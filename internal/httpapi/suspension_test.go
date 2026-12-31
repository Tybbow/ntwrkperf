package httpapi

import (
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// La suspension d'un espace : réservée à l'administration, annoncée aux membres, sans contrôle à la demande pendant qu'elle dure.
func TestSpaceSuspensionAccess(t *testing.T) {
	x := newAccessWorld(t)
	path := "/api/admin/spaces/" + x.space.String() + "/suspension"
	on, off := map[string]any{"suspended": true}, map[string]any{"suspended": false}

	// Ni le propriétaire de l'espace, ni un autre compte, ni un visiteur.
	for _, author := range []string{"eve", "tom", "visiteur"} {
		if code, out := x.call(author, "PUT", path, on); code != 403 {
			t.Errorf("%s : %d %v", author, code, out)
		}
	}
	if code, out := x.call("", "PUT", path, map[string]any{}); code != 400 {
		t.Errorf("sans champ : %d %v", code, out)
	}
	if code, out := x.call("", "PUT", "/api/admin/spaces/"+x.team.String()+"/suspension", on); code != 404 {
		t.Errorf("un groupe d'utilisateurs n'est pas un espace : %d %v", code, out)
	}

	before := len(x.mails.Messages())
	code, out := x.call("chef", "PUT", path, on)
	if code != 200 || out["suspended_at"] == nil || out["notified"] != float64(1) {
		t.Fatalf("suspension : %d %v", code, out)
	}
	sent := x.mails.Messages()[before:]
	if len(sent) != 1 || !slices.Contains(sent[0].To, "eve"+accessMail) || !strings.Contains(sent[0].Body(), "L’administration a suspendu l’espace de eve"+accessMail) {
		t.Errorf("e-mail au propriétaire : %+v", sent)
	}
	var by string
	if err := x.store.DB.QueryRow(`SELECT suspended_by FROM user_groups WHERE id = $1`, x.space).Scan(&by); err != nil || by != "chef"+accessMail {
		t.Errorf("auteur : %q %v", by, err)
	}
	if code, out = x.call("chef", "PUT", path, on); code != 200 || out["notified"] != float64(0) || len(x.mails.Messages()) != before+1 {
		t.Errorf("déjà suspendu : %d %v, pas de second e-mail", code, out)
	}

	// Le membre voit la suspension, et ne peut plus mesurer à la demande.
	code, out = x.call("eve", "GET", "/api/spaces", nil)
	spaces, _ := out["spaces"].([]any)
	if code != 200 || len(spaces) == 0 || spaces[0].(map[string]any)["suspended_at"] == nil {
		t.Errorf("espaces d'Eve : %d %v", code, out)
	}
	if code, out = x.call("eve", "POST", "/api/monitors/"+x.secret.ID.String()+"/poll", nil); code != 409 {
		t.Errorf("contrôle immédiat : %d %v", code, out)
	}
	if code, out = x.call("eve", "POST", "/api/probe", map[string]any{"url": "https://test-acces-essai.example/"}); code != 409 {
		t.Errorf("test d'URL : %d %v", code, out)
	}
	code, out = x.call("eve", "GET", "/api/monitors/"+x.secret.ID.String(), nil)
	if code != 200 || out["suspended"] != true || out["enabled"] != true || out["status"] != "paused" {
		t.Errorf("URL suspendue : %d %v", code, out)
	}

	code, out = x.call("", "PUT", path, off)
	if code != 200 || out["suspended_at"] != nil || out["notified"] != float64(1) {
		t.Fatalf("réactivation : %d %v", code, out)
	}
	if code, out = x.call("eve", "GET", "/api/monitors/"+x.secret.ID.String(), nil); code != 200 || out["suspended"] == true || out["status"] == "paused" {
		t.Errorf("après la réactivation : %d %v", code, out)
	}
}

// L'utilisation de la plateforme et la suspension sont réservées à l'administration dans les trois modes, et la première ne nomme
// rien d'un espace privé.
func TestPlatformRoutesInEveryMode(t *testing.T) {
	x := newAccessWorld(t)
	get := func(author, path string) (int, string) {
		t.Helper()
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set("X-API-Key", "k")
		switch author {
		case "":
		case "visiteur":
			req.Header.Set("X-Visitor", "1")
		default:
			req.Header.Set("X-User-Token", x.tokens[author])
		}
		w := httptest.NewRecorder()
		x.srv.Handler().ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}
	suspension := "/api/admin/spaces/" + x.space.String() + "/suspension"
	for _, mode := range []string{"Public", "Interne", "Privé"} {
		x.mode(mode)
		for _, path := range []string{"/api/admin/usage", "/api/admin/hidden-urls"} {
			for _, author := range []string{"", "chef"} {
				if code, body := get(author, path); code != 200 || strings.Contains(body, "test-acces-secret") {
					t.Errorf("%s, %q, %s : %d %s", mode, author, path, code, body)
				}
			}
			for _, author := range []string{"eve", "lea", "tom", "visiteur"} {
				if code, body := get(author, path); code != 403 {
					t.Errorf("%s, %s, %s : %d %s", mode, author, path, code, body)
				}
			}
		}
		for _, author := range []string{"eve", "lea", "tom", "visiteur"} {
			if code, out := x.call(author, "PUT", suspension, map[string]any{"suspended": true}); code != 403 {
				t.Errorf("%s, %s : suspension %d %v", mode, author, code, out)
			}
		}
	}
}
