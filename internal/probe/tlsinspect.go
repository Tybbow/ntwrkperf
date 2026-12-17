package probe

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"monitoring/internal/model"
	"monitoring/internal/proxy"
)

// Inspection TLS d'un hôte (voir model.TLSReport). Une poignée de négociations courtes, chacune limitée à une version ou à
// une famille de suites, sans requête HTTP : le serveur ne voit que des débuts de connexion. Les failles d'implémentation
// (ROBOT, POODLE-TLS, Heartbleed…) demanderaient un vrai scanner : elles ne sont pas cherchées.

const tlsInspectTimeout = 10 * time.Second

// Fingerprint : l'empreinte SHA-256 d'un certificat, en hexadécimal majuscule (comme les navigateurs l'affichent).
func Fingerprint(c *x509.Certificate) string {
	sum := sha256.Sum256(c.Raw)
	return strings.ToUpper(hex.EncodeToString(sum[:]))
}

// suite families : toutes les suites que Go sait proposer, sûres ou non, rangées par famille pour les essais en TLS 1.2.
var (
	allSuites                    []uint16
	cbcSuites, desSuites, rc4Set []uint16
	rsaKexSuites                 []uint16
)

func init() {
	for _, list := range [][]*tls.CipherSuite{tls.CipherSuites(), tls.InsecureCipherSuites()} {
		for _, c := range list {
			allSuites = append(allSuites, c.ID)
			if !slices.Contains(c.SupportedVersions, tls.VersionTLS12) {
				continue
			}
			switch {
			case strings.Contains(c.Name, "_RC4_"):
				rc4Set = append(rc4Set, c.ID)
			case strings.Contains(c.Name, "_3DES_"):
				desSuites = append(desSuites, c.ID)
			case strings.Contains(c.Name, "_CBC_"):
				cbcSuites = append(cbcSuites, c.ID)
			}
			if strings.HasPrefix(c.Name, "TLS_RSA_WITH_") {
				rsaKexSuites = append(rsaKexSuites, c.ID)
			}
		}
	}
}

