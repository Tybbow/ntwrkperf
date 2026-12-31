package httpapi

import (
	"archive/zip"
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"monitoring/internal/logging"
	"monitoring/internal/model"
)

// L'administration ne reçoit rien du contenu privé d'un espace dont elle n'est pas membre, quel que soit son mécanisme : la clé
// d'installation (scripts et espace d'administration), le compte administrateur et sa clé personnelle. Le test lit les routes dans
// server.go : une route ajoutée est essayée d'office.

// privacyWorld : le monde de accessWorld, plus une URL privée d'Ève dont tout porte la marque « zzprive », rangée dans un groupe du
// site avant que l'API ne le refuse, suivie par un abonné et par un canal, avec une mesure, des incidents et une maintenance.
type privacyWorld struct {
	*accessWorld
	m                    model.Monitor
	series, eveID, check string
	channel              model.ID
	chefKey              string
}

func newPrivacyWorld(t *testing.T) *privacyWorld {
	x := &privacyWorld{accessWorld: newAccessWorld(t)}
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	x.m = model.Monitor{Name: "zzprive nom", URL: "https://test-acces-zzprive.example/zzprive-chemin?cle=zzprive", Enabled: true,
		AlertEnabled: true, FailureThreshold: 3, SpaceID: x.space, ExpectedHeaders: "X-Zzprive: zzprive", BodyRegex: "zzprive-regex"}
	must(x.store.CreateMonitor(ctx, &x.m))
	must(x.store.SetDomainPublic(ctx, x.m.DomainID, false))

	db := x.store.DB
	exec := func(q string, args ...any) {
		t.Helper()
		_, err := db.ExecContext(ctx, q, args...)
		must(err)
	}
	now := time.Now()
	c := model.Check{MonitorID: x.m.ID, CheckedAt: now.Add(-time.Minute), Error: "zzprive-erreur", IP: "203.0.113.77", TotalMs: 12}
	must(x.store.InsertCheck(ctx, &c))
	x.check = c.ID.String()
	exec(`INSERT INTO incidents (monitor_id, started_at, resolved_at, last_error) VALUES ($1, $2, $3, 'zzprive-ancien')`, x.m.ID, now.Add(-3*time.Hour), now.Add(-2*time.Hour))
	must(x.store.StartIncident(ctx, x.m.ID, "down", "zzprive-erreur", now.Add(-time.Hour)))
	var series model.ID
	must(db.QueryRowContext(ctx, `INSERT INTO maintenance_series (monitor_id, name, note, mode, timezone, rule, generated_until)
		VALUES ($1, 'zzprive-maintenance', 'zzprive-note', 'observe', 'Europe/Paris', '{"start":"2030-01-01T10:00","duration_minutes":60,"frequency":"once"}', $2)
		RETURNING id`, x.m.ID, now.Add(48*time.Hour)).Scan(&series))
	x.series = series.String()
	exec(`INSERT INTO maintenance_occurrences (series_id, monitor_id, original_start, starts_at, ends_at, mode, name)
		VALUES ($1, $2, $3, $3, $4, 'observe', 'zzprive-maintenance')`, series, x.m.ID, now.Add(time.Hour), now.Add(2*time.Hour))

	exec(`INSERT INTO domain_group_members (group_id, domain_id) VALUES ($1, $2)`, x.group, x.m.DomainID)
	_, err := x.store.Subscribe(ctx, "eve"+accessMail, x.m.DomainID, false, "jeton-zzz-prive")
	must(err)
	exec(`DELETE FROM channels WHERE name = 'test-acces canal'`)
	t.Cleanup(func() { db.Exec(`DELETE FROM channels WHERE name = 'test-acces canal'`) })
	must(db.QueryRowContext(ctx, `INSERT INTO channels (name, kind, config, all_domains) VALUES ('test-acces canal', 'webhook', '', false) RETURNING id`).Scan(&x.channel))
	exec(`INSERT INTO channel_domains (channel_id, domain_id) VALUES ($1, $2), ($1, $3)`, x.channel, x.m.DomainID, x.a.DomainID)
	var eve model.ID
	must(db.QueryRowContext(ctx, `SELECT id FROM users WHERE email = $1`, "eve"+accessMail).Scan(&eve))
	x.eveID = eve.String()

	// Un journal du service de collecte qui nomme l'URL privée, comme ses lignes d'erreur.
	dir := t.TempDir()
	ctl := logging.New(logging.ServiceAPI, dir)
	t.Cleanup(ctl.Close)
	x.srv.Logs = ctl
	line := `level=WARN err="lookup www.test-acces-zzprive.example: no such host" url=https://test-acces-zzprive.example/zzprive-chemin site=test-acces-a.example` + "\n"
	must(os.WriteFile(filepath.Join(dir, "checker.log"), []byte(line), 0o600))

	code, out := x.call("chef", "POST", "/api/auth/keys", map[string]string{"name": "essai"})
	if code != 201 {
		t.Fatalf("clé de l'administrateur : %d %v", code, out)
	}
	x.chefKey = out["key"].(string)
	return x
}

