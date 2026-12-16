package main

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"monitoring/internal/channel"
	"monitoring/internal/db"
	"monitoring/internal/mail"
	"monitoring/internal/model"
	"monitoring/internal/secrets"
)

// Un ticket par incident : ouvert à l'ouverture, résolu à la résolution, jamais en double, repris après un échec.
func TestTicketConnectors(t *testing.T) {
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
	box, _ := secrets.New("cle-de-test-pour-les-tickets")
	store.Secrets = box
	ctx := context.Background()
	cleanup := func() {
		conn.Exec(`DELETE FROM channels WHERE name LIKE 'test-tickets-%'`)
		conn.Exec(`DELETE FROM domain_groups WHERE name LIKE 'test-tickets-%'`)
		conn.Exec(`DELETE FROM domains WHERE name IN ('tickets-a.example', 'tickets-b.example')`)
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
	a, b := mk("https://tickets-a.example/"), mk("https://tickets-b.example/")
	ch, err := store.CreateChannel(ctx, db.ChannelInput{Name: "test-tickets-jira", Kind: "jira", Enabled: true, AllDomains: true,
		Config: channel.Config{URL: "https://jira.example", User: "ana@x.fr", Token: "tok", Project: "OPS"}})
	if err != nil {
		t.Fatal(err)
	}
	g, _ := store.CreateGroup(ctx, "test-tickets-Production", nil)
	store.SetGroupDomains(ctx, g.ID, []model.ID{a.DomainID, b.DomainID})
	store.SetGroupAlerts(ctx, g.ID, model.GroupAlerts{Down: true, DownDomain: "any", DownGroup: "any", SlowDomain: "any", SlowGroup: "any"})
	for _, m := range []model.Monitor{a, b} {
		if err := store.StartIncident(ctx, m.ID, "down", "timeout", time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.StartGroupIncident(ctx, g.ID, "down", "2 domaines sur 2 : tickets-a.example, tickets-b.example", time.Now()); err != nil {
		t.Fatal(err)
	}

	type call struct{ op, title, text string }
	var calls []call
	failOpen := true
	partial := false
	n := 0
	api := ticketAPI{
		open: func(_ context.Context, kind string, cfg channel.Config, d channel.TicketData) (channel.Ticket, error) {
			if failOpen {
				return channel.Ticket{}, errors.New("réponse 500")
			}
			n++
			calls = append(calls, call{"open", d.Title, d.Text})
			return channel.Ticket{Ref: "OPS-" + string(rune('0'+n)), URL: "https://jira.example/browse/OPS-" + string(rune('0'+n))}, nil
		},
		resolve: func(_ context.Context, kind string, cfg channel.Config, tk channel.Ticket, d channel.TicketData) error {
			calls = append(calls, call{"resolve " + tk.Ref, "", d.Text})
			if partial {
				return &channel.PartialError{Msg: "commentaire ajouté, mais la fermeture du ticket " + tk.Ref + " a échoué"}
			}
			return nil
		},
	}
	cfg := mail.Config{PublicURL: "https://suivi.example", Location: time.UTC}
	job := func() db.ChannelJob {
		jobs, err := store.EnabledChannels(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, j := range jobs {
			if j.ID == ch.ID {
				return j
			}
		}
		t.Fatal("connecteur introuvable")
		return db.ChannelJob{}
	}

	// Jira refuse : rien n'est créé, l'erreur est notée, et rien n'est marqué comme livré.
	if err := deliverTickets(ctx, store, cfg, job(), api); err == nil {
		t.Fatal("la création refusée doit remonter pour être retentée")
	}
	if list, _ := store.ListChannels(ctx); func() bool {
		for _, c := range list {
			if c.ID == ch.ID {
				return c.LastError == "réponse 500"
			}
		}
		return false
	}() == false {
		t.Error("l'erreur doit être notée sur le connecteur")
	}

	// Reprise : un ticket par incident (deux URL et un groupe), pas un de plus.
	failOpen = false
	if err := deliverTickets(ctx, store, cfg, job(), api); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 3 {
		t.Fatalf("%d tickets ouverts, attendu 3 : %+v", len(calls), calls)
	}
	titles := []string{}
	for _, c := range calls {
		titles = append(titles, c.title)
	}
	joined := strings.Join(titles, " | ")
	for _, want := range []string{"Panne : Accueil (tickets-a.example)", "Panne : Accueil (tickets-b.example)", "Panne du groupe : test-tickets-Production"} {
		if !strings.Contains(joined, want) {
			t.Errorf("titre %q absent : %s", want, joined)
		}
	}
	for _, c := range calls {
		if strings.Contains(c.title, "groupe") && !strings.Contains(c.text, "2 domaines sur 2") {
			t.Errorf("texte du groupe : %q", c.text)
		}
		if !strings.Contains(c.text, "https://suivi.example/") {
			t.Errorf("le ticket doit renvoyer vers l'interface : %q", c.text)
		}
	}
	// Un second passage ne recrée rien.
	if err := deliverTickets(ctx, store, cfg, job(), api); err != nil || len(calls) != 3 {
		t.Fatalf("second passage : %v, %d appels", err, len(calls))
	}

	// Résolution d'une URL et du groupe : les bons tickets sont mis à jour, une fois. La fermeture du groupe est refusée : erreur
	// partielle, notée sur le connecteur, rien à retenter.
	partial = true
	open, _ := store.OpenIncident(ctx, a.ID)
	store.ResolveIncident(ctx, open.ID, time.Now())
	gopen, _ := store.OpenGroupIncidents(ctx)
	store.ResolveGroupIncident(ctx, gopen[g.ID].ID, time.Now())
	if err := deliverTickets(ctx, store, cfg, job(), api); err != nil {
		t.Fatalf("une fermeture refusée n'est pas un échec à retenter : %v", err)
	}
	resolved := 0
	for _, c := range calls[3:] {
		if strings.HasPrefix(c.op, "resolve ") {
			resolved++
		}
	}
	if resolved != 2 {
		t.Fatalf("%d tickets résolus, attendu 2 : %+v", resolved, calls[3:])
	}
	if err := deliverTickets(ctx, store, cfg, job(), api); err != nil || len(calls) != 5 {
		t.Fatalf("la résolution n'est annoncée qu'une fois : %v, %d appels", err, len(calls))
	}
	list, _ := store.ListChannels(ctx)
	for _, c := range list {
		if c.ID == ch.ID && !strings.Contains(c.LastError, "fermeture du ticket") {
			t.Errorf("la fermeture refusée doit se voir sur le connecteur : %q", c.LastError)
		}
	}

	// Un incident né avant le connecteur, ou dont le ticket n'a jamais été créé : sa résolution ne fait rien.
	tk, found, _ := store.GetTicket(ctx, ch.ID, db.TicketURL, open.ID)
	if !found || tk.Ref == "" {
		t.Errorf("la référence du ticket doit être gardée : %+v %v", tk, found)
	}
}
