package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"monitoring/internal/channel"
	"monitoring/internal/db"
	"monitoring/internal/mail"
	"monitoring/internal/mail/mailtest"
	"monitoring/internal/model"
	"monitoring/internal/probe"
	"monitoring/internal/secrets"
)

// Certificats des destinations https d'un parcours, de la connexion au mail. Les sites sont de vrais serveurs TLS de cette machine,
// chacun avec son nom et son certificat ; les attendus viennent des certificats fabriqués ici, pas du code.

const day = 24 * time.Hour

// certOf : un certificat neuf pour ces noms, émis par org, qui prend fin dans left.
func certOf(t *testing.T, org string, left time.Duration, names ...string) *tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	serial, _ := rand.Int(rand.Reader, big.NewInt(1<<62))
	now := time.Now()
	tpl := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: names[0], Organization: []string{org}}, DNSNames: names,
		NotBefore: now.Add(-60 * day), NotAfter: now.Add(left), KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return &tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf}
}

// certSite : un site https. serve donne le certificat de chaque négociation, dans l'ordre où elles arrivent (compté à partir de 0).
type certSite struct {
	name, port string
	serve      atomic.Pointer[func(n int) *tls.Certificate]
	shakes     atomic.Int32
}

func (s *certSite) always(c *tls.Certificate) {
	f := func(int) *tls.Certificate { return c }
	s.serve.Store(&f)
}

func (s *certSite) url() string { return "https://" + s.name + ":" + s.port + "/" }

// newCertSite lance le site name. next : où il redirige ("" : il répond 200).
func newCertSite(t *testing.T, name string, c *tls.Certificate, next string) *certSite {
	t.Helper()
	s := &certSite{name: name}
	s.always(c)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if next != "" {
			http.Redirect(w, r, next, http.StatusFound)
			return
		}
		w.Write([]byte("ok"))
	}))
	srv.Config.ErrorLog = slogDiscard()
	srv.TLS = &tls.Config{GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
		return (*s.serve.Load())(int(s.shakes.Add(1)) - 1), nil
	}}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	s.port = u.Port()
	return s
}

type certWorld struct {
	t     *testing.T
	store *db.Store
	s     *Scheduler
	ctx   context.Context
	mails *mailtest.Server
	cfg   mail.Config
}

// newCertWorld : une base sans trace de ces noms, un serveur DNS qui les situe tous sur cette machine, une abonnée à tous les domaines.
func newCertWorld(t *testing.T, names ...string) *certWorld {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL non défini (PostgreSQL requis)")
	}
	conn, err := db.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	store := db.NewStore(conn)
	ctx := context.Background()
	old, had, _ := store.Setting(ctx, "alerts")
	clean := func() {
		conn.Exec(`DELETE FROM domains WHERE name = ANY($1)`, names)
		conn.Exec(`DELETE FROM tls_reports WHERE host = ANY($1)`, names)
		conn.Exec(`DELETE FROM tls_changes WHERE host = ANY($1)`, names)
		conn.Exec(`DELETE FROM subscribers WHERE email LIKE '%@certif.example'`)
	}
	clean()
	dns := probe.DNSAddr()
	probe.SetDNSServer(nxDomain(t, names...))
	t.Cleanup(func() {
		probe.SetDNSServer(dns)
		clean()
		if had {
			store.SetSetting(ctx, "alerts", old)
		} else {
			store.ResetAlertGlobals(ctx)
		}
		conn.Close()
	})
	res, err := store.Subscribe(ctx, "ana@certif.example", 0, true, mail.Token())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.ConfirmSubscriber(ctx, res.Subscriber.Token); err != nil {
		t.Fatal(err)
	}
	srv := mailtest.Start(t)
	w := &certWorld{t: t, store: store, s: NewScheduler(store, time.Second), ctx: ctx, mails: srv,
		cfg: mail.Config{Host: srv.Host, Port: srv.Port, From: "n@certif.example", FromName: "ntwrkperf", PublicURL: "https://suivi.example", Location: time.UTC}}
	w.thresholds(30, 7)
	return w
}

