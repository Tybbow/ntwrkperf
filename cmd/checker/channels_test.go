package main

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"monitoring/internal/channel"
	"monitoring/internal/db"
	"monitoring/internal/mail"
	"monitoring/internal/model"
	"monitoring/internal/secrets"
)

// fakeSend note chaque message reçu, par adresse de canal ; fail fait échouer l'envoi vers cette adresse.
type fakeSend struct {
	mu   sync.Mutex
	got  map[string][]channel.Message
	fail map[string]bool
}

func (f *fakeSend) send(_ context.Context, _ string, cfg channel.Config, msg channel.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail[cfg.URL] {
		return errors.New("réponse 500")
	}
	f.got[cfg.URL] = append(f.got[cfg.URL], msg)
	return nil
}

func TestChannelsDelivery(t *testing.T) {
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
	box, _ := secrets.New("cle-de-test-pour-les-canaux")
	store.Secrets = box
	ctx := context.Background()
	cleanup := func() {
		conn.Exec(`DELETE FROM channels WHERE name LIKE 'test-livraison%'`)
		conn.Exec(`DELETE FROM domains WHERE name IN ('livraison-a.example', 'livraison-b.example')`)
	}
	cleanup()
	defer cleanup()

	mk := func(url string) model.Monitor {
		m := model.Monitor{Name: "Accueil", URL: url, Enabled: true, AlertEnabled: true, FailureThreshold: 3}
		if err := store.CreateMonitor(ctx, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	a, b := mk("https://livraison-a.example/"), mk("https://livraison-b.example/")
	const urlAll, urlA = "https://all.example/h", "https://only-a.example/h"
	if _, err := store.CreateChannel(ctx, db.ChannelInput{Name: "test-livraison-tous", Kind: "webhook", Enabled: true, AllDomains: true, Config: channel.Config{URL: urlAll}}); err != nil {
		t.Fatal(err)
	}
	chA, err := store.CreateChannel(ctx, db.ChannelInput{Name: "test-livraison-a", Kind: "slack", Enabled: true, DomainIDs: []model.ID{a.DomainID}, Config: channel.Config{URL: urlA}})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []model.Monitor{a, b} {
		if err := store.StartIncident(ctx, m.ID, "down", "timeout", time.Now()); err != nil {
			t.Fatal(err)
		}
	}

	cfg := mail.Config{PublicURL: "https://suivi.example", Location: time.UTC}
	journal := captureJournal(t, "trace")
	f := &fakeSend{got: map[string][]channel.Message{}, fail: map[string]bool{urlAll: true}}
	wait := map[model.ID]*retry{}

	// Le canal de tous les domaines échoue : l'autre reçoit quand même son message, et l'échec est noté.
	channelsOnce(ctx, store, cfg, f.send, wait)
	if len(f.got[urlA]) != 1 || len(f.got[urlAll]) != 0 {
		t.Fatalf("premier passage : %d message(s) pour le canal du domaine A, %d pour l'autre", len(f.got[urlA]), len(f.got[urlAll]))
	}
	if m := f.got[urlA][0]; m.Status != "down" || len(m.Alerts) != 1 || m.Alerts[0].Domain != "livraison-a.example" ||
		strings.Contains(m.Text, "livraison-b.example") || m.Link != "https://suivi.example/monitors/"+a.ID.String() {
		t.Errorf("message du domaine A : %+v", m)
	}
	list, _ := store.ListChannels(ctx)
	for _, c := range list {
		switch c.Name {
		case "test-livraison-tous":
			if c.LastError != "réponse 500" || c.LastSentAt != nil {
				t.Errorf("l'échec doit être noté sur le canal : %+v", c)
			}
		case "test-livraison-a":
			if c.LastError != "" || c.LastSentAt == nil {
				t.Errorf("le succès doit être noté sur le canal : %+v", c)
			}
		}
	}

	// Les journaux disent l'envoi accepté par un canal, l'échec de l'autre et sa prochaine tentative.
	journal.want("notify.delivery_accepted", "channel_type=slack")
	journal.want("notify.delivery_failed", "channel_type=webhook", "attempt=1", "decision=retry", "level=ERROR")

	// Un canal en échec attend avant de réessayer, puis reçoit son message une seule fois.
	f.fail[urlAll] = false
	channelsOnce(ctx, store, cfg, f.send, wait)
	if len(f.got[urlAll]) != 0 {
		t.Fatal("un canal qui vient d'échouer ne doit pas être retenté tout de suite")
	}
	for _, w := range wait {
		w.next = time.Time{}
	}
	channelsOnce(ctx, store, cfg, f.send, wait)
	channelsOnce(ctx, store, cfg, f.send, wait)
	if got := f.got[urlAll]; len(got) != 1 || len(got[0].Alerts) != 2 || got[0].Mass {
		t.Fatalf("canal de tous les domaines : %d message(s), attendu un seul qui regroupe les deux pannes", len(got))
	}
	if len(f.got[urlA]) != 1 {
		t.Fatalf("le canal du domaine A ne doit rien recevoir de plus : %d messages", len(f.got[urlA]))
	}

	journal.want("notify.delivery_accepted", "channel_type=webhook")
	for _, secret := range []string{urlAll, urlA, "test-livraison", "livraison-a.example"} {
		if all := journal.files() + journal.stderr(); strings.Contains(all, secret) {
			t.Errorf("les journaux contiennent %q", secret)
		}
	}

	// Rétablissement du domaine A : annoncé aux deux canaux concernés, une fois.
	open, _ := store.OpenIncident(ctx, a.ID)
	if err := store.ResolveIncident(ctx, open.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	channelsOnce(ctx, store, cfg, f.send, wait)
	channelsOnce(ctx, store, cfg, f.send, wait)
	for _, u := range []string{urlAll, urlA} {
		got := f.got[u]
		if len(got) != 2 || got[1].Status != "resolved" || got[1].Alerts[0].Event != "resolved" || got[1].Alerts[0].ResolvedAt == nil {
			t.Fatalf("%s : %d message(s), le dernier doit annoncer le rétablissement : %+v", u, len(got), got)
		}
	}

	// Panne ouverte puis refermée avant d'avoir été annoncée : aucun message. Un canal désactivé n'envoie rien.
	if err := store.StartIncident(ctx, a.ID, "down", "bref", time.Now()); err != nil {
		t.Fatal(err)
	}
	open, _ = store.OpenIncident(ctx, a.ID)
	store.ResolveIncident(ctx, open.ID, time.Now())
	if _, err := store.UpdateChannel(ctx, chA.ID, db.ChannelInput{Name: chA.Name, Kind: "slack", Enabled: false, DomainIDs: []model.ID{a.DomainID}}); err != nil {
		t.Fatal(err)
	}
	channelsOnce(ctx, store, cfg, f.send, wait)
	if len(f.got[urlAll]) != 2 || len(f.got[urlA]) != 2 {
		t.Errorf("après une panne annulée : %d et %d messages, attendu 2 et 2", len(f.got[urlAll]), len(f.got[urlA]))
	}

	// Configuration illisible (SECRETS_KEY changée) : l'échec est noté sur le canal, sans toucher aux autres.
	other, _ := secrets.New("une-autre-cle-de-chiffrement")
	store.Secrets = other
	channelsOnce(ctx, store, cfg, f.send, wait)
	got, _ := store.ListChannels(ctx)
	for _, c := range got {
		if c.Name == "test-livraison-tous" && !strings.Contains(c.LastError, "SECRETS_KEY") {
			t.Errorf("configuration illisible : %q", c.LastError)
		}
	}
}

func TestComposeChannelMass(t *testing.T) {
	now := time.Now()
	var opens []db.Notice
	for i := 0; i < 5; i++ {
		opens = append(opens, db.Notice{IncidentID: model.ID(i + 1), MonitorID: model.ID(i + 1), DomainID: model.ID(i + 1),
			Domain: string(rune('a'+i)) + ".example", MonitorName: "Accueil", URL: "https://x.example/", StartedAt: now, LastError: "timeout", FailureThreshold: 3})
	}
	msg := composeChannel(mail.Config{Location: time.UTC}, opens, nil, nil, nil, true, 5, 8)
	if msg.Status != "down" || !msg.Mass || !strings.HasPrefix(msg.Title, "Panne générale probable") || !strings.Contains(msg.Text, "5 domaines sur 8") || len(msg.Alerts) != 5 {
		t.Errorf("panne générale : %+v", msg)
	}
	if msg.Link != "" {
		t.Errorf("sans PUBLIC_URL, pas de lien : %q", msg.Link)
	}
}
