package httpapi

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/mail"
	"monitoring/internal/proxy"
	"monitoring/internal/secrets"
)

// Un mot de passe enregistré ne sert que pour le compte où il a été saisi : même serveur, même port, même protocole, même
// identifiant. Pour tout autre, l'API demande une nouvelle saisie, à l'enregistrement comme à l'essai, sans ouvrir de connexion ni
// toucher aux réglages enregistrés.

// listenerLog : un serveur qui note ce qu'on lui envoie et raccroche après avoir répondu reply.
type listenerLog struct {
	addr string
	mu   sync.Mutex
	got  []string
}

func startListener(t *testing.T, network, addr, reply string) *listenerLog {
	t.Helper()
	ln, err := net.Listen(network, addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	l := &listenerLog{addr: ln.Addr().String()}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			l.mu.Lock()
			i := len(l.got)
			l.got = append(l.got, "")
			l.mu.Unlock()
			go func() {
				defer c.Close()
				c.SetDeadline(time.Now().Add(2 * time.Second))
				r := bufio.NewReader(c)
				var b strings.Builder
				for {
					line, err := r.ReadString('\n')
					b.WriteString(line)
					if err != nil || strings.TrimSpace(line) == "" {
						break
					}
				}
				l.mu.Lock()
				l.got[i] = b.String()
				l.mu.Unlock()
				c.Write([]byte(reply))
			}()
		}
	}()
	return l
}

func (l *listenerLog) connections() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.got...)
}

type settingsAPI struct {
	t     *testing.T
	s     *Server
	store *db.Store
	key   string // la clé d'app_settings
}

func newSettingsAPI(t *testing.T, key string) *settingsAPI {
	t.Helper()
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
	store.Secrets, _ = secrets.New("cle-de-test-pour-les-mots-de-passe")
	clear := func() {
		conn.Exec(`DELETE FROM app_settings WHERE key = $1`, key)
		proxy.Set(nil)
		forgetProxyMode()
	}
	clear()
	t.Cleanup(clear)
	return &settingsAPI{t: t, s: New(store, "k", "", mail.Config{}), store: store, key: key}
}

func (x *settingsAPI) call(method, path string, body any) (int, string) {
	x.t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(method, path, strings.NewReader(string(raw)))
	req.Header.Set("X-API-Key", "k")
	w := httptest.NewRecorder()
	x.s.Handler().ServeHTTP(w, req)
	return w.Code, w.Body.String()
}

// saved : la valeur telle qu'elle est écrite en base, mot de passe chiffré compris.
func (x *settingsAPI) saved() string {
	x.t.Helper()
	raw, _, err := x.store.Setting(x.t.Context(), x.key)
	if err != nil {
		x.t.Fatal(err)
	}
	return raw
}

