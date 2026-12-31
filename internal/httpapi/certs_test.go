package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/mail"
	"monitoring/internal/model"
)

type certAPI struct {
	scopeAPI
	now time.Time
}

func newCertAPI(t *testing.T) *certAPI {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL non défini (PostgreSQL requis)")
	}
	conn, err := db.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if err := model.UseIDKey([]byte("une-clé-de-test-assez-longue")); err != nil {
		t.Fatal(err)
	}
	clean := func() {
		conn.Exec(`DELETE FROM domains WHERE name LIKE 'certs-api%' OR name = '127.0.0.1'`)
		conn.Exec(`DELETE FROM tls_reports WHERE host LIKE '%certs-api%'`)
	}
	clean()
	t.Cleanup(func() { clean(); conn.Close() })
	store := db.NewStore(conn)
	return &certAPI{scopeAPI{t: t, store: store, srv: New(store, "k", "", mail.Config{})}, time.Now().UTC().Truncate(time.Second)}
}

func (x *certAPI) must(err error) {
	x.t.Helper()
	if err != nil {
		x.t.Fatal(err)
	}
}

func (x *certAPI) add(address string, enabled bool) model.Monitor {
	x.t.Helper()
	m := model.Monitor{Name: address, URL: address, Enabled: enabled, AlertEnabled: true, FailureThreshold: 3, FollowRedirects: true, IntervalSeconds: 60}
	x.must(x.store.CreateMonitor(x.t.Context(), &m))
	got, err := x.store.GetMonitor(x.t.Context(), m.ID)
	x.must(err)
	return got
}

func (x *certAPI) end(days int) time.Time { return x.now.AddDate(0, 0, days) }

// met : la dernière mesure de m a rencontré ces destinations.
func (x *certAPI) met(m model.Monitor, certs ...model.DestCert) {
	x.t.Helper()
	x.must(x.store.SaveCerts(x.t.Context(), m, certs, x.now))
}

func (x *certAPI) cert(step int, host string, days int) model.DestCert {
	return model.DestCert{Step: step, Host: host, Port: "443", Issuer: "Autorité A", NotAfter: x.end(days), SHA256: strings.ToUpper(host)}
}

// inspect enregistre l'inspection d'un hôte : son certificat, et une faiblesse s'il le faut.
func (x *certAPI) inspect(host string, days int, weak bool) {
	x.t.Helper()
	r := model.TLSReport{Host: host, Port: "443", CheckedAt: x.now, Version: "TLS 1.3", Accepted: []string{"TLS 1.3"}, Findings: []model.Finding{},
		Chain: []model.CertInfo{{Subject: host, Issuer: "Autorité A", NotAfter: x.end(days), SHA256: strings.ToUpper(host)}}}
	if weak {
		r.Findings = append(r.Findings, model.Finding{Code: model.FindTLS10, Level: "warn"})
	}
	_, err := x.store.SaveTLSReport(x.t.Context(), model.TLSKey{Host: host, Port: "443"}, r)
	x.must(err)
}

func pub(id model.ID) string { b, _ := json.Marshal(id); return strings.Trim(string(b), `"`) }

type tlsView struct {
	TLS *model.TLSSummary `json:"tls"`
}