func (w *certWorld) must(err error) {
	w.t.Helper()
	if err != nil {
		w.t.Fatal(err)
	}
}

// thresholds règle les deux seuils d'alerte, en jours.
func (w *certWorld) thresholds(warn, crit int) {
	w.t.Helper()
	g := model.DefaultAlertGlobals()
	g.CertWarnDays, g.CertCritDays, g.NetworkGuard = warn, crit, false
	w.must(w.store.SetAlertGlobals(w.ctx, g))
	w.s.syncAlerts(w.ctx)
}

// watch crée une URL surveillée qui suit les redirections et accepte les certificats de ces essais (autosignés).
func (w *certWorld) watch(address string, set ...func(*model.Monitor)) model.Monitor {
	w.t.Helper()
	m := model.Monitor{Name: address, URL: address, Enabled: true, AlertEnabled: true, FailureThreshold: 3, FollowRedirects: true,
		InsecureTLS: true, IntervalSeconds: 60, TimeoutSeconds: 5}
	for _, f := range set {
		f(&m)
	}
	w.must(w.store.CreateMonitor(w.ctx, &m))
	m, err := w.store.GetMonitor(w.ctx, m.ID)
	w.must(err)
	return m
}

// mail fait passer l'envoi des alertes et renvoie les mails nouveaux.
func (w *certWorld) mail() []string {
	w.t.Helper()
	before := len(w.mails.Messages())
	w.must(notifyOnce(w.ctx, w.store, w.cfg))
	var out []string
	for _, m := range w.mails.Messages()[before:] {
		out = append(out, m.Body())
	}
	return out
}

func (w *certWorld) inspected(m model.Monitor) db.MonitorTLS {
	w.t.Helper()
	got, err := w.store.MonitorTLS(w.ctx, m)
	w.must(err)
	if got.Report == nil || len(got.Report.Chain) == 0 {
		w.t.Fatalf("inspection absente : %+v", got)
	}
	return got
}

// Un contrôle qui voit un autre certificat fait refaire l'inspection au passage suivant, sans attendre celle du lendemain, et une
// seule fois. L'état lu dans la base au début du passage effaçait la demande : elle n'était jamais suivie d'effet.
func TestChangedCertificateIsInspectedAgain(t *testing.T) {
	const name = "renouvele.certif.example"
	w := newCertWorld(t, name)
	first, second := certOf(t, "Autorité A", 80*day, name), certOf(t, "Autorité A", 90*day, name)
	site := newCertSite(t, name, first, "")
	m := w.watch(site.url())
	now := time.Now()

	w.s.check(w.ctx, m)
	tlsOnce(w.ctx, w.store, w.s.tls, now)
	if got := w.inspected(m); got.Report.Chain[0].SHA256 != probe.Fingerprint(first.Leaf) {
		t.Fatalf("première inspection : %+v", got.Report.Chain[0])
	}
	quiet := func(when string, at time.Time) {
		t.Helper()
		w.s.check(w.ctx, m)
		n := site.shakes.Load()
		tlsOnce(w.ctx, w.store, w.s.tls, at)
		if d := site.shakes.Load() - n; d != 0 {
			t.Errorf("%s : %d négociation(s) de trop, l'inspection n'avait pas à être refaite", when, d)
		}
	}
	quiet("même certificat", now.Add(5*time.Minute))

	site.always(second)
	w.s.check(w.ctx, m)
	tlsOnce(w.ctx, w.store, w.s.tls, now.Add(10*time.Minute))
	got := w.inspected(m)
	if got.Report.Chain[0].SHA256 != probe.Fingerprint(second.Leaf) {
		t.Fatalf("certificat changé depuis 10 min : l'inspection montre toujours celui qui prend fin le %s", got.Report.Chain[0].NotAfter)
	}
	if len(got.Changes) != 1 {
		t.Errorf("changements notés : %+v", got.Changes)
	}
	quiet("nouveau certificat déjà inspecté", now.Add(15*time.Minute))
}

