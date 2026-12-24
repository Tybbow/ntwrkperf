package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/telemetry"
)

// Santé de la plateforme : GET /api/admin/platform (administration). L'état de chaque composant (voir telemetry.Evaluate), le
// détail du checker et de l'API, les tendances lues dans les échantillons et la chronologie des changements d'état.
// Réglage des alertes internes : GET/PUT /api/settings/platform {alert_mode: off | observe | notify}.

// platformWindows : les fenêtres de tendance proposées, et le pas de leurs points (au plus 300 points).
var platformWindows = map[string]struct{ span, step time.Duration }{
	"1h":  {time.Hour, 5 * time.Minute},
	"24h": {24 * time.Hour, 15 * time.Minute},
	"7d":  {7 * 24 * time.Hour, time.Hour},
	"14d": {14 * 24 * time.Hour, 2 * time.Hour},
}

// PlatformInput lit ce qu'il faut pour juger de la santé de la plateforme. La base injoignable n'est pas une erreur : c'est
// une entrée (DBReachable faux), et le checker est alors « inconnu », pas « arrêté ».
func (s *Server) PlatformInput(ctx context.Context, now time.Time) telemetry.HealthInput {
	in := telemetry.HealthInput{Now: now, API: s.tel.snapshot(s.store)}
	pctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	start := time.Now()
	if err := s.store.DB.PingContext(pctx); err != nil {
		return in
	}
	ping := float64(time.Since(start)) / float64(time.Millisecond)
	in.PingMs = &ping
	hb, err := s.store.LastHeartbeat(pctx)
	if err != nil {
		return in
	}
	in.DBReachable = true
	if hb != nil {
		in.BeatAt, in.Checker = &hb.At, hb.Telemetry
	}
	in.CheckerPrev = s.previousCheckerSample(pctx, now)
	in.APIPrev = s.previousAPISample(pctx, now)
	in.Partitions, in.LastDay, _ = s.store.PartitionSpan(pctx)
	return in
}

// previous… : l'échantillon le plus récent qui a au moins telemetry.WindowMin (au plus 15 minutes), pour une fenêtre.
func (s *Server) previousCheckerSample(ctx context.Context, now time.Time) *telemetry.CheckerSnapshot {
	list, err := s.store.PlatformSamples(ctx, "checker", now.Add(-15*time.Minute))
	if err != nil {
		return nil
	}
	for i := len(list) - 1; i >= 0; i-- {
		if now.Sub(list[i].At) >= telemetry.WindowMin {
			var snap telemetry.CheckerSnapshot
			if json.Unmarshal(list[i].Data, &snap) == nil {
				return &snap
			}
			return nil
		}
	}
	return nil
}

func (s *Server) previousAPISample(ctx context.Context, now time.Time) *telemetry.APISnapshot {
	list, err := s.store.PlatformSamples(ctx, "api", now.Add(-15*time.Minute))
	if err != nil {
		return nil
	}
	for i := len(list) - 1; i >= 0; i-- {
		if now.Sub(list[i].At) >= telemetry.WindowMin && list[i].Gen == s.tel.proc.Gen {
			var snap telemetry.APISnapshot
			if json.Unmarshal(list[i].Data, &snap) == nil {
				return &snap
			}
			return nil
		}
	}
	return nil
}

type quantiles struct {
	P50 *float64 `json:"p50_ms"`
	P95 *float64 `json:"p95_ms"`
	Max *float64 `json:"max_ms"`
}

func quantilesOf(h telemetry.HistSnap) quantiles {
	q := quantiles{P50: h.Quantile(0.5), P95: h.Quantile(0.95)}
	if h.Count > 0 {
		m := h.MaxMs
		q.Max = &m
	}
	return q
}

type checkerWindowView struct {
	From       time.Time            `json:"from"`
	To         time.Time            `json:"to"`
	SinceBoot  bool                 `json:"since_boot"`
	Slots      telemetry.SlotCounts `json:"slots"`
	Results    map[string]uint64    `json:"results"`
	Coverage   *float64             `json:"coverage"`
	Lateness   quantiles            `json:"lateness"`
	Write      quantiles            `json:"write"`
	Reconciled bool                 `json:"reconciled"`
}