func TestSavedProxyPasswordStaysWithItsAccount(t *testing.T) {
	x := newSettingsAPI(t, "proxy")
	const answer = "HTTP/1.1 200 Connection established\r\n\r\n"
	home, other := startListener(t, "tcp", "127.0.0.1:0", answer), startListener(t, "tcp", "127.0.0.1:0", answer)
	_, port, _ := net.SplitHostPort(home.addr)
	config := func(url, user, password string) map[string]any {
		return map[string]any{"enabled": true, "url": url, "user": user, "password": password, "display": "proxy"}
	}
	if code, raw := x.call("PUT", "/api/settings/proxy", config("http://"+home.addr, "ana", "S3cret!")); code != 200 {
		t.Fatalf("enregistrement : %d %s", code, raw)
	}
	before := x.saved()

	for _, c := range []struct{ name, url, user string }{
		{"autre port", "http://" + other.addr, "ana"},
		{"autre hôte", "http://localhost:" + port, "ana"},
		{"autre protocole", "https://" + home.addr, "ana"},
		{"autre identifiant", "http://" + home.addr, "bob"},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, call := range []struct {
				method, path string
				body         any
			}{
				{"PUT", "/api/settings/proxy", config(c.url, c.user, "")},
				{"POST", "/api/settings/proxy/test", map[string]any{"config": config(c.url, c.user, "")}},
			} {
				code, raw := x.call(call.method, call.path, call.body)
				if code != http.StatusBadRequest || !strings.Contains(raw, "Saisissez celui de cette configuration") {
					t.Errorf("%s %s : %d %s, attendu un refus qui demande le mot de passe", call.method, call.path, code, raw)
				}
			}
			if got := append(home.connections(), other.connections()...); len(got) > 0 {
				t.Errorf("une connexion a été ouverte avant le refus : %q", got)
			}
			if after := x.saved(); after != before {
				t.Errorf("un refus a modifié les réglages :\n%s\n%s", before, after)
			}
			if p := proxy.Current(); p == nil || p.URL.Host != home.addr || p.User != "ana" || p.Password != "S3cret!" {
				t.Errorf("un refus a changé le proxy appliqué : %+v", p)
			}
		})
	}

	// Le même compte, écrit autrement : le mot de passe est repris, à l'essai comme à l'enregistrement.
	same := config("HTTP://"+home.addr+"/", " ana ", "")
	if code, raw := x.call("POST", "/api/settings/proxy/test", map[string]any{"config": same}); code != 200 || !strings.Contains(raw, `"ok":true`) {
		t.Errorf("essai du même compte : %d %s", code, raw)
	}
	if got := home.connections(); len(got) != 1 || !strings.Contains(got[0], "Proxy-Authorization: Basic YW5hOlMzY3JldCE=") { // ana:S3cret!
		t.Errorf("l'essai du même compte envoie le mot de passe enregistré : %q", got)
	}
	if code, raw := x.call("PUT", "/api/settings/proxy", same); code != 200 || proxy.Current().Password != "S3cret!" {
		t.Errorf("enregistrement du même compte : %d %s", code, raw)
	}
	// Un autre proxy, avec son mot de passe : accepté, et lui seul est envoyé.
	moved := config("http://"+other.addr, "ana", "nouveau")
	if code, raw := x.call("POST", "/api/settings/proxy/test", map[string]any{"config": moved}); code != 200 || !strings.Contains(raw, `"ok":true`) {
		t.Errorf("essai d'un autre proxy avec son mot de passe : %d %s", code, raw)
	}
	if got := other.connections(); len(got) != 1 || !strings.Contains(got[0], "Proxy-Authorization: Basic YW5hOm5vdXZlYXU=") { // ana:nouveau
		t.Errorf("l'autre proxy a reçu : %q", got)
	}
	if code, raw := x.call("PUT", "/api/settings/proxy", moved); code != 200 || proxy.Current().Password != "nouveau" || proxy.Current().URL.Host != other.addr {
		t.Errorf("enregistrement d'un autre proxy : %d %s", code, raw)
	}
	// Sans identifiant, il n'y a pas de mot de passe à reprendre.
	if code, raw := x.call("PUT", "/api/settings/proxy", config("http://"+home.addr, "", "")); code != 200 || proxy.Current().Password != "" {
		t.Errorf("sans identifiant : %d %s", code, raw)
	}
}

