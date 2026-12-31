package probe

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"monitoring/internal/model"
	"monitoring/internal/proxy"
)

// leafFor : un certificat autosigné pour ce nom, valable encore `days` jours.
func leafFor(t *testing.T, name string, days int) *tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	serial, _ := rand.Int(rand.Reader, big.NewInt(1<<62))
	tpl := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: name, Organization: []string{"Autorité de " + name}},
		DNSNames: []string{name}, NotBefore: time.Now().AddDate(0, 0, -60), NotAfter: time.Now().AddDate(0, 0, days),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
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

// certHosts : un serveur https qui répond pour plusieurs noms, chacun avec son certificat. route : où redirige « hôte/chemin ».
type certHosts struct {
	port   string
	certs  map[string]*tls.Certificate
	route  map[string]string
	shakes atomic.Int32
}

func newCertHosts(t *testing.T, days map[string]int) *certHosts {
	t.Helper()
	s := &certHosts{certs: map[string]*tls.Certificate{}, route: map[string]string{}}
	names := map[string]dnsAnswer{}
	for n, d := range days {
		s.certs[n], names[n] = leafFor(t, n, d), dnsAnswer{v4: "127.0.0.1"}
	}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		if to := s.route[host+r.URL.Path]; to != "" {
			http.Redirect(w, r, to, http.StatusFound)
		}
	}))
	srv.Config.ErrorLog = log.New(io.Discard, "", 0)
	srv.TLS = &tls.Config{GetCertificate: func(h *tls.ClientHelloInfo) (*tls.Certificate, error) {
		s.shakes.Add(1)
		if c := s.certs[h.ServerName]; c != nil {
			return c, nil
		}
		return nil, fmt.Errorf("nom inattendu : %s", h.ServerName)
	}}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	_, s.port, _ = net.SplitHostPort(srv.Listener.Addr().String())
	simulDNS(t, names)
	return s
}

func (s *certHosts) at(name, path string) string { return "https://" + name + ":" + s.port + path }

// met : ce que la mesure dit avoir rencontré, « étape hôte:port nom », le nom étant celui du certificat dont l'empreinte est rendue, suivi
// de « refusé » quand la vérification n'en a pas voulu.
func (s *certHosts) met(t *testing.T, c model.Check) []string {
	t.Helper()
	var out []string
	for _, d := range c.Certs {
		name := "?"
		for n, x := range s.certs {
			if Fingerprint(x.Leaf) == d.SHA256 {
				name = n
				if !d.NotAfter.Equal(x.Leaf.NotAfter) || d.Issuer != "Autorité de "+n {
					t.Errorf("certificat de %s : fin %v, émetteur %q", n, d.NotAfter, d.Issuer)
				}
			}
		}
		line := fmt.Sprintf("%d %s:%s %s", d.Step, d.Host, d.Port, name)
		if d.Refused {
			line += " refusé"
		}
		out = append(out, line)
	}
	return out
}

