package probe

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"monitoring/internal/logging"
)

// MaxDNSServers : le serveur principal et deux serveurs de secours.
const MaxDNSServers = 3

// systemDNS désigne le résolveur de la machine dans une liste de serveurs (seul, il s'écrit par une chaîne vide).
const systemDNS = "systeme"

// fallbackAfter : un serveur DNS qui n'a pas répondu au bout de ce délai laisse la place au suivant.
const fallbackAfter = 3 * time.Second

// DNSServerFor traduit le réglage DNS_SERVER en adresses « hôte:port » à interroger ("" = résolveur du système).
// Le réglage est un serveur, ou une liste séparée par des virgules (au plus MaxDNSServers) : le premier est le
// principal, les suivants ne servent que si le principal ne répond pas (jamais pour un nom qui n'existe pas).
// Un serveur vaut systeme (ou vide), cloudflare, google, ou l'adresse IP d'un serveur DNS, avec ou sans port
// (10.0.0.53, 10.0.0.53:5353, 2001:db8::53, [2001:db8::53]:5353). « systeme » est le choix à faire en entreprise :
// seul le DNS de la machine connaît les noms internes (intranet.entreprise.local…). La réponse est la liste des
// adresses séparées par des virgules, le résolveur de la machine s'y écrivant « systeme ».
func DNSServerFor(value string) (string, error) {
	parts := strings.Split(value, ",")
	if len(parts) > MaxDNSServers {
		return "", fmt.Errorf("au plus %d serveurs DNS (un principal et %d de secours)", MaxDNSServers, MaxDNSServers-1)
	}
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		a, err := oneDNSServer(p)
		if err != nil {
			return "", err
		}
		out = append(out, cmp.Or(a, systemDNS))
	}
	if len(out) == 1 && out[0] == systemDNS {
		return "", nil
	}
	return strings.Join(out, ","), nil
}

func oneDNSServer(value string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(value))
	switch v {
	case "", "systeme", "système", "system":
		return "", nil
	case "cloudflare":
		return "1.1.1.1:53", nil
	case "google":
		return "8.8.8.8:53", nil
	}
	if ip := net.ParseIP(v); ip != nil {
		return net.JoinHostPort(ip.String(), "53"), nil
	}
	if host, port, err := net.SplitHostPort(v); err == nil {
		if ip := net.ParseIP(host); ip != nil {
			if p, err := strconv.Atoi(port); err == nil && p > 0 && p < 65536 {
				return net.JoinHostPort(ip.String(), port), nil
			}
		}
	}
	return "", fmt.Errorf("DNS_SERVER doit valoir systeme, cloudflare, google ou l'adresse IP d'un serveur DNS, séparés par des virgules s'il y a des serveurs de secours (reçu %q)", value)
}

// DNSAddrs : les serveurs DNS imposés, le principal d'abord ; vide pour le seul résolveur du système.
func DNSAddrs() []string {
	if a := DNSAddr(); a != "" {
		return strings.Split(a, ",")
	}
	return nil
}

// primaryDNS : l'adresse du serveur DNS principal, vide s'il s'agit du résolveur de la machine.
func primaryDNS() string {
	if l := DNSAddrs(); len(l) > 0 && l[0] != systemDNS {
		return l[0]
	}
	return ""
}

// resolverFor : un résolveur qui n'interroge que ce serveur (systemDNS : celui de la machine). L'étape du contexte retient
// l'adresse du serveur réellement interrogé ; le résolveur peut l'appeler depuis plusieurs goroutines à la fois (A et AAAA).
func resolverFor(server string) *net.Resolver {
	return &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			if server != systemDNS {
				address = server
			}
			if host, _, err := net.SplitHostPort(address); err == nil {
				if h := hopOf(ctx); h != nil {
					h.note(func(time.Time) { h.dnsServer = host })
				}
			}
			var d net.Dialer
			return d.DialContext(quiet{ctx}, network, address)
		},
	}
}

