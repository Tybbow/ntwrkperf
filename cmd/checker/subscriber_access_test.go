package main

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/mail"
	"monitoring/internal/mail/mailtest"
	"monitoring/internal/model"
)

// accessWorld : deux domaines du site, A dans le groupe Production ouvert à l'équipe de Léa, B dans aucun groupe, et des abonnés
// confirmés : Léa (compte, voit A), Tom (compte sans droit), Chef (administrateur) et l'adresse d'un client, sans compte.
type accessWorld struct {
	t           *testing.T
	store       *db.Store
	srv         *mailtest.Server
	cfg         mail.Config
	a, b        model.Monitor
	group, team model.ID
	users       map[string]model.ID
}

const accessMail = "@test-droits.fr"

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
	if err := model.UseIDKey([]byte("une-clé-de-test-assez-longue")); err != nil {
		t.Fatal(err)
	}
	x := &accessWorld{t: t, store: db.NewStore(conn), srv: mailtest.Start(t), users: map[string]model.ID{}}
	x.cfg = mail.Config{Host: x.srv.Host, Port: x.srv.Port, From: "n@test-droits.fr", FromName: "Monitoring", PublicURL: "https://suivi.example", Location: time.UTC}
	clean := func() {
		x.store.SetPrivate(context.Background(), false)
		conn.Exec(`DELETE FROM subscribers WHERE email LIKE '%` + accessMail + `'`)
		conn.Exec(`DELETE FROM users WHERE email LIKE '%` + accessMail + `'`)
		conn.Exec(`DELETE FROM user_groups WHERE name LIKE 'test-droits%'`)
		conn.Exec(`DELETE FROM domain_groups WHERE name LIKE 'test-droits%'`)
		conn.Exec(`DELETE FROM domains WHERE name LIKE 'test-droits-%'`)
	}
	clean()
	t.Cleanup(clean)
	x.a, x.b = x.monitor("a", 0), x.monitor("b", 0)
	g, err := x.store.CreateGroup(t.Context(), "test-droits Production", nil)
	x.must(err)
	x.group = g.ID
	x.setGroup(x.a.DomainID)
	_, err = x.store.SetGroupAlerts(t.Context(), g.ID, model.GroupAlerts{Down: true, DownDomain: "any", DownGroup: "any", SlowDomain: "any", SlowGroup: "any"})
	x.must(err)
	x.team, err = x.store.SaveUserGroup(t.Context(), 0, "test-droits équipe", "", []model.GroupAccess{{GroupID: g.ID, Level: "read"}})
	x.must(err)
	groups, err := x.store.ListUserGroups(t.Context())
	x.must(err)
	i := slices.IndexFunc(groups, func(g model.UserGroup) bool { return g.Admin })
	x.account("lea", x.team)
	x.account("tom")
	x.account("chef", groups[i].ID)
	return x
}

func (x *accessWorld) must(err error) {
	x.t.Helper()
	if err != nil {
		x.t.Fatal(err)
	}
}

func (x *accessWorld) monitor(name string, space model.ID) model.Monitor {
	m := model.Monitor{Name: "Page " + name, URL: "https://test-droits-" + name + ".example/", Enabled: true, AlertEnabled: true, FailureThreshold: 3, SpaceID: space}
	x.must(x.store.CreateMonitor(x.t.Context(), &m))
	return m
}

func (x *accessWorld) setGroup(domains ...model.ID) {
	_, err := x.store.SetGroupDomains(x.t.Context(), x.group, domains)
	x.must(err)
}

// account crée un compte actif.
func (x *accessWorld) account(name string, groups ...model.ID) {
	u, err := x.store.CreateUser(x.t.Context(), name+accessMail, groups, "empreinte-"+name)
	x.must(err)
	_, err = x.store.AcceptInvite(x.t.Context(), "empreinte-"+name, "mot-de-passe-haché")
	x.must(err)
	x.users[name] = u.ID
}

// follow abonne une adresse et la confirme, comme le faisait n'importe quelle demande.
func (x *accessWorld) follow(name string, domain, group model.ID, all bool) {
	x.t.Helper()
	var res db.Subscription
	var err error
	if group != 0 {
		res, err = x.store.SubscribeGroup(x.t.Context(), name+accessMail, group, mail.Token())
	} else {
		res, err = x.store.Subscribe(x.t.Context(), name+accessMail, domain, all, mail.Token())
	}
	x.must(err)
	x.must(x.store.ConfirmSubscriber(x.t.Context(), res.Subscriber.Token))
}

// outage ouvre une panne sur chaque URL et envoie les mails du passage. Elle rend les mails reçus, par nom d'abonné, puis referme tout.
func (x *accessWorld) outage(urls ...model.Monitor) map[string]mailtest.Msg {
	x.t.Helper()
	ctx, before := x.t.Context(), len(x.srv.Messages())
	for _, m := range urls {
		x.must(x.store.StartIncident(ctx, m.ID, "down", "timeout", time.Now()))
	}
	x.must(notifyOnce(ctx, x.store, x.cfg))
	got := x.received(before)
	for _, m := range urls { // refermées et tues : la panne suivante repart de rien
		inc, err := x.store.OpenIncident(ctx, m.ID)
		x.must(err)
		x.must(x.store.ResolveIncident(ctx, inc.ID, time.Now()))
		x.must(x.store.MarkNotified(ctx, []model.ID{inc.ID}))
	}
	return got
}

