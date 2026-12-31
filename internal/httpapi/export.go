package httpapi

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/model"
)

// Une nouvelle colonne s'ajoute à la fin : un script qui lit les autres par leur place n'est pas dérangé. Les colonnes de phase valent 0
// quand la phase n'a pas eu lieu, comme avant : etats_phases le dit.
var exportHeader = []string{"heure_utc", "succes", "code", "erreur", "dns_ms", "connexion_ms", "tls_ms",
	"ttfb_ms", "download_ms", "total_ms", "taille_octets", "ip", "serveur_dns", "proxy_ms", "via_proxy",
	"redirections", "redirections_ms", "parcours_ms", "requete_finale_ms", "perimetre", "etats_phases", "phase_echec", "etape_echec"}

func exportRow(c model.Check) []string {
	f := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	row := []string{c.CheckedAt.UTC().Format(time.RFC3339Nano), strconv.FormatBool(c.Success), strconv.Itoa(c.StatusCode),
		csvText(c.Error), f(c.DNSMs), f(c.ConnectMs), f(c.TLSMs), f(c.TTFBMs), f(c.DownloadMs), f(c.TotalMs),
		strconv.FormatInt(c.SizeBytes, 10), csvText(c.IP), csvText(c.DNSServer), f(c.ProxyMs), strconv.FormatBool(c.ViaProxy)}
	var redirects, redirect, whole, last, step string // vides : inconnu, ou sans objet
	if c.Redirects != nil {
		redirects = strconv.Itoa(*c.Redirects)
	}
	if c.RedirectMs != nil {
		redirect = f(*c.RedirectMs)
	}
	if path, final, ok := c.PathTimes(); ok {
		whole, last = f(path), f(final)
	}
	if c.FailedStep > 0 {
		step = strconv.Itoa(c.FailedStep)
	}
	return append(row, redirects, redirect, whole, last, c.MeasureScope, phaseStates(c), c.FailedPhase, step)
}

// phaseStates : « dns=skipped tls=failed », dans l'ordre du parcours ; vide quand chaque phase a été mesurée.
func phaseStates(c model.Check) string {
	var out []string
	for p := model.PhaseDNS; p <= model.PhaseRedirect; p++ {
		if st, ok := c.PhaseStates[p.String()]; ok {
			out = append(out, p.String()+"="+string(st))
		}
	}
	return strings.Join(out, " ")
}