// checkerPoint, apiPoint : un point de tendance. Restart : un démarrage a eu lieu dans la tranche (les compteurs y repartent
// de zéro ; rien n'est soustrait d'une génération à l'autre). Les champs nil ne sont pas mesurés dans la tranche.
type checkerPoint struct {
	At          time.Time `json:"at"`
	Restart     bool      `json:"restart,omitempty"`
	Samples     int       `json:"samples"`
	Eligible    uint64    `json:"eligible"`
	Missed      uint64    `json:"missed"`
	Suspended   uint64    `json:"suspended"`
	Persisted   uint64    `json:"persisted"`
	Ignored     uint64    `json:"ignored"`
	WriteFailed uint64    `json:"write_failed"`
	Failures    uint64    `json:"target_failures"` // résultats persistés en échec (cibles), à part de la collecte
	Coverage    *float64  `json:"coverage"`
	LateP95     *float64  `json:"late_p95_ms"`
	WriteP95    *float64  `json:"write_p95_ms"`
	RSS         *uint64   `json:"rss_bytes"`
	Goroutines  int       `json:"goroutines"`
}

type apiPoint struct {
	At       time.Time `json:"at"`
	Restart  bool      `json:"restart,omitempty"`
	Samples  int       `json:"samples"`
	Count    uint64    `json:"count"`
	Server   uint64    `json:"server_errors"`
	Timeouts uint64    `json:"timeouts"`
	P95      *float64  `json:"p95_ms"`
	RSS      *uint64   `json:"rss_bytes"`
}

type platformReport struct {
	Now        time.Time                  `json:"now"`
	Window     string                     `json:"window"`
	AlertMode  string                     `json:"alert_mode"`
	Overall    string                     `json:"overall"`
	Components []telemetry.Component      `json:"components"`
	BeatAt     *time.Time                 `json:"heartbeat_at"`
	Checker    *telemetry.CheckerSnapshot `json:"checker"`
	CheckerWin *checkerWindowView         `json:"checker_window"`
	API        telemetry.APISnapshot      `json:"api"`
	Database   struct {
		Reachable  bool       `json:"reachable"`
		PingMs     *float64   `json:"ping_ms"`
		Partitions int        `json:"partitions"`
		LastDay    *time.Time `json:"last_partition_day"`
	} `json:"database"`
	Trends struct {
		Step    float64        `json:"step_seconds"`
		Checker []checkerPoint `json:"checker"`
		API     []apiPoint     `json:"api"`
	} `json:"trends"`
	Events []db.PlatformEvent `json:"events"`
	Bounds []float64          `json:"bounds_ms"`
}

func (s *Server) platformHealth(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	win := r.URL.Query().Get("window")
	spec, ok := platformWindows[win]
	if !ok {
		win, spec = "24h", platformWindows["24h"]
	}
	in := s.PlatformInput(r.Context(), now)
	rep := platformReport{Now: now.UTC(), Window: win, Components: telemetry.Evaluate(in), BeatAt: in.BeatAt, Checker: in.Checker,
		API: in.API, Events: []db.PlatformEvent{}, Bounds: telemetry.Bounds(), AlertMode: AlertModeObserve}
	rep.Overall = telemetry.Worst(rep.Components)
	rep.Database.Reachable, rep.Database.PingMs, rep.Database.Partitions, rep.Database.LastDay = in.DBReachable, in.PingMs, in.Partitions, in.LastDay
	rep.Trends.Step = spec.step.Seconds()
	rep.Trends.Checker, rep.Trends.API = []checkerPoint{}, []apiPoint{}
	if in.Checker != nil {
		cw := telemetry.WindowOf(*in.Checker, in.CheckerPrev)
		rep.CheckerWin = &checkerWindowView{From: cw.From, To: cw.To, SinceBoot: cw.SinceBoot, Slots: cw.Slots, Results: cw.Results,
			Coverage: cw.Coverage(), Lateness: quantilesOf(cw.Lateness), Write: quantilesOf(cw.Write), Reconciled: in.Checker.Slots.Reconciled()}
	}
	if in.DBReachable {
		ctx := r.Context()
		if mode, err := s.store.PlatformAlertMode(ctx); err == nil {
			rep.AlertMode = mode
		}
		from := now.Add(-spec.span)
		if list, err := s.store.PlatformSamples(ctx, "checker", from.Add(-10*time.Minute)); err == nil {
			rep.Trends.Checker = checkerTrend(list, from, spec.step)
		}
		if list, err := s.store.PlatformSamples(ctx, "api", from.Add(-10*time.Minute)); err == nil {
			rep.Trends.API = apiTrend(list, from, spec.step)
		}
		if evs, err := s.store.PlatformEvents(ctx, from, 200); err == nil {
			rep.Events = evs
		}
	}
	writeJSON(w, http.StatusOK, rep)
}

