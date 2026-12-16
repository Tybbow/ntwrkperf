package main

import (
	"context"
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

// Alertes par mail d'un compte : les URL de son espace et des groupes ouverts à ses groupes, jamais celles des autres ; un mail à
// l'ouverture, un au retour ; rien avant l'activation ; rien si l'URL n'alerte pas.
func TestNotifyAccounts(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL non défini (PostgreSQL requis)")
	}
	conn, err := db.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	store := db.NewStore(conn)
	ctx := context.Background()
	if err := model.UseIDKey([]byte("une-clé-de-test-assez-longue")); err != nil {
		t.Fatal(err)
	}
	cleanup := func() {
		conn.Exec(`DELETE FROM users WHERE email LIKE '%@notif-compte.example'`)
		conn.Exec(`DELETE FROM domains WHERE name LIKE 'notif-compte-%'`)
		conn.Exec(`DELETE FROM domain_groups WHERE name LIKE 'notif-compte%'`)
		conn.Exec(`DELETE FROM user_groups WHERE name LIKE 'notif-compte%'`)
	}
	cleanup()
	defer cleanup()
	srv := mailtest.Start(t)
	cfg := mail.Config{Host: srv.Host, Port: srv.Port, From: "n@notif-compte.example", PublicURL: "https://suivi.example", Location: time.UTC}

	hasher, _ := auth.NewHasher("un-poivre-assez-long-1234")
	account := func(email string) model.ID {
		plain, dig, _ := auth.Token()
		if _, err := store.CreateUser(ctx, email, nil, dig); err != nil {
			t.Fatal(err)
		}
		hash, _ := hasher.Hash("un mot de passe solide")
		id, err := store.AcceptInvite(ctx, auth.Digest(plain), hash)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	ana, ben, cleo := account("ana@notif-compte.example"), account("ben@notif-compte.example"), account("cleo@notif-compte.example")
	space, err := store.EnsureSpace(ctx, ana)
	if err != nil {
		t.Fatal(err)
	}
	mk := func(url string, space model.ID, alert bool) model.Monitor {
		m := model.Monitor{Name: url, URL: url, Enabled: true, AlertEnabled: alert, FailureThreshold: 3, SpaceID: space}
		if err := store.CreateMonitor(ctx, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	resolve := func(m model.Monitor) {
		inc, err := store.OpenIncident(ctx, m.ID)
		if err != nil || inc == nil {
			t.Fatalf("incident à fermer : %v", err)
		}
		if err := store.ResolveIncident(ctx, inc.ID, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	mine, quiet := mk("https://notif-compte-ana.example/", space, true), mk("https://notif-compte-silence.example/", space, false)
	other := mk("https://notif-compte-autre.example/", 0, true)
	// Cléo lit un groupe de domaines du site, qui contient `other`.
	g, _ := store.CreateGroup(ctx, "notif-compte groupe", nil)
	store.SetGroupDomains(ctx, g.ID, []model.ID{other.DomainID})
	ug, err := store.SaveUserGroup(ctx, 0, "notif-compte équipe", "", []model.GroupAccess{{GroupID: g.ID, Level: "read"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.AddSpaceMember(ctx, space, "ben@notif-compte.example", "user", "x"); err != nil {
		t.Fatal(err)
	}
	conn.Exec(`INSERT INTO user_group_members(user_id, user_group_id) VALUES ($1, $2)`, cleo, ug)

	// Un incident déjà ouvert avant l'activation n'est pas annoncé.
	if err := store.StartIncident(ctx, mine.ID, "down", "statut 503", time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	for _, u := range []model.ID{ana, ben, cleo} {
		prefs := db.AlertPrefs{Enabled: true, URLs: true, Certs: true, Names: true, Groups: true}
		if u == ben {
			prefs.Language = "en" // Ben lit ses mails en anglais
		}
		if err := store.SetAlertPrefs(ctx, u, prefs); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.SetGroupAlerts(ctx, g.ID, model.GroupAlerts{Down: true, DownDomain: "any", DownGroup: "any", SlowDomain: "any", SlowGroup: "any"}); err != nil {
		t.Fatal(err)
	}
	if err := notifyAccounts(ctx, store, cfg); err != nil {
		t.Fatal(err)
	}
	if n := len(srv.Messages()); n != 0 {
		t.Fatalf("un incident né avant l'activation a été annoncé : %d mail(s)", n)
	}

	// Nouveaux incidents : ceux de l'espace vont à Ana et à Ben (membre), pas à Cléo ; celui du groupe va à Cléo seule.
	resolve(mine)
	for _, m := range []model.Monitor{mine, quiet, other} {
		if err := store.StartIncident(ctx, m.ID, "down", "statut 503", time.Now().Add(time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	// Un certificat qui expire sur l'URL de l'espace, une panne du groupe de Cléo.
	if _, err := conn.Exec(`INSERT INTO cert_alerts (monitor_id, not_after, level) VALUES ($1, now() + interval '5 days', 'crit')`, mine.ID); err != nil {
		t.Fatal(err)
	}
	if err := store.StartGroupIncident(ctx, g.ID, "down", "2 domaines sur 2", time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := notifyAccounts(ctx, store, cfg); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, m := range srv.Messages() {
		for _, to := range m.To {
			got[to] += m.Body()
		}
	}
	if len(got) != 3 {
		t.Fatalf("destinataires : %d (attendu 3)", len(got))
	}
	for who, wantIn := range map[string][]string{"ana@notif-compte.example": {"notif-compte-ana"}, "ben@notif-compte.example": {"notif-compte-ana"}, "cleo@notif-compte.example": {"notif-compte-autre"}} {
		body := got[who]
		for _, w := range wantIn {
			if !strings.Contains(body, w) {
				t.Errorf("%s ne reçoit pas %s :\n%s", who, w, body)
			}
		}
		if strings.Contains(body, "notif-compte-silence") {
			t.Errorf("%s reçoit une URL qui n'alerte pas", who)
		}
		if who != "cleo@notif-compte.example" && strings.Contains(body, "notif-compte-autre") || who == "cleo@notif-compte.example" && strings.Contains(body, "notif-compte-ana") {
			t.Errorf("%s reçoit l'URL d'un autre périmètre", who)
		}
		if who == "cleo@notif-compte.example" && !strings.Contains(body, "notif-compte groupe") {
			t.Errorf("Cléo ne reçoit pas l'alerte de son groupe :\n%s", body)
		}
		if who != "cleo@notif-compte.example" && strings.Contains(body, "notif-compte groupe") {
			t.Errorf("%s reçoit l'alerte d'un groupe qui ne lui est pas ouvert", who)
		}
		if who != "cleo@notif-compte.example" && !strings.Contains(strings.ToLower(body), "expir") {
			t.Errorf("%s ne reçoit pas l'alerte de certificat :\n%s", who, body)
		}
		if who == "cleo@notif-compte.example" && strings.Contains(strings.ToLower(body), "expir") {
			t.Errorf("Cléo reçoit le certificat d'un espace qui n'est pas le sien")
		}
		if !strings.Contains(body, "/compte") {
			t.Errorf("%s : pas de lien pour régler les alertes", who)
		}
	}
	// La langue du compte : Ben en anglais, Ana dans celle du site.
	if !strings.Contains(got["ben@notif-compte.example"], "Down since") || strings.Contains(got["ana@notif-compte.example"], "Down since") {
		t.Errorf("langue des mails :\nBen :\n%s\nAna :\n%s", got["ben@notif-compte.example"], got["ana@notif-compte.example"])
	}
	// Une seconde passe n'envoie rien de plus.
	before := len(srv.Messages())
	if err := notifyAccounts(ctx, store, cfg); err != nil {
		t.Fatal(err)
	}
	if len(srv.Messages()) != before {
		t.Errorf("mails en double : %d -> %d", before, len(srv.Messages()))
	}
	// Le retour à la normale est annoncé une fois.
	resolve(mine)
	if err := notifyAccounts(ctx, store, cfg); err != nil {
		t.Fatal(err)
	}
	if n := len(srv.Messages()) - before; n != 2 {
		t.Errorf("retour à la normale : %d mail(s), attendu 2 (Ana et Ben)", n)
	}
	// Couper les alertes d'un compte les arrête.
	store.SetAlertPrefs(ctx, ben, db.AlertPrefs{})
	if p, _ := store.GetAlertPrefs(ctx, ben); p.Enabled {
		t.Error("alertes de Ben encore actives")
	}
}
