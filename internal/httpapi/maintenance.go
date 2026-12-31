package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"monitoring/internal/logging"
	"monitoring/internal/maintenance"
	"monitoring/internal/model"
)

// Maintenance planifiée d'une URL (Administration > Gérer les URL > Maintenance). Tout est réservé à qui gère l'URL, lecture
// comprise : nom et commentaire sont internes. L'aperçu et l'exécution partagent le même calcul (internal/maintenance).

const (
	maxMaintenanceName = 120
	maxMaintenanceNote = 2000
	previewSlots       = 5
	historyPage        = 20
)

// maintenanceForm : ce que le formulaire envoie. La fin d'une plage se donne par sa durée ou par sa date et son heure.
type maintenanceForm struct {
	Name       string           `json:"name"`
	Note       string           `json:"note"`
	Mode       string           `json:"mode"`
	Timezone   string           `json:"timezone"`
	Rule       maintenance.Rule `json:"rule"`
	Immediate  bool             `json:"immediate"`
	EndDate    string           `json:"end_date"`
	EndTime    string           `json:"end_time"`
	RequestKey string           `json:"request_key"`
}

// formError : refus d'une saisie ; suggest propose une heure quand celle demandée n'existe pas.
type formError struct{ msg, suggest string }

func (e formError) Error() string { return e.msg }

func refuse(msg string) error { return formError{msg: msg} }

func writeFormErr(w http.ResponseWriter, err error) {
	var f formError
	if errors.As(err, &f) {
		body := map[string]string{"error": f.msg}
		if f.suggest != "" {
			body["error"] += " : première heure possible " + f.suggest
			body["suggest_time"] = f.suggest
		}
		writeJSON(w, http.StatusBadRequest, body)
		return
	}
	dbErr(w, err)
}

// build vérifie une saisie et la ramène à une programmation. from : aucune occurrence ne commence avant.
func (f maintenanceForm) build(monitorID model.ID, now time.Time) (x model.MaintenanceSeries, from time.Time, err error) {
	x = model.MaintenanceSeries{MonitorID: monitorID, Name: strings.TrimSpace(f.Name), Note: strings.TrimSpace(f.Note),
		Mode: f.Mode, Timezone: f.Timezone, Rule: f.Rule, RequestKey: f.RequestKey}
	if x.Mode == "" {
		x.Mode = model.ModeObserve
	}
	if x.Mode != model.ModeObserve && x.Mode != model.ModeSuspend {
		return x, from, refuse("mode inconnu")
	}
	if utf8.RuneCountInString(x.Name) > maxMaintenanceName || utf8.RuneCountInString(x.Note) > maxMaintenanceNote || len(x.RequestKey) > 64 {
		return x, from, refuse("nom ou commentaire trop long")
	}
	loc, err := time.LoadLocation(x.Timezone)
	if x.Timezone == "" || x.Timezone == "Local" || err != nil {
		return x, from, refuse("fuseau horaire inconnu")
	}
	from = now
	if f.Immediate {
		if x.Rule.Kind != maintenance.Once {
			return x, from, refuse("le début immédiat vaut pour une maintenance ponctuelle")
		}
		from = now.Truncate(time.Minute) // le formulaire et la règle comptent à la minute
		local := from.In(loc)
		x.Rule.Date, x.Rule.Time = local.Format("2006-01-02"), local.Format("15:04")
	}
	// Fin donnée par sa date et son heure : la durée est le temps écoulé entre les deux instants.
	if f.EndDate != "" || f.EndTime != "" {
		start, ok, _ := maintenance.Instant(loc, x.Rule.Date, x.Rule.Time)
		end, endOK, _ := maintenance.Instant(loc, f.EndDate, f.EndTime)
		if !endOK {
			return x, from, refuse("la date ou l'heure de fin n'existe pas")
		}
		if ok {
			if !end.After(start) {
				return x, from, refuse("la fin doit suivre le début")
			}
			x.Rule.Minutes = int(end.Sub(start) / time.Minute)
		} else if x.Rule.Minutes == 0 {
			x.Rule.Minutes = 1 // le début n'existe pas : refusé plus bas avec une proposition
		}
	}
	if err := x.Rule.Validate(); err != nil {
		return x, from, refuse(err.Error())
	}
	if x.Rule.Kind == maintenance.Once {
		start, ok, _ := maintenance.Instant(loc, x.Rule.Date, x.Rule.Time)
		if !ok {
			return x, from, formError{msg: "cette heure n'existe pas ce jour-là (passage à l'heure d'été)", suggest: nextExisting(loc, x.Rule.Date, x.Rule.Time)}
		}
		if start.Before(from.Add(-time.Minute)) {
			return x, from, refuse("une maintenance ne peut pas commencer dans le passé")
		}
		if f.Immediate {
			from = start
		} else if start.Before(from) {
			from = start // la minute en cours
		}
		return x, from, nil
	}
	if x.Rule.Date < now.In(loc).Format("2006-01-02") {
		return x, from, refuse("une série ne peut pas commencer dans le passé")
	}
	// L'occurrence d'aujourd'hui est déjà passée : la série commence à la suivante, sans la compter parmi les N.
	for range 3 {
		first := x.Rule.Slots(loc, time.Time{}, time.Time{}, 1)
		i := slices.IndexFunc(first, func(s maintenance.Slot) bool { return s.Skipped == "" })
		if i < 0 || !first[i].Start.Before(now) {
			break
		}
		d, _ := time.Parse("2006-01-02", first[i].Date)
		x.Rule.Date = d.AddDate(0, 0, 1).Format("2006-01-02")
	}
	if !slices.ContainsFunc(x.Rule.Slots(loc, now, time.Time{}, 1), func(s maintenance.Slot) bool { return s.Skipped == "" }) {
		return x, from, refuse("cette règle ne donne aucune occurrence à venir")
	}
	return x, from, nil
}