// raw : comme call, avec le corps tel quel. author « clé » : la clé personnelle de l'administrateur.
func (x *privacyWorld) raw(author, method, path string, body any) (int, string) {
	x.t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(method, path, strings.NewReader(string(b)))
	req.Header.Set("X-API-Key", "k")
	switch author {
	case "":
	case "visiteur":
		req.Header.Set("X-Visitor", "1")
	case "clé":
		req.Header.Set(userKeyHeader, x.chefKey)
	default:
		req.Header.Set("X-User-Token", x.tokens[author])
	}
	w := httptest.NewRecorder()
	x.srv.Handler().ServeHTTP(w, req)
	return w.Code, w.Body.String()
}

// secrets : ce qu'aucune réponse ne doit contenir pour l'administration, identifiants compris.
func (x *privacyWorld) secrets(private bool) []string {
	s := []string{"zzprive", "203.0.113.77", x.m.ID.String(), x.m.DomainID.String(), "test-acces-secret", x.secret.ID.String(), x.secret.DomainID.String()}
	if private { // en mode Privé, un domaine d'espace rendu public n'ouvre rien de plus
		s = append(s, "test-acces-ouvert", x.open.ID.String(), x.open.DomainID.String())
	}
	return s
}

func (x *privacyWorld) clean(what, body string, private bool) {
	x.t.Helper()
	for _, s := range x.secrets(private) {
		if i := strings.Index(body, s); i >= 0 {
			x.t.Errorf("%s : la réponse contient « %s » : …%s…", what, s, body[max(0, i-120):min(len(body), i+80)])
			return
		}
	}
}

// route : les routes de l'API déclarées dans server.go.
var routeDecl = regexp.MustCompile(`mux\.HandleFunc\("(GET|POST|PATCH|PUT|DELETE) (/api/[^"]*)"`)

func (x *privacyWorld) routes() [][2]string {
	x.t.Helper()
	src, err := os.ReadFile("server.go")
	if err != nil {
		x.t.Fatal(err)
	}
	var out [][2]string
	for _, m := range routeDecl.FindAllStringSubmatch(string(src), -1) {
		out = append(out, [2]string{m[1], m[2]})
	}
	if len(out) < 100 {
		x.t.Fatalf("%d routes lues dans server.go", len(out))
	}
	return out
}

// fill remplace les paramètres d'une route par le monitor, le domaine ou l'espace donné.
func (x *privacyWorld) fill(path string, m model.Monitor) (string, bool) {
	id := ""
	switch {
	case strings.HasPrefix(path, "/api/monitors/{id}"):
		id = m.ID.String()
	case strings.HasPrefix(path, "/api/domains/{id}"):
		id = m.DomainID.String()
	case strings.HasPrefix(path, "/api/spaces/{id}"):
		id = x.space.String()
	}
	if id == "" {
		return strings.NewReplacer("{id}", x.group.String()).Replace(path), false
	}
	return strings.NewReplacer("{id}", id, "{check}", x.check, "{series}", x.series, "{start}", "2030-01-01T10:00:00Z", "{user}", x.eveID).Replace(path), true
}

