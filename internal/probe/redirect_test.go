package probe

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"

	"monitoring/internal/model"
)

// seen : une requête reçue par un des serveurs de test.
type seen struct {
	scheme, host, path, method, body string
	header                           http.Header
}

// site : deux serveurs locaux (http et https) qui répondent pour tous les noms, et gardent ce qu'ils reçoivent.
// /va?code=302&vers=<adresse> redirige ; tout autre chemin répond 200.
type site struct {
	mu          sync.Mutex
	got         []seen
	http, other string // ports http
	https       string // port https
}

func newSite(t *testing.T) *site {
	t.Helper()
	s := &site{}
	handler := func(scheme string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(r.Body)
			s.mu.Lock()
			s.got = append(s.got, seen{scheme, r.Host, r.URL.Path, r.Method, string(b), r.Header.Clone()})
			s.mu.Unlock()
			if r.URL.Path != "/va" {
				return
			}
			code, _ := strconv.Atoi(r.URL.Query().Get("code"))
			w.Header().Set("Location", r.URL.Query().Get("vers"))
			w.WriteHeader(code)
		})
	}
	plain, other := httptest.NewServer(handler("http")), httptest.NewServer(handler("http"))
	secure := httptest.NewTLSServer(handler("https"))
	port := func(x *httptest.Server) string { _, p, _ := net.SplitHostPort(x.Listener.Addr().String()); return p }
	s.http, s.other, s.https = port(plain), port(other), port(secure)
	dns := startFakeDNS(t, 0)
	go func() {
		for range dns.asked { // le serveur de test s'arrête quand sa file de questions est pleine
		}
	}()
	SetDNSServer(dns.addr)
	t.Cleanup(func() { SetDNSServer(""); plain.Close(); other.Close(); secure.Close() })
	return s
}

func (s *site) requests() []seen {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.got
	s.got = nil
	return out
}

// via : l'adresse qui redirige vers dest avec ce code. from : « http://a.test:port ».
func via(from string, code int, dest string) string {
	return fmt.Sprintf("%s/va?code=%d&vers=%s", from, code, url.QueryEscape(dest))
}

// Ce qui est saisi pour une URL n'est transmis qu'à son origine : protocole, hôte et port.
func TestRedirectKeepsOwnDataAtTheOrigin(t *testing.T) {
	s := newSite(t)
	a, b := "http://a.test:"+s.http, "http://b.test:"+s.http
	private := map[string]string{
		"X-Api-Key": "cle", "Cookie": "session=1", "X-Tenant": "client", "User-Agent": "Robot-cle-42",
	}
	accounts := map[string]*model.Auth{
		"aucun":   nil,
		"basic":   {Kind: "basic", Username: "robot", Secret: "s3cret"},
		"bearer":  {Kind: "bearer", Secret: "s3cret"},
		"en-tête": {Kind: "header", HeaderName: "X-Acces", Secret: "s3cret"},
	}
	for _, c := range []struct {
		name, start string
		same        bool   // la dernière étape est à l'origine de l'URL, sans être passée ailleurs
		back        bool   // elle y est de nouveau, après une autre origine
		referer     string // attendu à la dernière étape ; « complet » : l'adresse de l'étape précédente
	}{
		{"même origine, adresse complète", via(a, 302, a+"/fin"), true, false, "complet"},
		{"même origine, adresse relative", via(a, 302, "/fin"), true, false, "complet"},
		{"même origine en majuscules", via(a, 302, "HTTP://A.test:"+s.http+"/fin"), true, false, "complet"},
		{"autre domaine", via(a, 302, b+"/fin"), false, false, a + "/"},
		{"autre domaine, code 307 sans corps", via(a, 307, b+"/fin"), false, false, a + "/"},
		{"sous-domaine", via(a, 301, "http://www.a.test:"+s.http+"/fin"), false, false, a + "/"},
		{"autre port", via(a, 308, "http://a.test:"+s.other+"/fin"), false, false, a + "/"},
		{"http vers https, même hôte", via(a, 301, "https://a.test:"+s.https+"/fin"), false, false, a + "/"},
		{"https vers http, même hôte", via("https://a.test:"+s.https, 302, a+"/fin"), false, false, ""},
		{"adresse sans protocole", via(a, 302, "//b.test:"+s.http+"/fin"), false, false, a + "/"},
		{"retour à l'origine", via(a, 302, via(b, 302, a+"/fin")), false, true, b + "/"},
		{"deux étapes ailleurs", via(a, 302, via(b, 302, "/fin")), false, false, "complet"},
	} {
		for kind, auth := range accounts {
			for _, browser := range []bool{true, false} {
				m := monitor(c.start)
				m.Auth, m.BrowserHeaders, m.InsecureTLS = auth, browser, true
				m.Headers = map[string]string{"Accept-Language": "de", "Host": "interne.a.test"}
				for k, v := range private {
					m.Headers[k] = v
				}
				chk := Run(context.Background(), m)
				got := s.requests()
				label := fmt.Sprintf("%s, identifiant %s, en-têtes de navigateur %v", c.name, kind, browser)
				if !chk.Success || len(got) < 2 {
					t.Fatalf("%s : %+v, %d requêtes", label, chk, len(got))
				}
				for i, q := range got {
					last := i == len(got)-1
					if !last && i > 0 {
						continue // étape intermédiaire du retour à l'origine : vérifiée par « autre domaine »
					}
					own := i == 0 || c.same || c.back
					for k, v := range private {
						want := ""
						if own && !(k == "Cookie" && last && c.back) {
							want = v
						}
						if k == "User-Agent" && !own {
							want = UserAgent
						}
						if h := q.header.Get(k); h != want {
							t.Errorf("%s, étape %d : %s = %q, attendu %q", label, i+1, k, h, want)
						}
					}
					if v := q.header.Get("Accept-Language"); v != "de" {
						t.Errorf("%s, étape %d : Accept-Language = %q, attendu de", label, i+1, v)
					}
					sent := q.header.Get("Authorization") + q.header.Get("X-Acces")
					if want := auth != nil && (i == 0 || c.same); (sent != "") != want {
						t.Errorf("%s, étape %d : identifiant transmis = %v, attendu %v", label, i+1, sent != "", want)
					}
				}
				last, prev := got[len(got)-1], got[len(got)-2]
				if !c.same && !c.back && strings.HasPrefix(last.host, "interne.") {
					t.Errorf("%s : l'en-tête Host saisi est envoyé à une autre origine", label)
				}
				ref := last.header.Get("Referer")
				if c.referer == "complet" {
					if !strings.Contains(ref, prev.path+"?") {
						t.Errorf("%s : Referer = %q, attendu l'adresse complète de l'étape précédente", label, ref)
					}
				} else if ref != c.referer {
					t.Errorf("%s : Referer = %q, attendu %q", label, ref, c.referer)
				}
			}
		}
	}
}