// quiet : un contexte sans ses valeurs, donc sans le suivi de la mesure. La connexion au serveur DNS n'est pas celle du site : sans
// cela, elle serait signalée comme une connexion TCP.
type quiet struct{ context.Context }

func (quiet) Value(any) any { return nil }

// warnFallback écrit un avertissement quand un serveur de secours a répondu à la place du principal, au plus une fois par minute :
// une panne du principal toucherait chaque mesure et noierait les journaux.
var lastFallbackWarn atomic.Int64

// dnsFallbacks : résolutions faites par un serveur de secours depuis le démarrage (autosurveillance).
var dnsFallbacks atomic.Uint64

// DNSFallbacks : le nombre de résolutions faites par un serveur DNS de secours depuis le démarrage du processus.
func DNSFallbacks() uint64 { return dnsFallbacks.Load() }

func warnFallback(ctx context.Context, attempt int) {
	now := time.Now().Unix()
	if last := lastFallbackWarn.Load(); now-last < 60 || !lastFallbackWarn.CompareAndSwap(last, now) {
		return
	}
	logging.Warn(ctx, "", "dns.fallback_used", "serveur DNS de secours utilisé : le principal ne répond pas", "attempt", attempt)
}

// lookupWithFallback résout un nom avec le premier serveur, puis le suivant seulement si celui-ci ne répond pas
// (erreur, ou rien au bout de fallbackAfter). « Ce nom n'existe pas » est une réponse : un autre serveur dirait la
// même chose, et le dernier mot revient au principal.
func lookupWithFallback(ctx context.Context, servers []string, host string) ([]net.IPAddr, error) {
	var last error
	for i, srv := range servers {
		actx, cancel := ctx, context.CancelFunc(func() {})
		if i < len(servers)-1 {
			actx, cancel = context.WithTimeout(ctx, fallbackAfter)
		}
		ips, err := resolverFor(srv).LookupIPAddr(actx, host)
		cancel()
		if err == nil {
			if i > 0 {
				dnsFallbacks.Add(1)
				warnFallback(ctx, i+1)
				if h := hopOf(ctx); h != nil && h.note(func(time.Time) {}) {
					h.say("dns.fallback", "Réponse donnée par un serveur DNS de secours", "attempt", i+1)
				}
			}
			return ips, nil
		}
		var de *net.DNSError
		if errors.As(err, &de) && de.IsNotFound || ctx.Err() != nil {
			return nil, err
		}
		last = err
	}
	return nil, last
}

// dialWithFallback ouvre la connexion après avoir résolu le nom avec lookupWithFallback. network : tcp, tcp4 ou tcp6.
func dialWithFallback(ctx context.Context, d *net.Dialer, servers []string, network, host, port string) (net.Conn, error) {
	ips, err := lookupWithFallback(ctx, servers, host)
	if err != nil {
		return nil, err
	}
	var last error
	for _, ip := range ips {
		if v4 := ip.IP.To4() != nil; (network == "tcp4" && !v4) || (network == "tcp6" && v4) {
			continue
		}
		c, err := d.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return c, nil
		}
		last = err
	}
	if last == nil {
		last = fmt.Errorf("aucune adresse %s pour %s", network, host)
	}
	return nil, last
}

// Dialer ouvre les connexions comme les checks : les noms sont résolus par le serveur DNS imposé (DNSServer), pas par
// celui de la machine. Sinon un site interne que le checker atteint ne le serait pas par la recherche d'icônes.
func Dialer() *net.Dialer {
	resolver := &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			if a := primaryDNS(); a != "" {
				address = a
			}
			var d net.Dialer
			return d.DialContext(ctx, network, address)
		},
	}
	return &net.Dialer{Timeout: 30 * time.Second, Resolver: resolver}
}

// EffectiveDNS : le réglage de la page Paramètres l'emporte sur DNS_SERVER (variable d'environnement) quand il existe.
func EffectiveDNS(stored, env string) string {
	if strings.TrimSpace(stored) != "" {
		return stored
	}
	return env
}
