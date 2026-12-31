package httpapi

import (
	"encoding/base64"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"monitoring/internal/model"
	"monitoring/internal/proxy"
)

// Un connecteur modifié ou essayé avec un secret laissé vide : le secret enregistré n'est repris que pour la même destination et le
// même compte. Sinon l'API demande une nouvelle saisie, sans ouvrir de connexion ni toucher au connecteur.

// service : un faux service (messagerie ou tickets) qui note ses connexions et ce qu'il reçoit.
type service struct {
	*httptest.Server
	mu    sync.Mutex
	conns int
	auth  []string // l'en-tête d'autorisation ou la signature de chaque requête
}

func startService(t *testing.T) *service {
	t.Helper()
	s := &service{}
	s.Server = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		s.mu.Lock()
		s.auth = append(s.auth, r.Header.Get("Authorization")+r.Header.Get("X-Ntwrkperf-Signature"))
		s.mu.Unlock()
		w.Write([]byte(`{}`))
	}))
	s.Config.ConnState = func(_ net.Conn, st http.ConnState) {
		if st == http.StateNew {
			s.mu.Lock()
			s.conns++
			s.mu.Unlock()
		}
	}
	s.Start()
	t.Cleanup(s.Close)
	return s
}

// take : les connexions et les requêtes reçues depuis le dernier appel.
func (s *service) take() (conns int, auth []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	conns, auth = s.conns, s.auth
	s.conns, s.auth = 0, nil
	s.CloseClientConnections() // la prochaine requête ouvrira une connexion que l'on verra
	return conns, auth
}

type config = map[string]string

func basic(user, secret string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+secret))
}