func TestSpaceContentStaysPrivateFromAdmins(t *testing.T) {
	x := newPrivacyWorld(t)
	routes := x.routes()
	for _, mode := range []string{"Public", "Interne", "Privé"} {
		x.mode(mode)
		private := mode == "Privé"
		for _, author := range []string{"", "chef", "clé"} {
			who := mode + ", " + map[string]string{"": "clé d'installation", "chef": "compte administrateur", "clé": "clé personnelle"}[author]
			for _, rt := range routes {
				method, path := rt[0], rt[1]
				if method != "GET" || path == "/api/logs/download" {
					continue
				}
				full, resource := x.fill(path, x.m)
				q := "?range=24h&window=24h&limit=50&domain_id=" + x.m.DomainID.String() + "&ids=" + x.m.DomainID.String()
				if resource {
					q = "?range=24h"
				}
				code, body := x.raw(author, "GET", full+q, nil)
				what := who + " : GET " + path
				if code >= 500 {
					t.Errorf("%s : %d %s", what, code, body)
				}
				if resource && code == 200 {
					t.Errorf("%s sur une ressource privée : %d %s", what, code, body)
				}
				x.clean(what, body, private)
			}
			// La liste sans filtre, et le domaine public d'un espace : lu hors mode Privé, jamais réglé.
			_, list := x.raw(author, "GET", "/api/monitors", nil)
			x.clean(who+" : GET /api/monitors", list, private)
			if !private && !strings.Contains(list, "test-acces-ouvert") {
				t.Errorf("%s : le domaine public d'un espace devrait être listé", who)
			}
			if !strings.Contains(list, "test-acces-a.example") {
				t.Errorf("%s : les URL du site devraient être listées : %s", who, list)
			}
			if author == "clé" { // en lecture seule
				continue
			}
			for _, rt := range routes {
				method, path := rt[0], rt[1]
				if method == "GET" {
					continue
				}
				for _, m := range []model.Monitor{x.m, x.open} {
					full, resource := x.fill(path, m)
					if !resource {
						break
					}
					code, body := x.raw(author, method, full, map[string]any{"name": "pris", "email": "v9" + accessMail, "role": "user", "public": true})
					want := []int{404}
					if m.ID == x.open.ID && !private && !strings.HasPrefix(path, "/api/spaces/") {
						want = []int{403}
					}
					if strings.Contains(path, "/maintenance/") || strings.HasPrefix(path, "/api/spaces/{id}/members/{user}") {
						want = []int{403, 404}
					}
					if !slices.Contains(want, code) {
						t.Errorf("%s : %s %s : %d %s, attendu %v", who, method, path, code, body, want)
					}
					x.clean(who+" : "+method+" "+path, body, private)
				}
			}
		}
		x.writesByBody(mode)
		x.logs(mode, private)
	}

	// Rien n'a changé, ni n'est parti par mail.
	m, err := x.store.GetMonitor(t.Context(), x.m.ID)
	if err != nil || m.Name != "zzprive nom" || !m.Enabled {
		t.Errorf("l'URL privée a changé : %+v %v", m, err)
	}
	var members, followed, listed int
	err = x.store.DB.QueryRow(`SELECT (SELECT COUNT(*) FROM user_group_members WHERE user_group_id = $1),
		(SELECT COUNT(*) FROM channel_domains WHERE channel_id = $2 AND domain_id = $3),
		(SELECT COUNT(*) FROM domain_group_members WHERE group_id = $4 AND domain_id = $3)`, x.space, x.channel, x.m.DomainID, x.group).Scan(&members, &followed, &listed)
	if err != nil || members != 1 || followed != 1 || listed != 1 {
		t.Errorf("membres %d, domaine suivi par le canal %d, rangé dans le groupe %d, %v", members, followed, listed, err)
	}
	for _, msg := range x.mails.Messages() {
		if body := msg.Body(); strings.Contains(body, "zzprive") {
			t.Errorf("un mail nomme le domaine privé : %v %s", msg, body)
		}
	}
}

// logs : l'aperçu (lu avec les autres routes) et l'archive, anonymisée ou non, ne nomment pas l'hôte privé et gardent ceux du site.
func (x *privacyWorld) logs(mode string, private bool) {
	x.t.Helper()
	for _, author := range []string{"", "chef", "clé"} {
		for _, q := range []string{"?anonymize=0", "?anonymize=1"} {
			code, body := x.raw(author, "GET", "/api/logs/download"+q, nil)
			if author == "clé" && code == 403 {
				continue
			}
			if code != 200 {
				x.t.Fatalf("%s, %q : archive %s : %d %s", mode, author, q, code, body)
			}
			zr, err := zip.NewReader(strings.NewReader(body), int64(len(body)))
			if err != nil {
				x.t.Fatal(err)
			}
			var all strings.Builder
			for _, f := range zr.File {
				rc, err := f.Open()
				if err != nil {
					x.t.Fatal(err)
				}
				io.Copy(&all, rc)
				rc.Close()
			}
			x.clean(mode+" : archive des journaux "+q, all.String(), private)
			if q == "?anonymize=0" && !strings.Contains(all.String(), "site=test-acces-a.example") {
				x.t.Errorf("%s : l'archive brute garde les hôtes du site : %s", mode, all.String())
			}
		}
	}
}