func TestSavedMailPasswordStaysWithItsAccount(t *testing.T) {
	x := newSettingsAPI(t, "mail")
	home, other := startListener(t, "tcp", "127.0.0.1:0", "554 fermé\r\n"), startListener(t, "tcp", "127.0.0.1:0", "554 fermé\r\n")
	config := func(addr, user, password string) map[string]any {
		host, port, _ := net.SplitHostPort(addr)
		var n int
		fmt.Sscan(port, &n)
		return map[string]any{"host": host, "port": n, "user": user, "password": password, "from": "alerte@exemple.com"}
	}
	if code, raw := x.call("PUT", "/api/settings/mail", config(home.addr, "n@exemple.com", "TOPSECRET")); code != 200 {
		t.Fatalf("enregistrement : %d %s", code, raw)
	}
	before := x.saved()
	_, port, _ := net.SplitHostPort(home.addr)

	for _, c := range []struct{ name, addr, user string }{
		{"autre port", other.addr, "n@exemple.com"},
		{"autre serveur", "localhost:" + port, "n@exemple.com"},
		{"autre chiffrement", "127.0.0.1:465", "n@exemple.com"}, // TLS dès la connexion au lieu de STARTTLS
		{"port par défaut", "127.0.0.1:0", "n@exemple.com"},     // 0 vaut 465
		{"autre identifiant", home.addr, "autre@exemple.com"},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, call := range []struct {
				method, path string
				body         any
			}{
				{"PUT", "/api/settings/mail", config(c.addr, c.user, "")},
				{"POST", "/api/settings/mail/test", map[string]any{"to": "ana@exemple.com", "config": config(c.addr, c.user, "")}},
			} {
				code, raw := x.call(call.method, call.path, call.body)
				if code != http.StatusBadRequest || !strings.Contains(raw, "Saisissez celui de cette configuration") {
					t.Errorf("%s %s : %d %s, attendu un refus qui demande le mot de passe", call.method, call.path, code, raw)
				}
			}
			if got := append(home.connections(), other.connections()...); len(got) > 0 {
				t.Errorf("une connexion a été ouverte avant le refus : %q", got)
			}
			if after := x.saved(); after != before {
				t.Errorf("un refus a modifié les réglages :\n%s\n%s", before, after)
			}
		})
	}

	password := func() string {
		cfg, _, err := x.store.MailConfig(t.Context(), mail.Config{})
		if err != nil {
			t.Fatal(err)
		}
		return cfg.Password
	}
	// Le même compte : un autre expéditeur ou une autre adresse du site ne demandent pas de nouvelle saisie.
	same := config(home.addr, " n@exemple.com ", "")
	same["from"], same["public_url"] = "Suivi <suivi@exemple.com>", "https://suivi.exemple.com"
	if code, raw := x.call("PUT", "/api/settings/mail", same); code != 200 || password() != "TOPSECRET" {
		t.Errorf("enregistrement du même compte : %d %s", code, raw)
	}
	x.call("POST", "/api/settings/mail/test", map[string]any{"to": "ana@exemple.com", "config": same}) // le faux serveur refuse, mais il est joint
	if got := home.connections(); len(got) != 1 {
		t.Errorf("l'essai du même compte doit joindre son serveur : %q", got)
	}
	// Un autre serveur, avec son mot de passe : accepté.
	if code, raw := x.call("PUT", "/api/settings/mail", config(other.addr, "n@exemple.com", "nouveau")); code != 200 || password() != "nouveau" {
		t.Errorf("enregistrement d'un autre serveur : %d %s", code, raw)
	}
}

// Des réglages chiffrés avec une autre SECRETS_KEY sont illisibles : le mot de passe est à saisir de nouveau, rien n'est écrit.
func TestUnreadableSavedPasswordIsAskedAgain(t *testing.T) {
	for _, c := range []struct {
		key, path string
		config    map[string]any
	}{
		{"proxy", "/api/settings/proxy", map[string]any{"enabled": true, "url": "http://proxy.example:3128", "user": "ana", "display": "proxy"}},
		{"mail", "/api/settings/mail", map[string]any{"host": "smtp.example", "port": 587, "user": "n@exemple.com", "from": "n@exemple.com"}},
	} {
		x := newSettingsAPI(t, c.key)
		with := map[string]any{"password": "S3cret!"}
		for k, v := range c.config {
			with[k] = v
		}
		if code, raw := x.call("PUT", c.path, with); code != 200 {
			t.Fatalf("%s : %d %s", c.key, code, raw)
		}
		before := x.saved()
		x.store.Secrets, _ = secrets.New("une-autre-cle-de-chiffrement")
		for _, call := range []struct {
			method, path string
			body         any
		}{{"PUT", c.path, c.config}, {"POST", c.path + "/test", map[string]any{"config": c.config}}} {
			if c.key == "mail" && call.method == "POST" {
				call.body.(map[string]any)["to"] = "ana@exemple.com"
			}
			if code, raw := x.call(call.method, call.path, call.body); code != http.StatusBadRequest || !strings.Contains(raw, "illisible") {
				t.Errorf("%s %s : %d %s", call.method, call.path, code, raw)
			}
		}
		if after := x.saved(); after != before {
			t.Errorf("%s : un refus a modifié les réglages", c.key)
		}
	}
}
