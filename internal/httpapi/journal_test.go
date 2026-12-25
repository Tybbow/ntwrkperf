package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"monitoring/internal/db"
	"monitoring/internal/logging"
	"monitoring/internal/mail"
	"monitoring/internal/model"
)

// Une requête de l'application se suit par son request_id jusqu'à la base, un contrôle manuel par son run_id rattaché à elle,
// et le niveau Trace réglé dans l'administration vaut encore après un redémarrage.
func TestJournalAPI(t *testing.T) {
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
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }))
	t.Cleanup(target.Close)
	m := &model.Monitor{Name: "Nom zzsecret", URL: target.URL + "/zzsecret", Method: "GET", IntervalSeconds: 60, TimeoutSeconds: 5, Enabled: true}
	if err := store.CreateMonitor(t.Context(), m); err != nil {
		t.Fatal(err)
	}
	conn.Exec(`DELETE FROM app_settings WHERE key = 'logs'`)
	t.Cleanup(func() {
		conn.Exec(`DELETE FROM app_settings WHERE key = 'logs'`)
		conn.Exec(`DELETE FROM domains WHERE id=$1`, m.DomainID)
	})

	dir := t.TempDir()
	ctl := logging.New(logging.ServiceAPI, dir)
	previous := slog.Default()
	slog.SetDefault(slog.New(ctl.Handler()))
	t.Cleanup(func() { slog.SetDefault(previous); ctl.Close() })
	s := New(store, "k", "", mail.Config{})
	s.Logs = ctl
	call := func(method, path, body string, headers ...string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("X-API-Key", "k")
		for i := 0; i < len(headers); i += 2 {
			req.Header.Set(headers[i], headers[i+1])
		}
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, req)
		return w
	}
	read := func() string {
		b, err := os.ReadFile(filepath.Join(dir, "ntwrkperf.log"))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	with := func(fragments ...string) []string {
		var out []string
	next:
		for _, l := range strings.Split(read(), "\n") {
			for _, f := range fragments {
				if !strings.Contains(l+" ", " "+f+" ") {
					continue next
				}
			}
			out = append(out, l)
		}
		return out
	}
	want := func(fragments ...string) {
		t.Helper()
		if len(with(fragments...)) == 0 {
			t.Errorf("aucune ligne avec %q :\n%s", fragments, read())
		}
	}

	if w := call("PUT", "/api/settings/logs", `{"level":"trace"}`); w.Code != 200 {
		t.Fatalf("niveau trace : %d %s", w.Code, w.Body)
	}
	// Redémarrage : un contrôleur neuf relit le réglage enregistré, sans expiration ni filtre.
	restarted := logging.New(logging.ServiceWorker, t.TempDir())
	t.Cleanup(restarted.Close)
	if err := store.SyncLogs(context.Background(), restarted); err != nil || restarted.Config().Level != "trace" {
		t.Fatalf("après redémarrage : %v %q", err, restarted.Config().Level)
	}

	// Une lecture : son identifiant vient du serveur web, la route remplace le chemin.
	const id = "0123456789abcdef"
	w := call("GET", "/api/monitors/"+m.ID.String()+"/checks?limit=10", "", "X-Request-ID", id, "X-Load-ID", "fedcba9876543210", "X-Load-Page", "2")
	if w.Code != 200 || w.Header().Get("X-Request-ID") != id {
		t.Fatalf("lecture : %d %q", w.Code, w.Header().Get("X-Request-ID"))
	}
	want("event=request.started", "request_id="+id, "load_id=fedcba9876543210", "page=2", "route=/api/monitors/{id}/checks")
	want("event=db.query", "request_id="+id, "table=checks")
	want("event=data.checks", "request_id="+id, "rows=0", "source=raw")
	want("event=request.finished", "request_id="+id, "http_status=200", "level=DEBUG")
	if w := call("GET", "/api/monitors/"+m.ID.String()+"/series?range=24h", "", "X-Request-ID", "1111111111111111"); w.Code != 200 {
		t.Fatalf("série : %d %s", w.Code, w.Body)
	}
	want("event=data.series", "request_id=1111111111111111")

	// Un identifiant reçu sans la clé d'API, ou mal formé, n'est pas repris.
	req := httptest.NewRequest("GET", "/api/site", nil)
	req.Header.Set("X-Request-ID", "2222222222222222")
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if got := rec.Header().Get("X-Request-ID"); got == "2222222222222222" || got == "" {
		t.Errorf("identifiant d'un inconnu repris : %q", got)
	}

	// La relecture du niveau par le serveur web et le relais de ses lignes ne se journalisent pas.
	call("GET", "/api/settings/logs", "", "X-Log-Poll", "1", "X-Request-ID", "3333333333333333")
	call("POST", "/api/logs/ingest", `{"lines":[{"level":"info","msg":"ligne du web"}]}`, "X-Request-ID", "4444444444444444")
	if got := append(with("request_id=3333333333333333", "event=request.finished"), with("request_id=4444444444444444", "event=request.finished")...); len(got) != 0 {
		t.Errorf("journalisation en boucle :\n%s", strings.Join(got, "\n"))
	}

	// Contrôle manuel : les mêmes étapes qu'un contrôle planifié, sous la requête qui l'a demandé. Un 503 de la cible n'est pas
	// une erreur du service.
	const poll = "5555555555555555"
	if w := call("POST", "/api/monitors/"+m.ID.String()+"/poll", "", "X-Request-ID", poll); w.Code != 200 {
		t.Fatalf("contrôle manuel : %d %s", w.Code, w.Body)
	}
	lines := with("event=check.finished", "parent_id="+poll)
	if len(lines) != 1 || !strings.Contains(lines[0], "origin=manual") || !strings.Contains(lines[0], "target_result=unexpected_status") ||
		!strings.Contains(lines[0], "raw_write=confirmed") || !strings.Contains(lines[0], "http_status=503") {
		t.Fatalf("synthèse du contrôle manuel : %q", lines)
	}
	run := regexp.MustCompile(` run_id=(\S+)`).FindStringSubmatch(lines[0])[1]
	want("event=check.started", "run_id="+run, "origin=manual")
	want("event=http.headers_received", "run_id="+run, "http_status=503")
	want("event=db.check.completed", "run_id="+run, "raw_write=confirmed")
	// Ce test ne lance aucune recherche d'icône, mais celles des tests précédents tournent encore en arrière-plan et échouent
	// quand leur domaine est supprimé ou leur base fermée : leurs lignes arrivent dans ce journal.
	errorLines := slices.DeleteFunc(with("level=ERROR"), func(l string) bool { return strings.Contains(l, " event=icons.failed ") })
	if len(errorLines) != 0 {
		t.Errorf("erreurs inattendues :\n%s", strings.Join(errorLines, "\n"))
	}
	if all := read(); strings.Contains(all, "zzsecret") || strings.Contains(all, "127.0.0.1") {
		t.Errorf("une valeur saisie est sortie :\n%s", all)
	}
}
