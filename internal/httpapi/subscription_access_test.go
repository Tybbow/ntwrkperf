package httpapi

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"monitoring/internal/auth"
	"monitoring/internal/db"
	"monitoring/internal/mail"
	"monitoring/internal/mail/mailtest"
	"monitoring/internal/model"
)

// accessWorld : un site avec deux domaines (A dans un groupe ouvert à Léa, B dans aucun), l'espace d'Ève (un domaine privé, un
// domaine rendu public) et quatre comptes : Léa (voit A), Tom (aucun droit), Ève (son espace) et Chef (administrateur).
type accessWorld struct {
	t                  *testing.T
	store              *db.Store
	srv                *Server
	mails              *mailtest.Server
	a, b, secret, open model.Monitor // A et B : domaines du site. secret et open : domaines de l'espace d'Ève
	group              model.ID      // ouvert à l'équipe de Léa
	team               model.ID      // l'équipe de Léa
	space              model.ID      // l'espace d'Ève
	tokens             map[string]string
}

const accessMail = "@test-acces.fr"

func newAccessWorld(t *testing.T) *accessWorld {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL non défini (PostgreSQL requis)")
	}
	conn, err := db.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	x := &accessWorld{t: t, store: db.NewStore(conn), tokens: map[string]string{}}
	if err := model.UseIDKey([]byte("une-clé-de-test-assez-longue")); err != nil {
		t.Fatal(err)
	}
	clean := func() {
		x.store.SetPrivate(context.Background(), false)
		x.store.SetPresentation(context.Background(), false)
		conn.Exec(`DELETE FROM subscribers WHERE email LIKE '%` + accessMail + `'`)
		conn.Exec(`DELETE FROM users WHERE email LIKE '%` + accessMail + `'`)
		conn.Exec(`DELETE FROM user_groups WHERE name LIKE 'test-acces%'`)
		conn.Exec(`DELETE FROM domain_groups WHERE name LIKE 'test-acces%'`)
		conn.Exec(`DELETE FROM domains WHERE name LIKE 'test-acces-%'`)
	}
	clean()
	t.Cleanup(clean)
	x.mails = mailtest.Start(t)
	x.srv = New(x.store, "k", "", mail.Config{Host: x.mails.Host, Port: x.mails.Port, From: "n@test-acces.fr", PublicURL: "https://suivi.example", Location: time.UTC})
	h, _ := auth.NewHasher("un-poivre-assez-long-1234")
	x.srv.SetHasher(h)

	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	mk := func(name string, space model.ID) model.Monitor {
		m := model.Monitor{Name: name, URL: "https://test-acces-" + name + ".example/", Enabled: true, AlertEnabled: true, FailureThreshold: 3, SpaceID: space}
		must(x.store.CreateMonitor(ctx, &m))
		return m
	}
	x.a, x.b = mk("a", 0), mk("b", 0)
	g, err := x.store.CreateGroup(ctx, "test-acces Production", nil)
	must(err)
	x.group = g.ID
	_, err = x.store.SetGroupDomains(ctx, g.ID, []model.ID{x.a.DomainID})
	must(err)
	x.team, err = x.store.SaveUserGroup(ctx, 0, "test-acces équipe", "", []model.GroupAccess{{GroupID: g.ID, Level: "read"}})
	must(err)
	groups, err := x.store.ListUserGroups(ctx)
	must(err)
	var admins model.ID
	for _, ug := range groups {
		if ug.Admin {
			admins = ug.ID
		}
	}
	account := func(name string, groups ...model.ID) model.ID {
		plain, dig, _ := auth.Token()
		u, err := x.store.CreateUser(ctx, name+accessMail, groups, dig)
		must(err)
		code, out := x.call("", "POST", "/api/auth/invite/accept", map[string]any{"token": plain, "password": "un mot de passe solide"})
		if code != 200 {
			t.Fatalf("activation de %s : %d %v", name, code, out)
		}
		x.tokens[name] = out["token"].(string)
		return u.ID
	}
	account("lea", x.team)
	account("tom")
	account("chef", admins)
	x.space, err = x.store.EnsureSpace(ctx, account("eve"))
	must(err)
	x.secret, x.open = mk("secret", x.space), mk("ouvert", x.space)
	must(x.store.SetDomainPublic(ctx, x.secret.DomainID, false))
	must(x.store.SetDomainPublic(ctx, x.open.DomainID, true))
	return x
}