// La synthèse donne la fin la plus proche de tout le parcours et l'hôte concerné ; les constats restent ceux de l'inspection.
func TestCertificateSummaryNamesTheNearestExpiry(t *testing.T) {
	x := newCertAPI(t)
	const own, sso = "certs-api.example", "sso.certs-api.example"
	m := x.add("https://"+own+"/", true)
	same := x.add("https://"+own+"/page", true)
	plain := x.add("http://"+own+"/", true)
	paused := x.add("https://"+own+"/pause", false)
	x.inspect(own, 80, true)

	one := func(m model.Monitor) *model.TLSSummary {
		t.Helper()
		var v tlsView
		x.call("GET", "/api/monitors/"+pub(m.ID), "", &v)
		return v.TLS
	}
	check := func(when string, got *model.TLSSummary, worst, host string, findings, hosts int, end time.Time) {
		t.Helper()
		if got == nil || got.Worst != worst || got.Host != host || got.Findings != findings || got.Hosts != hosts || got.NotAfter == nil || !got.NotAfter.Equal(end) {
			t.Errorf("%s : %+v, attendu %s, %s, %d constat(s), %d hôte(s), fin %s", when, got, worst, host, findings, hosts, end)
		}
	}
	type domain struct {
		ID     model.ID   `json:"id"`
		Expiry *time.Time `json:"tls_expiry"`
		tlsView
	}
	// Avant la première mesure : l'inspection seule. Une adresse en http n'en a pas.
	check("inspection seule", one(m), "warn", own, 1, 1, x.end(80))
	if got := one(plain); got != nil {
		t.Errorf("adresse en http sans destination connue : %+v", got)
	}

	x.met(m, x.cert(1, own, 80), x.cert(2, sso, 5))
	x.met(same, x.cert(1, own, 80))
	x.met(plain, x.cert(2, own, 80))
	x.met(paused, x.cert(1, own, 80), x.cert(2, "ancien.certs-api.example", 1))
	check("destination d'une redirection", one(m), "warn", sso, 1, 1, x.end(5))
	check("adresse en http qui redirige", one(plain), "", own, 0, 0, x.end(80))

	// Un certificat que les mesures refusent, même loin de sa fin, met la synthèse en défaut.
	refused := x.cert(2, sso, 70)
	refused.Refused = true
	x.met(same, x.cert(1, own, 80), refused)
	check("certificat refusé à une étape", one(same), "crit", sso, 1, 1, x.end(70))
	// Son hôte est aussi celui d'une URL sans défaut : le domaine est en défaut quand même, et ses constats ne comptent qu'une fois.
	var broken domain
	x.call("GET", "/api/domains/"+pub(m.DomainID), "", &broken)
	check("domaine dont une URL a un certificat refusé", broken.TLS, "crit", sso, 1, 1, x.end(5))
	x.met(same, x.cert(2, sso, 95))

	// Certificat renouvelé depuis l'inspection : celui que voient les mesures fait foi.
	x.met(same, x.cert(1, own, 90))
	check("certificat renouvelé", one(same), "warn", own, 1, 1, x.end(90))

	// La liste des URL et le domaine disent la même chose ; l'URL en pause ne compte pas pour son domaine.
	var list []struct {
		ID model.ID `json:"id"`
		tlsView
	}
	x.call("GET", "/api/monitors?domain_id="+pub(m.DomainID), "", &list)
	for _, v := range list {
		if v.ID == m.ID {
			check("liste des URL", v.TLS, "warn", sso, 1, 1, x.end(5))
		}
	}
	if len(list) != 4 {
		t.Errorf("%d URL dans la liste", len(list))
	}
	var d domain
	x.call("GET", "/api/domains/"+pub(m.DomainID), "", &d)
	check("page du domaine", d.TLS, "warn", sso, 1, 1, x.end(5))
	var all []domain
	x.call("GET", "/api/domains", "", &all)
	i := slices.IndexFunc(all, func(d domain) bool { return d.ID == m.DomainID })
	if i < 0 {
		t.Fatal("domaine absent de la liste")
	}
	check("liste des domaines", all[i].TLS, "warn", sso, 1, 1, x.end(5))
	for _, got := range []*time.Time{d.Expiry, all[i].Expiry} {
		if got == nil || !got.Equal(x.end(5)) {
			t.Errorf("tls_expiry du domaine : %v", got)
		}
	}
}