// nextExisting : la première heure qui existe après une heure sautée par le passage à l'heure d'été.
func nextExisting(loc *time.Location, date, clock string) string {
	t, err := time.Parse("15:04", clock)
	if err != nil {
		return ""
	}
	for i := 1; i <= 180; i++ {
		c := t.Add(time.Duration(i) * time.Minute).Format("15:04")
		if _, ok, _ := maintenance.Instant(loc, date, c); ok {
			return c
		}
	}
	return ""
}

// managedMonitor : l'URL du chemin, pour qui la gère.
func (s *Server) managedMonitor(w http.ResponseWriter, r *http.Request) (model.Monitor, bool) {
	id, ok := pathID(w, r)
	if !ok {
		return model.Monitor{}, false
	}
	m, err := s.store.GetMonitor(r.Context(), id)
	if err != nil {
		dbErr(w, err)
		return model.Monitor{}, false
	}
	if a := actorOf(r); !a.admin() && !a.perimeter.Manage[m.DomainID] {
		writeErr(w, http.StatusForbidden, "droits insuffisants")
		return model.Monitor{}, false
	}
	return m, true
}

// managedSeries : la programmation du chemin, qui doit être celle de l'URL.
func (s *Server) managedSeries(w http.ResponseWriter, r *http.Request) (model.Monitor, model.MaintenanceSeries, bool) {
	m, ok := s.managedMonitor(w, r)
	if !ok {
		return m, model.MaintenanceSeries{}, false
	}
	id, ok := model.ParseID(r.PathValue("series"))
	if !ok {
		writeErr(w, http.StatusNotFound, "introuvable")
		return m, model.MaintenanceSeries{}, false
	}
	x, err := s.store.OneSeries(r.Context(), m.ID, id)
	if err != nil {
		dbErr(w, err)
		return m, x, false
	}
	return m, x, true
}

// comingOf : les occurrences à venir d'une série après now, au plus n. written : ses occurrences déjà écrites, par début
// d'origine ; elles l'emportent sur le calcul (déplacées, ignorées).
func comingOf(x model.MaintenanceSeries, written []model.Occurrence, now time.Time, n int) []model.Occurrence {
	loc, err := time.LoadLocation(x.Timezone)
	if err != nil || x.SuspendedAt != nil {
		return nil
	}
	var out []model.Occurrence
	seen := map[int64]bool{}
	for _, o := range written {
		if o.SeriesID != x.ID {
			continue
		}
		seen[o.OriginalStart.Unix()] = true
		if o.Status == model.OccurrencePlanned && o.StartsAt.After(now) {
			out = append(out, o)
		}
	}
	for _, slot := range x.Rule.Slots(loc, now, time.Time{}, n+len(seen)+1) {
		if slot.Skipped != "" || !slot.Start.After(now) || seen[slot.Start.Unix()] || x.EndsBefore != nil && !slot.Start.Before(*x.EndsBefore) {
			continue
		}
		out = append(out, model.Occurrence{SeriesID: x.ID, MonitorID: x.MonitorID, OriginalStart: slot.Start, StartsAt: slot.Start,
			EndsAt: slot.End, Mode: x.Mode, Name: x.Name, Note: x.Note, Status: model.OccurrencePlanned})
	}
	slices.SortFunc(out, func(a, b model.Occurrence) int { return a.StartsAt.Compare(b.StartsAt) })
	return out[:min(n, len(out))]
}

