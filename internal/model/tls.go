package model

import (
	"net"
	"net/url"
	"strings"
	"time"
)

// Inspection TLS d'un hôte : le certificat servi, la chaîne, ce que le serveur négocie et ce qu'il accepte encore. Faite une
// fois par jour par le checker, et aussitôt que l'empreinte du certificat vu par les mesures change (voir cmd/checker/tls.go).
// Les autres destinations https d'une URL (celles de ses redirections) ne sont pas inspectées : les mesures relèvent leur certificat
// au passage (DestCert), sans requête de plus.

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
	SubjectOU  string    `json:"subject_ou,omitempty"`
	Issuer     string    `json:"issuer"`
	IssuerOrg  string    `json:"issuer_org,omitempty"`
	IssuerOU   string    `json:"issuer_ou,omitempty"`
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

// DestCert : le certificat présenté par une destination https d'une URL, relevé pendant la mesure : son adresse (étape 1), ou une
// adresse où mène une de ses redirections. Le certificat d'un proxy n'en est jamais un : la négociation avec lui appartient à la phase
// proxy. Un certificat que la vérification a refusé (expiré, autre nom…) en est un : c'est bien lui que la destination présente.
type DestCert struct {
	Step     int       `json:"step"` // première étape du parcours où la destination est rencontrée
	Host     string    `json:"host"`
	Port     string    `json:"port"`
	Issuer   string    `json:"issuer"`
	NotAfter time.Time `json:"not_after"`
	SHA256   string    `json:"sha256"`
	Refused  bool      `json:"refused,omitempty"` // la vérification l'a refusé (autre nom, autorité inconnue, expiré…)
	SeenAt   time.Time `json:"seen_at"`           // dernière mesure qui l'a rencontrée, à une heure près
}

// Name : l'hôte, avec son port quand ce n'est pas celui de https.
func (c DestCert) Name() string { return HostName(c.Host, c.Port) }

// HostName : « www.exemple.fr », ou « www.exemple.fr:8443 » quand le port n'est pas celui de https.
func HostName(host, port string) string {
	if port == "443" {
		return host
	}
	return net.JoinHostPort(host, port)
}

// Finding : un constat. Level : crit (les navigateurs refusent, ou le certificat n'est pas valable), warn (une faiblesse
// réelle acceptée par le serveur : TLS 1.0/1.1, RC4, 3DES, clé ou signature faible) ou info (bon à savoir, sans risque pour
// un navigateur actuel : suites CBC, échange RSA, TLS 1.3 absent).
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

// TLSSummary : la synthèse des certificats d'une URL ou d'un domaine, sans charger tout le rapport (le cadenas de la liste et de la
// carte). Les constats viennent de l'inspection : pour un domaine, le pire de ses hôtes https. La fin est la plus proche parmi les
// destinations https que rencontrent les mesures, redirections comprises ; Host est l'hôte qui présente ce certificat.
type TLSSummary struct {
	Worst    string     `json:"worst"`     // crit, warn ou "" (rien à signaler) ; crit aussi quand les mesures refusent le certificat d'une destination
	Findings int        `json:"findings"`  // constats crit et warn de l'inspection
	NotAfter *time.Time `json:"not_after"` // fin la plus proche
	Host     string     `json:"host,omitempty"`
	Hosts    int        `json:"hosts,omitempty"` // hôtes inspectés
}

// Ends retient la fin d'un certificat si elle est plus proche que celle déjà connue.
func (a *TLSSummary) Ends(at time.Time, host string) {
	if a.NotAfter == nil || at.Before(*a.NotAfter) {
		a.NotAfter, a.Host = &at, host
	}
}

// Merge : le résumé de deux hôtes réunis (un domaine).
func (a TLSSummary) Merge(b TLSSummary) TLSSummary {
	rank := map[string]int{"crit": 2, "warn": 1}
	if rank[b.Worst] > rank[a.Worst] {
		a.Worst = b.Worst
	}
	a.Findings += b.Findings
	if b.NotAfter != nil {
		a.Ends(*b.NotAfter, b.Host)
	}
	a.Hosts += b.Hosts
	return a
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

// KeyFor : la clé de cette destination quand c'est l'URL m qui la rencontre. L'IP imposée ne vaut que pour l'hôte de l'URL : une
// redirection vers un autre hôte passe par le DNS.
func (c DestCert) KeyFor(m Monitor) TLSKey {
	k := TLSKey{Host: c.Host, Port: c.Port}
	if u, err := url.Parse(m.URL); err == nil && strings.EqualFold(u.Hostname(), c.Host) {
		k.TargetIP = m.TargetIP
	}
	return k
}

// URLRef : une URL désignée par son identifiant, son nom et son adresse.
type URLRef struct {
	ID   ID     `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
}
