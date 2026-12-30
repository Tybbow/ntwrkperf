package main

import (
	"strings"
	"testing"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/model"
)

// Ce qu'un administrateur a autorisé part aussi en mode privé, et rien de plus. « Tous les domaines » se limite, pour un compte, à
// ce qu'il voit.
func TestAuthorizedAddressReceives(t *testing.T) {
	x := newAccessWorld(t)
	ctx := t.Context()
	x.must(x.store.SetPrivate(ctx, true))
	x.follow("lea", 0, 0, true)
	x.follow("client", x.a.DomainID, 0, false)
	x.follow("client", x.b.DomainID, 0, false)
	x.follow("astreinte", 0, 0, true)
	x.wantMails("avant", x.outage(x.a, x.b), map[string]string{"lea": "a"})

	subs, err := x.store.ListSubscribers(ctx)
	x.must(err)
	sub := map[string]model.Subscriber{}
	for _, s := range subs {
		sub[strings.TrimSuffix(s.Email, accessMail)] = s
	}
	resumed, err := x.store.GrantSubscription(ctx, sub["client"], db.SubscriptionTarget{DomainID: x.b.DomainID})
	if err != nil || !resumed {
		t.Fatalf("autorisation du domaine B pour le client : %v %v", resumed, err)
	}
	x.wantMails("le client suit B", x.outage(x.a, x.b), map[string]string{"lea": "a", "client": "b"})
	if _, n, err := x.store.AuthorizeSubscriber(ctx, sub["astreinte"].ID, true); err != nil || n != 1 {
		t.Fatalf("autorisation de l'astreinte : %d %v", n, err)
	}
	x.wantMails("l'astreinte suit tout", x.outage(x.a, x.b), map[string]string{"lea": "a", "client": "b", "astreinte": "ab"})
	if _, n, err := x.store.AuthorizeSubscriber(ctx, sub["astreinte"].ID, false); err != nil || n != 1 {
		t.Fatalf("retrait : %d %v", n, err)
	}
	x.wantMails("autorisation retirée", x.outage(x.a, x.b), map[string]string{"lea": "a", "client": "b"})
}

// Une alerte retenue l'est pour de bon : elle ne part pas plus tard si le droit revient. Le journal le dit sans adresse ni nom.
func TestWithheldAlertIsNotSentLater(t *testing.T) {
	x := newAccessWorld(t)
	ctx := t.Context()
	x.must(x.store.SetPrivate(ctx, true))
	x.follow("tom", x.a.DomainID, 0, false)
	x.follow("tom", 0, x.group, false)
	x.must(x.store.StartIncident(ctx, x.a.ID, "down", "timeout", time.Now()))
	x.must(x.store.StartGroupIncident(ctx, x.group, "down", "1 domaine sur 1", time.Now()))
	journal := captureJournal(t, "info")
	for range 2 {
		x.must(notifyOnce(ctx, x.store, x.cfg))
		x.must(notifyGroups(ctx, x.store, x.cfg))
		x.must(x.store.SetPrivate(ctx, false)) // le droit revient avant le second passage
	}
	if n := len(x.srv.Messages()); n != 0 {
		t.Errorf("%d mail(s) partis pour une alerte retenue", n)
	}
	logs := journal.files()
	if n := strings.Count(logs, "event=notify.withheld"); n != 2 {
		t.Errorf("%d ligne(s) « alerte retenue », attendu 2 (l'URL et le groupe) :\n%s", n, logs)
	}
	journal.want("notify.withheld", "reason=not_authorized", "task=mail_subscribers")
	if strings.Contains(logs, accessMail) || strings.Contains(logs, "test-droits") {
		t.Errorf("le journal contient une adresse ou un nom :\n%s", logs)
	}
}

// Sans pouvoir lire les droits, rien ne part, et rien n'est perdu : l'envoi se fait au passage suivant.
func TestUnreadableRightsSendNothing(t *testing.T) {
	x := newAccessWorld(t)
	ctx := t.Context()
	x.follow("lea", x.a.DomainID, 0, false)
	x.must(x.store.StartIncident(ctx, x.a.ID, "down", "timeout", time.Now()))
	rename := func(from, to string) {
		if _, err := x.store.DB.Exec(`ALTER TABLE ` + from + ` RENAME TO ` + to); err != nil {
			t.Fatal(err)
		}
	}
	rename("user_group_access", "user_group_access_ailleurs")
	err := notifyOnce(ctx, x.store, x.cfg)
	rename("user_group_access_ailleurs", "user_group_access")
	if err == nil || len(x.srv.Messages()) != 0 {
		t.Fatalf("droits illisibles : %d mail(s), erreur %v", len(x.srv.Messages()), err)
	}
	x.must(notifyOnce(ctx, x.store, x.cfg))
	x.wantMails("droits de nouveau lisibles", x.received(0), map[string]string{"lea": "a"})
}

// Le message de panne générale compte les domaines de tout le site : il ne va qu'à ceux qui voient tout le site.
func TestMassOutageCountNeedsWholeSite(t *testing.T) {
	x := newAccessWorld(t)
	ctx := t.Context()
	all := []model.Monitor{x.a, x.b}
	for _, name := range []string{"c", "d", "e", "f"} {
		all = append(all, x.monitor(name, 0))
	}
	x.follow("lea", 0, 0, true)
	x.follow("chef", 0, 0, true)
	head := func(body string) bool { return strings.HasPrefix(body, "Panne générale probable : 6 domaines") }
	got := x.outage(all...)
	if !head(got["lea"].Body()) || !head(got["chef"].Body()) {
		t.Fatalf("hors mode privé, le mail annonce la panne générale :\n%s", got["lea"].Body())
	}
	x.must(x.store.SetPrivate(ctx, true))
	got = x.outage(all...)
	if !head(got["chef"].Body()) {
		t.Errorf("un administrateur voit tout le site :\n%s", got["chef"].Body())
	}
	if head(got["lea"].Body()) || !strings.Contains(got["lea"].Body(), "test-droits-a.example") {
		t.Errorf("Léa ne voit qu'un domaine, son mail compte ceux du site :\n%s", got["lea"].Body())
	}
}