// InspectTLS inspecte le certificat et la configuration TLS de l'hôte d'une URL https, par le même chemin que la mesure (DNS
// réglé, IP imposée, proxy, adresses publiques seulement pour une URL d'espace). Sans connexion possible, Error dit pourquoi.
func InspectTLS(ctx context.Context, m model.Monitor) model.TLSReport {
	r := model.TLSReport{CheckedAt: time.Now().UTC(), Chain: []model.CertInfo{}, Accepted: []string{}, Findings: []model.Finding{}}
	key, ok := model.TLSKeyOf(m)
	if !ok {
		r.Error = "pas une adresse https"
		return r
	}
	r.Host, r.Port = key.Host, key.Port
	u, _ := url.Parse(m.URL)
	dial, restricted := connDialer(m, key.Host, nil)
	var px *url.URL
	if m.TargetIP == "" && !restricted {
		px, _ = proxy.For(&http.Request{URL: u})
	}
	r.ViaProxy = px != nil
	target := net.JoinHostPort(key.Host, key.Port)

	// handshake : une connexion neuve, une négociation, puis on referme. Le certificat n'est pas vérifié ici : il l'est à part
	// (validate), pour nommer ce qui ne va pas au lieu d'échouer.
	handshake := func(cfg *tls.Config) (tls.ConnectionState, string, error) {
		hctx, cancel := context.WithTimeout(ctx, tlsInspectTimeout)
		defer cancel()
		var conn net.Conn
		var err error
		if px != nil {
			if conn, err = dial(hctx, "tcp", proxy.Addr(px)); err == nil {
				conn, err = proxy.Tunnel(hctx, conn, px, target, m.InsecureTLS)
			}
		} else {
			conn, err = dial(hctx, "tcp", target)
		}
		if err != nil {
			return tls.ConnectionState{}, "", err
		}
		defer conn.Close()
		ip := ""
		if host, _, err := net.SplitHostPort(conn.RemoteAddr().String()); err == nil {
			ip = host
		}
		cfg.ServerName, cfg.InsecureSkipVerify = key.Host, true
		tc := tls.Client(conn, cfg)
		if err := tc.HandshakeContext(hctx); err != nil {
			return tls.ConnectionState{}, ip, err
		}
		return tc.ConnectionState(), ip, nil
	}
	accepts := func(minV, maxV uint16, suites []uint16) (string, bool) {
		if len(suites) == 0 {
			return "", false
		}
		st, _, err := handshake(&tls.Config{MinVersion: minV, MaxVersion: maxV, CipherSuites: suites})
		if err != nil {
			return "", false
		}
		return tls.CipherSuiteName(st.CipherSuite), true
	}

	st, ip, err := handshake(&tls.Config{NextProtos: []string{"h2", "http/1.1"}})
	if err != nil {
		r.Error = cleanErr(err)
		return r
	}
	if ctx.Err() != nil {
		r.Error = cleanErr(ctx.Err())
		return r
	}
	r.IP, r.Version, r.Cipher, r.ALPN = ip, tls.VersionName(st.Version), tls.CipherSuiteName(st.CipherSuite), st.NegotiatedProtocol
	for _, c := range st.PeerCertificates {
		r.Chain = append(r.Chain, certInfo(c))
	}
	r.Findings = append(r.Findings, validate(st.PeerCertificates, key.Host, time.Now())...)

	// Versions acceptées : chacune seule, avec toutes les suites que Go connaît (un vieux serveur n'a souvent que du CBC).
	versions := []struct {
		v    uint16
		find string
	}{{tls.VersionTLS10, model.FindTLS10}, {tls.VersionTLS11, model.FindTLS11}, {tls.VersionTLS12, ""}, {tls.VersionTLS13, ""}}
	has12 := false
	for _, x := range versions {
		ok := st.Version == x.v
		if !ok {
			_, ok = accepts(x.v, x.v, allSuites)
		}
		if !ok {
			if x.v == tls.VersionTLS13 {
				r.Findings = append(r.Findings, model.Finding{Code: model.FindNoTLS13, Level: "info"})
			}
			continue
		}
		r.Accepted = append(r.Accepted, tls.VersionName(x.v))
		has12 = has12 || x.v == tls.VersionTLS12
		if x.find != "" {
			r.Findings = append(r.Findings, model.Finding{Code: x.find, Level: "warn"})
		}
	}
	// Familles de suites, en TLS 1.2 seulement (TLS 1.3 n'en a que de sûres). RC4 et 3DES sont des faiblesses (warn) ; CBC et
	// l'échange de clé RSA, encore acceptés par la plupart des serveurs pour les vieux clients, sont seulement notés (info) :
	// les navigateurs négocient de toute façon une suite moderne quand le serveur en a une.
	if has12 {
		for _, f := range []struct {
			code, level string
			suites      []uint16
		}{{model.FindRC4, "warn", rc4Set}, {model.Find3DES, "warn", desSuites}, {model.FindCBC, "info", cbcSuites}, {model.FindNoPFS, "info", rsaKexSuites}} {
			if name, ok := accepts(tls.VersionTLS12, tls.VersionTLS12, f.suites); ok {
				r.Findings = append(r.Findings, model.Finding{Code: f.code, Level: f.level, Detail: name})
			}
		}
	}
	sortFindings(r.Findings)
	return r
}

// certInfo : ce qu'on garde d'un certificat.
func certInfo(c *x509.Certificate) model.CertInfo {
	ci := model.CertInfo{Subject: c.Subject.CommonName, Issuer: c.Issuer.CommonName, SANs: c.DNSNames,
		NotBefore: c.NotBefore.UTC(), NotAfter: c.NotAfter.UTC(), SHA256: Fingerprint(c), SigAlg: c.SignatureAlgorithm.String()}
	if len(c.Subject.Organization) > 0 {
		ci.SubjectOrg = c.Subject.Organization[0]
	}
	if len(c.Subject.OrganizationalUnit) > 0 {
		ci.SubjectOU = c.Subject.OrganizationalUnit[0]
	}
	if len(c.Issuer.Organization) > 0 {
		ci.IssuerOrg = c.Issuer.Organization[0]
	}
	if len(c.Issuer.OrganizationalUnit) > 0 {
		ci.IssuerOU = c.Issuer.OrganizationalUnit[0]
	}
	for _, ip := range c.IPAddresses {
		ci.SANs = append(ci.SANs, ip.String())
	}
	switch k := c.PublicKey.(type) {
	case *rsa.PublicKey:
		ci.KeyAlg, ci.KeyBits = "RSA", k.N.BitLen()
	case *ecdsa.PublicKey:
		ci.KeyAlg, ci.KeyBits = "ECDSA", k.Curve.Params().BitSize
	case ed25519.PublicKey:
		ci.KeyAlg, ci.KeyBits = "Ed25519", 256
	default:
		ci.KeyAlg = c.PublicKeyAlgorithm.String()
	}
	return ci
}

