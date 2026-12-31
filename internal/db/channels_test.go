package db

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"monitoring/internal/channel"
	"monitoring/internal/model"
	"monitoring/internal/secrets"
)

func openTestStore(t *testing.T) (*Store, *sql.DB) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL non défini (PostgreSQL requis)")
	}
	conn, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return NewStore(conn), conn
}

func TestChannels(t *testing.T) {
	s, conn := openTestStore(t)
	ctx := context.Background()
	conn.Exec(`DELETE FROM channels WHERE name LIKE 'test-canal%'`)
	defer conn.Exec(`DELETE FROM channels WHERE name LIKE 'test-canal%'`)

	m := &model.Monitor{Name: "x", URL: "https://test-canal.example/", Enabled: true}
	if err := s.CreateMonitor(ctx, m); err != nil {
		t.Fatal(err)
	}
	defer s.DeleteMonitor(ctx, m.ID)

	// Sans SECRETS_KEY, rien ne s'enregistre, et le message le dit.
	in := ChannelInput{Name: "test-canal-slack", Kind: "slack", Enabled: true, AllDomains: true,
		Config: channel.Config{URL: "https://hooks.slack.com/services/T0/B0/TOPSECRETTOKEN"}}
	if _, err := s.CreateChannel(ctx, in); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "SECRETS_KEY") {
		t.Fatalf("sans clé : %v", err)
	}

	box, err := secrets.New("cle-de-test-pour-les-canaux")
	if err != nil {
		t.Fatal(err)
	}
	s.Secrets = box
	c, err := s.CreateChannel(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if c.Hint != "hooks.slack.com" || !c.AllDomains || !c.Enabled || len(c.Domains) != 0 {
		t.Fatalf("canal créé : %+v", c)
	}

	// L'adresse est chiffrée en base : ni dans la config, ni dans le repère, ni dans ce que renvoie l'API.
	var raw []byte
	var hint string
	if err := conn.QueryRow(`SELECT config, hint FROM channels WHERE id = $1`, c.ID).Scan(&raw, &hint); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("TOPSECRETTOKEN")) || bytes.Contains(raw, []byte("hooks.slack.com")) || strings.Contains(hint, "TOPSECRET") {
		t.Fatal("l'adresse du webhook est lisible en base")
	}
	kind, cfg, err := s.ChannelConfig(ctx, c.ID)
	if err != nil || kind != "slack" || cfg.URL != in.Config.URL {
		t.Fatalf("relecture : %q %+v %v", kind, cfg, err)
	}

	// Refus : nom pris (sans tenir compte de la casse), type inconnu, adresse invalide, aucun domaine.
	dup := in
	dup.Name = "TEST-CANAL-SLACK"
	if _, err := s.CreateChannel(ctx, dup); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "déjà ce nom") {
		t.Errorf("nom en double : %v", err)
	}
	for name, bad := range map[string]ChannelInput{
		"type":    {Name: "test-canal-a", Kind: "sms", AllDomains: true},
		"adresse": {Name: "test-canal-b", Kind: "slack", AllDomains: true, Config: channel.Config{URL: "pas une adresse"}},
		"domaine": {Name: "test-canal-c", Kind: "slack", Config: channel.Config{URL: "https://x.example/h"}},
		"inconnu": {Name: "test-canal-d", Kind: "slack", DomainIDs: []model.ID{987654321}, Config: channel.Config{URL: "https://x.example/h"}},
	} {
		if _, err := s.CreateChannel(ctx, bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s : %v, attendu une donnée refusée", name, err)
		}
	}

	// Modification : l'adresse laissée vide est conservée, le filtre par domaine s'applique, le type ne change pas.
	up, err := s.UpdateChannel(ctx, c.ID, ChannelInput{Name: "test-canal-slack-2", Kind: "slack", Enabled: false, DomainIDs: []model.ID{m.DomainID}})
	if err != nil {
		t.Fatal(err)
	}
	if up.Name != "test-canal-slack-2" || up.Enabled || up.AllDomains || len(up.Domains) != 1 || up.Domains[0].Name != "test-canal.example" {
		t.Fatalf("canal modifié : %+v", up)
	}
	if _, cfg, _ := s.ChannelConfig(ctx, c.ID); cfg.URL != in.Config.URL {
		t.Errorf("l'adresse laissée vide doit être conservée : %q", cfg.URL)
	}
	if _, err := s.UpdateChannel(ctx, c.ID, ChannelInput{Name: "x", Kind: "discord", AllDomains: true}); !errors.Is(err, ErrInvalid) {
		t.Errorf("changer de type : %v", err)
	}
	if _, err := s.UpdateChannel(ctx, 987654321, ChannelInput{Name: "x", Kind: "slack", AllDomains: true}); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("canal inconnu : %v", err)
	}
	if jobs, _ := s.EnabledChannels(ctx); len(jobs) != 0 {
		for _, j := range jobs {
			if j.ID == c.ID {
				t.Error("un canal désactivé ne doit pas envoyer")
			}
		}
	}

	// Une configuration chiffrée avec une autre clé reste listée mais n'est pas lisible : le canal échoue seul.
	other, _ := secrets.New("une-autre-cle-de-chiffrement")
	s.Secrets = other
	if _, err := s.UpdateChannel(ctx, c.ID, ChannelInput{Name: "test-canal-slack-2", Kind: "slack", Enabled: true, DomainIDs: []model.ID{m.DomainID}}); !errors.Is(err, ErrInvalid) {
		t.Errorf("configuration illisible : %v, attendu un message pour l'utilisateur", err)
	}
	// Saisie en entier, elle remplace celle que l'on ne peut plus lire.
	again := ChannelInput{Name: "test-canal-slack-2", Kind: "slack", Enabled: true, DomainIDs: []model.ID{m.DomainID}, Config: channel.Config{URL: "https://hooks.slack.com/services/T1/B1/NOUVELLE"}}
	if _, err := s.UpdateChannel(ctx, c.ID, again); err != nil {
		t.Errorf("configuration illisible, saisie en entier : %v", err)
	}
	if _, cfg, err := s.ChannelConfig(ctx, c.ID); err != nil || cfg.URL != again.Config.URL {
		t.Errorf("nouvelle configuration : %q, %v", cfg.URL, err)
	}
	s.Secrets = box

	if err := s.DeleteChannel(ctx, c.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteChannel(ctx, c.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("suppression d'un canal absent : %v", err)
	}
}