// Un renouvellement en série (la même autorité, le même jour) : tous les hôtes changés passent d'un coup, avant ceux du jour.
func TestManyChangedCertificatesAreInspectedInOnePass(t *testing.T) {
	const n = tlsBatch + 2
	names := make([]string, n)
	for i := range names {
		names[i] = fmt.Sprintf("site%d.certif.example", i)
	}
	w := newCertWorld(t, names...)
	sites, urls := make([]*certSite, n), make([]model.Monitor, n)
	for i, name := range names {
		sites[i] = newCertSite(t, name, certOf(t, "Autorité A", 80*day, name), "")
		urls[i] = w.watch(sites[i].url())
	}
	now := time.Now()
	for range 2 { // tlsBatch premières inspections par passage
		tlsOnce(w.ctx, w.store, w.s.tls, now)
	}
	for i, name := range names {
		sites[i].always(certOf(t, "Autorité A", 90*day, name))
		w.s.check(w.ctx, urls[i])
	}
	tlsOnce(w.ctx, w.store, w.s.tls, now.Add(time.Minute))
	for _, m := range urls {
		if got := w.inspected(m); len(got.Changes) != 1 {
			t.Errorf("%s : %d changement(s) noté(s)", m.URL, len(got.Changes))
		}
	}
}

// Un certificat qui ne change pas ne se réécrit qu'une fois par heure ; ce qui change s'écrit aussitôt.
func TestCertificatesAreWrittenOnlyWhenNeeded(t *testing.T) {
	const name = "ecriture.certif.example"
	w := newCertWorld(t, name)
	m := w.watch("https://" + name + "/")
	now := time.Now().Truncate(time.Second)
	c := model.DestCert{Step: 1, Host: name, Port: "443", Issuer: "Autorité A", NotAfter: now.Add(80 * day), SHA256: "A1"}
	same := func() {}
	for _, tc := range []struct {
		name    string
		after   time.Duration
		change  func()
		written bool
	}{
		{"première mesure", 0, same, true},
		{"une minute après", time.Minute, same, false},
		{"presque une heure après", 59 * time.Minute, same, false},
		{"une heure après", time.Hour, same, true},
		{"refusé", 61 * time.Minute, func() { c.Refused = true }, true},
		{"accepté de nouveau", 62 * time.Minute, func() { c.Refused = false }, true},
		{"à une autre étape", 63 * time.Minute, func() { c.Step = 2 }, true},
		{"un autre certificat", 64 * time.Minute, func() { c.SHA256 = "A2" }, true},
		{"le même", 65 * time.Minute, same, false},
	} {
		tc.change()
		at := now.Add(tc.after)
		if !w.s.keepCerts(w.ctx, m, []model.DestCert{c}, at) {
			t.Fatalf("%s : non enregistré", tc.name)
		}
		all, err := w.store.MonitorCerts(w.ctx, []model.ID{m.ID})
		w.must(err)
		if len(all[m.ID]) != 1 {
			t.Fatalf("%s : %+v", tc.name, all[m.ID])
		}
		got := all[m.ID][0]
		if got.SeenAt.Equal(at) != tc.written {
			t.Errorf("%s : écrit %v, attendu %v", tc.name, !tc.written, tc.written)
		}
		if got.SHA256 != c.SHA256 || got.Step != c.Step || got.Refused != c.Refused {
			t.Errorf("%s : la base a %+v", tc.name, got)
		}
	}
}

// Entre deux passages, un certificat qui ne change pas laisse la base tranquille : elle n'est ni écrite, ni nettoyée à chaque mesure.
func TestUnchangedCertificateLeavesTheDatabaseAlone(t *testing.T) {
	const name, former = "calme.certif.example", "ancien.certif.example"
	w := newCertWorld(t, name)
	m := w.watch("https://" + name + "/")
	now := time.Now().Truncate(time.Second)
	met := []model.DestCert{{Step: 1, Host: name, Port: "443", NotAfter: now.Add(80 * day), SHA256: "A1"}}
	w.s.keepCerts(w.ctx, m, met, now)
	w.must(w.store.SaveCerts(w.ctx, m, []model.DestCert{{Step: 2, Host: former, Port: "443", NotAfter: now.Add(80 * day), SHA256: "B1"}}, now.Add(-30*time.Hour)))
	for _, tc := range []struct {
		after time.Duration
		left  int
	}{{time.Minute, 2}, {59 * time.Minute, 2}, {time.Hour, 1}} {
		w.s.keepCerts(w.ctx, m, met, now.Add(tc.after))
		all, err := w.store.MonitorCerts(w.ctx, []model.ID{m.ID})
		w.must(err)
		if len(all[m.ID]) != tc.left {
			t.Errorf("%s après : %d destination(s), %d attendue(s)", tc.after, len(all[m.ID]), tc.left)
		}
	}
}