// seriesView : une programmation, sa prochaine occurrence et ce qu'il lui reste d'un « après N occurrences ».
type seriesView struct {
	model.MaintenanceSeries
	Next      *model.Occurrence `json:"next"`
	Remaining int               `json:"remaining,omitempty"`
}

func (s *Server) maintenancePage(w http.ResponseWriter, r *http.Request) {
	m, ok := s.managedMonitor(w, r)
	if !ok {
		return
	}
	ctx, now := r.Context(), time.Now()
	var before *time.Time
	var beforeID model.ID
	if v := r.URL.Query().Get("before"); v != "" {
		t, err := time.Parse(time.RFC3339Nano, v)
		id, ok := model.ParseID(r.URL.Query().Get("before_id"))
		if err != nil || !ok {
			writeErr(w, http.StatusBadRequest, "repère d'historique invalide")
			return
		}
		before, beforeID = &t, id
	}
	list, err := s.store.MaintenanceSeries(ctx, m.ID)
	if err != nil {
		dbErr(w, err)
		return
	}
	written, err := s.store.SeriesOccurrences(ctx, m.ID, now)
	if err != nil {
		dbErr(w, err)
		return
	}
	history, err := s.store.History(ctx, m.ID, before, beforeID, historyPage+1)
	if err != nil {
		dbErr(w, err)
		return
	}
	// Le curseur d'historique porte l'identifiant interne de la dernière ligne rendue.
	var next map[string]string
	if len(history) > historyPage {
		last := history[historyPage-1]
		next = map[string]string{"before": last.StartsAt.Format(time.RFC3339Nano), "before_id": last.ID.String()}
		history = history[:historyPage]
	}
	suspended := map[model.ID]*time.Time{}
	views, upcoming := []seriesView{}, []model.Occurrence{}
	for _, x := range list {
		suspended[x.ID] = x.SuspendedAt
		coming := comingOf(x, written, now, previewSlots)
		upcoming = append(upcoming, coming...)
		v := seriesView{MaintenanceSeries: x}
		if len(coming) > 0 {
			v.Next = &coming[0]
		}
		if loc, err := time.LoadLocation(x.Timezone); err == nil && x.Rule.Count > 0 && v.Next != nil {
			v.Remaining = x.Rule.Count - x.Rule.Before(loc, v.Next.OriginalStart)
		}
		views = append(views, v)
	}
	slices.SortFunc(upcoming, func(a, b model.Occurrence) int { return a.StartsAt.Compare(b.StartsAt) })
	active := []model.Occurrence{}
	for _, o := range written {
		if at := suspended[o.SeriesID]; o.ActiveAt(now) && (at == nil || o.StartsAt.Before(*at)) {
			active = append(active, o)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"monitor": map[string]any{"id": m.ID, "name": m.Name, "url": m.URL, "method": m.Method, "domain_id": m.DomainID,
			"enabled": m.Enabled, "interval_seconds": m.IntervalSeconds},
		"planned": m.Planned, "active": active, "upcoming": upcoming[:min(previewSlots, len(upcoming))],
		"series": views, "history": history, "history_next": next,
	})
}

// overlap : une plage déjà prévue qui recoupe l'aperçu.
type overlap struct {
	Name  string    `json:"name"`
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
	Mode  string    `json:"mode"`
}

func (s *Server) overlaps(ctx context.Context, monitorID model.ID, slots []maintenance.Slot, except model.ID, now time.Time) ([]overlap, error) {
	out := []overlap{}
	list, err := s.store.MaintenanceSeries(ctx, monitorID)
	if err != nil {
		return nil, err
	}
	written, err := s.store.SeriesOccurrences(ctx, monitorID, now)
	if err != nil {
		return nil, err
	}
	for _, x := range list {
		if x.ID == except {
			continue
		}
		others := comingOf(x, written, now, 50)
		for _, o := range written { // ce qui est en cours recoupe aussi
			if o.SeriesID == x.ID && o.ActiveAt(now) {
				others = append(others, o)
			}
		}
		for _, o := range others {
			if slices.ContainsFunc(slots, func(n maintenance.Slot) bool {
				return n.Skipped == "" && n.Start.Before(o.End()) && o.StartsAt.Before(n.End)
			}) {
				out = append(out, overlap{o.Name, o.StartsAt, o.End(), o.Mode})
				break
			}
		}
	}
	return out, nil
}