// validate : la validité du certificat servi et de sa chaîne, avec les racines de la machine. Chaque défaut est nommé une fois.
func validate(chain []*x509.Certificate, host string, now time.Time) []model.Finding {
	if len(chain) == 0 {
		return nil
	}
	var out []model.Finding
	add := func(code, level, detail string) {
		out = append(out, model.Finding{Code: code, Level: level, Detail: detail})
	}
	leaf := chain[0]
	switch {
	case now.After(leaf.NotAfter):
		add(model.FindExpired, "crit", leaf.NotAfter.UTC().Format(time.DateOnly))
	case now.Before(leaf.NotBefore):
		add(model.FindNotYetValid, "crit", leaf.NotBefore.UTC().Format(time.DateOnly))
	}
	if err := leaf.VerifyHostname(host); err != nil {
		names := certInfo(leaf).SANs
		if len(names) == 0 && leaf.Subject.CommonName != "" {
			names = []string{leaf.Subject.CommonName}
		}
		if len(names) > 5 {
			names = append(names[:5], "…")
		}
		add(model.FindNameMismatch, "crit", strings.Join(names, ", "))
	}
	// La chaîne, vérifiée à une date où le certificat du site est valable (son expiration est déjà nommée) : un intermédiaire
	// expiré ressort quand même.
	at := now
	if at.After(leaf.NotAfter) || at.Before(leaf.NotBefore) {
		at = leaf.NotBefore.Add(time.Minute)
	}
	inter := x509.NewCertPool()
	for _, c := range chain[1:] {
		inter.AddCert(c)
	}
	_, err := leaf.Verify(x509.VerifyOptions{Intermediates: inter, CurrentTime: at})
	var unknown x509.UnknownAuthorityError
	var insecure x509.InsecureAlgorithmError
	var invalidCert x509.CertificateInvalidError
	switch {
	case err == nil:
	case errors.As(err, &unknown):
		switch {
		case len(chain) == 1 && leaf.CheckSignatureFrom(leaf) == nil:
			add(model.FindSelfSigned, "crit", "")
		case !issuerServed(chain):
			add(model.FindIncompleteChain, "crit", leaf.Issuer.CommonName)
		default:
			add(model.FindUntrusted, "crit", chain[len(chain)-1].Issuer.CommonName)
		}
	case errors.As(err, &insecure):
		add(model.FindWeakSignature, "crit", insecure.Error())
	case errors.As(err, &invalidCert) && invalidCert.Reason == x509.Expired:
		add(model.FindExpired, "crit", invalidCert.Cert.Subject.CommonName)
	default:
		add(model.FindUntrusted, "crit", err.Error())
	}
	// Signature faible acceptée par la vérification (une racine ne compte pas : sa signature n'est pas vérifiée).
	if !slices.ContainsFunc(out, func(f model.Finding) bool { return f.Code == model.FindWeakSignature }) {
		for _, c := range chain {
			if c.CheckSignatureFrom(c) == nil && len(chain) > 1 {
				continue // racine servie avec la chaîne
			}
			switch c.SignatureAlgorithm {
			case x509.MD5WithRSA, x509.SHA1WithRSA, x509.ECDSAWithSHA1, x509.DSAWithSHA1:
				add(model.FindWeakSignature, "warn", fmt.Sprintf("%s (%s)", c.SignatureAlgorithm, c.Subject.CommonName))
			}
		}
	}
	ci := certInfo(leaf)
	if (ci.KeyAlg == "RSA" && ci.KeyBits < 2048) || (ci.KeyAlg == "ECDSA" && ci.KeyBits < 256) {
		add(model.FindWeakKey, "warn", fmt.Sprintf("%s %d", ci.KeyAlg, ci.KeyBits))
	}
	return out
}

// issuerServed : l'émetteur du certificat du site est-il dans la chaîne servie ? Sinon l'intermédiaire manque : les
// navigateurs le retrouvent souvent, les clients d'API rarement.
func issuerServed(chain []*x509.Certificate) bool {
	for _, c := range chain[1:] {
		if chain[0].CheckSignatureFrom(c) == nil {
			return true
		}
	}
	return false
}

// sortFindings : les constats graves d'abord, dans l'ordre de leur découverte.
func sortFindings(fs []model.Finding) {
	rank := map[string]int{"crit": 0, "warn": 1, "info": 2}
	slices.SortStableFunc(fs, func(a, b model.Finding) int { return rank[a.Level] - rank[b.Level] })
}