// Chaque destination https du parcours donne son certificat, sans une négociation de plus que les requêtes de la mesure.
func TestEveryHTTPSDestinationGivesItsCertificate(t *testing.T) {
	s := newCertHosts(t, map[string]int{"a.test": 80, "b.test": 60, "c.test": 40, "vieux.test": -2})
	port := s.port
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, s.at("b.test", "/"), http.StatusMovedPermanently)
	}))
	defer plain.Close()
	_, plainPort, _ := net.SplitHostPort(plain.Listener.Addr().String())
	s.route["a.test/deux"] = s.at("b.test", "/suite")
	s.route["b.test/suite"] = s.at("c.test", "/")
	s.route["a.test/soi"] = "/suite"
	s.route["a.test/suite"] = s.at("A.test", "/fin")
	s.route["a.test/vieux"] = s.at("vieux.test", "/")
	s.route["a.test/perdu"] = "https://inconnu.test/"
	for _, tc := range []struct {
		name, url string
		strict    bool // le certificat est vérifié
		imposed   bool // l'IP est imposée
		noFollow  bool
		want      []string
		requests  int32
	}{
		{name: "une adresse", url: s.at("a.test", "/"), want: []string{"1 a.test:" + port + " a.test"}, requests: 1},
		{name: "trois sites", url: s.at("a.test", "/deux"), requests: 3,
			want: []string{"1 a.test:" + port + " a.test", "2 b.test:" + port + " b.test", "3 c.test:" + port + " c.test"}},
		{name: "départ en http", url: "http://a.test:" + plainPort + "/", want: []string{"2 b.test:" + port + " b.test"}, requests: 1},
		{name: "le même hôte trois fois", url: s.at("a.test", "/soi"), want: []string{"1 a.test:" + port + " a.test"}, requests: 3},
		{name: "IP imposée", url: s.at("a.test", "/deux"), imposed: true, requests: 3,
			want: []string{"1 a.test:" + port + " a.test", "2 b.test:" + port + " b.test", "3 c.test:" + port + " c.test"}},
		{name: "redirection non suivie", url: s.at("a.test", "/deux"), noFollow: true, want: []string{"1 a.test:" + port + " a.test"}, requests: 1},
		{name: "certificat expiré, accepté", url: s.at("a.test", "/vieux"), requests: 2,
			want: []string{"1 a.test:" + port + " a.test", "2 vieux.test:" + port + " vieux.test"}},
		{name: "certificat refusé", url: s.at("vieux.test", "/"), strict: true, want: []string{"1 vieux.test:" + port + " vieux.test refusé"}, requests: 1},
		{name: "destination introuvable", url: s.at("a.test", "/perdu"), want: []string{"1 a.test:" + port + " a.test"}, requests: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := monitor(tc.url)
			m.InsecureTLS, m.FollowRedirects = !tc.strict, !tc.noFollow
			if tc.imposed {
				m.TargetIP = "127.0.0.1"
			}
			before := s.shakes.Load()
			c := Run(context.Background(), m)
			if got := s.met(t, c); !slices.Equal(got, tc.want) {
				t.Errorf("destinations %q, attendu %q (%s)", got, tc.want, c.Error)
			}
			if n := s.shakes.Load() - before; n != tc.requests {
				t.Errorf("%d négociations TLS, attendu %d", n, tc.requests)
			}
			if tc.strict && c.TLSExpiry != nil {
				t.Errorf("tls_expiry d'une négociation refusée : %v", c.TLSExpiry)
			}
		})
	}
}

// Derrière un proxy en https, la première négociation est la sienne : son certificat, proche de sa fin, n'est pas celui du site.
func TestProxyCertificateIsNotADestination(t *testing.T) {
	s := newCertHosts(t, map[string]int{"depart.example": 80, "arrivee.example": 60, "proxy.example": 2})
	s.route["depart.example/"] = "https://arrivee.example/"
	raw, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ln := tls.NewListener(raw, &tls.Config{Certificates: []tls.Certificate{*s.certs["proxy.example"]}})
	addr, connects := serveConnectProxy(t, ln, "127.0.0.1:"+s.port, 0, "", "")
	u, err := proxy.Parse("https://" + addr)
	if err != nil {
		t.Fatal(err)
	}
	proxy.Set(&proxy.Config{Enabled: true, URL: u})
	t.Cleanup(func() { proxy.Set(nil) })

	m := monitor("https://depart.example/")
	m.InsecureTLS, m.FollowRedirects = true, true
	c := Run(context.Background(), m)
	if !c.Success || connects.Load() != 2 {
		t.Fatalf("deux tunnels et une réponse attendus : %+v (CONNECT reçus : %d)", c, connects.Load())
	}
	if got, want := s.met(t, c), []string{"1 depart.example:443 depart.example", "2 arrivee.example:443 arrivee.example"}; !slices.Equal(got, want) {
		t.Errorf("destinations %q, attendu %q", got, want)
	}

	// L'inspection passe par le même proxy et décrit le certificat du site.
	r := InspectTLS(context.Background(), m)
	if r.Error != "" || !r.ViaProxy || len(r.Chain) != 1 || r.Chain[0].Subject != "depart.example" {
		t.Errorf("inspection à travers le proxy : %+v", r)
	}

	// Un certificat de proxy refusé : la phase proxy est en cause, et aucune destination n'est rencontrée.
	m.InsecureTLS = false
	c = Run(context.Background(), m)
	if c.Success || !strings.Contains(c.Error, "proxy") || len(c.Certs) != 0 {
		t.Errorf("proxy refusé : %+v, destinations %q", c.Error, s.met(t, c))
	}
}
