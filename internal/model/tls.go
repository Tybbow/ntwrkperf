package model

import (
	"net/url"
	"strings"
	"time"
)

// Inspection TLS d'un hôte : le certificat servi, la chaîne, ce que le serveur négocie et ce qu'il accepte encore. Faite une
// fois par jour par le checker, et aussitôt que l'empreinte du certificat vu par les mesures change (voir cmd/checker/tls.go).

// TLSReport : le résultat d'une inspection.
type TLSReport struct {
	Host      string     `json:"host"`
	Port      string     `json:"port"`
	IP        string     `json:"ip,omitempty"` // adresse jointe (celle du proxy quand l'inspection passe par lui)
	ViaProxy  bool       `json:"via_proxy"`
	CheckedAt time.Time  `json:"checked_at"`
	Version   string     `json:"version"` // négociée avec les réglages par défaut : « TLS 1.3 »
	Cipher    string     `json:"cipher"`  // suite négociée : « TLS_AES_128_GCM_SHA256 »
	ALPN      string     `json:"alpn,omitempty"`
	Chain     []CertInfo `json:"chain"`    // dans l'ordre servi : le certificat du site d'abord
	Accepted  []string   `json:"accepted"` // versions acceptées, de la plus ancienne à la plus récente
	Findings  []Finding  `json:"findings"` // les constats, les plus graves d'abord
	Error     string     `json:"error,omitempty"`
}

// CertInfo : un certificat de la chaîne.
type CertInfo struct {
	Subject    string    `json:"subject"` // nom commun (CN)
	SubjectOrg string    `json:"subject_org,omitempty"`
	Issuer     string    `json:"issuer"`
	IssuerOrg  string    `json:"issuer_org,omitempty"`
	SANs       []string  `json:"sans,omitempty"`
	NotBefore  time.Time `json:"not_before"`
	NotAfter   time.Time `json:"not_after"`
	SHA256     string    `json:"sha256"`
	SigAlg     string    `json:"signature_algorithm"`
	KeyAlg     string    `json:"key_algorithm"`
	KeyBits    int       `json:"key_bits,omitempty"`
}

// IssuerName : l'organisation de l'émetteur, ou son nom commun s'il n'en a pas. Sert à reconnaître un changement d'autorité :
// le nom commun d'un intermédiaire change souvent d'un renouvellement à l'autre (Let's Encrypt R10, R11, E5…).
func (c CertInfo) IssuerName() string {
	if c.IssuerOrg != "" {
		return c.IssuerOrg
	}
	return c.Issuer
}

// Finding : un constat. Level : crit (les navigateurs refusent, ou le certificat n'est pas valable), warn (une faiblesse
// acceptée par le serveur) ou info.
type Finding struct {
	Code   string `json:"code"`
	Level  string `json:"level"`
	Detail string `json:"detail,omitempty"`
}

// Codes des constats.
const (
	FindExpired         = "expired"          // certificat expiré (ou un intermédiaire)
	FindNotYetValid     = "not_yet_valid"    // pas encore valable
	FindNameMismatch    = "name_mismatch"    // le nom de l'URL n'est pas couvert
	FindSelfSigned      = "self_signed"      // signé par lui-même
	FindIncompleteChain = "incomplete_chain" // l'intermédiaire n'est pas servi
	FindUntrusted       = "untrusted"        // autorité inconnue
	FindWeakSignature   = "weak_signature"   // MD5 ou SHA-1
	FindWeakKey         = "weak_key"         // RSA sous 2 048 bits, ECDSA sous 256
	FindTLS10           = "tls10"            // TLS 1.0 accepté
	FindTLS11           = "tls11"            // TLS 1.1 accepté
	FindRC4             = "rc4"              // suites RC4 acceptées
	Find3DES            = "3des"             // suites 3DES acceptées (SWEET32)
	FindCBC             = "cbc"              // suites CBC acceptées en TLS 1.2
	FindNoPFS           = "no_pfs"           // échange de clé RSA accepté : pas de confidentialité persistante
	FindNoTLS13         = "no_tls13"         // TLS 1.3 refusé
)

// TLSChange : le certificat servi a changé (autre empreinte).
type TLSChange struct {
	ChangedAt   time.Time  `json:"changed_at"`
	OldSHA256   string     `json:"old_sha256"`
	NewSHA256   string     `json:"new_sha256"`
	OldIssuer   string     `json:"old_issuer"`
	NewIssuer   string     `json:"new_issuer"`
	OldNotAfter *time.Time `json:"old_not_after"`
	NewNotAfter *time.Time `json:"new_not_after"`
}

// TLSSummary : de quoi colorer une URL sans charger tout son rapport (liste des URL, carte).
type TLSSummary struct {
	Worst    string `json:"worst"`    // crit, warn ou "" (rien à signaler)
	Findings int    `json:"findings"` // constats crit et warn
}

// TLSKey : ce qu'une inspection désigne. Deux URL du même hôte, du même port et de la même IP imposée partagent la leur.
type TLSKey struct {
	Host, Port, TargetIP string
}

// TLSKeyOf : la clé de l'URL, false si elle n'est pas en https.
func TLSKeyOf(m Monitor) (TLSKey, bool) {
	u, err := url.Parse(m.URL)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" {
		return TLSKey{}, false
	}
	port := u.Port()
	if port == "" {
		port = "443"
	}
	return TLSKey{Host: strings.ToLower(u.Hostname()), Port: port, TargetIP: m.TargetIP}, true
}