func TestSavedConnectorSecretStaysWithItsDestination(t *testing.T) {
	x := newSettingsAPI(t, "proxy")
	model.UseIDKey([]byte("cle-de-test-des-identifiants"))
	clear := func() { x.store.DB.Exec(`DELETE FROM channels WHERE name LIKE 'essai-connecteur%'`) }
	clear()
	t.Cleanup(clear)
	home, other := startService(t), startService(t)
	_, port, _ := net.SplitHostPort(home.Listener.Addr().String())

	for _, k := range []struct {
		kind    string
		saved   config
		secret  string            // le champ du secret
		sent    string            // ce que reçoit le service avec le secret enregistré ; vide pour une signature, qui change à chaque message
		changes map[string]config // ce que l'on change, en laissant le secret vide
		moved   config            // une autre destination, avec ses propres identifiants
		newSent string
	}{
		{
			kind: "webhook", saved: config{"url": home.URL + "/equipe", "secret": "S3cret-1"}, secret: "secret",
			changes: map[string]config{
				"autre port":      {"url": other.URL + "/equipe"},
				"autre hôte":      {"url": "http://localhost:" + port + "/equipe"},
				"autre protocole": {"url": "https://127.0.0.1:" + port + "/equipe"},
				"autre chemin":    {"url": home.URL + "/autre"},
			},
			moved: config{"url": other.URL + "/equipe", "secret": "S3cret-2"},
		},
		{
			kind: "ntfy", saved: config{"url": home.URL + "/sujet", "token": "S3cret-1"}, secret: "token", sent: "Bearer S3cret-1",
			changes: map[string]config{
				"autre port":      {"url": other.URL + "/sujet"},
				"autre hôte":      {"url": "http://localhost:" + port + "/sujet"},
				"autre protocole": {"url": "https://127.0.0.1:" + port + "/sujet"},
				"autre sujet":     {"url": home.URL + "/autre"},
			},
			moved: config{"url": other.URL + "/sujet", "token": "S3cret-2"}, newSent: "Bearer S3cret-2",
		},
		{
			kind: "jira", saved: config{"url": home.URL, "user": "ana@exemple.com", "token": "S3cret-1", "project": "OPS"}, secret: "token", sent: basic("ana@exemple.com", "S3cret-1"),
			changes: map[string]config{
				"autre port":      {"url": other.URL},
				"autre hôte":      {"url": "http://localhost:" + port},
				"autre protocole": {"url": "https://127.0.0.1:" + port},
				"autre compte":    {"user": "bob@exemple.com"},
				"autre projet":    {"project": "WEB"},
				// le jeton est saisi, mais le compte enregistré ne part pas non plus vers une autre adresse
				"autre adresse, compte laissé vide": {"url": other.URL, "token": "S3cret-2"},
			},
			moved: config{"url": other.URL, "user": "bob@exemple.com", "token": "S3cret-2"}, newSent: basic("bob@exemple.com", "S3cret-2"),
		},
		{
			kind: "servicenow", saved: config{"url": home.URL, "user": "robot", "secret": "S3cret-1"}, secret: "secret", sent: basic("robot", "S3cret-1"),
			changes: map[string]config{
				"autre port":        {"url": other.URL},
				"autre hôte":        {"url": "http://localhost:" + port},
				"autre protocole":   {"url": "https://127.0.0.1:" + port},
				"autre utilisateur": {"user": "root"},
				"autre table":       {"table": "sys_user"},
			},
			moved: config{"url": other.URL, "user": "robot", "secret": "S3cret-2"}, newSent: basic("robot", "S3cret-2"),
		},
	} {
		t.Run(k.kind, func(t *testing.T) {
			// Création : tous les identifiants viennent de la saisie. Sans le secret obligatoire, rien n'est écrit ni essayé.
			if k.kind == "jira" || k.kind == "servicenow" {
				without := maps.Clone(k.saved)
				delete(without, k.secret)
				for _, path := range []string{"/api/channels", "/api/channels/test"} {
					if code, raw := x.call("POST", path, map[string]any{"name": "essai-connecteur sans secret", "kind": k.kind, "config": without}); code != http.StatusBadRequest {
						t.Errorf("POST %s sans secret : %d %s", path, code, raw)
					}
				}
			}
			code, raw := x.call("POST", "/api/channels", map[string]any{"name": "essai-connecteur " + k.kind, "kind": k.kind, "config": k.saved})
			if code != http.StatusCreated {
				t.Fatalf("création : %d %s", code, raw)
			}
			var id model.ID
			if err := x.store.DB.QueryRow(`SELECT id FROM channels WHERE name = $1`, "essai-connecteur "+k.kind).Scan(&id); err != nil {
				t.Fatal(err)
			}
			row := func() (s string) {
				if err := x.store.DB.QueryRow(`SELECT count(*) OVER () || row_to_json(c)::text FROM channels c WHERE name LIKE 'essai-connecteur%' ORDER BY (id = $1) DESC`, id).Scan(&s); err != nil {
					t.Fatal(err)
				}
				return s
			}
			patch, test := "/api/channels/"+id.String(), func(c config) map[string]any { return map[string]any{"id": id, "kind": k.kind, "config": c} }
			if n, _ := home.take(); n != 0 {
				t.Errorf("la création a ouvert %d connexion(s)", n)
			}
			before := row()

			for name, change := range k.changes {
				// la modification touche aussi au nom et à l'état : un refus ne doit rien en garder
				if code, raw := x.call("PATCH", patch, map[string]any{"name": "essai-connecteur renommé", "enabled": false, "config": change}); code != http.StatusBadRequest || !strings.Contains(raw, "Saisissez") {
					t.Errorf("%s, modification : %d %s, attendu un refus qui demande la saisie", name, code, raw)
				}
				if code, raw := x.call("POST", "/api/channels/test", test(change)); code != http.StatusBadRequest || !strings.Contains(raw, "Saisissez") {
					t.Errorf("%s, essai : %d %s, attendu un refus qui demande la saisie", name, code, raw)
				}
				if after := row(); after != before {
					t.Errorf("%s : un refus a modifié le connecteur\n%s\n%s", name, before, after)
				}
			}
			a, _ := home.take()
			b, _ := other.take()
			if a+b != 0 {
				t.Errorf("%d connexion(s) ouverte(s) avant un refus", a+b)
			}

			// La même destination : le secret enregistré est repris, à l'essai comme à la modification.
			if code, raw := x.call("POST", "/api/channels/test", test(config{"url": k.saved["url"] + "/"})); code != 200 || !strings.Contains(raw, `"ok":true`) {
				t.Errorf("essai de la même destination : %d %s", code, raw)
			}
			_, got := home.take()
			for _, h := range got {
				if h == "" || k.sent != "" && h != k.sent {
					t.Errorf("le service a reçu %q, attendu %q", h, k.sent)
				}
			}
			if len(got) == 0 {
				t.Error("le service enregistré n'a rien reçu")
			}
			if code, raw := x.call("PATCH", patch, map[string]any{"enabled": false, "config": config{"url": k.saved["url"]}}); code != 200 {
				t.Errorf("modification de la même destination : %d %s", code, raw)
			}
			if _, cfg, err := x.store.ChannelConfig(t.Context(), id); err != nil || cfg.Token+cfg.Secret != "S3cret-1" {
				t.Errorf("secret perdu : %v", err)
			}

			// Une autre destination, avec ses identifiants : acceptée, et eux seuls sont envoyés.
			if code, raw := x.call("POST", "/api/channels/test", test(k.moved)); code != 200 || !strings.Contains(raw, `"ok":true`) {
				t.Errorf("essai d'une autre destination avec ses identifiants : %d %s", code, raw)
			}
			_, got = other.take()
			for _, h := range got {
				if h == "" || k.newSent != "" && h != k.newSent {
					t.Errorf("l'autre service a reçu %q, attendu %q", h, k.newSent)
				}
			}
			if len(got) == 0 {
				t.Error("l'autre service n'a rien reçu")
			}
			if code, raw := x.call("PATCH", patch, map[string]any{"config": k.moved}); code != 200 {
				t.Errorf("modification vers une autre destination avec ses identifiants : %d %s", code, raw)
			}
			if _, cfg, err := x.store.ChannelConfig(t.Context(), id); err != nil || cfg.Token+cfg.Secret != "S3cret-2" {
				t.Errorf("nouveau secret non enregistré : %v", err)
			}
		})
	}
}

