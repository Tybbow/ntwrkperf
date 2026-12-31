package httpapi

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"monitoring/internal/db"
	"monitoring/internal/model"
	"monitoring/internal/secrets"
)

// La requête d'une URL qui envoie un identifiant, des en-têtes ou un corps appartient aux administrateurs, du groupe Administrateurs ou
// par la clé d'installation. Un compte qui a le niveau « manage » garde tout le reste : nom, fréquence, seuils, pause, contrôle immédiat.
func TestProtectedRequestIsReservedToAdmins(t *testing.T) {
	x := newAccessWorld(t)
	x.store.Secrets, _ = secrets.New("cle-de-test-pour-les-requetes")
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := x.store.SaveUserGroup(ctx, x.team, "test-acces équipe", "", []model.GroupAccess{{GroupID: x.group, Level: "manage"}})
	must(err)
	var home, other atomic.Int32 // les serveurs qui reçoivent les contrôles : celui de l'URL, et un autre
	count := func(n *atomic.Int32) *httptest.Server {
		srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { n.Add(1) }))
		t.Cleanup(srv.Close)
		return srv
	}
	siteURL, otherURL := count(&home).URL+"/etat", count(&other).URL+"/etat"
	clean := func() { // les URL avant leurs identifiants, qui ne se suppriment pas tant qu'ils servent
		x.store.DB.Exec(`DELETE FROM domains WHERE name = '127.0.0.1' OR name LIKE 'test-acces-%'`)
		x.store.DB.Exec(`DELETE FROM credentials WHERE name LIKE 'test-acces%'`)
	}
	x.store.DB.Exec(`DELETE FROM domains WHERE name = '127.0.0.1'`)
	x.store.DB.Exec(`DELETE FROM credentials WHERE name LIKE 'test-acces%'`)
	t.Cleanup(clean)
	credential := func(name string) *model.ID {
		c, err := x.store.CreateCredential(ctx, db.CredentialInput{Name: name, Kind: "basic", Username: "robot", Secret: "S3cret"})
		must(err)
		return &c.ID
	}
	cred, cred2 := credential("test-acces un"), credential("test-acces deux")

	// Une seconde URL garde le domaine, et donc le groupe, quand la première en change.
	keep := model.Monitor{Name: "test-acces garde", URL: "https://test-acces-a.example/garde", Enabled: true, FailureThreshold: 3}
	must(x.store.CreateMonitor(ctx, &keep))

	// Chaque sorte de requête protégée, et une ordinaire, sur le domaine que Léa gère.
	set := func(m model.Monitor) model.Monitor {
		t.Helper()
		cur, err := x.store.GetMonitor(ctx, x.a.ID)
		must(err)
		m.ID, m.Name, m.UpdatedAt = cur.ID, "test-acces", cur.UpdatedAt
		m.Enabled, m.IntervalSeconds, m.TimeoutSeconds, m.FailureThreshold, m.MaxBodyBytes, m.MeasureScope = true, 60, 5, 3, 1<<20, model.MeasurePath
		if m.URL == "" {
			m.URL = "https://test-acces-a.example/"
		}
		if m.Method == "" {
			m.Method = "GET"
		}
		must(x.store.UpdateMonitor(ctx, &m))
		m, err = x.store.GetMonitor(ctx, x.a.ID)
		must(err)
		return m
	}
	path := "/api/monitors/" + x.a.ID.String()
	refused := func(code int, out map[string]any) bool {
		msg, _ := out["error"].(string)
		return code == http.StatusForbidden && strings.Contains(msg, "réservée aux administrateurs")
	}
	row := func() (s string) {
		t.Helper()
		must(x.store.DB.QueryRow(`SELECT row_to_json(m)::text FROM monitors m WHERE id = $1`, x.a.ID).Scan(&s))
		return s
	}
	kinds := map[string]model.Monitor{
		"identifiant": {CredentialID: cred},
		"en-têtes":    {Headers: map[string]string{"X-Cle": "S3cret"}},
		"adresse":     {URL: "https://robot:S3cret@test-acces-a.example/"},
		"corps":       {Method: "POST", Body: `{"cle":"S3cret"}`, BodyType: "json"},
	}
	definition := map[string]map[string]any{
		"hôte":                      {"url": "https://test-acces-ailleurs.example/"},
		"port":                      {"url": "https://test-acces-a.example:8443/"},
		"protocole":                 {"url": "http://test-acces-a.example/"},
		"chemin":                    {"url": "https://test-acces-a.example/autre"},
		"paramètres de l'adresse":   {"url": "https://test-acces-a.example/?vers=ailleurs"},
		"méthode":                   {"method": "PUT"},
		"IP imposée":                {"target_ip": "192.0.2.1"},
		"version d'IP":              {"ip_version": "4"},
		"certificat non vérifié":    {"insecure_tls": true},
		"en-têtes de navigateur":    {"browser_headers": true},
		"identifiant":               {"credential_id": cred2.String()},
		"identifiant retiré ou nul": {"credential_id": nil, "headers": map[string]string{"X-A": "b"}},
		"en-têtes":                  {"headers": map[string]string{"X-Cle": "autre"}},
		"en-têtes, autre casse":     {"Headers": map[string]string{"X-Autre": "b"}},
		"identifiant, autre casse":  {"Credential_ID": cred2.String()},
		"corps":                     {"method": "POST", "body": `{"cle":"autre"}`},
		"type du corps":             {"body_type": "text"},
		"un champ permis et l'hôte": {"name": "discret", "url": "https://test-acces-ailleurs.example/"},
	}
	for kind, m := range kinds {
		for what, change := range definition {
			set(m)
			before := row()
			if code, out := x.call("lea", "PATCH", path, change); !refused(code, out) {
				t.Errorf("%s, %s : %d %v, attendu 403", kind, what, code, out)
			}
			if after := row(); after != before {
				t.Errorf("%s, %s : l'URL a changé\n%s\n%s", kind, what, before, after)
			}
			for _, admin := range []string{"chef", ""} { // le compte nominatif d'un administrateur, puis la clé d'installation
				set(m)
				if code, out := x.call(admin, "PATCH", path, change); code != http.StatusOK {
					t.Errorf("%s, %s, administrateur « %s » : %d %v", kind, what, admin, code, out)
				}
			}
		}
		// La surveillance courante, avec les champs de la requête renvoyés tels quels ou absents.
		cur := set(m)
		same := map[string]any{"url": cur.URL, "method": cur.Method, "body": cur.Body, "headers": cur.Headers, "credential_id": cur.CredentialID}
		for _, daily := range []map[string]any{{"name": "test-acces b"}, {"interval_seconds": 120}, {"timeout_seconds": 7}, {"max_total_ms": 900}, {"alert_enabled": false},
			{"expected_status": "200"}, {"follow_redirects": true}, {"enabled": false}, {"enabled": true}} {
			change := maps.Clone(same)
			maps.Copy(change, daily)
			for _, body := range []map[string]any{daily, change} {
				if code, out := x.call("lea", "PATCH", path, body); code != http.StatusOK {
					t.Errorf("%s, surveillance courante %v : %d %v", kind, daily, code, out)
				}
			}
		}
	}

	// Une URL ordinaire reste modifiable, mais Léa ne lui donne ni identifiant, ni en-têtes, ni corps.
	for what, change := range definition {
		set(model.Monitor{})
		reserved := false
		switch what {
		case "identifiant", "identifiant, autre casse", "identifiant retiré ou nul", "en-têtes", "en-têtes, autre casse", "corps":
			reserved = true
		}
		if code, out := x.call("lea", "PATCH", path, change); reserved != refused(code, out) || !reserved && code != http.StatusOK {
			t.Errorf("URL ordinaire, %s : %d %v, réservé attendu : %v", what, code, out, reserved)
		}
	}

	// Ce qui part : après un refus, le contrôle immédiat de Léa va toujours au serveur de l'URL.
	local := set(model.Monitor{URL: siteURL, CredentialID: cred})
	_, err = x.store.SetGroupDomains(ctx, x.group, []model.ID{keep.DomainID, local.DomainID})
	must(err)
	if code, out := x.call("lea", "PATCH", path, map[string]any{"url": otherURL}); !refused(code, out) {
		t.Errorf("autre serveur : %d %v", code, out)
	}
	if code, out := x.call("lea", "POST", path+"/poll", nil); code != http.StatusOK || home.Load() != 1 || other.Load() != 0 {
		t.Errorf("contrôle après un refus : %d %v, %d au serveur de l'URL et %d à l'autre", code, out, home.Load(), other.Load())
	}
	// Léa ne lit toujours pas cette définition.
	if code, _ := x.call("lea", "GET", path+"/settings", nil); code != http.StatusForbidden {
		t.Errorf("réglages complets : %d, attendu 403", code)
	}
}
