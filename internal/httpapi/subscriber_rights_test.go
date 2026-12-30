package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"monitoring/internal/db"
	"monitoring/internal/logging"
	"monitoring/internal/mail"
	"monitoring/internal/model"
)

// listed : l'abonné tel que le lit l'administration.
func (x *accessWorld) listed(name string) model.Subscriber {
	x.t.Helper()
	req := httptest.NewRequest("GET", "/api/subscribers", nil)
	req.Header.Set("X-API-Key", "k")
	w := httptest.NewRecorder()
	x.srv.Handler().ServeHTTP(w, req)
	var list []model.Subscriber
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		x.t.Fatalf("%d %s", w.Code, w.Body)
	}
	for _, s := range list {
		if s.Email == name+accessMail {
			return s
		}
	}
	x.t.Fatalf("abonné %s absent", name)
	return model.Subscriber{}
}

func (x *accessWorld) follow(name string, domain model.ID, all bool) {
	x.t.Helper()
	res, err := x.store.Subscribe(x.t.Context(), name+accessMail, domain, all, mail.Token())
	if err != nil {
		x.t.Fatal(err)
	}
	if err := x.store.ConfirmSubscriber(x.t.Context(), res.Subscriber.Token); err != nil {
		x.t.Fatal(err)
	}
}

// Les abonnements d'avant la mise à jour restent, suspendus s'ils ne sont plus permis, et l'administrateur les régularise.
func TestSubscribersAreSuspendedThenAuthorized(t *testing.T) {
	x := newAccessWorld(t)
	x.follow("client", x.a.DomainID, false)
	x.follow("client", x.b.DomainID, false)
	x.follow("lea", x.a.DomainID, false)
	x.follow("lea", x.b.DomainID, false)
	x.follow("lea", 0, true)
	state := func(s model.Subscriber) string {
		var b strings.Builder
		for _, d := range s.Domains {
			b.WriteString(strings.TrimSuffix(strings.TrimPrefix(d.Name, "test-acces-"), ".example"))
			if d.Suspended {
				b.WriteString("-")
			}
		}
		if s.Suspended {
			b.WriteString(" suspendu")
		}
		if s.Authorized {
			b.WriteString(" autorisé")
		}
		if s.AllLimited {
			b.WriteString(" limité")
		}
		return b.String()
	}
	want := func(what, name, want string) {
		t.Helper()
		if got := state(x.listed(name)); got != want {
			t.Errorf("%s : %s = %q, attendu %q", what, name, got, want)
		}
	}
	want("hors mode privé", "client", "ab")
	want("hors mode privé", "lea", "ab")
	x.mode("Privé")
	want("mode privé", "client", "a-b- suspendu")
	want("mode privé", "lea", "ab- suspendu limité")

	patch := func(author, name, body string) int {
		t.Helper()
		var in any
		_ = json.Unmarshal([]byte(body), &in)
		sub, _ := x.subscriber(name + accessMail)
		code, _ := x.call(author, "PATCH", "/api/subscribers/"+sub.ID.String(), in)
		return code
	}
	for author, code := range map[string]int{"visiteur": 403, "tom": 403, "lea": 403} {
		if got := patch(author, "client", `{"authorized":true}`); got != code {
			t.Errorf("régularisation par %s : %d, attendu %d", author, got, code)
		}
	}
	if got := patch("", "client", `{}`); got != 400 {
		t.Errorf("corps vide : %d, attendu 400", got)
	}
	if code, _ := x.call("", "PATCH", "/api/subscribers/"+model.ID(999999999).String(), map[string]any{"authorized": true}); code != 404 {
		t.Errorf("abonné inconnu : %d, attendu 404", code)
	}
	want("après les refus", "client", "a-b- suspendu")
	if got := patch("chef", "client", `{"authorized":true}`); got != 200 {
		t.Fatalf("régularisation par un administrateur : %d", got)
	}
	want("régularisé", "client", "ab autorisé")
	if got := patch("", "client", `{"authorized":false}`); got != 200 {
		t.Fatalf("retrait : %d", got)
	}
	want("autorisation retirée", "client", "a-b- suspendu")

	// L'autorisation ne porte que sur ce qui est suspendu : l'abonnement de Léa au domaine A continue de suivre ses droits.
	if got := patch("chef", "lea", `{"authorized":true}`); got != 200 {
		t.Fatalf("régularisation de Léa : %d", got)
	}
	want("Léa régularisée", "lea", "ab autorisé")
	if sub, _ := x.subscriber("lea" + accessMail); sub.Domains[0].Granted || !sub.Domains[1].Granted || !sub.AllGranted {
		t.Errorf("autorisations de Léa : %+v", sub)
	}
}