// csvText neutralise un texte qu'un tableur prendrait pour une formule (=, +, -, @, tabulation, retour chariot au début) :
// un message d'erreur peut reprendre ce que le serveur surveillé a répondu, et le CSV est public.
func csvText(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// Résumés par heure ou par jour (precision=hour ou day) : la même tranche que les graphiques, pour les périodes plus
// anciennes que les mesures brutes.
var exportSummaryHeader = []string{"heure_utc", "requetes", "reussies", "depassements", "dns_ms", "connexion_ms", "tls_ms", "ttfb_ms",
	"download_ms", "total_ms", "p95_ms", "moyenne_tronquee_ms", "min_ms", "max_ms", "taille_octets", "proxy_ms", "exclues", "perimetre"}

// exportSummary : un résumé en JSON, avec le périmètre de ses durées.
type exportSummary struct {
	model.Bucket
	MeasureScope string `json:"measure_scope,omitempty"`
}

func exportSummaryRow(b model.Bucket) []string {
	f := func(v *float64) string {
		if v == nil {
			return ""
		}
		return strconv.FormatFloat(*v, 'f', -1, 64)
	}
	n := strconv.Itoa
	return []string{b.T.UTC().Format(time.RFC3339), n(b.Checks), n(b.Successes), n(b.Violations), f(b.AvgDNSMs), f(b.AvgConnect),
		f(b.AvgTLSMs), f(b.AvgTTFBMs), f(b.AvgDownload), f(b.AvgTotalMs), f(b.P95TotalMs), f(b.TrimMeanMs), f(b.MinTotalMs),
		f(b.MaxTotalMs), f(b.AvgSize), f(b.AvgProxyMs), n(b.Excluded), b.Scope.String()}
}

// exportName : nom du fichier téléchargé. L'identifiant est celui que montre l'API, jamais le numéro interne.
func exportName(id model.ID, from time.Time, format, precision string) string {
	kind := "requetes"
	if precision != "" {
		kind = "resumes-" + precision
	}
	return fmt.Sprintf("%s-%s-%s.%s", kind, id, from.Format("2006-01-02"), format)
}

// exportSummaries écrit les résumés par heure ou par jour terminés de la période, du plus ancien au plus récent. Ils sont
// lus comme les séries (Store.Series) : dans les mesures brutes tant qu'elles existent, puis dans les cumuls ; un résumé
// par heure reste donc possible sans cumuls d'une heure (conservation à 0) et pour les heures pas encore cumulées.
func (s *Server) exportSummaries(r *http.Request, id model.ID, daily bool, from, to time.Time, write func([]string, any) error) error {
	step := time.Hour
	if daily {
		step = 24 * time.Hour
	}
	lo, hi := from.Truncate(step), to.Truncate(step) // la tranche en cours n'est pas finie
	if lo.Before(from) {
		lo = lo.Add(step) // une tranche commencée avant la période n'en fait pas partie
	}
	if !lo.Before(hi) {
		return nil
	}
	series, err := s.store.Series(r.Context(), db.ByMonitor, []model.ID{id}, lo, hi, step)
	if err != nil || len(series) == 0 {
		return err
	}
	mode := s.proxyDisplay(r.Context())
	for _, b := range series[0].Buckets {
		if b.Checks == 0 {
			continue
		}
		shapeBucket(&b, mode)
		b.Maint = nil // les temps en maintenance ne servent qu'à la courbe : l'export ne les donne pas
		if err := write(exportSummaryRow(b), exportSummary{b, b.Scope.String()}); err != nil {
			return err
		}
	}
	return nil
}

// Un export parcourt toutes les mesures de la période (jusqu'à 365 jours) et il est public : quelques-uns à la fois
// suffisent, au-delà la réponse est 429 plutôt que d'occuper toutes les connexions à la base.
const maxExports = 2

var exportSlots = make(chan struct{}, maxExports)

// GET /api/monitors/{id}/export?range=yesterday&tz=Europe/Paris&format=csv
//
// Tous les checks de la période en une seule réponse (CSV par défaut, ou format=json), du plus ancien au
// plus récent. C'est l'API qui parcourt la base : le client n'a pas à paginer.
func (s *Server) exportChecks(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	select {
	case exportSlots <- struct{}{}:
		defer func() { <-exportSlots }()
	default:
		w.Header().Set("Retry-After", "10")
		writeErr(w, http.StatusTooManyRequests, "Des exports sont déjà en cours : réessayez dans un instant.")
		return
	}

	format := "csv" // liste blanche : csv (défaut) ou json
	if r.URL.Query().Get("format") == "json" {
		format = "json"
	}
	// precision : les mesures brutes (défaut), ou les résumés par heure (hour) ou par jour (day), qui remontent plus loin.
	precision := r.URL.Query().Get("precision")
	switch precision {
	case "", "raw":
		precision = ""
	case "hour", "day":
	default:
		writeErr(w, http.StatusBadRequest, "precision : raw (défaut), hour ou day")
		return
	}
	from, to := period(r)
	if _, err := s.store.GetMonitor(r.Context(), id); err != nil {
		dbErr(w, err)
		return
	}

	w.Header().Set("Content-Disposition", `attachment; filename="`+exportName(id, from, format, precision)+`"`)
	// Un export d'un an dépasse la limite d'écriture du serveur (90 s) : il a la sienne.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(15 * time.Minute))

	// write écrit une ligne : le CSV prend ses cellules, le JSON l'objet.
	header := exportHeader
	if precision != "" {
		header = exportSummaryHeader
	}
	var write func(cells []string, v any) error
	var finish func() error
	if format == "csv" {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		cw := csv.NewWriter(w)
		_ = cw.Write(header)
		write = func(cells []string, _ any) error { return cw.Write(cells) }
		finish = func() error { cw.Flush(); return cw.Error() }
	} else {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		enc := json.NewEncoder(w)
		enc.SetEscapeHTML(false)
		_, _ = w.Write([]byte("[\n"))
		first := true
		write = func(_ []string, v any) error {
			if !first {
				if _, err := w.Write([]byte(",\n")); err != nil {
					return err
				}
			}
			first = false
			return enc.Encode(v)
		}
		finish = func() error { _, err := w.Write([]byte("]\n")); return err }
	}
	var err error
	if precision == "" {
		mode := s.proxyDisplay(r.Context())
		err = s.store.EachCheck(r.Context(), id, from, to, func(c model.Check) error { shapeCheck(&c, mode); return write(exportRow(c), c) })
	} else {
		err = s.exportSummaries(r, id, precision == "day", from, to, write)
	}
	if err == nil {
		err = finish()
	}
	if err != nil {
		// Les en-têtes sont déjà partis : le code de réponse ne peut plus changer. La connexion est coupée sans fin de
		// réponse : le téléchargement échoue au lieu de laisser un fichier tronqué qui aurait l'air complet.
		slog.Error("export interrompu", "event", "export.failed", "monitor_id", id, "request_id", w.Header().Get(requestIDHeader), "err", err)
		panic(http.ErrAbortHandler)
	}
}
