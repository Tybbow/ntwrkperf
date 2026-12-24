package httpapi

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"monitoring/internal/db"
	"monitoring/internal/logging"
	"monitoring/internal/mail"
	"monitoring/internal/model"
)

func TestLogsAPI(t *testing.T) {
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
	conn.Exec(`DELETE FROM app_settings WHERE key = 'logs'`)
	conn.Exec(`DELETE FROM domains WHERE name = 'test-journaux.example'`)
	t.Cleanup(func() {
		conn.Exec(`DELETE FROM app_settings WHERE key = 'logs'`)
		conn.Exec(`DELETE FROM domains WHERE name = 'test-journaux.example'`)
	})
	m := &model.Monitor{Name: "j", URL: "https://test-journaux.example/accueil", Enabled: true}
	if err := store.CreateMonitor(t.Context(), m); err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	ctl := logging.New(logging.ServiceAPI, dir)
	t.Cleanup(ctl.Close)
	s := New(store, "k", "", mail.Config{})
	s.Logs = ctl
	call := func(method, path, body string, key bool) (int, []byte, string) {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if key {
			req.Header.Set("X-API-Key", "k")
		}
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, req)
		return w.Code, w.Body.Bytes(), w.Header().Get("Content-Disposition")
	}

	// Réglages : valeurs d'origine, validation, enregistrement appliqué tout de suite.
	code, raw, _ := call("GET", "/api/settings/logs", "", true)
	var st struct {
		Config logging.Config `json:"config"`
		Stored bool           `json:"stored"`
		Status logging.Status `json:"status"`
	}
	if json.Unmarshal(raw, &st); code != 200 || st.Stored || st.Config != logging.Default() || st.Status.Dir != dir {
		t.Fatalf("réglages d'origine : %d %s", code, raw)
	}
	for _, bad := range []string{`{"level":"bavard"}`, `{"max_files":1}`, `{"min_free_unit":"mo"}`, `{"autre":1}`} {
		if code, _, _ := call("PUT", "/api/settings/logs", bad, true); code != 400 {
			t.Errorf("%s : %d, attendu 400", bad, code)
		}
	}
	if code, _, _ := call("PUT", "/api/settings/logs", `{"level":"debug"}`, false); code != 401 {
		t.Errorf("sans clé : %d, attendu 401", code)
	}
	if code, raw, _ = call("PUT", "/api/settings/logs", `{"level":"debug","files":"split","max_size_mb":5}`, true); code != 200 {
		t.Fatalf("enregistrement : %d %s", code, raw)
	}
	if c := ctl.Config(); c.Level != "debug" || c.Files != "split" || c.MaxSizeMB != 5 || c.MaxFiles != 5 {
		t.Fatalf("réglages appliqués : %+v (un champ absent garde sa valeur)", c)
	}

	// Les lignes du serveur web arrivent par l'API et vont dans leur fichier.
	body := `{"lines":[{"t":"2026-12-12T10:00:00Z","level":"info","msg":"démarrage","fields":{"port":"3000"}},{"t":"2026-12-12T10:00:01Z","level":"error","msg":"api injoignable","fields":{"cible":"https://test-journaux.example/accueil","password":"S3cret"}}]}`
	if code, _, _ = call("POST", "/api/logs/ingest", body, true); code != 204 {
		t.Fatalf("ingest : %d", code)
	}
	if code, _, _ = call("POST", "/api/logs/ingest", body, false); code != 401 {
		t.Errorf("ingest sans clé : %d, attendu 401", code)
	}
	if code, _, _ = call("POST", "/api/logs/ingest", `{"lines":[`+strings.TrimSuffix(strings.Repeat(`{"msg":"x"},`, 501), ",")+`]}`, true); code != 400 {
		t.Errorf("501 lignes : %d, attendu 400", code)
	}
	web, err := os.ReadFile(filepath.Join(dir, "web.log"))
	if err != nil || !strings.Contains(string(web), "service=web") || !strings.Contains(string(web), "msg=démarrage") || strings.Contains(string(web), "S3cret") ||
		strings.Contains(string(web), "test-journaux.example") {
		t.Fatalf("web.log : %v\n%s", err, web)
	}
	// Une URL et une adresse IP sont retirées avant l'écriture : ni le fichier ni l'archive brute ne les reçoivent.
	slog.New(ctl.Handler()).Info("check https://test-journaux.example/accueil", "url", "https://test-journaux.example/accueil", "ip", "203.0.113.9")
	written, err := os.ReadFile(filepath.Join(dir, "api.log"))
	if err != nil || strings.Contains(string(written), "test-journaux.example") || strings.Contains(string(written), "203.0.113.9") {
		t.Fatalf("api.log : %v\n%s", err, written)
	}
	// Un fichier écrit par une version antérieure peut en contenir : l'anonymisation à l'export reste nécessaire.
	old := "time=2026-12-11T10:00:00Z level=INFO msg=check service=api url=https://test-journaux.example/accueil ip=203.0.113.9\n"
	if err := os.WriteFile(filepath.Join(dir, "api.log.1"), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}

	// Aperçu et archive : anonymisés par défaut, bruts seulement sur demande.
	code, raw, _ = call("GET", "/api/logs/preview", "", true)
	if code != 200 || strings.Contains(string(raw), "test-journaux.example") || strings.Contains(string(raw), "203.0.113.9") {
		t.Fatalf("aperçu anonymisé : %d %s", code, raw)
	}
	zipOf := func(path string) (map[string]string, string) {
		code, raw, disp := call("GET", path, "", true)
		if code != 200 {
			t.Fatalf("%s : %d %s", path, code, raw)
		}
		zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, f := range zr.File {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			rc.Close()
			out[f.Name] = string(b)
		}
		return out, disp
	}
	anon, disp := zipOf("/api/logs/download")
	all := ""
	for name, content := range anon {
		if name != "LISEZMOI.txt" {
			all += content
		}
	}
	if strings.Contains(all, "test-journaux.example") || strings.Contains(all, "203.0.113.9") || !strings.Contains(all, "url-001") || !strings.Contains(disp, "journaux-ntwrkperf-") {
		t.Fatalf("archive anonymisée (%s) :\n%s", disp, all)
	}
	raw2, disp2 := zipOf("/api/logs/download?anonymize=0")
	if !strings.Contains(raw2["api.log.1"], "test-journaux.example") || !strings.Contains(disp2, "journaux-bruts-") {
		t.Fatalf("archive brute (%s) : %v", disp2, raw2)
	}

	// Sans dossier de journaux (LOG_DIR absent), il n'y a rien à télécharger.
	s.Logs = logging.New(logging.ServiceAPI, "")
	if code, _, _ := call("GET", "/api/logs/download", "", true); code != 404 {
		t.Errorf("sans dossier : %d, attendu 404", code)
	}
	// Retour aux valeurs d'origine.
	s.Logs = ctl
	if code, _, _ := call("DELETE", "/api/settings/logs", "", true); code != 200 || ctl.Config() != logging.Default() {
		t.Errorf("réinitialisation : %d %+v", code, ctl.Config())
	}
}