// Une destination que les contrôles ne rencontrent plus est oubliée après 24 heures, même s'ils n'en rencontrent plus aucune : le site
// ne redirige plus vers https, ou ne répond plus.
func TestDestinationsNoLongerMetAreForgotten(t *testing.T) {
	const name = "oubli.certif.example"
	w := newCertWorld(t, name)
	now := time.Now().Truncate(time.Second)
	for _, restarted := range []bool{false, true} {
		m := w.watch(fmt.Sprintf("http://%s/%v", name, restarted))
		w.s.keepCerts(w.ctx, m, []model.DestCert{{Step: 2, Host: name, Port: "443", NotAfter: now.Add(80 * day), SHA256: "A1"}}, now)
		if restarted {
			w.s = NewScheduler(w.store, time.Second)
		}
		for _, tc := range []struct {
			after time.Duration
			left  int
		}{{time.Hour, 1}, {24 * time.Hour, 1}, {25*time.Hour + time.Minute, 0}} {
			w.s.keepCerts(w.ctx, m, nil, now.Add(tc.after))
			all, err := w.store.MonitorCerts(w.ctx, []model.ID{m.ID})
			w.must(err)
			if len(all[m.ID]) != tc.left {
				t.Errorf("service redémarré %v, %s après : %d destination(s), %d attendue(s)", restarted, tc.after, len(all[m.ID]), tc.left)
			}
		}
	}
}

// Une URL qui redirige vers un autre site voit un autre certificat à chaque contrôle : ce n'est pas un changement.
func TestRedirectToAnotherSiteIsNotACertificateChange(t *testing.T) {
	const from, to = "depart.certif.example", "arrivee.certif.example"
	w := newCertWorld(t, from, to)
	dest := newCertSite(t, to, certOf(t, "Autorité B", 60*day, to), "")
	site := newCertSite(t, from, certOf(t, "Autorité A", 80*day, from), dest.url())
	m := w.watch(site.url())
	w.s.check(w.ctx, m)
	tlsOnce(w.ctx, w.store, w.s.tls, time.Now())

	j := captureJournal(t, "trace")
	for range 3 {
		w.s.check(w.ctx, m)
	}
	if n := strings.Count(j.files(), "tls.recheck_requested"); n != 0 {
		t.Errorf("%d demande(s) d'inspection en 3 contrôles, alors qu'aucun certificat n'a changé", n)
	}
	before := site.shakes.Load()
	tlsOnce(w.ctx, w.store, w.s.tls, time.Now().Add(5*time.Minute))
	if d := site.shakes.Load() - before; d != 0 {
		t.Errorf("%d négociation(s) de trop", d)
	}
}

