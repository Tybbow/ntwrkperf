package channel

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type req struct {
	Method, Path, Auth string
	Body               map[string]any
}

// fakeServer note les requêtes reçues et répond avec ce que donne handler.
func fakeServer(t *testing.T, handler func(r req) (int, string)) (*httptest.Server, *[]req) {
	var mu sync.Mutex
	var got []req
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var body map[string]any
		json.Unmarshal(b, &body)
		q := req{Method: r.Method, Path: r.URL.RequestURI(), Auth: r.Header.Get("Authorization"), Body: body}
		mu.Lock()
		got = append(got, q)
		mu.Unlock()
		code, reply := handler(q)
		w.WriteHeader(code)
		io.WriteString(w, reply)
	}))
	t.Cleanup(srv.Close)
	return srv, &got
}

func TestCleanTickets(t *testing.T) {
	ok := Config{URL: "https://x.atlassian.net", User: "ana@x.fr", Token: "tok", Project: "OPS", Secret: "inutile", ChatID: "1"}
	if err := ok.Clean("jira"); err != nil || ok.Secret != "" || ok.ChatID != "" {
		t.Fatalf("jira valide : %v %+v", err, ok)
	}
	for name, c := range map[string]Config{
		"sans jeton":       {URL: "https://x", Project: "OPS"},
		"sans projet":      {URL: "https://x", Token: "t"},
		"projet invalide":  {URL: "https://x", Token: "t", Project: "O P"},
		"transition texte": {URL: "https://x", Token: "t", Project: "OPS", Transition: "fermer"},
		"adresse invalide": {URL: "x.atlassian.net", Token: "t", Project: "OPS"},
	} {
		if err := c.Clean("jira"); err == nil {
			t.Errorf("jira %s : refusé attendu", name)
		}
	}
	sn := Config{URL: "https://x.service-now.com", User: "api", Secret: "pw", Token: "inutile", Project: "OPS"}
	if err := sn.Clean("servicenow"); err != nil || sn.Table != "incident" || sn.Token != "" || sn.Project != "" {
		t.Fatalf("servicenow valide : %v %+v", err, sn)
	}
	for name, c := range map[string]Config{
		"sans mot de passe": {URL: "https://x", User: "u"},
		"table invalide":    {URL: "https://x", User: "u", Secret: "p", Table: "Inc ident"},
		"urgence inconnue":  {URL: "https://x", User: "u", Secret: "p", Priority: "9"},
		"état texte":        {URL: "https://x", User: "u", Secret: "p", ResolveCode: "résolu"},
	} {
		if err := c.Clean("servicenow"); err == nil {
			t.Errorf("servicenow %s : refusé attendu", name)
		}
	}
	// Les champs de tickets ne traînent pas dans un connecteur d'un autre type.
	w := Config{URL: "https://hooks.example/x", User: "u", Project: "OPS", Table: "incident"}
	if err := w.Clean("webhook"); err != nil || w.User != "" || w.Project != "" || w.Table != "" {
		t.Fatalf("webhook : %v %+v", err, w)
	}
}