// call : author est le nom d'un compte, « visiteur », ou vide pour un script qui a la clé d'installation.
func (x *accessWorld) call(author, method, path string, body any) (int, map[string]any) {
	x.t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(method, path, strings.NewReader(string(b)))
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
	out := map[string]any{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func (x *accessWorld) mode(name string) {
	x.t.Helper()
	if err := x.store.SetPrivate(x.t.Context(), name == "Privé"); err != nil {
		x.t.Fatal(err)
	}
	if err := x.store.SetPresentation(x.t.Context(), name == "Public"); err != nil {
		x.t.Fatal(err)
	}
	x.srv.resetMode()
}

func (x *accessWorld) subscriber(email string) (sub model.Subscriber, found bool) {
	x.t.Helper()
	list, err := x.store.ListSubscribers(x.t.Context())
	if err != nil {
		x.t.Fatal(err)
	}
	for _, s := range list {
		if s.Email == email {
			return s, true
		}
	}
	return sub, false
}

// Un abonnement demande de voir la cible. Une cible qui n'est pas publique ne se suit qu'avec l'adresse de son compte. Une demande
// refusée ne laisse aucune trace : ni abonné, ni mail, donc aucun nom de domaine à qui n'a pas à le connaître.
func TestSubscriptionNeedsRights(t *testing.T) {
	x := newAccessWorld(t)
	site, private, public := map[string]any{"domain_id": x.a.DomainID.String()}, map[string]any{"domain_id": x.secret.DomainID.String()}, map[string]any{"domain_id": x.open.DomainID.String()}
	other := map[string]any{"domain_id": x.b.DomainID.String()}
	group, all := map[string]any{"group_id": x.group.String()}, map[string]any{"all": true}
	const own = "" // l'adresse du compte
	type try struct {
		what, author, email string
		target              map[string]any
		want                int
	}
	opened := []try{
		{"un visiteur suit un domaine du site", "visiteur", "v1", site, 200},
		{"un visiteur suit tout le site", "visiteur", "v2", all, 200},
		{"un visiteur suit un groupe", "visiteur", "v3", group, 200},
		// 409 : les droits le permettent, mais un domaine d'espace ne se suit pas par abonnement (il n'enverrait rien).
		{"le domaine public d'un espace, vu par un visiteur", "visiteur", "v4", public, 409},
		{"un visiteur ne suit pas le domaine privé d'un espace", "visiteur", "v5", private, 404},
		{"un autre compte non plus", "tom", own, private, 404},
		{"un membre de l'espace le voit", "eve", own, private, 409},
		{"un membre n'y abonne pas une autre adresse", "eve", "v6", private, 403},
	}
	closed := []try{
		{"un visiteur ne suit rien : domaine", "visiteur", "v1", site, 404},
		{"un visiteur ne suit rien : groupe", "visiteur", "v2", group, 404},
		{"un visiteur ne suit rien : tout le site", "visiteur", "v3", all, 403},
		{"un compte sans droit : tout le site", "tom", own, all, 403},
		{"un compte sans droit : domaine", "tom", own, site, 404},
		{"un compte sans droit : groupe", "tom", own, group, 404},
		{"un compte qui voit le domaine", "lea", own, site, 200},
		{"un compte qui voit le groupe", "lea", own, group, 200},
		{"ce compte et un domaine qu'il ne voit pas", "lea", own, other, 404},
		{"ce compte et tout le site", "lea", own, all, 403},
		{"ce compte et l'adresse d'un autre", "lea", "v4", site, 403},
		{"le domaine public d'un espace n'est plus public", "tom", own, public, 404},
		{"un membre de l'espace", "eve", own, private, 409},
		{"un administrateur abonne qui il veut", "chef", "v5", all, 200},
		{"un script aussi", "", "v6", other, 200},
	}
	for mode, tries := range map[string][]try{"Public": opened, "Interne": opened, "Privé": closed} {
		for _, c := range tries {
			t.Run(mode+"/"+c.what, func(t *testing.T) {
				x.t = t
				x.mode(mode)
				email := c.email
				if email == own {
					email = c.author
				}
				email += accessMail
				if _, err := x.store.DB.Exec(`DELETE FROM subscribers WHERE email = $1`, email); err != nil {
					t.Fatal(err)
				}
				x.srv.budget = mailBudget{} // le plafond de 30 mails par heure n'est pas le sujet
				before := len(x.mails.Messages())
				body := map[string]any{"email": email}
				for k, v := range c.target {
					body[k] = v
				}
				code, out := x.call(c.author, "POST", "/api/subscriptions", body)
				if code != c.want {
					t.Fatalf("%d %v, attendu %d", code, out, c.want)
				}
				_, found := x.subscriber(email)
				sent := len(x.mails.Messages()) - before
				if ok := code == 200; found != ok || (sent == 1) != ok {
					t.Errorf("réponse %d : abonné enregistré %v, %d mail(s)", code, found, sent)
				}
			})
		}
	}
	x.t = t
}

// Le lien des mails ne montre pas le nom de ce que l'adresse n'a plus le droit de suivre.
func TestSubscriptionPageHidesLostNames(t *testing.T) {
	x := newAccessWorld(t)
	ctx := t.Context()
	for _, d := range []model.ID{x.a.DomainID, x.b.DomainID} {
		if _, err := x.store.Subscribe(ctx, "lea"+accessMail, d, false, mail.Token()); err != nil {
			t.Fatal(err)
		}
	}
	sub, _ := x.subscriber("lea" + accessMail)
	names := func(out map[string]any) string {
		b, _ := json.Marshal(out["domains"])
		return string(b)
	}
	if code, out := x.call("visiteur", "GET", "/api/subscription?token="+sub.Token, nil); code != 200 || len(out["domains"].([]any)) != 2 {
		t.Fatalf("hors mode privé : %d %v", code, out)
	}
	x.mode("Privé") // Léa ne voit que le domaine A
	for _, c := range []struct {
		method, path string
		body         any
	}{
		{"GET", "/api/subscription?token=" + sub.Token, nil},
		{"POST", "/api/subscription/confirm", map[string]string{"token": sub.Token}},
		{"POST", "/api/subscription/language", map[string]string{"token": sub.Token, "language": "fr"}},
	} {
		code, out := x.call("visiteur", c.method, c.path, c.body)
		if code != 200 || !strings.Contains(names(out), "test-acces-a.example") || strings.Contains(names(out), "test-acces-b.example") {
			t.Errorf("%s %s : %d %v, attendu le domaine A seul", c.method, c.path, code, out)
		}
	}
}
