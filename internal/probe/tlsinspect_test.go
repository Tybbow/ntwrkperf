//go:debug tls10server=1
//go:debug tlsrsakex=1
//go:debug tls3des=1

package probe

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"monitoring/internal/model"
)

// Les directives go:debug ci-dessus ne servent qu'aux serveurs de test, configurés exprès avec de vieilles options : le
// client de l'inspection, lui, les propose explicitement et n'en a pas besoin (vérifié dans un programme séparé).

func tlsServer(t *testing.T, cfg *tls.Config) *httptest.Server {
	t.Helper()
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	srv.TLS = cfg
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return srv
}

func codes(fs []model.Finding) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.Code)
	}
	return out
}

// Un serveur qui accepte tout : TLS 1.0 et 1.1, RC4, 3DES, CBC, échange de clé RSA. Le certificat de test est autosigné.
func TestInspectTLSPermissiveServer(t *testing.T) {
	var all []uint16
	for _, c := range tls.CipherSuites() {
		all = append(all, c.ID)
	}
	for _, c := range tls.InsecureCipherSuites() {
		all = append(all, c.ID)
	}
	srv := tlsServer(t, &tls.Config{MinVersion: tls.VersionTLS10, CipherSuites: all})
	r := InspectTLS(context.Background(), monitor(srv.URL))
	if r.Error != "" {
		t.Fatal(r.Error)
	}
	got := codes(r.Findings)
	for _, want := range []string{model.FindSelfSigned, model.FindTLS10, model.FindTLS11, model.FindRC4, model.Find3DES, model.FindCBC, model.FindNoPFS} {
		if !slices.Contains(got, want) {
			t.Errorf("constat %q absent : %v", want, got)
		}
	}
	if slices.Contains(got, model.FindNameMismatch) || slices.Contains(got, model.FindNoTLS13) {
		t.Errorf("constats en trop : %v", got)
	}
	if r.Findings[0].Level != "crit" {
		t.Errorf("le constat grave d'abord : %v", r.Findings)
	}
	if len(r.Chain) == 0 || len(r.Chain[0].SHA256) != 64 || r.Version != "TLS 1.3" || !slices.Equal(r.Accepted, []string{"TLS 1.0", "TLS 1.1", "TLS 1.2", "TLS 1.3"}) {
		t.Errorf("chaîne %v, version %q, versions acceptées %v", r.Chain, r.Version, r.Accepted)
	}
}

// Un serveur moderne : TLS 1.2 et 1.3 avec des suites AEAD et ECDHE seulement. Plus rien à signaler, sauf le certificat de test.
func TestInspectTLSModernServer(t *testing.T) {
	srv := tlsServer(t, &tls.Config{MinVersion: tls.VersionTLS12, CipherSuites: []uint16{
		tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256, tls.TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305_SHA256, tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256}})
	r := InspectTLS(context.Background(), monitor(srv.URL))
	if got := codes(r.Findings); !slices.Equal(got, []string{model.FindSelfSigned}) {
		t.Errorf("constats : %v", got)
	}
	if !slices.Equal(r.Accepted, []string{"TLS 1.2", "TLS 1.3"}) {
		t.Errorf("versions acceptées : %v", r.Accepted)
	}
}

// Le nom de l'URL n'est pas dans le certificat : constat nommé, avec les noms que le certificat couvre.
func TestInspectTLSNameMismatch(t *testing.T) {
	srv := tlsServer(t, &tls.Config{MinVersion: tls.VersionTLS12})
	_, port, _ := net.SplitHostPort(srv.Listener.Addr().String())
	m := monitor("https://autre-site.example:" + port + "/")
	m.TargetIP = "127.0.0.1"
	r := InspectTLS(context.Background(), m)
	i := slices.IndexFunc(r.Findings, func(f model.Finding) bool { return f.Code == model.FindNameMismatch })
	if r.Error != "" || i < 0 || r.Findings[i].Detail == "" {
		t.Fatalf("nom absent du certificat : %+v", r)
	}
}

// Rien n'écoute : l'erreur est dite, sans constat.
func TestInspectTLSUnreachable(t *testing.T) {
	r := InspectTLS(context.Background(), monitor("https://127.0.0.1:1/"))
	if r.Error == "" || len(r.Findings) != 0 {
		t.Fatalf("hôte injoignable : %+v", r)
	}
	if r := InspectTLS(context.Background(), monitor("http://127.0.0.1/")); r.Error == "" {
		t.Fatal("une adresse http n'a pas de certificat")
	}
}