func TestJiraTickets(t *testing.T) {
	srv, got := fakeServer(t, func(r req) (int, string) {
		switch {
		case r.Method == "POST" && r.Path == "/rest/api/2/issue":
			return 201, `{"id":"10001","key":"OPS-7"}`
		case strings.HasSuffix(r.Path, "/transitions"):
			return 400, `{"errorMessages":["Transition 31 is not valid for this issue"]}`
		case r.Method == "POST":
			return 201, `{}`
		case r.Path == "/rest/api/2/myself":
			return 200, `{}`
		case r.Path == "/rest/api/2/project/OPS":
			return 200, `{}`
		}
		return 404, `{}`
	})
	cfg := Config{URL: srv.URL + "/", User: "ana@x.fr", Token: "s3cret", Project: "OPS", Priority: "High", Transition: "31"}
	ctx := context.Background()
	tk, err := OpenTicket(ctx, "jira", cfg, TicketData{Title: "Panne : Accueil (example.com)", Text: "En panne depuis 14:02", Link: "https://suivi.example/monitors/x"})
	if err != nil || tk.Ref != "OPS-7" || tk.URL != srv.URL+"/browse/OPS-7" {
		t.Fatalf("création : %+v %v", tk, err)
	}
	f := (*got)[0].Body["fields"].(map[string]any)
	if f["project"].(map[string]any)["key"] != "OPS" || f["issuetype"].(map[string]any)["name"] != "Bug" || f["priority"].(map[string]any)["name"] != "High" ||
		f["summary"] != "Panne : Accueil (example.com)" || !strings.Contains(f["description"].(string), "https://suivi.example/monitors/x") {
		t.Errorf("corps de la création : %v", f)
	}
	// Cloud : e-mail et jeton en Basic.
	if a := (*got)[0].Auth; !strings.HasPrefix(a, "Basic ") {
		t.Errorf("authentification : %q", a)
	}
	// Résolution : le commentaire passe, la transition est refusée : l'erreur est partielle (rien à retenter).
	err = ResolveTicket(ctx, "jira", cfg, tk, TicketData{Text: "Rétabli à 14:20"})
	var pe *PartialError
	if !errors.As(err, &pe) || !strings.Contains(err.Error(), "OPS-7") || !strings.Contains(err.Error(), "Transition 31") {
		t.Fatalf("résolution : %v", err)
	}
	if c := (*got)[1]; c.Path != "/rest/api/2/issue/OPS-7/comment" || c.Body["body"] != "Rétabli à 14:20" {
		t.Errorf("commentaire : %+v", c)
	}
	// Incident clos sans retour à la normale constaté : le commentaire, et le ticket reste ouvert.
	seen := len(*got)
	if err := ResolveTicket(ctx, "jira", cfg, tk, TicketData{Text: "suivi interrompu", KeepOpen: true}); err != nil {
		t.Fatalf("ticket laissé ouvert : %v", err)
	}
	if n := (*got)[seen:]; len(n) != 1 || n[0].Path != "/rest/api/2/issue/OPS-7/comment" || n[0].Body["body"] != "suivi interrompu" {
		t.Errorf("un commentaire et rien d'autre : %+v", n)
	}
	// Sans transition réglée : un simple commentaire, sans erreur.
	cfg.Transition = ""
	if err := ResolveTicket(ctx, "jira", cfg, tk, TicketData{Text: "ok"}); err != nil {
		t.Fatalf("commentaire seul : %v", err)
	}
	// Data Center : sans e-mail, le jeton est un jeton personnel en Bearer. Le test d'accès ne crée rien.
	pat := Config{URL: srv.URL, Token: "pat", Project: "OPS"}
	before := len(*got)
	if err := Send(ctx, "jira", pat, TestMessage("fr")); err != nil {
		t.Fatalf("test d'accès : %v", err)
	}
	reqs := (*got)[before:]
	if len(reqs) != 2 || reqs[0].Path != "/rest/api/2/myself" || reqs[1].Path != "/rest/api/2/project/OPS" || !strings.HasPrefix(reqs[0].Auth, "Bearer pat") {
		t.Errorf("test d'accès : %+v", reqs)
	}
	for _, r := range reqs {
		if r.Method != "GET" {
			t.Errorf("le test d'accès ne crée rien : %s %s", r.Method, r.Path)
		}
	}
}

