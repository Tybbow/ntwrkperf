package main

// Changement du périmètre de la mesure pendant un incident de lenteur : il ne se présente comme un retour à la normale que si des mesures
// comparables le montrent.

import (
	"context"
	"mime"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"monitoring/internal/auth"
	"monitoring/internal/channel"
	"monitoring/internal/db"
	"monitoring/internal/i18n"
	"monitoring/internal/mail"
	"monitoring/internal/mail/mailtest"
	"monitoring/internal/model"
	"monitoring/internal/secrets"
)

type scopeCase struct {
	t     *testing.T
	store *db.Store
	ctx   context.Context
	at    time.Time
}

func newScopeCase(t *testing.T, domains ...string) *scopeCase {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL non défini (PostgreSQL requis)")
	}
	conn, err := db.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	clean := func() {
		conn.Exec(`DELETE FROM domain_groups WHERE name LIKE 'Périmètre %'`)
		conn.Exec(`DELETE FROM domains WHERE name = ANY($1)`, domains)
		conn.Exec(`DELETE FROM subscribers WHERE email LIKE '%@perimetre.example'`)
		conn.Exec(`DELETE FROM channels WHERE name LIKE 'test-perimetre%'`)
		conn.Exec(`DELETE FROM users WHERE email LIKE '%@perimetre.example'`)
		conn.Exec(`DELETE FROM user_groups WHERE name LIKE 'Périmètre %'`)
	}
	clean()
	t.Cleanup(func() { clean(); conn.Close() })
	return &scopeCase{t: t, store: db.NewStore(conn), ctx: context.Background(), at: time.Now().Add(-3 * time.Hour)}
}

func (x *scopeCase) must(err error) {
	x.t.Helper()
	if err != nil {
		x.t.Fatal(err)
	}
}

func (x *scopeCase) monitor(domain string, limit *float64) *model.Monitor {
	x.t.Helper()
	m := &model.Monitor{Name: "Accueil", URL: "https://" + domain + "/", Enabled: true, AlertEnabled: true, AlertSlow: true, FailureThreshold: 2,
		FollowRedirects: true, MeasureScope: model.MeasurePath, MaxTotalMs: limit, IntervalSeconds: 60}
	x.must(x.store.CreateMonitor(x.ctx, m))
	return m
}

// change enregistre un autre périmètre, comme le ferait le formulaire, et relit l'URL comme le fait le service de collecte.
func (x *scopeCase) change(m *model.Monitor, scope string) {
	x.t.Helper()
	m.MeasureScope = scope
	x.must(x.store.UpdateMonitor(x.ctx, m))
	stored, err := x.store.GetMonitor(x.ctx, m.ID)
	x.must(err)
	*m = stored
}

// measure enregistre une mesure de l'URL avec ses réglages actuels. steps : « lente », « normale », « directe » (lente, sans redirection)
// ou « échec ».
func (x *scopeCase) measure(m *model.Monitor, kind string) model.Check {
	x.t.Helper()
	x.at = x.at.Add(time.Minute)
	one, redirect := 1, 80.0
	c := model.Check{MonitorID: m.ID, CheckedAt: x.at, Success: true, StatusCode: 200, TotalMs: 900, Scope: m.Scope(), Redirects: &one, RedirectMs: &redirect}
	switch kind {
	case "normale":
		c.TotalMs = 100
	case "directe":
		c.Redirects, c.RedirectMs = new(int), nil
	case "échec":
		c.Success, c.StatusCode, c.TotalMs, c.Error = false, 503, 90, "code 503 inattendu"
	}
	x.must(x.store.InsertCheck(x.ctx, &c))
	return c
}

// group crée un groupe avec ses domaines et ses règles.
func (x *scopeCase) group(name string, parent *model.ID, rules model.GroupAlerts, domains ...model.ID) model.Group {
	x.t.Helper()
	g, err := x.store.CreateGroup(x.ctx, name, parent)
	x.must(err)
	if len(domains) > 0 {
		_, err = x.store.SetGroupDomains(x.ctx, g.ID, domains)
		x.must(err)
	}
	_, err = x.store.SetGroupAlerts(x.ctx, g.ID, rules)
	x.must(err)
	return g
}