// Chaque destination https d'un parcours donne son alerte, qu'elle soit au départ, au milieu ou à la fin.
func TestEveryDestinationOfThePathRaisesItsAlert(t *testing.T) {
	const a, b, c = "un.certif.example", "deux.certif.example", "trois.certif.example"
	for _, tc := range []struct {
		name  string
		left  [3]time.Duration
		hosts []string // les sites dont le certificat est sous un seuil
	}{
		{"la première", [3]time.Duration{5 * day, 80 * day, 80 * day}, []string{a}},
		{"une étape intermédiaire", [3]time.Duration{80 * day, 5 * day, 80 * day}, []string{b}},
		{"la dernière", [3]time.Duration{80 * day, 80 * day, 5 * day}, []string{c}},
		{"deux certificats à la fois", [3]time.Duration{20 * day, 80 * day, 5 * day}, []string{a, c}},
		{"aucune", [3]time.Duration{80 * day, 80 * day, 80 * day}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newCertWorld(t, a, b, c)
			last := newCertSite(t, c, certOf(t, "Autorité C", tc.left[2], c), "")
			middle := newCertSite(t, b, certOf(t, "Autorité B", tc.left[1], b), last.url())
			first := newCertSite(t, a, certOf(t, "Autorité A", tc.left[0], a), middle.url())
			m := w.watch(first.url())
			for range 2 {
				w.s.check(w.ctx, m)
			}
			got := w.mail()
			if len(tc.hosts) == 0 {
				if len(got) != 0 {
					t.Fatalf("aucun certificat sous un seuil, mais %d mail(s) : %s", len(got), got)
				}
				return
			}
			if len(got) != 1 {
				t.Fatalf("%d mail(s), 1 attendu", len(got))
			}
			if n := strings.Count(got[0], "Expire le "); n != len(tc.hosts) {
				t.Errorf("%d échéance(s) dans le mail, %d attendue(s) :\n%s", n, len(tc.hosts), got[0])
			}
			for _, h := range tc.hosts {
				if !strings.Contains(got[0], "Présenté par "+h+":") {
					t.Errorf("le mail ne nomme pas %s :\n%s", h, got[0])
				}
			}
			if again := w.mail(); len(again) != 0 {
				t.Errorf("%d mail(s) de plus au passage suivant", len(again))
			}
		})
	}
}

// Un certificat partagé ne s'annonce qu'une fois : ni par URL, ni par domaine l'un après l'autre.
func TestSharedCertificateIsAnnouncedOnce(t *testing.T) {
	const a, b = "partage.certif.example", "partage2.certif.example"
	w := newCertWorld(t, a, b)
	shared := certOf(t, "Autorité A", 20*day, a, b)
	one, two := newCertSite(t, a, shared, ""), newCertSite(t, b, shared, "")
	w.thresholds(10, 7) // le certificat est encore loin du seuil
	first, second, other := w.watch(one.url()), w.watch(one.url()+"page"), w.watch(two.url())
	all := []model.Monitor{first, second, other}
	for _, m := range all {
		w.s.check(w.ctx, m)
	}
	if got := w.mail(); len(got) != 0 {
		t.Fatalf("au-dessus du seuil : %d mail(s)", len(got))
	}

	// Il passe sous le seuil : les contrôles des trois URL s'en aperçoivent l'un après l'autre, comme en service.
	w.thresholds(30, 7)
	var got []string
	for _, m := range all {
		w.s.check(w.ctx, m)
		got = append(got, w.mail()...)
	}
	if len(got) != 1 {
		t.Fatalf("%d mails pour un même certificat, 1 attendu :\n%s", len(got), strings.Join(got, "\n=====\n"))
	}
	for _, d := range []string{a, b} {
		if n := strings.Count(got[0], "Certificat : "+d+"\n"); n != 1 {
			t.Errorf("domaine %s annoncé %d fois :\n%s", d, n, got[0])
		}
	}

	// Seuil rouge : une autre alerte, une fois elle aussi.
	w.thresholds(30, 25)
	got = nil
	for _, m := range all {
		w.s.check(w.ctx, m)
		got = append(got, w.mail()...)
	}
	if len(got) != 1 || !strings.Contains(got[0], "urgent") {
		t.Fatalf("seuil rouge : %d mail(s)\n%s", len(got), got)
	}
}

// Une alerte déjà envoyée par la version précédente (une par URL, sans hôte) ne repart pas après la mise à jour.
func TestAlertSentBeforeTheUpdateIsNotRepeated(t *testing.T) {
	const name = "avant.certif.example"
	w := newCertWorld(t, name)
	cert := certOf(t, "Autorité A", 20*day, name)
	site := newCertSite(t, name, cert, "")
	first, second := w.watch(site.url()), w.watch(site.url()+"page")
	_, err := w.store.DB.Exec(`INSERT INTO cert_alerts (monitor_id, not_after, level, notified_at) VALUES ($1, $2, 'warn', now())`,
		second.ID, cert.Leaf.NotAfter)
	w.must(err)
	w.s.check(w.ctx, first)
	w.s.check(w.ctx, second)
	if got := w.mail(); len(got) != 0 {
		t.Errorf("alerte déjà envoyée, répétée :\n%s", got[0])
	}
}