// previewMaintenance : les cinq prochaines occurrences d'une saisie, ses dates sautées et les recoupements.
func (s *Server) previewMaintenance(w http.ResponseWriter, r *http.Request) {
	m, ok := s.managedMonitor(w, r)
	if !ok {
		return
	}
	var in struct {
		maintenanceForm
		Replaces model.ID `json:"replaces"` // la série modifiée : elle ne se recoupe pas elle-même
	}
	if !decodeBody(w, r, &in) {
		return
	}
	now := time.Now()
	x, from, err := in.build(m.ID, now)
	if err != nil {
		writeFormErr(w, err)
		return
	}
	loc, _ := time.LoadLocation(x.Timezone)
	slots := x.Rule.Slots(loc, from, time.Time{}, previewSlots)
	others, err := s.overlaps(r.Context(), m.ID, slots, in.Replaces, now)
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"slots": slots, "duration_minutes": x.Rule.Minutes, "overlaps": others})
}

func (s *Server) logWindow(ctx context.Context, event, message string, monitorID, seriesID model.ID, args ...any) {
	// Ni nom ni commentaire : ce sont des saisies libres.
	logging.Info(ctx, "", event, message, append([]any{"monitor_id", monitorID, "series_id", seriesID}, args...)...)
}

func (s *Server) createMaintenance(w http.ResponseWriter, r *http.Request) {
	m, ok := s.managedMonitor(w, r)
	if !ok {
		return
	}
	var in maintenanceForm
	if !decodeBody(w, r, &in) {
		return
	}
	if strings.TrimSpace(in.Name) == "" {
		writeErr(w, http.StatusBadRequest, "donnez un nom à l'intervention")
		return
	}
	now := time.Now()
	x, from, err := in.build(m.ID, now)
	if err != nil {
		writeFormErr(w, err)
		return
	}
	created, err := s.store.CreateSeries(r.Context(), &x, from)
	if err != nil {
		dbErr(w, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
		s.logWindow(r.Context(), "window.created", "maintenance planifiée créée", m.ID, x.ID, "mode", x.Mode)
	}
	writeJSON(w, status, x)
}

// replaceMaintenance : « cette occurrence et les suivantes ». La nouvelle programmation est écrite, puis l'ancienne est
// coupée à partir de from ; rien de ce qui a commencé ne change. Rejouée avec le même request_key, elle ne fait rien de plus.
func (s *Server) replaceMaintenance(w http.ResponseWriter, r *http.Request) {
	m, old, ok := s.managedSeries(w, r)
	if !ok {
		return
	}
	var in struct {
		maintenanceForm
		From time.Time `json:"from"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	now := time.Now()
	if strings.TrimSpace(in.Name) == "" || in.RequestKey == "" {
		writeErr(w, http.StatusBadRequest, "donnez un nom à l'intervention")
		return
	}
	if !in.From.After(now) {
		writeErr(w, http.StatusConflict, "cette occurrence a commencé : l'historique ne se réécrit pas")
		return
	}
	x, from, err := in.build(m.ID, now)
	if err != nil {
		writeFormErr(w, err)
		return
	}
	created, err := s.store.CreateSeries(r.Context(), &x, from)
	if err == nil && x.ID != old.ID {
		err = s.store.CutSeries(r.Context(), old.ID, in.From, false)
	}
	if err != nil {
		dbErr(w, err)
		return
	}
	if created {
		s.logWindow(r.Context(), "window.updated", "maintenance planifiée remplacée à partir d'une occurrence", m.ID, x.ID, "mode", x.Mode, "replaces_id", old.ID)
	}
	writeJSON(w, http.StatusOK, x)
}

// cancelMaintenance : plus d'occurrence à partir de ?from (absent : aucune à venir).
func (s *Server) cancelMaintenance(w http.ResponseWriter, r *http.Request) {
	m, x, ok := s.managedSeries(w, r)
	if !ok {
		return
	}
	from := time.Now()
	if v := r.URL.Query().Get("from"); v != "" {
		t, err := time.Parse(time.RFC3339Nano, v)
		if err != nil || !t.After(from) {
			writeErr(w, http.StatusConflict, "cette occurrence a commencé : l'historique ne se réécrit pas")
			return
		}
		from = t
	}
	if err := s.store.CutSeries(r.Context(), x.ID, from, x.Rule.Kind == maintenance.Once); err != nil {
		dbErr(w, err)
		return
	}
	s.logWindow(r.Context(), "window.cancelled", "maintenance planifiée annulée", m.ID, x.ID)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) suspendMaintenance(w http.ResponseWriter, r *http.Request) {
	m, x, ok := s.managedSeries(w, r)
	if !ok {
		return
	}
	if err := s.store.SuspendSeries(r.Context(), x.ID, time.Now()); err != nil {
		dbErr(w, err)
		return
	}
	s.logWindow(r.Context(), "window.series_suspended", "série de maintenances suspendue", m.ID, x.ID)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) resumeMaintenance(w http.ResponseWriter, r *http.Request) {
	m, x, ok := s.managedSeries(w, r)
	if !ok {
		return
	}
	if err := s.store.ResumeSeries(r.Context(), x, time.Now()); err != nil {
		dbErr(w, err)
		return
	}
	s.logWindow(r.Context(), "window.series_resumed", "série de maintenances reprise", m.ID, x.ID)
	w.WriteHeader(http.StatusNoContent)
}

// stopMaintenance termine maintenant l'intervention en cours ; l'heure de fin prévue reste dans l'historique.
func (s *Server) stopMaintenance(w http.ResponseWriter, r *http.Request) {
	m, x, ok := s.managedSeries(w, r)
	if !ok {
		return
	}
	n, err := s.store.StopSeries(r.Context(), x.ID, time.Now())
	if err != nil {
		dbErr(w, err)
		return
	}
	if n == 0 {
		writeErr(w, http.StatusConflict, "aucune intervention en cours")
		return
	}
	s.logWindow(r.Context(), "window.stopped", "maintenance planifiée terminée avant l'heure", m.ID, x.ID)
	w.WriteHeader(http.StatusNoContent)
}

// patchOccurrence : « cette occurrence » seulement. {"skip": true} l'ignore ; sinon elle est déplacée ou modifiée.
func (s *Server) patchOccurrence(w http.ResponseWriter, r *http.Request) {
	m, x, ok := s.managedSeries(w, r)
	if !ok {
		return
	}
	unix, err := strconv.ParseInt(r.PathValue("start"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusNotFound, "introuvable")
		return
	}
	var in struct {
		maintenanceForm
		Skip bool `json:"skip"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	now := time.Now()
	var moved model.MaintenanceSeries
	if !in.Skip {
		in.Rule.Kind, in.Immediate = maintenance.Once, false
		if moved, _, err = in.build(m.ID, now); err != nil {
			writeFormErr(w, err)
			return
		}
		if moved.Name == "" {
			writeErr(w, http.StatusBadRequest, "donnez un nom à l'intervention")
			return
		}
	}
	o, err := s.store.EnsureOccurrence(r.Context(), x, time.Unix(unix, 0).UTC())
	if errors.Is(err, sql.ErrNoRows) {
		writeErr(w, http.StatusNotFound, "cette occurrence n'existe pas")
		return
	}
	if err != nil {
		dbErr(w, err)
		return
	}
	event, message := "window.skipped", "occurrence de maintenance ignorée"
	if in.Skip {
		o.Status = model.OccurrenceSkipped
	} else {
		event, message = "window.updated", "occurrence de maintenance modifiée"
		loc, _ := time.LoadLocation(moved.Timezone)
		start, _, _ := maintenance.Instant(loc, moved.Rule.Date, moved.Rule.Time)
		o.StartsAt, o.EndsAt = start, start.Add(time.Duration(moved.Rule.Minutes)*time.Minute)
		o.Mode, o.Name, o.Note, o.Status = moved.Mode, moved.Name, moved.Note, model.OccurrencePlanned
	}
	changed, err := s.store.UpdateOccurrence(r.Context(), o)
	if err != nil {
		dbErr(w, err)
		return
	}
	if !changed {
		writeErr(w, http.StatusConflict, "cette occurrence a commencé : l'historique ne se réécrit pas")
		return
	}
	s.logWindow(r.Context(), event, message, m.ID, x.ID, "mode", o.Mode)
	w.WriteHeader(http.StatusNoContent)
}

// nextMaintenances : la prochaine maintenance de chaque URL que l'auteur gère, pour la liste d'administration.
func (s *Server) nextMaintenances(w http.ResponseWriter, r *http.Request) {
	next, err := s.store.NextMaintenances(r.Context(), time.Now())
	if err != nil {
		dbErr(w, err)
		return
	}
	a := actorOf(r)
	out := map[string]model.PlannedInterval{}
	for domainID, list := range next {
		if a.admin() && !a.perimeter.Read[domainID] || !a.admin() && !a.perimeter.Manage[domainID] {
			continue
		}
		for id, p := range list {
			out[id.String()] = p
		}
	}
	writeJSON(w, http.StatusOK, out)
}
