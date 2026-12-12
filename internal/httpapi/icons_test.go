package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"monitoring/internal/db"
	"monitoring/internal/mail"
)

// Sans icône, POST /api/favicon dit pourquoi quand la page du site n'a pas répondu 200.
func TestFindFaviconReason(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL non défini (PostgreSQL requis)")
	}
	conn, err := db.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	s := New(db.NewStore(conn), "k", "", mail.Config{})

	status := http.StatusForbidden
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if status == http.StatusOK {
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte("<html><head><title>x</title></head><body>sans icône</body></html>"))
			return
		}
		http.Error(w, "non", status)
	}))
	t.Cleanup(site.Close)

	ask := func(url string) map[string]string {
		req := httptest.NewRequest("POST", "/api/favicon", strings.NewReader(`{"url":"`+url+`"}`))
		req.Header.Set("X-API-Key", "k")
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, req)
		var out map[string]string
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != 200 {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
		return out
	}
	if out := ask(site.URL + "/"); out["icon_url"] != "" || !strings.Contains(out["reason"], "403") || !strings.Contains(out["reason"], "robots") {
		t.Fatalf("403 : %v", out)
	}
	status = http.StatusServiceUnavailable
	if out := ask(site.URL + "/"); !strings.Contains(out["reason"], "503") {
		t.Fatalf("503 : %v", out)
	}
	status = http.StatusOK
	if out := ask(site.URL + "/"); out["icon_url"] != "" || out["reason"] != "" {
		t.Fatalf("page lue sans icône : %v (aucune raison à donner)", out)
	}
	// Adresse d'image saisie à la main : vérifiée telle quelle, avec la raison si ce n'est pas une image.
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x10\x00\x00\x00\x10\x08\x06\x00\x00\x00\x1f\xf3\xffa\x00\x00\x00\x00IEND\xaeB`\x82")
	img := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/favicon.png":
			w.Header().Set("Content-Type", "image/png")
			w.Write(png)
		case "/wall":
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte(`<html><head><script src="/_Incapsula_Resource?x=1"></script></head></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(img.Close)
	askIcon := func(icon string) map[string]string {
		req := httptest.NewRequest("POST", "/api/favicon", strings.NewReader(`{"url":"`+img.URL+`/api/","icon_url":"`+icon+`"}`))
		req.Header.Set("X-API-Key", "k")
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, req)
		var out map[string]string
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != 200 {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
		return out
	}
	if out := askIcon(img.URL + "/favicon.png"); out["icon_url"] != img.URL+"/favicon.png" || !strings.HasPrefix(out["preview"], "data:image/png;base64,") || out["reason"] != "" {
		t.Fatalf("image saisie : %v", out)
	}
	if out := askIcon(img.URL + "/absente.png"); out["icon_url"] != "" || !strings.Contains(out["reason"], "404") {
		t.Fatalf("image absente : %v", out)
	}
	if out := askIcon(img.URL + "/wall"); out["icon_url"] != "" || !strings.Contains(out["reason"], "pas une image utilisable") {
		t.Fatalf("page HTML à la place de l'image : %v", out)
	}
	// Recherche sur un site derrière une page anti-robot : la raison le dit.
	wall := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(`<html><head><script src="/_Incapsula_Resource?x=1"></script></head></html>`))
	}))
	t.Cleanup(wall.Close)
	if out := ask(wall.URL + "/api/"); out["icon_url"] != "" || !strings.Contains(out["reason"], "anti-robot (Imperva)") {
		t.Fatalf("site anti-robot : %v", out)
	}

	url := site.URL
	site.Close()
	if out := ask(url + "/"); !strings.Contains(out["reason"], "ne répond pas") {
		t.Fatalf("site injoignable : %v", out)
	}
}
