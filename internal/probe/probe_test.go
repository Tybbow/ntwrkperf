package probe

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"monitoring/internal/model"
)

func monitor(url string) model.Monitor {
	return model.Monitor{URL: url, Method: "GET", TimeoutSeconds: 5, FollowRedirects: true, BrowserHeaders: true}
}

func TestRunMeasuresDownload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		w.Write([]byte(strings.Repeat("a", 1000)))
		w.(http.Flusher).Flush()
		time.Sleep(150 * time.Millisecond) // simule un téléchargement lent
		w.Write([]byte(strings.Repeat("b", 1000)))
	}))
	defer srv.Close()

	c := Run(context.Background(), monitor(srv.URL))
	t.Logf("URL de test (serveur local temporaire): %s\n%s", srv.URL, c.Report())
	if !c.Success || c.StatusCode != 200 {
		t.Fatalf("attendu succès 200, got %+v", c)
	}
	if c.SizeBytes != 2000 {
		t.Errorf("taille = %d, attendu 2000", c.SizeBytes)
	}
	if c.DownloadMs < 100 {
		t.Errorf("download_ms = %.1f, attendu >= 100", c.DownloadMs)
	}
	if c.TotalMs < c.DownloadMs {
		t.Errorf("total (%.1f) < download (%.1f)", c.TotalMs, c.DownloadMs)
	}
}

// Avec une redirection, la somme des phases doit faire le temps total : l'attente de la réponse de redirection
// compte dans le TTFB (avant, elle n'était rangée dans aucune phase).
func TestRunRedirectPhasesAddUp(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			time.Sleep(150 * time.Millisecond)
			http.Redirect(w, r, "/fin", http.StatusFound)
			return
		}
		time.Sleep(50 * time.Millisecond)
		w.Write([]byte("ok"))
	}))
	defer srv.Close()

	c := Run(context.Background(), monitor(srv.URL))
	t.Logf("%s", c.Report())
	if !c.Success {
		t.Fatalf("attendu succès, got %+v", c)
	}
	if c.TTFBMs < 190 {
		t.Errorf("ttfb_ms = %.1f, attendu >= 200 (150 ms de la redirection + 50 ms de la page)", c.TTFBMs)
	}
	sum := c.DNSMs + c.ConnectMs + c.TLSMs + c.TTFBMs + c.DownloadMs
	if gap := c.TotalMs - sum; gap < 0 || gap > 5 {
		t.Errorf("total %.1f ms, somme des phases %.1f ms : écart %.1f ms", c.TotalMs, sum, gap)
	}
}

func TestRunUnexpectedStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }))
	defer srv.Close()
	c := Run(context.Background(), monitor(srv.URL))
	t.Logf("URL de test: %s\n%s", srv.URL, c.Report())
	if c.Success || c.StatusCode != 503 || c.Error == "" {
		t.Fatalf("attendu échec 503, got %+v", c)
	}
	m := monitor(srv.URL)
	m.ExpectedStatus = "503"
	if c := Run(context.Background(), m); !c.Success {
		t.Fatalf("503 attendu devrait réussir: %+v", c)
	}
}

func TestRunTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Second)
	}))
	defer srv.Close()
	m := monitor(srv.URL)
	m.TimeoutSeconds = 1
	c := Run(context.Background(), m)
	t.Logf("URL de test: %s\n%s", srv.URL, c.Report())
	if c.Success || c.Error != "timeout" {
		t.Fatalf("attendu timeout, got %+v", c)
	}
}

func TestRunConnectionRefused(t *testing.T) {
	c := Run(context.Background(), monitor("http://127.0.0.1:1"))
	t.Logf("URL de test: http://127.0.0.1:1\n%s", c.Report())
	if c.Success || c.Error == "" {
		t.Fatalf("attendu échec, got %+v", c)
	}
}

func TestRunExpectedBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"status":"healthy"}`))
	}))
	defer srv.Close()

	m := monitor(srv.URL)
	m.ExpectedBody = "healthy"
	if c := Run(context.Background(), m); !c.Success {
		t.Fatalf("texte présent: attendu succès, got %+v", c)
	}
	m.ExpectedBody = "degraded"
	c := Run(context.Background(), m)
	t.Logf("URL de test: %s\n%s", srv.URL, c.Report())
	if c.Success || c.StatusCode != 200 || c.Error == "" {
		t.Fatalf("texte absent: attendu échec avec statut 200, got %+v", c)
	}
}

func TestRunSendsBrowserHeadersAndAllowsOverride(t *testing.T) {
	var got http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = r.Header.Clone() }))
	defer srv.Close()

	Run(context.Background(), monitor(srv.URL))
	if ua := got.Get("User-Agent"); !strings.HasPrefix(ua, "Mozilla/5.0") {
		t.Errorf("User-Agent par défaut = %q, attendu celui d'un navigateur", ua)
	}
	if got.Get("Accept-Language") == "" || got.Get("Sec-Fetch-Mode") != "navigate" {
		t.Errorf("en-têtes de navigateur absents : %v", got)
	}

	m := monitor(srv.URL)
	m.Headers = map[string]string{"user-agent": "mon-agent/1", "X-Test": "1"}
	Run(context.Background(), m)
	if got.Get("User-Agent") != "mon-agent/1" || got.Get("X-Test") != "1" {
		t.Errorf("les en-têtes de l'URL doivent remplacer ceux par défaut : %v", got)
	}
	if got.Get("Accept-Language") == "" {
		t.Error("les autres en-têtes par défaut doivent rester")
	}
}

func TestDNSServerFor(t *testing.T) {
	ok := map[string]string{
		"":                    "",
		"systeme":             "",
		"Système":             "",
		" system ":            "",
		"cloudflare":          "1.1.1.1:53",
		"GOOGLE":              "8.8.8.8:53",
		"10.0.0.53":           "10.0.0.53:53",
		"10.0.0.53:5353":      "10.0.0.53:5353",
		"2001:db8::53":        "[2001:db8::53]:53",
		"[2001:db8::53]:5353": "[2001:db8::53]:5353",
	}
	for in, want := range ok {
		if got, err := DNSServerFor(in); err != nil || got != want {
			t.Errorf("DNSServerFor(%q) = %q, %v ; attendu %q", in, got, err, want)
		}
	}
	for _, in := range []string{"quad9", "dns.entreprise.local", "10.0.0.53:0", "10.0.0.53:99999", "10.0.0"} {
		if got, err := DNSServerFor(in); err == nil {
			t.Errorf("DNSServerFor(%q) = %q, une erreur était attendue", in, got)
		}
	}
}

func TestCleanErrNamesConfiguredDNSServer(t *testing.T) {
	old := DNSAddr()
	SetDNSServer("1.1.1.1:53")
	defer SetDNSServer(old)
	err := &url.Error{Op: "Get", URL: "http://web:3000/", Err: &net.OpError{Op: "dial", Net: "tcp",
		Err: &net.DNSError{Err: "no such host", Name: "web", Server: "127.0.0.11:53", IsNotFound: true}}}
	if got := cleanErr(err); !strings.Contains(got, "lookup web on 1.1.1.1:53") {
		t.Errorf("le message doit citer le serveur DNS réellement interrogé : %q", got)
	}
}

func TestEffectiveDNS(t *testing.T) {
	for _, c := range []struct{ stored, env, want string }{
		{"", "cloudflare", "cloudflare"},
		{"google", "cloudflare", "google"},
		{"  ", "systeme", "systeme"},
		{"10.0.0.53", "", "10.0.0.53"},
	} {
		if got := EffectiveDNS(c.stored, c.env); got != c.want {
			t.Errorf("EffectiveDNS(%q, %q) = %q ; attendu %q", c.stored, c.env, got, c.want)
		}
	}
}

func TestInspectReportsHeadersAndTitle(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("X-Test", "oui")
		w.Header().Add("Set-Cookie", "a=1")
		w.Header().Add("Set-Cookie", "b=2")
		io.WriteString(w, "<html><head><TITLE>\n  Accueil &amp;\n  Cie </TITLE></head><body>ok</body></html>")
	}))
	defer srv.Close()
	m := model.Monitor{URL: srv.URL, Method: "GET", TimeoutSeconds: 5, MaxBodyBytes: 1 << 20}
	chk, resp := Inspect(context.Background(), m)
	if !chk.Success {
		t.Fatalf("échec: %s", chk.Error)
	}
	if resp.Title != "Accueil & Cie" {
		t.Errorf("titre = %q", resp.Title)
	}
	got := map[string][]string{}
	for _, h := range resp.Headers {
		got[h.Name] = append(got[h.Name], h.Value)
	}
	if got["X-Test"][0] != "oui" || len(got["Set-Cookie"]) != 2 {
		t.Errorf("en-têtes = %v", resp.Headers)
	}
	if resp.Proto == "" {
		t.Error("protocole absent")
	}
}

func TestPageTitle(t *testing.T) {
	for _, c := range []struct{ body, ct, want string }{
		{"<title>A</title>", "text/html", "A"},
		{"<title>A</title>", "", "A"},
		{"<title>A</title>", "application/json", ""},
		{"pas de titre", "text/html", ""},
		{"<title>caf\xe9</title>", "text/html", "café"}, // ISO-8859-1
	} {
		if got := pageTitle([]byte(c.body), c.ct); got != c.want {
			t.Errorf("pageTitle(%q, %q) = %q, attendu %q", c.body, c.ct, got, c.want)
		}
	}
}

// Audit métrologique (M08) : la mesure s'arrête au plafond de lecture, qu'une règle de contenu (ici le mot de maintenance)
// oblige ou non à garder le corps. Le serveur envoie 4 octets, attend 40 ms, puis 4 autres ; le plafond est de 4 octets.
func TestRunBodyCapTimingDoesNotDependOnContentRules(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("1234"))
		w.(http.Flusher).Flush()
		time.Sleep(40 * time.Millisecond)
		w.Write([]byte("5678"))
	}))
	defer srv.Close()
	for _, word := range []string{"", "absent"} {
		m := monitor(srv.URL)
		m.MaxBodyBytes, m.MaintenanceWord = 4, word
		c := Run(context.Background(), m)
		if !c.Success || c.SizeBytes != 4 {
			t.Fatalf("mot %q : %+v", word, c)
		}
		if c.DownloadMs > 30 {
			t.Errorf("mot %q : lecture %.1f ms, elle doit s'arrêter au plafond", word, c.DownloadMs)
		}
	}
}