// checkerTrend : les écarts entre échantillons successifs de la même génération, regroupés par tranche de step. Le premier
// échantillon d'une génération ne donne rien (pas de point de départ) : sa tranche est marquée Restart.
func checkerTrend(list []db.PlatformSample, from time.Time, step time.Duration) []checkerPoint {
	type acc struct {
		p        checkerPoint
		late, wr telemetry.HistSnap
	}
	var out []*acc
	idx := map[int64]*acc{}
	var prev *telemetry.CheckerSnapshot
	for _, sm := range list {
		var cur telemetry.CheckerSnapshot
		if json.Unmarshal(sm.Data, &cur) != nil {
			continue
		}
		if sm.At.Before(from) {
			prev = &cur
			continue
		}
		key := sm.At.Truncate(step).Unix()
		a := idx[key]
		if a == nil {
			a = &acc{p: checkerPoint{At: sm.At.Truncate(step).UTC()}}
			idx[key] = a
			out = append(out, a)
		}
		a.p.Samples++
		a.p.RSS, a.p.Goroutines = cur.Resources.RSSBytes, cur.Resources.Goroutines
		if prev == nil || prev.Gen != cur.Gen {
			a.p.Restart = true
			prev = &cur
			continue
		}
		w := telemetry.WindowOf(cur, prev)
		w.Slots.InFlight = 0
		a.p.Eligible += w.Slots.Eligible
		a.p.Missed += w.Slots.Missed
		a.p.Suspended += w.Slots.Suspended
		a.p.Persisted += w.Slots.Persisted
		a.p.Ignored += w.Slots.IgnoredNetwork
		a.p.WriteFailed += w.Slots.WriteFailed
		for k, v := range w.Results {
			if k != "ok" && k != "maintenance" {
				a.p.Failures += v
			}
		}
		a.late, a.wr = a.late.Add(w.Lateness), a.wr.Add(w.Write)
		prev = &cur
	}
	res := make([]checkerPoint, 0, len(out))
	for _, a := range out {
		done := a.p.Persisted + a.p.Ignored + a.p.WriteFailed + a.p.Missed
		if done > 0 {
			v := float64(a.p.Persisted) / float64(done)
			a.p.Coverage = &v
		}
		a.p.LateP95, a.p.WriteP95 = a.late.Quantile(0.95), a.wr.Quantile(0.95)
		res = append(res, a.p)
	}
	return res
}

func apiTrend(list []db.PlatformSample, from time.Time, step time.Duration) []apiPoint {
	type acc struct {
		p   apiPoint
		lat telemetry.HistSnap
	}
	var out []*acc
	idx := map[int64]*acc{}
	var prev *telemetry.APISnapshot
	for _, sm := range list {
		var cur telemetry.APISnapshot
		if json.Unmarshal(sm.Data, &cur) != nil {
			continue
		}
		if sm.At.Before(from) {
			prev = &cur
			continue
		}
		key := sm.At.Truncate(step).Unix()
		a := idx[key]
		if a == nil {
			a = &acc{p: apiPoint{At: sm.At.Truncate(step).UTC()}}
			idx[key] = a
			out = append(out, a)
		}
		a.p.Samples++
		a.p.RSS = cur.Resources.RSSBytes
		if prev == nil || prev.Gen != cur.Gen {
			a.p.Restart = true
			prev = &cur
			continue
		}
		for g, r := range cur.Routes {
			pr := prev.Routes[g]
			a.p.Count += telemetry.Delta(r.Count, pr.Count)
			a.p.Server += telemetry.Delta(r.Server, pr.Server)
			a.p.Timeouts += telemetry.Delta(r.Timeouts, pr.Timeouts)
		}
		a.lat = a.lat.Add(cur.Latency.Sub(prev.Latency))
		prev = &cur
	}
	res := make([]apiPoint, 0, len(out))
	for _, a := range out {
		a.p.P95 = a.lat.Quantile(0.95)
		res = append(res, a.p)
	}
	return res
}

// ---------- réglage des alertes internes ----------

const (
	AlertModeOff     = "off"
	AlertModeObserve = "observe"
	AlertModeNotify  = "notify"
)

func (s *Server) getPlatformSettings(w http.ResponseWriter, r *http.Request) {
	mode, err := s.store.PlatformAlertMode(r.Context())
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"alert_mode": mode})
}

func (s *Server) putPlatformSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		AlertMode string `json:"alert_mode"`
	}
	raw, ok := readBody(w, r)
	if !ok {
		return
	}
	if err := decodeStrict(raw, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	switch in.AlertMode {
	case AlertModeOff, AlertModeObserve, AlertModeNotify:
	default:
		writeErr(w, http.StatusBadRequest, "alert_mode : off, observe ou notify")
		return
	}
	if err := s.store.SetPlatformAlertMode(r.Context(), in.AlertMode); err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"alert_mode": in.AlertMode})
}