// Telegram n'a qu'un serveur : la conversation décide de la destination. Tout sort par un faux proxy, qui refuse.
func TestSavedTelegramTokenStaysWithItsConversation(t *testing.T) {
	x := newSettingsAPI(t, "proxy")
	model.UseIDKey([]byte("cle-de-test-des-identifiants"))
	clear := func() { x.store.DB.Exec(`DELETE FROM channels WHERE name LIKE 'essai-connecteur%'`) }
	clear()
	t.Cleanup(clear)
	exit := startListener(t, "tcp", "127.0.0.1:0", "HTTP/1.1 403 Forbidden\r\nContent-Length: 0\r\n\r\n")
	u, err := proxy.Parse("http://" + exit.addr)
	if err != nil {
		t.Fatal(err)
	}
	proxy.Set(&proxy.Config{Enabled: true, URL: u})

	if code, raw := x.call("POST", "/api/channels", map[string]any{"name": "essai-connecteur telegram", "kind": "telegram", "config": config{"chat_id": "-100"}}); code != http.StatusBadRequest {
		t.Errorf("création sans jeton : %d %s", code, raw)
	}
	if code, raw := x.call("POST", "/api/channels", map[string]any{"name": "essai-connecteur telegram", "kind": "telegram", "config": config{"token": "1:S3cret", "chat_id": "-100"}}); code != http.StatusCreated {
		t.Fatalf("création : %d %s", code, raw)
	}
	var id model.ID
	if err := x.store.DB.QueryRow(`SELECT id FROM channels WHERE name = 'essai-connecteur telegram'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	moved := config{"chat_id": "-200"}
	for method, call := range map[string]struct {
		path string
		body any
	}{
		"PATCH": {"/api/channels/" + id.String(), map[string]any{"config": moved}},
		"POST":  {"/api/channels/test", map[string]any{"id": id, "kind": "telegram", "config": moved}},
	} {
		if code, raw := x.call(method, call.path, call.body); code != http.StatusBadRequest || !strings.Contains(raw, "Saisissez celui du bot") {
			t.Errorf("%s vers une autre conversation : %d %s", method, code, raw)
		}
	}
	if got := exit.connections(); len(got) != 0 {
		t.Errorf("une connexion a été ouverte avant le refus : %q", got)
	}
	if _, cfg, err := x.store.ChannelConfig(t.Context(), id); err != nil || cfg.ChatID != "-100" || cfg.Token != "1:S3cret" {
		t.Errorf("un refus a modifié le connecteur : %v", err)
	}
	// La même conversation part, vers Telegram seulement.
	x.call("POST", "/api/channels/test", map[string]any{"id": id, "kind": "telegram", "config": config{"chat_id": "-100"}})
	if got := exit.connections(); len(got) != 1 || !strings.HasPrefix(got[0], "CONNECT api.telegram.org:443 ") {
		t.Errorf("essai de la même conversation : %q", got)
	}
	// Une autre conversation avec un jeton saisi est acceptée.
	if code, raw := x.call("PATCH", "/api/channels/"+id.String(), map[string]any{"config": config{"chat_id": "-200", "token": "2:B"}}); code != 200 {
		t.Errorf("autre conversation avec un jeton : %d %s", code, raw)
	}
}