// L'abonnement posé par un administrateur est une autorisation, sauf pour un compte qui voit déjà la cible : celui-là suit ses droits.
func TestAdministratorSubscriptionIsAnAuthorization(t *testing.T) {
	x := newAccessWorld(t)
	add := func(author, name string, body map[string]any) string {
		t.Helper()
		x.srv.budget = mailBudget{}
		body["email"] = name + accessMail
		code, out := x.call(author, "POST", "/api/subscriptions", body)
		if code != 200 {
			t.Fatalf("%s abonne %s : %d %v", author, name, code, out)
		}
		return out["status"].(string)
	}
	a, b := map[string]any{"domain_id": x.a.DomainID.String()}, map[string]any{"domain_id": x.b.DomainID.String()}
	x.follow("client", x.a.DomainID, false) // inscrit seul, hors mode privé
	add("chef", "astreinte", b)
	add("chef", "lea", a)
	x.mode("Privé")
	if s := x.listed("astreinte"); s.Suspended || !s.Authorized {
		t.Errorf("l'adresse abonnée par un administrateur continue quand le site devient privé : %+v", s)
	}
	if s := x.listed("lea"); s.Suspended || s.Authorized {
		t.Errorf("Léa voit A par son équipe, aucune autorisation n'est à enregistrer : %+v", s)
	}
	if s := x.listed("client"); !s.Suspended {
		t.Errorf("l'adresse inscrite seule est suspendue : %+v", s)
	}
	// Abonner de nouveau une adresse suspendue la reprend, et le mail le dit. Une seconde fois ne change rien.
	if got := add("chef", "client", a); got != "subscribed" {
		t.Errorf("reprise : %s, attendu subscribed", got)
	}
	if got := add("chef", "client", a); got != "already" {
		t.Errorf("seconde fois : %s, attendu already", got)
	}
	if s := x.listed("client"); s.Suspended {
		t.Errorf("toujours suspendue : %+v", s)
	}
}