func TestScopeChangeDuringSlowness(t *testing.T) {
	const cut = model.ClosedScopeChanged
	limit := 500.0
	type step struct{ change, measure string }
	path, final := step{change: model.MeasurePath}, step{change: model.MeasureFinal}
	slow, ok, direct, fail := step{measure: "lente"}, step{measure: "normale"}, step{measure: "directe"}, step{measure: "échec"}
	for name, tc := range map[string]struct {
		steps []step
		want  []string // les incidents dans l'ordre : « lenteur fermée », « lenteur interrompue », « lenteur », « panne fermée »…
	}{
		"sans changement":                         {[]step{slow, slow, ok}, []string{"lenteur fermée"}},
		"aucune mesure lente après le changement": {[]step{slow, slow, final, ok}, []string{"lenteur interrompue"}},
		"pas encore de mesure":                    {[]step{slow, slow, final}, []string{"lenteur"}},
		"encore lente, puis normale":              {[]step{slow, slow, final, slow, ok}, []string{"lenteur fermée"}},
		"mesures sans redirection":                {[]step{direct, direct, final, ok}, []string{"lenteur fermée"}},
		"changement annulé avant une mesure":      {[]step{slow, slow, final, path, ok}, []string{"lenteur fermée"}},
		"échec, puis retour en ligne":             {[]step{slow, slow, final, fail, fail, ok}, []string{"lenteur interrompue", "panne fermée"}},
		"panne pendant le changement":             {[]step{fail, fail, final, ok}, []string{"panne fermée"}},
		"une lenteur de chaque périmètre":         {[]step{slow, final, slow}, nil},
		"deux lenteurs du nouveau":                {[]step{slow, final, slow, slow}, []string{"lenteur"}},
		"deux changements":                        {[]step{slow, slow, final, slow, path, ok}, []string{"lenteur interrompue"}},
	} {
		t.Run(name, func(t *testing.T) {
			x := newScopeCase(t, "perimetre-url.example")
			m := x.monitor("perimetre-url.example", &limit)
			for _, st := range tc.steps {
				if st.change != "" {
					x.change(m, st.change)
					continue
				}
				// Un service de collecte relancé à chaque mesure : rien de tout cela ne tient en mémoire.
				NewScheduler(x.store, time.Second).trackIncident(x.ctx, *m, x.measure(m, st.measure))
			}
			list, err := x.store.ListIncidents(x.ctx, "", m.ID, 0, nil, nil, 50)
			x.must(err)
			var got []string
			for _, i := range slices.Backward(list) {
				s := map[string]string{"slow": "lenteur", "down": "panne"}[i.Kind]
				switch {
				case i.ResolvedAt != nil && i.ClosedReason == cut:
					s += " interrompue"
				case i.ResolvedAt != nil:
					s += " fermée"
				}
				got = append(got, s)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("incidents : %q, attendu %q", got, tc.want)
			}
		})
	}
}

