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

type sent struct {
	mu       sync.Mutex
	mails    []mail.Message
	channels []channel.Message
}

func (s *sent) outbox() outbox {
	return outbox{
		mail: func(ctx context.Context, cfg mail.Config, m mail.Message) error {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.mails = append(s.mails, m)
			return nil
		},
		channel: func(ctx context.Context, kind string, cfg channel.Config, m channel.Message) error {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.channels = append(s.channels, m)
			return nil
		},
	}
}

// watchFixture ouvre la base de test, crée un connecteur « tous les domaines », règle deux adresses d'alerte du système, et
// remet tout en place à la fin.
func watchFixture(t *testing.T) (*db.Store, context.Context, mail.Config) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL non défini (PostgreSQL requis)")
	}
	conn, err := db.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() }) // enregistré le premier : exécuté le dernier
	store := db.NewStore(conn)
	ctx := context.Background()
	box, err := secrets.New("cle-de-test-surveillance-1234")
	if err != nil {
		t.Fatal(err)
	}
	store.Secrets = box
	saved := map[string]*string{}
	for _, k := range []string{"checker_heartbeat", "checker_watch", "alerts"} {
		if v, ok, _ := store.Setting(ctx, k); ok {
			saved[k] = &v
		} else {
			saved[k] = nil
		}
	}
	ch, err := store.CreateChannel(ctx, db.ChannelInput{Name: "test-surveillance", Kind: "webhook", Enabled: true, AllDomains: true,
		Config: channel.Config{URL: "https://example.test/hook"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		store.DeleteChannel(ctx, ch.ID)
		for k, v := range saved {
			if v != nil {
				store.SetSetting(ctx, k, *v)
			} else {
				store.DeleteSetting(ctx, k)
			}
		}
	})
	store.DeleteSetting(ctx, "checker_watch")
	g := model.DefaultAlertGlobals()
	g.SystemEmail = "ops@example.com, Admin@example.com"
	if err := store.SetAlertGlobals(ctx, g); err != nil {
		t.Fatal(err)
	}
	return store, ctx, mail.Config{Host: "smtp.test", Port: 25, From: "alertes@example.com", Location: time.UTC}
}

func TestWatchCheckerHeartbeat(t *testing.T) {
	store, ctx, env := watchFixture(t)
	var out sent
	now := time.Now()
	watch := func(started, at time.Time) {
		t.Helper()
		if err := watchOnce(ctx, store, env, started, at, out.outbox()); err != nil {
			t.Fatal(err)
		}
	}

	// Jamais de battement : rien à surveiller.
	store.DeleteSetting(ctx, "checker_heartbeat")
	watch(now.Add(-time.Hour), now)
	if len(out.mails)+len(out.channels) != 0 {
		t.Fatal("rien ne doit partir sans battement")
	}
	// Un battement récent : tout va bien.
	store.Beat(ctx, db.Heartbeat{At: now.Add(-20 * time.Second), Started: now.Add(-time.Hour)})
	watch(now.Add(-time.Hour), now)
	if len(out.mails)+len(out.channels) != 0 {
		t.Fatal("un battement de 20 s ne doit rien déclencher")
	}
	// L'API vient de démarrer : l'installation entière redémarre, le checker n'a pas encore battu.
	store.Beat(ctx, db.Heartbeat{At: now.Add(-10 * time.Minute)})
	watch(now.Add(-time.Minute), now)
	if len(out.mails)+len(out.channels) != 0 {
		t.Fatal("l'API attend 3 minutes avant de conclure")
	}
	// Le checker est arrêté depuis 10 minutes : un mail par adresse, un message par connecteur « tous les domaines ».
	watch(now.Add(-time.Hour), now)
	if len(out.mails) != 2 || len(out.channels) != 1 {
		t.Fatalf("%d mails, %d messages de connecteur, attendu 2 et 1", len(out.mails), len(out.channels))
	}
	if out.mails[0].To != "ops@example.com" || out.mails[1].To != "admin@example.com" || !strings.Contains(out.mails[0].Subject, "ne répond plus") {
		t.Fatalf("mails : %+v", out.mails)
	}
	if out.channels[0].Status != "checker_down" || !strings.Contains(out.channels[0].Text, "10 min") {
		t.Fatalf("connecteur : %+v", out.channels[0])
	}
	// Une seule alerte, pas une toutes les 30 s.
	watch(now.Add(-time.Hour), now.Add(30*time.Second))
	watch(now.Add(-time.Hour), now.Add(time.Minute))
	if len(out.mails) != 2 || len(out.channels) != 1 {
		t.Fatalf("alerte répétée : %d mails, %d messages", len(out.mails), len(out.channels))
	}
	// Même après un redémarrage de l'API (l'état est en base).
	watch(now.Add(-4*time.Minute), now.Add(2*time.Minute))
	if len(out.mails) != 2 {
		t.Fatal("alerte répétée après redémarrage de l'API")
	}
	// Le checker revient : une seule annonce de retour.
	store.Beat(ctx, db.Heartbeat{At: now.Add(3 * time.Minute)})
	watch(now.Add(-time.Hour), now.Add(3*time.Minute+5*time.Second))
	if len(out.mails) != 4 || len(out.channels) != 2 || out.channels[1].Status != "resolved" || !strings.Contains(out.mails[2].Subject, "a repris") {
		t.Fatalf("retour : %d mails, %d messages, %+v", len(out.mails), len(out.channels), out.channels)
	}
	watch(now.Add(-time.Hour), now.Add(4*time.Minute))
	if len(out.mails) != 4 {
		t.Fatal("retour annoncé deux fois")
	}
}