// L'alerte appartient au domaine, pas à l'URL qui la porte : supprimer cette URL, ou lui donner une adresse d'un autre domaine, ne la fait
// pas repartir pour les autres, même après un redémarrage du service de collecte.
func TestCertAlertSurvivesTheURLThatCarriesIt(t *testing.T) {
	const a, b = "porteur.certif.example", "ailleurs.certif.example"
	remove := func(w *certWorld, m model.Monitor, _ string) { w.must(w.store.DeleteMonitor(w.ctx, m.ID)) }
	rename := func(w *certWorld, m model.Monitor, _ string) {
		m.Name = "Accueil"
		w.must(w.store.UpdateMonitor(w.ctx, &m))
	}
	move := func(w *certWorld, m model.Monitor, to string) {
		m.URL = to
		w.must(w.store.UpdateMonitor(w.ctx, &m))
	}
	for _, tc := range []struct {
		name  string
		alone bool // aucune autre URL du domaine ne présente ce certificat
		leave func(w *certWorld, m model.Monitor, to string)
		mails int // les mails qui suivent
	}{
		{"supprimée", false, remove, 0},
		{"renommée", false, rename, 0},
		// Le domaine d'arrivée présente le même certificat et n'en a jamais été averti : son alerte à lui part.
		{"passée à un autre domaine", false, move, 1},
		{"seule, passée à un autre domaine", true, move, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newCertWorld(t, a, b)
			shared := certOf(t, "Autorité A", 20*day, a, b)
			one, two := newCertSite(t, a, shared, ""), newCertSite(t, b, shared, "")
			first := w.watch(one.url())
			w.s.check(w.ctx, first)
			if !tc.alone {
				w.s.check(w.ctx, w.watch(one.url()+"page"))
			}
			if got := w.mail(); len(got) != 1 {
				t.Fatalf("%d mail(s), 1 attendu", len(got))
			}
			tc.leave(w, first, two.url())

			w.s = NewScheduler(w.store, time.Second) // le service redémarre : il ne lui reste que la base
			w.s.syncAlerts(w.ctx)
			left, err := w.store.ListMonitors(w.ctx, 0, nil)
			w.must(err)
			for _, m := range left {
				if m.DomainID == first.DomainID || m.ID == first.ID {
					w.s.check(w.ctx, m)
				}
			}
			got := w.mail()
			if len(got) != tc.mails {
				t.Fatalf("%d mail(s) de plus, %d attendu(s) :\n%s", len(got), tc.mails, strings.Join(got, "\n=====\n"))
			}
			for _, body := range got {
				if strings.Contains(body, "Certificat : "+a+"\n") || !strings.Contains(body, "Certificat : "+b+"\n") {
					t.Errorf("le domaine %s a déjà eu son alerte, %s attend la sienne :\n%s", a, b, body)
				}
			}
		})
	}
}

// Une URL modifiée pendant un contrôle : ce contrôle n'enregistre rien, et le suivant note l'alerte.
func TestURLModifiedDuringACheckStillAlerts(t *testing.T) {
	const name = "modifiee.certif.example"
	w := newCertWorld(t, name)
	m := w.watch(newCertSite(t, name, certOf(t, "Autorité A", 20*day, name), "").url())
	stale := m
	m.Name = "Accueil"
	w.must(w.store.UpdateMonitor(w.ctx, &m))
	w.s.check(w.ctx, stale) // la mesure était partie avec les réglages d'avant
	if got := w.mail(); len(got) != 0 {
		t.Fatalf("un contrôle dépassé a donné %d mail(s)", len(got))
	}
	w.s.check(w.ctx, m)
	if got := w.mail(); len(got) != 1 {
		t.Errorf("%d mail(s) après le contrôle suivant, 1 attendu", len(got))
	}
}