// Sans seuil, une lenteur se juge au temps habituel. Un changement de périmètre fait recommencer l'apprentissage : ni lenteur annoncée
// d'après l'ancien, ni retour à la normale.
func TestScopeChangeRestartsUsualTime(t *testing.T) {
	x := newScopeCase(t, "perimetre-habituel.example")
	m := x.monitor("perimetre-habituel.example", nil)
	now := x.at
	for i := range 60 { // deux jours autour de 100 ms
		x.at = now.Add(-time.Duration(60-i) * 45 * time.Minute)
		x.measure(m, "normale")
	}
	x.at = now
	x.must(x.store.RefreshBaselines(x.ctx))
	track := func(kind string) string {
		t.Helper()
		s := NewScheduler(x.store, time.Second)
		s.syncAlerts(x.ctx)
		s.trackIncident(x.ctx, *m, x.measure(m, kind))
		list, err := x.store.ListIncidents(x.ctx, "", m.ID, 0, nil, nil, 1)
		x.must(err)
		switch {
		case len(list) == 0:
			return "aucun"
		case list[0].ResolvedAt == nil:
			return "ouvert : " + list[0].LastError
		}
		return "fermé " + list[0].ClosedReason
	}
	track("lente")
	if got := track("lente"); got != "ouvert : Plus lent que d'habitude : 900 ms au lieu de 100 ms en général" {
		t.Fatalf("lenteur attendue : %s", got)
	}
	x.change(m, model.MeasureFinal)
	if got := track("lente"); got != "fermé "+model.ClosedScopeChanged { // l'ancien temps habituel ne juge plus rien
		t.Errorf("après le changement : %s", got)
	}
	if got := track("lente"); got != "fermé "+model.ClosedScopeChanged {
		t.Errorf("aucune lenteur ne s'annonce pendant l'apprentissage : %s", got)
	}
	// Retour à l'ancien périmètre, dont le temps habituel est encore en base : les mesures prises entre-temps ne s'y comparent pas.
	x.change(m, model.MeasurePath)
	if got := track("lente"); got != "fermé "+model.ClosedScopeChanged {
		t.Errorf("une seule mesure lente depuis le retour : %s", got)
	}
	if got := track("lente"); !strings.HasPrefix(got, "ouvert : Plus lent que d'habitude") {
		t.Errorf("deux mesures lentes depuis le retour : %s", got)
	}
	x.change(m, model.MeasureFinal)
	x.must(x.store.RefreshBaselines(x.ctx))
	if b, err := x.store.GetBaseline(x.ctx, m.ID); err != nil || b == nil || b.Samples != 2 || b.Ready {
		t.Errorf("l'apprentissage devait recommencer avec les 2 mesures du nouveau périmètre : %+v %v", b, err)
	}
}