// Le corps ne quitte pas l'origine de l'URL, et ntwrkperf ne change pas la méthode pour suivre quand même la redirection.
func TestRedirectNeverMovesTheBody(t *testing.T) {
	s := newSite(t)
	a := "http://a.test:" + s.http
	for _, c := range []struct {
		code                 int
		method, body, dest   string
		wantMethod, wantBody string // de la dernière requête
		refused              string // début du message quand la redirection est refusée
	}{
		{301, "POST", "x=1", "http://b.test:" + s.http, "GET", "", ""},
		{302, "PUT", "x=1", "http://b.test:" + s.http, "GET", "", ""},
		{303, "POST", "x=1", "http://b.test:" + s.http, "GET", "", ""},
		{301, "HEAD", "", "http://b.test:" + s.http, "HEAD", "", ""},
		{307, "POST", "x=1", a, "POST", "x=1", ""},
		{308, "PUT", "x=1", a, "PUT", "x=1", ""},
		{307, "POST", "", "http://b.test:" + s.http, "POST", "", ""},
		{308, "DELETE", "", "http://b.test:" + s.http, "DELETE", "", ""},
		{307, "POST", "x=1", "http://b.test:" + s.http, "", "", "redirection 307 vers http://b.test:" + s.http + " non suivie"},
		{308, "PUT", "x=1", "http://www.a.test:" + s.http, "", "", "redirection 308 vers http://www.a.test:" + s.http + " non suivie"},
		{308, "POST", "x=1", "https://a.test:" + s.https, "", "", "redirection 308 vers https://a.test:" + s.https + " non suivie"},
		{307, "POST", "x=1", "http://a.test:" + s.other, "", "", "redirection 307 vers http://a.test:" + s.other + " non suivie"},
	} {
		m := monitor(via(a, c.code, c.dest+"/fin?ticket=VALEUR"))
		m.Method, m.Body, m.InsecureTLS = c.method, c.body, true
		chk := Run(context.Background(), m)
		got := s.requests()
		label := fmt.Sprintf("%s %d vers %s", c.method, c.code, c.dest)
		if c.refused != "" {
			if chk.Success || !strings.HasPrefix(chk.Error, c.refused) || strings.Contains(chk.Error, "VALEUR") {
				t.Errorf("%s : erreur %q, attendu « %s… »", label, chk.Error, c.refused)
			}
			if len(got) != 1 {
				t.Errorf("%s : %d requêtes envoyées, une seule attendue", label, len(got))
			}
			continue
		}
		if !chk.Success || len(got) != 2 {
			t.Errorf("%s : %+v, %d requêtes", label, chk, len(got))
			continue
		}
		if got[1].method != c.wantMethod || got[1].body != c.wantBody {
			t.Errorf("%s : %s %q, attendu %s %q", label, got[1].method, got[1].body, c.wantMethod, c.wantBody)
		}
	}
}

// Une boucle s'arrête à la dixième requête, avec un message que l'interface sait traduire.
func TestRedirectLoopStopsAtTheTenthRequest(t *testing.T) {
	s := newSite(t)
	var self *httptest.Server
	self = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.got = append(s.got, seen{path: r.URL.Path})
		s.mu.Unlock()
		http.Redirect(w, r, self.URL+"/?ticket=VALEUR", http.StatusFound)
	}))
	defer self.Close()
	if chk := Run(context.Background(), monitor(self.URL)); chk.Success || chk.Error != "une boucle de redirections a été détectée" {
		t.Errorf("erreur = %q, attendu une boucle", chk.Error)
	}
	if n := len(s.requests()); n != 10 {
		t.Errorf("%d requêtes envoyées, 10 attendues", n)
	}
}
