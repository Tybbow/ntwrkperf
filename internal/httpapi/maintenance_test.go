package httpapi

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/mail"
	"monitoring/internal/model"
)

// lastSunday : le dernier dimanche d'un mois, le jour des changements d'heure à Paris (mars et octobre).
func lastSunday(year int, month time.Month) time.Time {
	d := time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC)
	return d.AddDate(0, 0, -int(d.Weekday()))
}

func TestMaintenanceAPI(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL non défini (PostgreSQL requis)")
	}
	conn, err := db.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	store := db.NewStore(conn)
	if err := model.UseIDKey([]byte("une-clé-de-test-assez-longue")); err != nil {
		t.Fatal(err)
	}
	clean := func() { conn.Exec(`DELETE FROM domains WHERE name LIKE 'test-maintapi-%'`) }
	clean()
	t.Cleanup(clean)
	mk := func(name string) *model.Monitor {
		m := &model.Monitor{Name: name, URL: "https://test-maintapi-" + name + ".example/", Enabled: true, FailureThreshold: 3, IntervalSeconds: 60}
		if err := store.CreateMonitor(t.Context(), m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	m, other := mk("a"), mk("b")
	h := New(store, "k", "", mail.Config{Location: time.UTC}).Handler()
	base := "/api/monitors/" + m.ID.String() + "/maintenance"
	send := func(method, path string, body any, headers ...string) (int, []byte) {
		t.Helper()
		rd := strings.NewReader("")
		if body != nil {
			b, _ := json.Marshal(body)
			rd = strings.NewReader(string(b))
		}
		req := httptest.NewRequest(method, path, rd)
		req.Header.Set("X-API-Key", "k")
		for i := 0; i+1 < len(headers); i += 2 {
			req.Header.Set(headers[i], headers[i+1])
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w.Code, w.Body.Bytes()
	}
	type page struct {
		Active   []model.Occurrence `json:"active"`
		Upcoming []model.Occurrence `json:"upcoming"`
		Series   []seriesView       `json:"series"`
		History  []model.Occurrence `json:"history"`
		Planned  *model.PlannedNow  `json:"planned"`
	}
	read := func() page {
		t.Helper()
		code, raw := send("GET", base, nil)
		var p page
		if err := json.Unmarshal(raw, &p); code != 200 || err != nil {
			t.Fatalf("page : %d %s %v", code, raw, err)
		}
		return p
	}
	rule := func(kind, date, clock string, minutes int, more ...any) map[string]any {
		r := map[string]any{"kind": kind, "date": date, "time": clock, "duration_minutes": minutes}
		for i := 0; i+1 < len(more); i += 2 {
			r[more[i].(string)] = more[i+1]
		}
		return r
	}
	form := func(name, mode string, r map[string]any, more ...any) map[string]any {
		f := map[string]any{"name": name, "note": "commentaire-interne-secret", "mode": mode, "timezone": "Europe/Paris", "rule": r, "request_key": name}
		for i := 0; i+1 < len(more); i += 2 {
			f[more[i].(string)] = more[i+1]
		}
		return f
	}
	refused := func(what string, body map[string]any, want string) {
		t.Helper()
		if code, raw := send("POST", base, body); code != 400 || !strings.Contains(string(raw), want) {
			t.Errorf("%s : %d %s, attendu 400 « %s »", what, code, raw, want)
		}
	}
	year := time.Now().Year() + 1
	spring, autumn := lastSunday(year, time.March), lastSunday(year, time.October)
	day := func(d time.Time) string { return d.Format("2006-01-02") }

	// Saisies refusées.
	refused("passé", form("p", "observe", rule("once", "2020-01-01", "10:00", 30)), "dans le passé")
	refused("durée nulle", form("z", "observe", rule("once", day(spring.AddDate(0, 0, 1)), "10:00", 0)), "durée")
	refused("fin avant le début", form("f", "observe", rule("once", day(spring.AddDate(0, 0, 1)), "10:00", 0),
		"end_date", day(spring.AddDate(0, 0, 1)), "end_time", "09:00"), "doit suivre")
	refused("sans nom", form(" ", "observe", rule("once", day(spring), "10:00", 30)), "nom")
	refused("fuseau", form("tz", "observe", rule("once", day(spring), "10:00", 30), "timezone", "Lune/Base"), "fuseau")
	refused("heure sautée", form("h", "observe", rule("once", day(spring), "02:30", 30)), `"suggest_time":"03:00"`)

	// Aperçu d'une série hebdomadaire autour des deux changements d'heure.
	weekly := func(from time.Time) []struct {
		Date, Offset, Skipped string
		Repeats               bool
		Start, End            time.Time
	} {
		t.Helper()
		code, raw := send("POST", base+"/preview", form("Sauvegarde", "suspend", rule("weekly", day(from), "02:00", 60, "weekdays", []int{7})))
		var out struct {
			Slots []struct {
				Date, Offset, Skipped string
				Repeats               bool
				Start, End            time.Time
			} `json:"slots"`
		}
		if err := json.Unmarshal(raw, &out); code != 200 || err != nil {
			t.Fatalf("aperçu : %d %s", code, raw)
		}
		return out.Slots
	}
	if s := weekly(spring.AddDate(0, 0, -7)); len(s) != 6 || s[1].Date != day(spring) || s[1].Skipped != "missing_hour" || s[2].Offset != "+02:00" {
		t.Errorf("heure d'été : %+v", s)
	}
	if s := weekly(autumn); len(s) != 5 || !s[0].Repeats || s[0].Offset != "+02:00" || s[0].End.Sub(s[0].Start) != time.Hour || s[1].Offset != "+01:00" {
		t.Errorf("heure d'hiver : %+v", s)
	}
	if got := read(); len(got.Series) != 0 {
		t.Fatal("l'aperçu ne doit rien enregistrer")
	}

	// Intervention immédiate : créée une seule fois, même envoyée deux fois.
	now := form("Intervention", "observe", rule("once", "", "", 30), "immediate", true)
	code, raw := send("POST", base, now)
	var x model.MaintenanceSeries
	if json.Unmarshal(raw, &x); code != 201 {
		t.Fatalf("création : %d %s", code, raw)
	}
	if code, again := send("POST", base, now); code != 200 || !strings.Contains(string(again), x.ID.String()) {
		t.Errorf("double envoi : %d %s", code, again)
	}
	p := read()
	if len(p.Active) != 1 || p.Planned == nil || p.Planned.Mode != "observe" || len(p.Series) != 1 {
		t.Fatalf("intervention en cours : %+v", p)
	}

	// Ce que tout le monde voit : l'état, jamais le nom ni le commentaire. Un visiteur n'accède pas à la page.
	for _, headers := range [][]string{nil, {"X-Visitor", "1"}} {
		code, raw := send("GET", "/api/monitors/"+m.ID.String(), nil, headers...)
		if code != 200 || !strings.Contains(string(raw), `"status":"maintenance"`) || !strings.Contains(string(raw), `"planned":{"mode":"observe"`) {
			t.Errorf("URL en maintenance : %d %s", code, raw)
		}
		if strings.Contains(string(raw), "Intervention") || strings.Contains(string(raw), "secret") {
			t.Errorf("nom ou commentaire publié : %s", raw)
		}
	}
	for _, path := range []string{base, "/api/monitors/" + m.ID.String() + "/series"} {
		code, raw := send("GET", path, nil, "X-Visitor", "1")
		if path == base && code != 403 {
			t.Errorf("visiteur sur la page de maintenance : %d", code)
		}
		if strings.Contains(string(raw), "secret") {
			t.Errorf("commentaire publié par %s", path)
		}
	}

	// Une programmation n'est à personne d'autre qu'à son URL.
	if code, _ := send("POST", "/api/monitors/"+other.ID.String()+"/maintenance/"+x.ID.String()+"/stop", nil); code != 404 {
		t.Errorf("série d'une autre URL : %d, attendu 404", code)
	}

	// Fin anticipée : l'heure prévue reste, l'heure effective est notée ; une seconde fois, il n'y a plus rien à terminer.
	if code, raw := send("POST", base+"/"+x.ID.String()+"/stop", nil); code != 204 {
		t.Fatalf("fin anticipée : %d %s", code, raw)
	}
	if code, _ := send("POST", base+"/"+x.ID.String()+"/stop", nil); code != 409 {
		t.Errorf("seconde fin : %d, attendu 409", code)
	}
	p = read()
	if len(p.Active) != 0 || len(p.History) != 1 || p.History[0].EndedAt == nil || p.History[0].EndsAt.Sub(p.History[0].StartsAt) != 30*time.Minute {
		t.Errorf("historique après la fin anticipée : %+v", p.History)
	}
	start := strconv.FormatInt(p.History[0].OriginalStart.Unix(), 10)
	if code, _ := send("PATCH", base+"/"+x.ID.String()+"/occurrences/"+start, map[string]any{"skip": true}); code != 409 {
		t.Errorf("modifier une occurrence commencée : %d, attendu 409", code)
	}

	// Série mensuelle : ignorer la prochaine occurrence laisse la série intacte.
	code, raw = send("POST", base, form("Correctifs mensuels", "observe", rule("monthly", day(spring), "22:00", 45, "rank", 2, "weekday", 2)))
	var monthly model.MaintenanceSeries
	if json.Unmarshal(raw, &monthly); code != 201 {
		t.Fatalf("série mensuelle : %d %s", code, raw)
	}
	of := func(p page, id model.ID) []model.Occurrence {
		var out []model.Occurrence
		for _, o := range p.Upcoming {
			if o.SeriesID == id {
				out = append(out, o)
			}
		}
		return out
	}
	before := of(read(), monthly.ID)
	if len(before) != 5 {
		t.Fatalf("occurrences à venir : %d", len(before))
	}
	first := strconv.FormatInt(before[0].OriginalStart.Unix(), 10)
	if code, raw := send("PATCH", base+"/"+monthly.ID.String()+"/occurrences/"+first, map[string]any{"skip": true}); code != 204 {
		t.Fatalf("ignorer : %d %s", code, raw)
	}
	after := of(read(), monthly.ID)
	if len(after) != 5 || !after[0].StartsAt.Equal(before[1].StartsAt) {
		t.Errorf("après « ignorer » : %v puis %v", before[0].StartsAt, after[0].StartsAt)
	}

	// Suspendre puis reprendre la série.
	send("POST", base+"/"+monthly.ID.String()+"/suspend", nil)
	if n := len(of(read(), monthly.ID)); n != 0 {
		t.Errorf("série suspendue : %d occurrences annoncées", n)
	}
	send("POST", base+"/"+monthly.ID.String()+"/resume", nil)
	if n := len(of(read(), monthly.ID)); n != 5 {
		t.Errorf("série reprise : %d occurrences", n)
	}

	// Cette occurrence et les suivantes : l'ancienne série s'arrête avant, une nouvelle prend la suite.
	from := of(read(), monthly.ID)[1]
	body := form("Correctifs déplacés", "suspend", rule("monthly", day(from.StartsAt), "23:00", 30, "rank", 2, "weekday", 2), "from", from.StartsAt)
	for range 2 { // rejouée : rien de plus
		if code, raw := send("PATCH", base+"/"+monthly.ID.String(), body); code != 200 {
			t.Fatalf("remplacer : %d %s", code, raw)
		}
	}
	p = read()
	old, repl := of(p, monthly.ID), 0
	for _, v := range p.Series {
		if v.Name == "Correctifs déplacés" {
			repl++
		}
	}
	if repl != 1 || len(old) != 0 && old[len(old)-1].StartsAt.After(from.StartsAt) {
		t.Errorf("remplacement : %d série(s) nouvelle(s), ancienne encore annoncée %v", repl, old)
	}

	// Annuler tout ce qui vient ; la liste d'administration annonce la prochaine maintenance, puis plus rien.
	next := func() string {
		_, raw := send("GET", "/api/maintenance/next", nil)
		return string(raw)
	}
	if !strings.Contains(next(), m.ID.String()) {
		t.Errorf("prochaine maintenance absente : %s", next())
	}
	for _, v := range read().Series {
		send("DELETE", base+"/"+v.ID.String(), nil)
	}
	if p := read(); len(p.Upcoming) != 0 || strings.Contains(next(), m.ID.String()) {
		t.Errorf("après annulation : %+v %s", p.Upcoming, next())
	}
}