// La page « Alertes par groupe » ne compte parmi ceux qui reçoivent que ceux qui en ont le droit.
func TestGroupAlertsCountRecipients(t *testing.T) {
	x := newAccessWorld(t)
	for _, name := range []string{"lea", "client"} {
		res, err := x.store.SubscribeGroup(t.Context(), name+accessMail, x.group, mail.Token())
		if err != nil {
			t.Fatal(err)
		}
		x.store.ConfirmSubscriber(t.Context(), res.Subscriber.Token)
	}
	x.follow("client", 0, true)
	count := func() (group, all db.SubscriberCount) {
		out, err := x.store.GroupAlertsOverview(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		for _, g := range out.Groups {
			if g.ID == x.group {
				group = g.SubscriberCount
			}
		}
		return group, out.Everyone.SubscriberCount
	}
	if g, all := count(); g != (db.SubscriberCount{Subscribers: 2}) || all != (db.SubscriberCount{Subscribers: 1}) {
		t.Errorf("hors mode privé : %+v %+v", g, all)
	}
	x.mode("Privé")
	if g, all := count(); g != (db.SubscriberCount{Subscribers: 1, Suspended: 1}) || all != (db.SubscriberCount{Suspended: 1}) {
		t.Errorf("mode privé : %+v %+v", g, all)
	}
}

// Chaque écriture qui change des droits laisse une ligne au journal pour chaque abonné concerné, sans adresse ni nom.
func TestRightsChangesAreJournaled(t *testing.T) {
	x := newAccessWorld(t)
	x.follow("lea", x.a.DomainID, false)
	x.follow("eve", x.secret.DomainID, false)
	x.follow("client", x.b.DomainID, false)
	dir, previous := t.TempDir(), slog.Default()
	ctl := logging.New(logging.ServiceAPI, dir)
	slog.SetDefault(slog.New(ctl.Handler()))
	t.Cleanup(func() { slog.SetDefault(previous); ctl.Close() })
	seen := 0
	fresh := func() (lines []string) { // les lignes « subscription. » écrites depuis le dernier appel
		b, err := os.ReadFile(filepath.Join(dir, "ntwrkperf.log"))
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range strings.Split(string(b[seen:]), "\n") {
			if strings.Contains(l, "event=subscription.") {
				lines = append(lines, l)
			}
		}
		seen = len(b)
		return lines
	}
	user := func(name string) model.ID {
		var id model.ID
		if err := x.store.DB.QueryRow(`SELECT id FROM users WHERE email = $1`, name+accessMail).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	slog.Info("début de l'essai")
	x.srv.ReviewSubscribers(t.Context()) // le démarrage de l'API
	if got := fresh(); len(got) != 0 {
		t.Fatalf("rien n'est suspendu au démarrage : %q", got)
	}
	const off, on = "subscription.suspended", "subscription.resumed"
	for _, c := range []struct {
		what, method, path string
		body               any
		want               map[string]string // par abonné, l'événement attendu
	}{
		{"le site devient privé", "PUT", "/api/settings/site", map[string]any{"private": true}, map[string]string{"client": off}},
		{"le groupe perd le domaine A", "PUT", "/api/groups/" + x.group.String() + "/domains", map[string]any{"domain_ids": []string{}}, map[string]string{"lea": off}},
		{"le groupe reprend A et prend B", "PUT", "/api/groups/" + x.group.String() + "/domains",
			map[string]any{"domain_ids": []string{x.a.DomainID.String(), x.b.DomainID.String()}}, map[string]string{"lea": on}},
		{"Léa quitte son équipe", "PATCH", "/api/users/" + user("lea").String(), map[string]any{"groups": []string{}}, map[string]string{"lea": off}},
		{"Léa y revient", "PATCH", "/api/users/" + user("lea").String(), map[string]any{"groups": []string{x.team.String()}}, map[string]string{"lea": on}},
		{"l'équipe est supprimée", "DELETE", "/api/user-groups/" + x.team.String(), nil, map[string]string{"lea": off}},
		{"le compte d'Ève est supprimé, avec son espace", "DELETE", "/api/users/" + user("eve").String(), nil, nil},
		{"le site n'est plus privé", "PUT", "/api/settings/site", map[string]any{"private": false}, map[string]string{"lea": on, "client": on}},
		{"un réglage qui ne change aucun droit", "PUT", "/api/settings/site", map[string]any{"language": "fr"}, nil},
	} {
		if code, out := x.call("", c.method, c.path, c.body); code >= 300 {
			t.Fatalf("%s : %d %v", c.what, code, out)
		}
		got := fresh()
		if len(got) != len(c.want) {
			t.Errorf("%s : %d ligne(s), attendu %d : %q", c.what, len(got), len(c.want), got)
		}
		for name, event := range c.want {
			sub, _ := x.subscriber(name + accessMail)
			found := false
			for _, l := range got {
				found = found || strings.Contains(l, "event="+event+" ") && strings.Contains(l, "subscriber_id="+sub.ID.String()) && strings.Contains(l, "count=1")
			}
			if !found {
				t.Errorf("%s : pas de ligne %s pour %s : %q", c.what, event, name, got)
			}
		}
		for _, l := range got {
			if strings.Contains(l, accessMail) || strings.Contains(l, "test-acces") {
				t.Errorf("%s : le journal contient une adresse ou un nom : %s", c.what, l)
			}
		}
	}
	// Au démarrage suivant, une seule ligne donne le nombre d'abonnements suspendus.
	x.mode("Privé")
	x.srv.review.held = nil
	x.srv.ReviewSubscribers(t.Context())
	if got := fresh(); len(got) != 1 || !strings.Contains(got[0], "level=WARN") || !strings.Contains(got[0], "count=2") {
		t.Errorf("démarrage avec des abonnements suspendus : %q", got)
	}
}