func (x *accessWorld) received(before int) map[string]mailtest.Msg {
	got := map[string]mailtest.Msg{}
	for _, m := range x.srv.Messages()[before:] {
		got[strings.TrimSuffix(m.To[0], accessMail)] = m
	}
	return got
}

// wantMails : qui a reçu quoi. want donne pour chaque abonné les domaines que son mail doit nommer. Aucun autre ne doit y paraître.
func (x *accessWorld) wantMails(what string, got map[string]mailtest.Msg, want map[string]string) {
	x.t.Helper()
	for name, m := range got {
		if _, ok := want[name]; !ok {
			x.t.Errorf("%s : %s ne devait rien recevoir, il a reçu :\n%s", what, name, m.Body())
		}
	}
	for name, letters := range want {
		m, ok := got[name]
		if !ok {
			x.t.Errorf("%s : %s n'a rien reçu", what, name)
			continue
		}
		for _, l := range []string{"a", "b"} {
			if says := strings.Contains(m.Data+m.Body(), "test-droits-"+l+".example"); says != strings.Contains(letters, l) {
				x.t.Errorf("%s : le mail de %s nomme le domaine %s = %v :\n%s", what, name, l, says, m.Body())
			}
		}
	}
}

// Un abonnement n'est pas une permission. Hors mode privé, les domaines du site se lisent sans compte, chacun reçoit ce qu'il suit.
// En mode privé, une adresse ne reçoit que ce que voit le compte qui la porte, et son mail ne nomme rien d'autre.
func TestAlertsFollowRights(t *testing.T) {
	x := newAccessWorld(t)
	for _, name := range []string{"lea", "tom", "chef", "client"} {
		x.follow(name, x.a.DomainID, 0, false)
		x.follow(name, x.b.DomainID, 0, false)
	}
	x.follow("lea-tout", 0, 0, true) // pas de compte
	x.wantMails("hors mode privé", x.outage(x.a, x.b), map[string]string{"lea": "ab", "tom": "ab", "chef": "ab", "client": "ab", "lea-tout": "ab"})

	x.must(x.store.SetPrivate(t.Context(), true))
	x.wantMails("mode privé", x.outage(x.a, x.b), map[string]string{"lea": "a", "chef": "ab"})
	x.wantMails("mode privé, B seul", x.outage(x.b), map[string]string{"chef": "ab"}) // le pied du mail liste ce qu'il suit

	x.must(x.store.SetPrivate(t.Context(), false))
	x.wantMails("retour hors mode privé", x.outage(x.a), map[string]string{"lea": "ab", "tom": "ab", "chef": "ab", "client": "ab", "lea-tout": "a"})
}

// Chaque façon de perdre un droit compte dès l'envoi suivant, et le droit rendu rend les alertes. L'abonnement, lui, reste.
func TestLostRightStopsAlerts(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		what       string
		lose, gain func(x *accessWorld)
	}{
		{"le domaine quitte le groupe", func(x *accessWorld) { x.setGroup() }, func(x *accessWorld) { x.setGroup(x.a.DomainID) }},
		{"le compte quitte son équipe", func(x *accessWorld) { x.must(x.store.SetUserGroups(ctx, x.users["lea"], nil)) },
			func(x *accessWorld) { x.must(x.store.SetUserGroups(ctx, x.users["lea"], []model.ID{x.team})) }},
		{"le groupe n'est plus ouvert à l'équipe", func(x *accessWorld) {
			_, err := x.store.SaveUserGroup(ctx, x.team, "test-droits équipe", "", nil)
			x.must(err)
		}, func(x *accessWorld) {
			_, err := x.store.SaveUserGroup(ctx, x.team, "test-droits équipe", "", []model.GroupAccess{{GroupID: x.group, Level: "read"}})
			x.must(err)
		}},
		{"le groupe est supprimé", func(x *accessWorld) { x.must(x.store.DeleteGroup(ctx, x.group)) }, nil},
		{"l'équipe est supprimée", func(x *accessWorld) { x.must(x.store.DeleteUserGroup(ctx, x.team)) }, nil},
		{"le compte est supprimé par un administrateur", func(x *accessWorld) { x.must(x.store.DeleteUser(ctx, x.users["lea"])) }, nil},
	} {
		t.Run(c.what, func(t *testing.T) {
			x := newAccessWorld(t)
			x.must(x.store.SetPrivate(ctx, true))
			x.follow("lea", x.a.DomainID, 0, false)
			x.wantMails("avant", x.outage(x.a), map[string]string{"lea": "a"})
			c.lose(x)
			x.wantMails("après", x.outage(x.a), map[string]string{})
			subs, err := x.store.ConfirmedSubscribers(ctx)
			x.must(err)
			if !slices.ContainsFunc(subs, func(s model.Subscriber) bool { return s.Email == "lea"+accessMail && len(s.Domains) == 1 }) {
				t.Errorf("l'abonnement a disparu : %+v", subs)
			}
			if c.gain != nil {
				c.gain(x)
				x.wantMails("droit rendu", x.outage(x.a), map[string]string{"lea": "a"})
			}
		})
	}
}

