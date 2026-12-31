package db

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"monitoring/internal/model"
)

type certWorld struct {
	t   *testing.T
	s   *Store
	ctx context.Context
	now time.Time
}

func newCertWorld(t *testing.T) *certWorld {
	t.Helper()
	s, conn := openTestStore(t)
	clean := func() {
		conn.Exec(`DELETE FROM domains WHERE name LIKE '%certs-db.example'`)
		conn.Exec(`DELETE FROM user_groups WHERE name = 'Certificats'`)
	}
	clean()
	t.Cleanup(clean)
	return &certWorld{t: t, s: s, ctx: context.Background(), now: time.Now().UTC().Truncate(time.Second)}
}

func (w *certWorld) must(err error) {
	w.t.Helper()
	if err != nil {
		w.t.Fatal(err)
	}
}

func (w *certWorld) url(address string, set ...func(*model.Monitor)) model.Monitor {
	w.t.Helper()
	m := model.Monitor{Name: address, URL: address, Enabled: true, AlertEnabled: true, FailureThreshold: 3, FollowRedirects: true}
	for _, f := range set {
		f(&m)
	}
	w.must(w.s.CreateMonitor(w.ctx, &m))
	got, err := w.s.GetMonitor(w.ctx, m.ID)
	w.must(err)
	return got
}

// met : la mesure de m faite il y a `ago` a rencontré ces certificats, écrits « étape hôte:port empreinte jours restants ».
func (w *certWorld) met(m model.Monitor, ago time.Duration, certs ...model.DestCert) {
	w.t.Helper()
	w.must(w.s.SaveCerts(w.ctx, m, certs, w.now.Add(-ago)))
}

func (w *certWorld) cert(step int, host, port, sha string, days int) model.DestCert {
	return model.DestCert{Step: step, Host: host, Port: port, Issuer: "Autorité A", NotAfter: w.now.AddDate(0, 0, days), SHA256: sha}
}

// known : les destinations retenues pour m, « étape hôte:port empreinte ».
func (w *certWorld) known(m model.Monitor) []string {
	w.t.Helper()
	all, err := w.s.MonitorCerts(w.ctx, []model.ID{m.ID})
	w.must(err)
	var out []string
	for _, c := range all[m.ID] {
		out = append(out, strings.Join([]string{string(rune('0' + c.Step)), c.Host + ":" + c.Port, c.SHA256}, " "))
	}
	return out
}

func (w *certWorld) expect(m model.Monitor, when string, want ...string) {
	w.t.Helper()
	if got := w.known(m); !slices.Equal(got, want) {
		w.t.Errorf("%s : %q, attendu %q", when, got, want)
	}
}

// Une destination a une ligne, quelle que soit la suite des mesures : elle suit le certificat servi, et disparaît une fois un jour passé
// sans être rencontrée.
func TestDestinationCertificatesFollowTheMeasures(t *testing.T) {
	w := newCertWorld(t)
	m := w.url("https://certs-db.example/")
	a, b := w.cert(1, "certs-db.example", "443", "A1", 80), w.cert(2, "sso.example", "443", "B1", 10)
	w.met(m, 30*time.Hour, a, b)
	w.expect(m, "première mesure", "1 certs-db.example:443 A1", "2 sso.example:443 B1")
	near, err := w.s.NearestCerts(w.ctx, []model.ID{m.ID})
	w.must(err)
	if c := near[m.ID]; c.Host != "sso.example" || !c.NotAfter.Equal(b.NotAfter) {
		t.Errorf("fin la plus proche : %+v", c)
	}

	// Refusé par la vérification à une étape, quelle qu'elle soit : l'URL entière le sait, même si un autre prend fin avant.
	refused := a
	refused.Refused = true
	w.met(m, 25*time.Hour, refused)
	near, err = w.s.NearestCerts(w.ctx, []model.ID{m.ID})
	w.must(err)
	if c := near[m.ID]; c.Host != "sso.example" || !c.Refused {
		t.Errorf("un certificat refusé à l'étape 1 : %+v", c)
	}
	all, err := w.s.MonitorCerts(w.ctx, []model.ID{m.ID})
	w.must(err)
	if l := all[m.ID]; len(l) != 2 || !l[0].Refused || l[1].Refused {
		t.Errorf("seule l'étape 1 est refusée : %+v", l)
	}
	w.met(m, 24*time.Hour, a)

	// Le certificat de l'étape 2 est renouvelé : sa ligne change, la fin la plus proche devient celle de l'étape 1.
	b2 := w.cert(2, "sso.example", "443", "B2", 90)
	w.met(m, 20*time.Hour, b2)
	w.expect(m, "certificat renouvelé", "1 certs-db.example:443 A1", "2 sso.example:443 B2")
	near, err = w.s.NearestCerts(w.ctx, []model.ID{m.ID})
	w.must(err)
	if near[m.ID].Host != "certs-db.example" {
		t.Errorf("fin la plus proche après renouvellement : %+v", near[m.ID])
	}

	// Une étape de plus décale la destination ; le même hôte sur un autre port en est une autre.
	w.met(m, 10*time.Hour, a, w.cert(2, "certs-db.example", "8443", "A1", 80), w.cert(3, "sso.example", "443", "B2", 90))
	w.expect(m, "parcours allongé", "1 certs-db.example:443 A1", "2 certs-db.example:8443 A1", "3 sso.example:443 B2")

	// Le site ne redirige plus : les destinations restent un jour après leur dernière rencontre, puis sont oubliées.
	w.met(m, -13*time.Hour, a)
	w.expect(m, "23 h plus tard", "1 certs-db.example:443 A1", "2 certs-db.example:8443 A1", "3 sso.example:443 B2")
	w.met(m, -15*time.Hour, a)
	w.expect(m, "25 h plus tard", "1 certs-db.example:443 A1")
}

