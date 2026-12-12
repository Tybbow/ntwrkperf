// Package netguard : refuser les destinations internes pour les URL créées par des comptes. Un compte qui surveille une adresse ne doit pas
// pouvoir faire atteindre par le serveur sa propre machine, le réseau de l'entreprise ou les adresses de métadonnées d'un cloud.
// La vérification a lieu à la connexion (voir Control), sur l'adresse réellement jointe : elle couvre les redirections et les noms
// qui changent d'adresse entre deux résolutions (DNS rebinding).
package netguard

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"syscall"
)

// ErrInternal : la destination n'est pas une adresse publique.
var ErrInternal = errors.New("adresse interne ou réservée : refusée pour une URL de compte")

// Plages que IsPrivate, IsLoopback & co. ne couvrent pas.
var reserved = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),       // « ce réseau »
	netip.MustParsePrefix("100.64.0.0/10"),   // partage d'adresses des opérateurs (CGNAT)
	netip.MustParsePrefix("192.0.0.0/24"),    // protocoles IETF
	netip.MustParsePrefix("192.0.2.0/24"),    // documentation
	netip.MustParsePrefix("198.18.0.0/15"),   // tests de performance
	netip.MustParsePrefix("198.51.100.0/24"), // documentation
	netip.MustParsePrefix("203.0.113.0/24"),  // documentation
	netip.MustParsePrefix("240.0.0.0/4"),     // réservé et diffusion
	netip.MustParsePrefix("64:ff9b::/96"),    // NAT64
	netip.MustParsePrefix("2001:db8::/32"),   // documentation
}

// Public : l'adresse est-elle joignable depuis internet, et seulement par lui ?
func Public(a netip.Addr) bool {
	a = a.Unmap()
	if !a.IsValid() || a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() || a.IsLinkLocalMulticast() || a.IsMulticast() || a.IsUnspecified() || a.IsInterfaceLocalMulticast() {
		return false
	}
	for _, p := range reserved {
		if p.Contains(a) {
			return false
		}
	}
	return true
}

// Control est à poser sur net.Dialer.Control : il refuse toute connexion vers une adresse qui n'est pas publique.
func Control(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return ErrInternal
	}
	a, err := netip.ParseAddr(host)
	if err != nil || !Public(a) {
		return ErrInternal
	}
	return nil
}

// CheckHost vérifie, avant d'enregistrer une URL, que son hôte n'est pas interne : une adresse écrite en clair, ou un nom dont
// une des adresses est interne. Un nom qui ne se résout pas est accepté (le site peut être en panne) : la connexion sera
// refusée de toute façon si le nom pointe un jour vers une adresse interne.
func CheckHost(ctx context.Context, host string) error {
	host = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	if host == "" {
		return fmt.Errorf("adresse sans nom de site")
	}
	if a, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil {
		if !Public(a) {
			return ErrInternal
		}
		return nil
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") || !strings.Contains(host, ".") {
		return ErrInternal
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil
	}
	for _, a := range ips {
		if !Public(a) {
			return ErrInternal
		}
	}
	return nil
}