// Les incidents de groupe suivent la même règle, sous-groupes compris.
func TestGroupAlertsFollowRights(t *testing.T) {
	x := newAccessWorld(t)
	ctx := t.Context()
	child, err := x.store.CreateGroup(ctx, "test-droits Boutique", &x.group)
	x.must(err)
	_, err = x.store.SetGroupAlerts(ctx, child.ID, model.GroupAlerts{Down: true, DownDomain: "any", DownGroup: "any", SlowDomain: "any", SlowGroup: "any"})
	x.must(err)
	for _, name := range []string{"lea", "tom", "chef", "client"} {
		x.follow(name, 0, x.group, false)
	}
	announce := func(group model.ID) []string {
		t.Helper()
		before := len(x.srv.Messages())
		x.must(x.store.StartGroupIncident(ctx, group, "down", "1 domaine sur 1 : test-droits-a.example", time.Now()))
		x.must(notifyGroups(ctx, x.store, x.cfg))
		open, err := x.store.OpenGroupIncidents(ctx)
		x.must(err)
		x.must(x.store.ResolveGroupIncident(ctx, open[group].ID, time.Now()))
		x.must(x.store.MarkGroupNotified(ctx, []model.ID{open[group].ID}))
		var names []string
		for name := range x.received(before) {
			names = append(names, name)
		}
		slices.Sort(names)
		return names
	}
	want := func(what string, got []string, names ...string) {
		t.Helper()
		if !slices.Equal(got, names) {
			t.Errorf("%s : reçu par %v, attendu %v", what, got, names)
		}
	}
	want("hors mode privé", announce(x.group), "chef", "client", "lea", "tom")
	x.must(x.store.SetPrivate(ctx, true))
	want("mode privé", announce(x.group), "chef", "lea")
	want("mode privé, sous-groupe", announce(child.ID), "chef", "lea")
	x.must(x.store.SetUserGroups(ctx, x.users["lea"], nil))
	want("Léa a quitté l'équipe", announce(x.group), "chef")
}

// Le domaine privé d'un espace ne sort pas de l'espace par un groupe du site : ni les comptes à qui le groupe est ouvert, ni
// l'incident du groupe, que tous ses lecteurs voient, ne le nomment.
func TestPrivateSpaceDomainStaysInItsSpace(t *testing.T) {
	x := newAccessWorld(t)
	ctx := t.Context()
	space, err := x.store.EnsureSpace(ctx, x.users["tom"])
	x.must(err)
	secret := x.monitor("secret", space)
	x.must(x.store.SetDomainPublic(ctx, secret.DomainID, false))
	// Une installation peut déjà en avoir un dans un groupe : il y a été mis avant que l'ajout soit refusé.
	if _, err := x.store.DB.Exec(`INSERT INTO domain_group_members (group_id, domain_id) VALUES ($1, $2)`, x.group, secret.DomainID); err != nil {
		t.Fatal(err)
	}
	for _, private := range []bool{false, true} {
		lea, err := x.store.GetUser(ctx, x.users["lea"])
		x.must(err)
		p, err := x.store.UserPerimeter(ctx, lea, private)
		x.must(err)
		if p.Read[secret.DomainID] {
			t.Errorf("mode privé %v : Léa voit le domaine privé de l'espace de Tom par le groupe", private)
		}
	}
	sets, err := x.store.AlertGroups(ctx)
	x.must(err)
	for _, g := range sets {
		for _, d := range g.Domains {
			if g.ID == x.group && d.DomainID == secret.DomainID {
				t.Error("le domaine privé compte dans l'état du groupe, dont l'incident nomme les domaines")
			}
		}
	}
	// L'ajout d'un domaine d'espace est refusé et ne change rien. Celui qui y est déjà ne bloque pas les autres changements.
	open := x.monitor("ouvert", space)
	if _, err := x.store.SetGroupDomains(ctx, x.group, []model.ID{x.a.DomainID, open.DomainID}); err == nil {
		t.Error("un domaine d'espace est entré dans un groupe du site")
	}
	if g, err := x.store.GetGroup(ctx, x.group); err != nil || len(g.DomainIDs) != 2 {
		t.Errorf("le groupe a changé malgré le refus : %+v %v", g, err)
	}
	if _, err := x.store.SetGroupDomains(ctx, x.group, []model.ID{x.a.DomainID, x.b.DomainID, secret.DomainID}); err != nil {
		t.Errorf("un domaine d'espace déjà présent bloque le groupe : %v", err)
	}
}