// Les certificats d'une ancienne adresse ne sont pas ceux de la nouvelle : ils partent avec elle, et une mesure faite avec les anciens
// réglages, enregistrée après la modification, n'écrit rien.
func TestDestinationCertificatesOfAFormerAddress(t *testing.T) {
	w := newCertWorld(t)
	a := w.cert(1, "certs-db.example", "443", "A1", 80)
	for _, tc := range []struct {
		name   string
		change func(*model.Monitor)
		kept   bool
	}{
		{"nom", func(m *model.Monitor) { m.Name = "Accueil" }, true},
		{"adresse", func(m *model.Monitor) { m.URL = "https://www.certs-db.example/" }, false},
		{"IP imposée", func(m *model.Monitor) { m.TargetIP = "192.0.2.10" }, false},
		{"redirections", func(m *model.Monitor) { m.FollowRedirects = false }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w.t = t
			m := w.url("https://certs-db.example/" + strings.ReplaceAll(tc.name, " ", "-"))
			before := m
			w.met(m, 0, a)
			tc.change(&m)
			w.must(w.s.UpdateMonitor(w.ctx, &m))
			if tc.kept {
				w.expect(m, "après la modification", "1 certs-db.example:443 A1")
			} else {
				w.expect(m, "après la modification")
			}
			w.met(before, 0, w.cert(1, "certs-db.example", "443", "TARDIF", 80))
			if got := w.known(m); slices.ContainsFunc(got, func(s string) bool { return strings.HasSuffix(s, "TARDIF") }) {
				t.Errorf("une mesure de l'ancienne configuration a écrit : %q", got)
			}
		})
	}
}