func TestChannelNotices(t *testing.T) {
	s, conn := openTestStore(t)
	ctx := context.Background()
	box, _ := secrets.New("cle-de-test-pour-les-canaux")
	s.Secrets = box
	conn.Exec(`DELETE FROM channels WHERE name LIKE 'test-notices%'`)
	conn.Exec(`DELETE FROM domains WHERE name IN ('test-notices-a.example', 'test-notices-b.example')`)
	defer conn.Exec(`DELETE FROM channels WHERE name LIKE 'test-notices%'`)
	defer conn.Exec(`DELETE FROM domains WHERE name IN ('test-notices-a.example', 'test-notices-b.example')`)

	mk := func(url string) model.Monitor {
		m := model.Monitor{Name: url, URL: url, Enabled: true, AlertEnabled: true, FailureThreshold: 3}
		if err := s.CreateMonitor(ctx, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	a, b := mk("https://test-notices-a.example/"), mk("https://test-notices-b.example/")
	// Un incident déjà ouvert avant la création du canal n'est pas annoncé à ce canal.
	if err := s.StartIncident(ctx, a.ID, "down", "ancien", time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}

	all, err := s.CreateChannel(ctx, ChannelInput{Name: "test-notices-tous", Kind: "webhook", Enabled: true, AllDomains: true, Config: channel.Config{URL: "https://x.example/h"}})
	if err != nil {
		t.Fatal(err)
	}
	onlyB, err := s.CreateChannel(ctx, ChannelInput{Name: "test-notices-b", Kind: "webhook", Enabled: true, DomainIDs: []model.ID{b.DomainID}, Config: channel.Config{URL: "https://x.example/h"}})
	if err != nil {
		t.Fatal(err)
	}
	inc := func(m model.Monitor) {
		// Le premier incident de a est celui d'avant les canaux : on le ferme pour en ouvrir un nouveau.
		if open, _ := s.OpenIncident(ctx, m.ID); open != nil && open.LastError == "ancien" {
			s.ResolveIncident(ctx, open.ID, time.Now())
		}
		if err := s.StartIncident(ctx, m.ID, "down", "timeout", time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	inc(a)
	inc(b)
	slow := mk("https://test-notices-b.example/lent")
	if err := s.StartIncident(ctx, slow.ID, "slow", "lent", time.Now()); err != nil { // une lenteur n'est jamais annoncée
		t.Fatal(err)
	}

	count := func(c model.Channel) (opens, resolves int) {
		ns, err := s.ChannelNotices(ctx, c)
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range ns {
			if n.OpenPending {
				opens++
			}
			if !n.OpenPending && n.ResolvePending {
				resolves++
			}
		}
		return
	}
	if o, r := count(all); o != 2 || r != 0 {
		t.Fatalf("canal de tous les domaines : %d pannes, %d rétablies, attendu 2 et 0", o, r)
	}
	if o, _ := count(onlyB); o != 1 {
		t.Fatalf("canal du domaine B : %d pannes, attendu 1", o)
	}

	// Ce qui a été reçu n'est plus proposé ; la fermeture l'est une fois.
	ns, _ := s.ChannelNotices(ctx, all)
	var ids []model.ID
	for _, n := range ns {
		ids = append(ids, n.IncidentID)
	}
	if err := s.RecordDeliveries(ctx, all.ID, ids, nil); err != nil {
		t.Fatal(err)
	}
	if o, r := count(all); o != 0 || r != 0 {
		t.Fatalf("après envoi : %d pannes, %d rétablies", o, r)
	}
	if o, _ := count(onlyB); o != 1 {
		t.Error("ce qu'un canal a reçu ne regarde pas les autres")
	}
	open, _ := s.OpenIncident(ctx, a.ID)
	if err := s.ResolveIncident(ctx, open.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	if o, r := count(all); o != 0 || r != 1 {
		t.Fatalf("après fermeture : %d pannes, %d rétablies, attendu 0 et 1", o, r)
	}
	if err := s.RecordDeliveries(ctx, all.ID, nil, []model.ID{open.ID}); err != nil {
		t.Fatal(err)
	}
	if o, r := count(all); o != 0 || r != 0 {
		t.Fatalf("après l'annonce du rétablissement : %d pannes, %d rétablies", o, r)
	}
	// Rejouer une écriture déjà faite est sans effet.
	if err := s.RecordDeliveries(ctx, all.ID, ids, []model.ID{open.ID}); err != nil {
		t.Fatalf("écriture répétée : %v", err)
	}
	if err := s.SetChannelResult(ctx, all.ID, errors.New("réponse 500")); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetChannel(ctx, all.ID); got.LastError != "réponse 500" || got.LastAttemptAt == nil || got.LastSentAt != nil {
		t.Errorf("résultat d'un échec : %+v", got)
	}
	if err := s.SetChannelResult(ctx, all.ID, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetChannel(ctx, all.ID); got.LastError != "" || got.LastSentAt == nil {
		t.Errorf("résultat d'un succès : %+v", got)
	}
}