func TestJiraRefusalShowsReasonNotSecrets(t *testing.T) {
	srv, _ := fakeServer(t, func(r req) (int, string) {
		if r.Method == "POST" {
			return 400, `{"errors":{"priority":"Priority name 'Urgent' is not valid"}}`
		}
		return 401, `{}`
	})
	cfg := Config{URL: srv.URL, User: "ana@x.fr", Token: "tok-secret-123", Project: "OPS", Priority: "Urgent"}
	_, err := OpenTicket(context.Background(), "jira", cfg, TicketData{Title: "t"})
	if err == nil || !strings.Contains(err.Error(), "priority") || strings.Contains(err.Error(), "tok-secret-123") || strings.Contains(err.Error(), srv.URL) {
		t.Fatalf("raison du refus : %v", err)
	}
	if err := CheckAccess(context.Background(), "jira", cfg); err == nil || !strings.Contains(err.Error(), "accès refusé") {
		t.Fatalf("401 : %v", err)
	}
}

func TestServiceNowTickets(t *testing.T) {
	failClose := false
	srv, got := fakeServer(t, func(r req) (int, string) {
		switch {
		case r.Method == "POST" && r.Path == "/api/now/table/incident":
			return 201, `{"result":{"sys_id":"abc123","number":"INC0010001"}}`
		case r.Method == "PATCH" && failClose && r.Body["state"] != nil:
			return 403, `{"error":{"message":"Operation Failed","detail":"ACL Exception Update Failed due to security constraints"}}`
		case r.Method == "PATCH":
			return 200, `{"result":{}}`
		case r.Method == "GET":
			return 200, `{"result":[]}`
		}
		return 404, `{}`
	})
	cfg := Config{URL: srv.URL, User: "api", Secret: "pw", Table: "incident", Priority: "1", Impact: "3", AssignGroup: "grp-sys-id"}
	ctx := context.Background()
	tk, err := OpenTicket(ctx, "servicenow", cfg, TicketData{Title: "Panne : Accueil (example.com)", Text: "cause"})
	if err != nil || tk.Ref != "abc123" || !strings.Contains(tk.URL, "sys_id%3Dabc123") {
		t.Fatalf("création : %+v %v", tk, err)
	}
	if b := (*got)[0].Body; b["short_description"] != "Panne : Accueil (example.com)" || b["urgency"] != "1" || b["impact"] != "3" || b["assignment_group"] != "grp-sys-id" {
		t.Errorf("corps : %v", b)
	}
	if err := ResolveTicket(ctx, "servicenow", cfg, tk, TicketData{Text: "Rétabli"}); err != nil {
		t.Fatalf("résolution : %v", err)
	}
	if b := (*got)[1].Body; b["state"] != "6" || b["close_code"] != "Solution provided" || b["close_notes"] != "Rétabli" || (*got)[1].Path != "/api/now/table/incident/abc123" {
		t.Errorf("résolution : %+v", (*got)[1])
	}
	// Incident clos sans retour à la normale constaté : une note de travail, l'état du ticket ne change pas.
	seen := len(*got)
	if err := ResolveTicket(ctx, "servicenow", cfg, tk, TicketData{Text: "suivi interrompu", KeepOpen: true}); err != nil {
		t.Fatalf("ticket laissé ouvert : %v", err)
	}
	if n := (*got)[seen:]; len(n) != 1 || len(n[0].Body) != 1 || n[0].Body["work_notes"] != "suivi interrompu" {
		t.Errorf("une note de travail et rien d'autre : %+v", n)
	}
	// Résolution refusée par une règle de l'instance : la note de travail passe, l'erreur est partielle.
	failClose = true
	err = ResolveTicket(ctx, "servicenow", cfg, tk, TicketData{Text: "Rétabli"})
	var pe *PartialError
	if !errors.As(err, &pe) || !strings.Contains(err.Error(), "ACL") {
		t.Fatalf("résolution refusée : %v", err)
	}
	last := (*got)[len(*got)-1]
	if len(last.Body) != 1 || last.Body["work_notes"] != "Rétabli" {
		t.Errorf("note de travail seule attendue : %+v", last)
	}
	if err := Send(ctx, "servicenow", cfg, TestMessage("fr")); err != nil {
		t.Fatalf("test d'accès : %v", err)
	}
}