// writesByBody : les écritures qui désignent le domaine privé dans leur corps plutôt que dans leur adresse.
func (x *privacyWorld) writesByBody(mode string) {
	x.t.Helper()
	private := mode == "Privé"
	dom, space := x.m.DomainID.String(), x.space.String()
	for _, author := range []string{"", "chef"} {
		for _, c := range []struct {
			method, path string
			body         map[string]any
			want         int
		}{
			{"POST", "/api/subscriptions", map[string]any{"email": "v9" + accessMail, "domain_id": dom}, 404},
			{"POST", "/api/monitors/alerts", map[string]any{"ids": []string{x.m.ID.String()}, "alert_enabled": false}, 200},
			{"POST", "/api/channels", map[string]any{"name": "test-acces autre", "kind": "webhook", "domain_ids": []string{dom}, "all_domains": false}, 400},
			{"PATCH", "/api/channels/" + x.channel.String(), map[string]any{"enabled": true}, 200},
			{"POST", "/api/monitors", map[string]any{"url": "https://test-acces-neuve.example/", "space_id": space}, 404},
			{"POST", "/api/probe", map[string]any{"url": "https://test-acces-neuve.example/", "space_id": space}, 404},
			// Inviter un membre, soi-même compris : réservé à l'administrateur de l'espace.
			{"POST", "/api/spaces/" + space + "/members", map[string]any{"email": "chef" + accessMail, "role": "admin"}, 404},
			{"PUT", "/api/groups/" + x.group.String() + "/domains", map[string]any{"domain_ids": []string{x.a.DomainID.String()}}, 200},
		} {
			code, body := x.raw(author, c.method, c.path, c.body)
			// Modifier un canal demande SECRETS_KEY, absente d'ici : sa réponse reste contrôlée.
			if code != c.want && !(c.method == "PATCH" && code == 400) {
				x.t.Errorf("%s, %q : %s %s %v : %d %s, attendu %d", mode, author, c.method, c.path, c.body, code, body, c.want)
			}
			x.clean(mode+" : "+c.method+" "+c.path, body, private)
		}
	}
}

// Un administrateur membre d'un espace garde les droits de ce rôle, avec son compte et sa clé. La clé d'installation n'en a aucun.
func TestAdminMemberOfSpaceKeepsAccess(t *testing.T) {
	x := newPrivacyWorld(t)
	var chef model.ID
	if err := x.store.DB.QueryRow(`SELECT id FROM users WHERE email = $1`, "chef"+accessMail).Scan(&chef); err != nil {
		t.Fatal(err)
	}
	mine, err := x.store.EnsureSpace(t.Context(), chef)
	if err != nil {
		t.Fatal(err)
	}
	own := model.Monitor{Name: "perso", URL: "https://test-acces-chef.example/", Enabled: true, FailureThreshold: 3, SpaceID: mine}
	if err := x.store.CreateMonitor(t.Context(), &own); err != nil {
		t.Fatal(err)
	}
	if _, err := x.store.DB.Exec(`INSERT INTO user_group_members (user_group_id, user_id, role) VALUES ($1, $2, 'user')`, x.space, chef); err != nil {
		t.Fatal(err)
	}
	mon := "/api/monitors/" + x.m.ID.String()
	for _, mode := range []string{"Public", "Interne", "Privé"} {
		x.mode(mode)
		for _, author := range []string{"chef", "clé"} {
			for _, p := range []string{mon, mon + "/export?range=24h", "/api/monitors/" + own.ID.String()} {
				if code, body := x.raw(author, "GET", p, nil); code != 200 {
					t.Errorf("%s, %s : GET %s : %d %s", mode, author, p, code, body)
				}
			}
			if _, list := x.raw(author, "GET", "/api/monitors", nil); !strings.Contains(list, "zzprive nom") || !strings.Contains(list, "test-acces-chef") {
				t.Errorf("%s, %s : ses deux espaces devraient être listés : %s", mode, author, list)
			}
		}
		if code, body := x.raw("chef", "PATCH", mon, map[string]any{"name": "pris"}); code != 403 {
			t.Errorf("%s : simple membre, il ne règle pas : %d %s", mode, code, body)
		}
		if code, body := x.raw("chef", "PATCH", "/api/monitors/"+own.ID.String(), map[string]any{"name": "perso"}); code != 200 {
			t.Errorf("%s : son propre espace se règle : %d %s", mode, code, body)
		}
		if code, _ := x.raw("", "GET", mon, nil); code != 404 {
			t.Errorf("%s : la clé d'installation n'est membre de rien : %d", mode, code)
		}
		if code, body := x.raw("", "GET", "/api/spaces/"+x.space.String()+"/members", nil); code != 404 {
			t.Errorf("%s : la clé d'installation ne liste pas les membres : %d %s", mode, code, body)
		}
	}
}