// Une alerte par domaine et par seuil, toutes à la fois, avec les hôtes du domaine qui présentent le certificat.
func TestCertAlertsByDomain(t *testing.T) {
	w := newCertWorld(t)
	var space model.ID
	w.must(w.s.DB.QueryRow(`INSERT INTO user_groups (name) VALUES ('Certificats') RETURNING id`).Scan(&space))
	silent := func(m *model.Monitor) { m.AlertEnabled = false }
	paused := func(m *model.Monitor) { m.Enabled = false }
	private := func(m *model.Monitor) { m.SpaceID = space }

	shared := func(step int, host, port string) model.DestCert { return w.cert(step, host, port, "PARTAGE-DB", 5) }
	first := w.url("https://certs-db.example/")
	second := w.url("https://certs-db.example/page")
	www := w.url("https://www.certs-db.example:8443/")
	six := w.url("https://certs-db.example/ipv6")
	quiet := w.url("https://muet.certs-db.example/", silent)
	off := w.url("https://pause.certs-db.example/", paused)
	mine := w.url("https://espace.certs-db.example/", private)
	other := w.url("https://autre.certs-db.example/")
	w.met(first, 0, w.cert(1, "certs-db.example", "443", "SEUL-DB", 80), shared(2, "www.certs-db.example", "443"))
	w.met(second, 0, shared(1, "certs-db.example", "443"))
	w.met(www, 0, shared(1, "www.certs-db.example", "8443"))
	w.met(six, 0, shared(1, "2001:db8::1", "8443"))
	w.met(quiet, 0, shared(1, "muet.certs-db.example", "443"))
	w.met(off, 0, shared(1, "pause.certs-db.example", "443"))
	w.met(mine, 0, shared(1, "espace.certs-db.example", "443"))
	w.met(other, 0, w.cert(1, "autre.certs-db.example", "443", "AUTRE-DB", 5))

	c := shared(1, "certs-db.example", "443")
	add := func(level string, want int) {
		t.Helper()
		domains, n, err := w.s.AddCertAlerts(w.ctx, c, level)
		w.must(err)
		if n != want {
			t.Errorf("seuil %s : %d alerte(s) nouvelle(s), %d attendue(s)", level, n, want)
		}
		if len(domains) != 2 || !slices.Contains(domains, second.DomainID) || !slices.Contains(domains, mine.DomainID) {
			t.Errorf("domaines concernés : %v", domains)
		}
	}
	add("warn", 2) // le domaine du site et celui de l'espace ; ni l'URL sans alerte, ni celle en pause, ni l'autre certificat
	add("warn", 0)
	add("crit", 2)
	rows, err := w.s.DB.Query(`SELECT d.name, m.id, a.host FROM cert_alerts a JOIN monitors m ON m.id = a.monitor_id JOIN domains d ON d.id = m.domain_id
		WHERE d.name LIKE '%certs-db.example' AND a.level = 'warn' ORDER BY d.name`)
	w.must(err)
	defer rows.Close()
	type alert struct {
		domain string
		id     model.ID
		host   string
	}
	var got []alert
	for rows.Next() {
		var a alert
		w.must(rows.Scan(&a.domain, &a.id, &a.host))
		got = append(got, a)
	}
	want := []alert{
		// L'URL qui porte l'alerte : celle dont l'adresse présente le certificat, avant celle qui n'y arrive que par une redirection.
		{"certs-db.example", second.ID, "[2001:db8::1]:8443, certs-db.example, www.certs-db.example, www.certs-db.example:8443"},
		{"espace.certs-db.example", mine.ID, "espace.certs-db.example"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("alertes :\n%+v\nattendu :\n%+v", got, want)
	}

	// Une autorité qui change suit la même règle : une alerte par domaine et par certificat.
	for _, m := range []model.Monitor{first, www} {
		w.must(w.s.AddCertChangeAlert(w.ctx, m.ID, "certs-db.example", c.NotAfter, "Autorité A → Autorité B"))
	}
	var n int
	w.must(w.s.DB.QueryRow(`SELECT count(*) FROM cert_alerts a JOIN monitors m ON m.id = a.monitor_id WHERE m.domain_id = $1 AND a.level = 'changed'`,
		first.DomainID).Scan(&n))
	if n != 1 {
		t.Errorf("%d alertes de changement d'autorité pour un même certificat", n)
	}
}

// L'alerte d'un certificat encore en service n'est pas purgée : elle repartirait. Le seuil orange va jusqu'à un an.
func TestCertAlertOutlivesThePurgeWhileInService(t *testing.T) {
	w := newCertWorld(t)
	m := w.url("https://certs-db.example/")
	insert := func(days int) (id model.ID) {
		w.must(w.s.DB.QueryRow(`INSERT INTO cert_alerts (monitor_id, not_after, level, created_at, notified_at)
			VALUES ($1, $2, 'warn', now() - interval '100 days', now()) RETURNING id`, m.ID, w.now.AddDate(0, 0, days)).Scan(&id))
		return id
	}
	inService, over := insert(60), insert(-10)
	w.must(w.s.PurgeCertAlerts(w.ctx))
	left := func(id model.ID) (n int) {
		w.must(w.s.DB.QueryRow(`SELECT count(*) FROM cert_alerts WHERE id = $1`, id).Scan(&n))
		return n
	}
	if left(inService) != 1 || left(over) != 0 {
		t.Errorf("certificat en service gardé : %d (attendu 1), certificat fini gardé : %d (attendu 0)", left(inService), left(over))
	}
}