func TestScopeChangeInGroup(t *testing.T) {
	limit := 500.0
	const any, all = "any", "all"
	type step struct{ url, do string } // do : une mesure, « finale » ou « parcours » (changement), « groupe : … » (l'état attendu)
	for name, tc := range map[string]struct {
		rule  string // comment les domaines font la lenteur du groupe
		steps []step
	}{
		"redevenue normale sous un autre périmètre": {any, []step{
			{"a", "lente"}, {"a", "lente"}, {"b", "normale"}, {"b", "normale"}, {"", "ouvert"},
			{"a", "finale"}, {"", "ouvert"}, {"a", "normale"}, {"", "ouvert"}, {"a", "normale"}, {"", "interrompu"}}},
		"encore lente sous un autre périmètre": {any, []step{
			{"a", "lente"}, {"a", "lente"}, {"b", "normale"}, {"b", "normale"}, {"", "ouvert"},
			{"a", "finale"}, {"a", "lente"}, {"", "ouvert"}, {"a", "lente"}, {"", "ouvert"}, {"a", "normale"}, {"", "fermé"}}},
		"une autre URL redevient normale": {all, []step{
			{"a", "lente"}, {"a", "lente"}, {"b", "lente"}, {"b", "lente"}, {"", "ouvert"},
			{"a", "finale"}, {"", "ouvert"}, {"b", "normale"}, {"", "fermé"}}},
		"une autre URL garde l'incident ouvert": {any, []step{
			{"a", "lente"}, {"a", "lente"}, {"b", "lente"}, {"b", "lente"}, {"", "ouvert"},
			{"a", "finale"}, {"a", "normale"}, {"a", "normale"}, {"", "ouvert"}, {"b", "normale"}, {"", "interrompu"}}},
		"mesures sans redirection": {any, []step{
			{"a", "directe"}, {"a", "directe"}, {"b", "normale"}, {"b", "normale"}, {"", "ouvert"},
			{"a", "finale"}, {"a", "normale"}, {"", "fermé"}}},
		"pas de lenteur d'après l'ancien périmètre": {any, []step{
			{"a", "normale"}, {"a", "lente"}, {"b", "normale"}, {"b", "normale"}, {"", "aucun"},
			{"a", "finale"}, {"", "aucun"}, {"a", "lente"}, {"", "aucun"}, {"a", "lente"}, {"", "ouvert"}}},
		"panne pendant le changement": {any, []step{
			{"a", "échec"}, {"a", "échec"}, {"b", "normale"}, {"b", "normale"}, {"", "ouvert"},
			{"a", "finale"}, {"a", "normale"}, {"", "fermé"}}},
	} {
		t.Run(name, func(t *testing.T) {
			x := newScopeCase(t, "perimetre-a.example", "perimetre-b.example")
			urls := map[string]*model.Monitor{"a": x.monitor("perimetre-a.example", &limit), "b": x.monitor("perimetre-b.example", &limit)}
			// Le groupe et son parent : la même lenteur les ouvre, la même raison les ferme.
			rules := model.GroupAlerts{Down: true, Slow: true, DownDomain: any, DownGroup: any, SlowDomain: any, SlowGroup: tc.rule}
			parent := x.group("Périmètre parent", nil, rules)
			child := x.group("Périmètre enfant", &parent.ID, rules, urls["a"].DomainID, urls["b"].DomainID)
			for i, st := range tc.steps {
				switch st.do {
				case "finale", "parcours":
					x.change(urls[st.url], map[string]string{"finale": model.MeasureFinal, "parcours": model.MeasurePath}[st.do])
				case "aucun", "ouvert", "fermé", "interrompu":
					NewScheduler(x.store, time.Second).evalGroups(x.ctx) // relancé à chaque fois : rien ne tient en mémoire
					for _, g := range []model.Group{parent, child} {
						list, err := x.store.ListGroupIncidents(x.ctx, "", g.ID, nil, nil, 10)
						x.must(err)
						got := "aucun"
						if len(list) > 0 {
							if got = "ouvert"; list[0].ResolvedAt != nil {
								if got = "fermé"; list[0].ClosedReason == model.ClosedScopeChanged {
									got = "interrompu"
								}
							}
						}
						if got != st.do || len(list) > 1 {
							t.Fatalf("étape %d, %s : %d incident(s), le dernier %s, attendu %s", i+1, g.Name, len(list), got, st.do)
						}
					}
				default:
					x.measure(urls[st.url], st.do)
				}
			}
		})
	}
}