// Le réseau du checker : annoncé après 2 minutes, une seule fois, puis son retour avec la durée. Une coupure plus courte ne
// dit rien, et une annonce qui n'a pu partir est refaite.
func TestWatchCheckerNetwork(t *testing.T) {
	store, ctx, env := watchFixture(t)
	var out sent
	now := time.Now()
	started := now.Add(-time.Hour)
	beat := func(at time.Time, down *time.Time) {
		store.Beat(ctx, db.Heartbeat{At: at, Started: started, NetworkDownSince: down})
	}
	watch := func(at time.Time, o outbox) {
		t.Helper()
		if err := watchOnce(ctx, store, env, started, at, o); err != nil {
			t.Fatal(err)
		}
	}
	at := func(d time.Duration) *time.Time { t := now.Add(d); return &t }

	// Réseau interrompu depuis 30 s : trop tôt.
	beat(now, at(-30*time.Second))
	watch(now, out.outbox())
	if len(out.mails)+len(out.channels) != 0 {
		t.Fatal("une coupure de 30 s ne doit rien annoncer")
	}
	// Coupure très courte, déjà finie : rien non plus, ni au retour.
	beat(now.Add(40*time.Second), nil)
	watch(now.Add(45*time.Second), out.outbox())
	if len(out.mails)+len(out.channels) != 0 {
		t.Fatal("une coupure courte ne doit rien annoncer au retour non plus")
	}
	// Interrompu depuis 3 minutes : un mail par adresse et un message par connecteur, une seule fois.
	beat(now.Add(10*time.Minute), at(7*time.Minute))
	watch(now.Add(10*time.Minute), out.outbox())
	if len(out.mails) != 2 || len(out.channels) != 1 || out.channels[0].Status != "network_down" || !strings.Contains(out.mails[0].Subject, "réseau du service de collecte est interrompu") {
		t.Fatalf("interruption : %d mails, %d messages %+v", len(out.mails), len(out.channels), out.channels)
	}
	watch(now.Add(10*time.Minute+30*time.Second), out.outbox())
	if len(out.mails) != 2 || len(out.channels) != 1 {
		t.Fatal("interruption annoncée deux fois")
	}
	// Retour du réseau : une annonce, avec la durée.
	beat(now.Add(14*time.Minute), nil)
	watch(now.Add(14*time.Minute+5*time.Second), out.outbox())
	if len(out.mails) != 4 || len(out.channels) != 2 || out.channels[1].Status != "resolved" ||
		!strings.Contains(out.channels[1].Text, "rétabli") && !strings.Contains(out.channels[1].Text, "de nouveau Internet") || !strings.Contains(out.channels[1].Text, "7 min") {
		t.Fatalf("retour : %d mails, %d messages %+v", len(out.mails), len(out.channels), out.channels)
	}
	watch(now.Add(15*time.Minute), out.outbox())
	if len(out.mails) != 4 {
		t.Fatal("retour annoncé deux fois")
	}

	// Une annonce qui n'a pu partir (rien ne passe pendant la coupure) est refaite au passage suivant.
	failing := outbox{
		mail: func(ctx context.Context, cfg mail.Config, m mail.Message) error { return errors.New("injoignable") },
		channel: func(ctx context.Context, kind string, cfg channel.Config, m channel.Message) error {
			return errors.New("injoignable")
		},
	}
	var retry sent
	later := now.Add(30 * time.Minute)
	beat(later, &later)
	later = later.Add(3 * time.Minute)
	beat(later, at(27*time.Minute))
	watch(later, failing)
	watch(later.Add(30*time.Second), retry.outbox()) // cette fois, ça passe
	if len(retry.mails) != 2 || len(retry.channels) != 1 {
		t.Fatalf("annonce non refaite : %d mails, %d messages", len(retry.mails), len(retry.channels))
	}
	watch(later.Add(time.Minute), retry.outbox())
	if len(retry.mails) != 2 {
		t.Fatal("annonce refaite alors qu'elle était partie")
	}

	// Un battement périmé (checker arrêté) ne dit rien du réseau.
	beat(now.Add(-time.Hour), at(-70*time.Minute))
	store.SetWatch(ctx, db.Watch{})
	var stale sent
	watch(now.Add(time.Hour), stale.outbox())
	for _, m := range stale.channels {
		if m.Status == "network_down" {
			t.Fatal("un battement périmé ne doit pas annoncer une coupure du réseau")
		}
	}
}
