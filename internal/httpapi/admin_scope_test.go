package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"monitoring/internal/model"
)

// Ce qu'une action de l'administration n'a pas le droit de toucher sans le dire : le domaine d'un espace déjà rangé dans un groupe, et les
// alertes des URL d'un espace.

// Enregistrer un groupe avec ses seuls changements garde les domaines que l'appelant ne cite pas.
func TestGroupChangesKeepOtherDomains(t *testing.T) {
	x := newAccessWorld(t)
	path := "/api/groups/" + x.group.String() + "/domains"
	// Un domaine d'espace rangé dans ce groupe avant que l'API ne le refuse.
	if _, err := x.store.DB.Exec(`INSERT INTO domain_group_members (group_id, domain_id) VALUES ($1, $2)`, x.group, x.secret.DomainID); err != nil {
		t.Fatal(err)
	}
	a, b, secret := x.a.DomainID.String(), x.b.DomainID.String(), x.secret.DomainID.String()
	put := func(body map[string]any, code int, want ...string) {
		t.Helper()
		got, out := x.call("", "PUT", path, body)
		if got != code {
			t.Fatalf("%v : %d %v, attendu %d", body, got, out, code)
		}
		g, err := x.store.GetGroup(t.Context(), x.group)
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, d := range g.DomainIDs {
			ids = append(ids, d.String())
		}
		slices.Sort(ids)
		slices.Sort(want)
		if !slices.Equal(ids, want) {
			t.Fatalf("%v : le groupe contient %v, attendu %v", body, ids, want)
		}
	}
	put(map[string]any{"add": []string{b}}, 200, a, b, secret)
	put(map[string]any{"remove": []string{a}}, 200, b, secret)
	put(map[string]any{"add": []string{a, a}, "remove": []string{b}}, 200, a, secret)
	put(map[string]any{"add": []string{a}, "remove": []string{b}}, 200, a, secret) // déjà fait : rien ne change

	// Un appel refusé ou incomplet laisse le groupe tel quel.
	put(map[string]any{"add": []string{x.open.DomainID.String()}, "remove": []string{a}}, 400, a, secret)
	put(map[string]any{"add": []string{"AAAAAAAAAA"}, "remove": []string{a}}, 400, a, secret)
	put(map[string]any{}, 400, a, secret)
	put(map[string]any{"domain_ids": []string{}, "add": []string{b}}, 400, a, secret)

	// La liste complète reste une liste complète, et retirer un domaine d'espace reste possible en le nommant.
	put(map[string]any{"domain_ids": []string{a, secret}}, 200, a, secret)
	put(map[string]any{"remove": []string{secret}}, 200, a)
	put(map[string]any{"domain_ids": []string{}}, 200)
	if code, out := x.call("lea", "PUT", path, map[string]any{"add": []string{b}}); code != 401 && code != 403 {
		t.Fatalf("un compte ordinaire modifie le groupe : %d %v", code, out)
	}
}

// Les alertes en masse ne changent que les URL du site.
func TestBulkAlertsLeaveSpaceURLs(t *testing.T) {
	x := newAccessWorld(t)
	alerts := func(id model.ID) [2]bool {
		t.Helper()
		m, err := x.store.GetMonitor(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		return [2]bool{m.AlertEnabled, m.AlertSlow}
	}
	ids := []string{x.a.ID.String(), x.b.ID.String(), x.secret.ID.String(), x.open.ID.String()}
	before := [2][2]bool{alerts(x.secret.ID), alerts(x.open.ID)}
	for _, author := range []string{"", "chef"} {
		for _, on := range []bool{false, true} {
			code, out := x.call(author, "POST", "/api/monitors/alerts", map[string]any{"ids": ids, "alert_enabled": on, "alert_slow": on})
			if code != 200 || out["updated"] != 2.0 || out["ignored"] != 2.0 {
				t.Fatalf("%q, %v : %d %v", author, on, code, out)
			}
			if a, b := alerts(x.a.ID), alerts(x.b.ID); a != [2]bool{on, on} || b != a {
				t.Fatalf("les URL du site : %v %v, attendu %v", a, b, on)
			}
			if got := [2][2]bool{alerts(x.secret.ID), alerts(x.open.ID)}; got != before {
				t.Fatalf("les URL de l'espace ont changé : %v, elles valaient %v", got, before)
			}
		}
	}
	// Une par une non plus : l'URL privée d'un espace est introuvable pour l'administration, l'URL publique se lit sans se régler.
	for id, want := range map[model.ID]int{x.secret.ID: 404, x.open.ID: 403} {
		if code, out := x.call("", "PATCH", "/api/monitors/"+id.String(), map[string]any{"alert_enabled": !before[0][0]}); code != want {
			t.Fatalf("réglage d'une URL d'espace : %d %v, attendu %d", code, out, want)
		}
	}
	if got := [2][2]bool{alerts(x.secret.ID), alerts(x.open.ID)}; got != before {
		t.Fatalf("les URL de l'espace ont changé : %v, elles valaient %v", got, before)
	}
}

// La liste des URL dit à un administrateur, et à lui seul, lesquelles appartiennent à un espace. L'URL privée d'un espace n'y est pas.
func TestMonitorListNamesSpaceForAdmins(t *testing.T) {
	x := newAccessWorld(t)
	list := func(author string) map[string]any {
		t.Helper()
		req := httptest.NewRequest("GET", "/api/monitors", nil)
		req.Header.Set("X-API-Key", "k")
		if author == "visiteur" {
			req.Header.Set("X-Visitor", "1")
		} else if author != "" {
			req.Header.Set("X-User-Token", x.tokens[author])
		}
		w := httptest.NewRecorder()
		x.srv.Handler().ServeHTTP(w, req)
		var rows []map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &rows); err != nil || w.Code != http.StatusOK {
			t.Fatalf("%q : %d %v", author, w.Code, err)
		}
		out := map[string]any{}
		for _, r := range rows {
			if strings.HasPrefix(r["domain"].(string), "test-acces-") {
				out[r["id"].(string)] = r["space_id"]
			}
		}
		return out
	}
	for _, author := range []string{"", "chef"} {
		got := list(author)
		if _, seen := got[x.secret.ID.String()]; seen || len(got) != 3 || got[x.a.ID.String()] != nil || got[x.open.ID.String()] != x.space.String() {
			t.Fatalf("%q : %v", author, got)
		}
	}
	for _, author := range []string{"visiteur", "tom", "eve"} {
		got := list(author)
		if _, seen := got[x.open.ID.String()]; !seen {
			t.Fatalf("%q ne voit pas l'URL publique : %v", author, got)
		}
		for id, space := range got {
			if space != nil {
				t.Fatalf("%q reçoit l'espace de %s : %v", author, id, space)
			}
		}
	}
}