// Un certificat refusé parce qu'il est expiré est celui qu'il faut identifier en premier : son alerte part, avec son hôte.
func TestExpiredCertificateIsIdentified(t *testing.T) {
	const from, to = "entree.certif.example", "expire.certif.example"
	w := newCertWorld(t, from, to)
	dest := newCertSite(t, to, certOf(t, "Autorité B", -2*day, to), "")
	plain := httptest.NewServer(http.RedirectHandler(dest.url(), http.StatusMovedPermanently))
	t.Cleanup(plain.Close)
	u, _ := url.Parse(plain.URL)
	m := w.watch("http://"+from+":"+u.Port()+"/", func(m *model.Monitor) { m.InsecureTLS = false })
	w.s.check(w.ctx, m)
	last, err := w.store.RecentChecks(w.ctx, []model.ID{m.ID}, 1)
	w.must(err)
	if c := last[m.ID]; len(c) != 1 || c[0].Success || !strings.Contains(c[0].Error, "expired") {
		t.Fatalf("le contrôle devait échouer sur le certificat expiré : %+v", c)
	}
	got := w.mail()
	if len(got) != 1 || !strings.Contains(got[0], "Présenté par "+to) || !strings.Contains(got[0], "A expiré le ") {
		t.Fatalf("mail du certificat expiré : %s", got)
	}
	var level string
	w.must(w.store.DB.QueryRow(`SELECT level FROM cert_alerts WHERE monitor_id = $1`, m.ID).Scan(&level))
	if level != "crit" {
		t.Errorf("un certificat expiré est au seuil rouge, pas %q", level)
	}
}

// Le webhook reçoit une entrée par certificat et par domaine, avec les hôtes qui le présentent ; Slack et les autres ont le texte du mail.
func TestChannelNamesTheHostsOfACertificate(t *testing.T) {
	const from, to = "source.certif.example", "cible.certif.example"
	w := newCertWorld(t, from, to)
	box, err := secrets.New("cle-de-test-pour-les-canaux")
	w.must(err)
	w.store.Secrets = box
	drop := func() { w.store.DB.Exec(`DELETE FROM channels WHERE name = 'test-certificats'`) }
	drop()
	t.Cleanup(drop)
	_, err = w.store.CreateChannel(w.ctx, db.ChannelInput{Name: "test-certificats", Kind: "webhook", Enabled: true, AllDomains: true,
		Config: channel.Config{URL: "https://certificats.example/h"}})
	w.must(err)

	orange, red := certOf(t, "Autorité A", 20*day, from), certOf(t, "Autorité B", 5*day, to)
	dest := newCertSite(t, to, red, "")
	site := newCertSite(t, from, orange, dest.url())
	first, second := w.watch(site.url()), w.watch(site.url()+"page")
	for _, m := range []model.Monitor{first, second} {
		w.s.check(w.ctx, m)
	}
	f := &fakeSend{got: map[string][]channel.Message{}, fail: map[string]bool{}}
	for range 2 {
		channelsOnce(w.ctx, w.store, w.cfg, f.send, map[model.ID]*retry{})
	}
	got := f.got["https://certificats.example/h"]
	if len(got) != 1 || got[0].Status != "certificate" {
		t.Fatalf("%d message(s), 1 attendu : %+v", len(got), got)
	}
	want := map[string]channel.Alert{
		from + ":" + site.port: {Level: "warn", ExpiresAt: &orange.Leaf.NotAfter},
		to + ":" + dest.port:   {Level: "crit", ExpiresAt: &red.Leaf.NotAfter},
	}
	if len(got[0].Alerts) != len(want) {
		t.Errorf("%d entrées pour deux certificats : %+v", len(got[0].Alerts), got[0].Alerts)
	}
	for _, a := range got[0].Alerts {
		x, ok := want[a.Host]
		if !ok || a.Event != "certificate" || a.Domain != from || a.URL != first.URL || a.Level != x.Level || !a.ExpiresAt.Equal(*x.ExpiresAt) {
			t.Errorf("entrée inattendue : %+v", a)
		}
	}
	for h := range want {
		if !strings.Contains(got[0].Text, "Présenté par "+h) {
			t.Errorf("le texte ne nomme pas %s :\n%s", h, got[0].Text)
		}
	}
}