// La fenêtre du certificat : chaque destination https du domaine, une fois, avec les URL qui la rencontrent. Une destination de
// redirection se reconnaît, et ne montre que le certificat relevé par les contrôles.
func TestCertificateDetailListsEveryDestination(t *testing.T) {
	x := newCertAPI(t)
	const own, www, sso, far = "certs-api.example", "www.certs-api.example", "sso.certs-api.example", "certs-api-loin.example"
	a := x.add("https://"+own+"/", true)
	b := x.add("https://"+www+"/", true)
	c := x.add("http://"+own+"/", true)
	other := x.add("https://"+far+"/", true) // un autre domaine, déjà inspecté
	x.inspect(own, 80, false)
	x.inspect(far, 70, true)
	x.met(a, x.cert(1, own, 80), x.cert(2, www, 60), x.cert(3, sso, 5))
	x.met(b, x.cert(1, www, 60))
	x.met(c, x.cert(2, own, 80), x.cert(3, far, 70))

	type entry struct {
		Host        string            `json:"host"`
		Redirect    bool              `json:"redirect"`
		Certificate *model.DestCert   `json:"certificate"`
		Monitors    []model.URLRef    `json:"monitors"`
		Report      *model.TLSReport  `json:"report"`
		Changes     []model.TLSChange `json:"changes"`
	}
	var got []entry
	x.call("GET", "/api/domains/"+pub(a.DomainID)+"/tls", "", &got)
	type line struct {
		host               string
		redirect, reported bool
		urls               int
		days               int
	}
	var lines []line
	for _, e := range got {
		l := line{host: e.Host, redirect: e.Redirect, reported: e.Report != nil, urls: len(e.Monitors)}
		if e.Certificate != nil {
			l.days = int(e.Certificate.NotAfter.Sub(x.now).Hours() / 24)
		}
		if e.Changes == nil {
			t.Errorf("%s : changes absent", e.Host)
		}
		lines = append(lines, l)
	}
	// L'inspection de far n'apparaît que dans son domaine : celui-ci est peut-être privé, et elle dirait qu'il surveille cet hôte.
	want := []line{{own, false, true, 2, 80}, {www, false, false, 2, 60}, {sso, true, false, 1, 5}, {far, true, false, 1, 70}}
	if !slices.Equal(lines, want) {
		t.Errorf("destinations du domaine :\n%+v\nattendu :\n%+v", lines, want)
	}
	var there []entry
	x.call("GET", "/api/domains/"+pub(other.DomainID)+"/tls", "", &there)
	if len(there) != 1 || there[0].Report == nil || there[0].Redirect {
		t.Errorf("domaine qui surveille %s : %+v", far, there)
	}
	// Deux URL voient deux certificats au même hôte : le plus récemment vu fait foi, dans un sens comme dans l'autre.
	for _, tc := range []struct {
		first, second model.Monitor
		days          int
	}{{a, b, 61}, {b, a, 62}} {
		x.now = x.now.Add(time.Minute)
		x.met(tc.first, x.cert(2, www, 30))
		x.now = x.now.Add(time.Minute)
		x.met(tc.second, x.cert(2, www, tc.days))
		var again []entry
		x.call("GET", "/api/domains/"+pub(a.DomainID)+"/tls", "", &again)
		if c := again[1].Certificate; c == nil || !c.NotAfter.Equal(x.end(tc.days)) {
			t.Errorf("certificat le plus récent de %s : %+v, attendu une fin dans %d jours", www, c, tc.days)
		}
	}

	var one struct {
		Report       *model.TLSReport `json:"report"`
		Destinations []model.DestCert `json:"destinations"`
	}
	x.call("GET", "/api/monitors/"+pub(a.ID)+"/tls", "", &one)
	var hosts []string
	for _, d := range one.Destinations {
		hosts = append(hosts, d.Host)
	}
	if one.Report == nil || !slices.Equal(hosts, []string{own, www, sso}) {
		t.Errorf("destinations de l'URL : %q, inspection %v", hosts, one.Report != nil)
	}
	d := x.add("https://certs-api-neuve.example/", true)
	if _, body := x.raw("GET", "/api/monitors/"+pub(d.ID)+"/tls", ""); !strings.Contains(body, `"destinations":[]`) {
		t.Errorf("URL jamais mesurée : %s", body)
	}
}

// « Interroger maintenant » montre un certificat renouvelé sans attendre le contrôle suivant.
func TestPollNowKeepsTheCertificate(t *testing.T) {
	x := newCertAPI(t)
	site := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer site.Close()
	m := x.add(site.URL+"/", true)
	m.InsecureTLS = true
	x.must(x.store.UpdateMonitor(t.Context(), &m))
	x.call("POST", "/api/monitors/"+pub(m.ID)+"/poll", "", nil)
	var v tlsView
	x.call("GET", "/api/monitors/"+pub(m.ID), "", &v)
	if v.TLS == nil || v.TLS.NotAfter == nil || !v.TLS.NotAfter.Equal(site.Certificate().NotAfter) || !strings.HasPrefix(v.TLS.Host, "127.0.0.1:") {
		t.Errorf("synthèse après « Interroger maintenant » : %+v", v.TLS)
	}
}