// Ce que reçoivent les abonnés, les canaux et les tickets quand le suivi d'une lenteur s'arrête, dans les cinq langues.
func TestInterruptedSlownessIsNotARecovery(t *testing.T) {
	limit := 500.0
	x := newScopeCase(t, "perimetre-avis.example")
	box, err := secrets.New("cle-de-test-pour-le-perimetre")
	x.must(err)
	x.store.Secrets = box
	m := x.monitor("perimetre-avis.example", &limit)
	g := x.group("Périmètre avis", nil, model.GroupAlerts{Slow: true, DownDomain: "any", DownGroup: "any", SlowDomain: "any", SlowGroup: "any"}, m.DomainID)
	// Un compte qui lit ce groupe reçoit les mêmes alertes que les abonnés, par un autre chemin.
	plain, digest, _ := auth.Token()
	_, err = x.store.CreateUser(x.ctx, "bea@perimetre.example", nil, digest)
	x.must(err)
	hasher, err := auth.NewHasher("un-poivre-assez-long-1234")
	x.must(err)
	hash, err := hasher.Hash("un mot de passe solide")
	x.must(err)
	bea, err := x.store.AcceptInvite(x.ctx, auth.Digest(plain), hash)
	x.must(err)
	team, err := x.store.SaveUserGroup(x.ctx, 0, "Périmètre équipe", "", []model.GroupAccess{{GroupID: g.ID, Level: "read"}})
	x.must(err)
	x.must(x.store.SetAlertPrefs(x.ctx, bea, db.AlertPrefs{Enabled: true, URLs: true, Groups: true}))
	for _, q := range []string{`INSERT INTO user_group_members (user_id, user_group_id) VALUES ($1, $2)`,
		`UPDATE users SET alert_mail_since = now() - interval '1 hour' WHERE id = $1 AND $2 > 0`} {
		_, err = x.store.DB.ExecContext(x.ctx, q, bea, team)
		x.must(err)
	}
	res, err := x.store.Subscribe(x.ctx, "ana@perimetre.example", 0, true, mail.Token())
	x.must(err)
	x.must(x.store.ConfirmSubscriber(x.ctx, res.Subscriber.Token))
	hook, err := x.store.CreateChannel(x.ctx, db.ChannelInput{Name: "test-perimetre", Kind: "webhook", Enabled: true, AllDomains: true,
		Config: channel.Config{URL: "https://canal-perimetre.example/h"}})
	x.must(err)
	jira, err := x.store.CreateChannel(x.ctx, db.ChannelInput{Name: "test-perimetre-tickets", Kind: "jira", Enabled: true, AllDomains: true,
		Config: channel.Config{URL: "https://jira.perimetre.example", User: "a@perimetre.example", Token: "t", Project: "OPS", Transition: "31"}})
	x.must(err)
	// Un canal n'annonce pas ce qui a commencé avant lui : ceux-ci existaient déjà.
	_, err = x.store.DB.ExecContext(x.ctx, `UPDATE channels SET created_at = now() - interval '1 hour' WHERE id IN ($1, $2)`, hook.ID, jira.ID)
	x.must(err)

	srv := mailtest.Start(t)
	cfg := mail.Config{Host: srv.Host, Port: srv.Port, From: "n@perimetre.example", FromName: "Monitoring", Location: time.UTC, Lang: "fr"}
	f := &fakeSend{got: map[string][]channel.Message{}, fail: map[string]bool{}}
	var tickets []channel.TicketData
	api := ticketAPI{
		open: func(context.Context, string, channel.Config, channel.TicketData) (channel.Ticket, error) {
			return channel.Ticket{Ref: "OPS-1"}, nil
		},
		resolve: func(_ context.Context, _ string, _ channel.Config, _ channel.Ticket, d channel.TicketData) error {
			tickets = append(tickets, d)
			return nil
		},
	}
	send := func() []mailtest.Msg {
		t.Helper()
		before := len(srv.Messages())
		x.must(notifyOnce(x.ctx, x.store, cfg))
		x.must(notifyGroups(x.ctx, x.store, cfg))
		x.must(notifyAccounts(x.ctx, x.store, cfg))
		jobs, err := x.store.EnabledChannels(x.ctx)
		x.must(err)
		for _, job := range jobs {
			switch job.ID {
			case hook.ID:
				x.must(deliver(x.ctx, x.store, cfg, job, f.send))
				x.must(deliverGroups(x.ctx, x.store, cfg, job, f.send))
			case jira.ID:
				x.must(deliverTickets(x.ctx, x.store, cfg, job, api))
			}
		}
		return srv.Messages()[before:]
	}
	x.at = time.Now().Add(-10 * time.Minute)
	s := NewScheduler(x.store, time.Second)
	track := func(kind string) { t.Helper(); s.trackIncident(x.ctx, *m, x.measure(m, kind)); s.evalGroups(x.ctx) }
	track("lente")
	track("lente")
	if got := send(); len(got) != 3 {
		t.Fatalf("un mail pour l'URL et un pour le groupe attendus pour l'abonnée, un seul pour le compte, %d reçus", len(got))
	}
	x.change(m, model.MeasureFinal)
	track("normale")
	track("normale")

	mails := send()
	if len(mails) != 3 || len(f.got["https://canal-perimetre.example/h"]) != 4 || len(tickets) != 2 {
		t.Fatalf("%d mails, %d messages de canal, %d tickets, attendu 3, 4 et 2", len(mails), len(f.got["https://canal-perimetre.example/h"]), len(tickets))
	}
	var texts []string
	for _, msg := range mails {
		subject, err := new(mime.WordDecoder).DecodeHeader(msg.Header("Subject"))
		x.must(err)
		text := subject + "\n" + msg.Body()
		if len(msg.To) == 1 && msg.To[0] == "bea@perimetre.example" && strings.Count(text, "Aucun retour à la normale") != 2 {
			t.Errorf("l'URL et le groupe attendus dans le mail du compte :\n%s", text)
		}
		texts = append(texts, text)
	}
	for i, msg := range f.got["https://canal-perimetre.example/h"][2:] {
		texts = append(texts, msg.Title+"\n"+msg.Text)
		event := []string{"slow_closed", "group_slow_closed"}[i]
		if msg.Status != "closed" || len(msg.Alerts) != 1 || msg.Alerts[0].Event != event || msg.Alerts[0].ClosedReason != "scope_changed" || msg.Alerts[0].ResolvedAt == nil {
			t.Errorf("message de canal : %+v", msg)
		}
	}
	for _, d := range tickets {
		texts = append(texts, i18n.T("fr", "label.slowCut")+"\n"+d.Text)
		if !d.KeepOpen {
			t.Error("le ticket devait rester ouvert")
		}
	}
	for _, text := range texts {
		if !strings.Contains(text, "Suivi de la lenteur interrompu") && !strings.Contains(text, "suivi de la lenteur interrompu") ||
			!strings.Contains(text, "Aucun retour à la normale n’a été constaté") || strings.Contains(text, "Temps de réponse normal") || strings.Contains(text, "Revenu à la normale") {
			t.Errorf("texte trompeur ou incomplet :\n%s", text)
		}
	}
	// Le tableau de bord ne le compte pas parmi les rétablissements.
	recent, err := x.store.RecentRecoveries(x.ctx, 50)
	x.must(err)
	for _, r := range recent {
		if r.TargetID == m.ID || r.TargetID == g.ID {
			t.Errorf("présenté comme un rétablissement : %+v", r)
		}
	}

	now := time.Now()
	n := db.Notice{MonitorID: 1, MonitorName: "API", URL: "https://a.example/", DomainID: 1, Domain: "a.example", Kind: "slow", StartedAt: now.Add(-time.Hour),
		ResolvedAt: &now, ClosedReason: model.ClosedScopeChanged}
	gn := db.GroupNotice{GroupID: 1, Group: "Production", Kind: "slow", StartedAt: n.StartedAt, ResolvedAt: &now, ClosedReason: model.ClosedScopeChanged}
	for _, lang := range []string{"fr", "en", "de", "es", "pt"} {
		cfg := mail.Config{Location: time.UTC, Lang: lang}
		subject, body := alertSubject(lang, nil, []db.Notice{n}, nil, false, 0), alertBody(cfg, nil, []db.Notice{n}, nil, nil, false, 0, 0)
		gsubject, gbody := groupSubject(lang, nil, []db.GroupNotice{gn}), groupAlertBody(cfg, nil, []db.GroupNotice{gn})
		if want := i18n.T(lang, "label.slowCut"); !strings.HasPrefix(subject, want) || !strings.HasPrefix(gsubject, want) || !strings.HasPrefix(body, want) || !strings.HasPrefix(gbody, want) {
			t.Errorf("%s : %q, %q\n%s%s", lang, subject, gsubject, body, gbody)
		}
		for _, s := range []string{subject, body, gsubject, gbody} {
			if strings.Contains(s, i18n.T(lang, "label.slowOk")) || strings.Contains(s, "%!") {
				t.Errorf("%s : %s", lang, s)
			}
		}
	}
}
