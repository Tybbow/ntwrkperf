// Package proxy décide par quel proxy sortent les requêtes de la surveillance (mesures, test d'une URL, icônes, annuaire
// des noms de domaine, connecteurs). Les réglages de l'administration (Paramètres > Surveillance > Proxy) l'emportent ;
// sans eux, les variables HTTP_PROXY, HTTPS_PROXY et NO_PROXY s'appliquent comme avant.
package proxy

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"
)

// Config : un proxy réglé dans l'administration. URL est prête à l'emploi (schéma, hôte, port, sans identifiants).
type Config struct {
	Enabled  bool
	URL      *url.URL
	User     string
	Password string
	NoProxy  string // hôtes qui n'y passent pas (voir Excluded)
}

// SameAccount : les deux réglages désignent-ils le même compte sur le même proxy ? Même protocole, même hôte, même port et même
// identifiant. Un mot de passe enregistré ne sert que pour ce compte.
func (c Config) SameAccount(o Config) bool {
	return c.URL != nil && o.URL != nil && c.URL.Scheme == o.URL.Scheme && strings.EqualFold(c.URL.Host, o.URL.Host) && c.User == o.User
}

var current atomic.Pointer[Config]

// Set applique les réglages de l'administration ; nil rend la main aux variables d'environnement. Lu et écrit de plusieurs
// goroutines.
func Set(c *Config) { current.Store(c) }

// Current : les réglages en vigueur, nil quand le proxy de l'administration n'est pas activé.
func Current() *Config {
	if c := current.Load(); c != nil && c.Enabled && c.URL != nil {
		return c
	}
	return nil
}

// For choisit le proxy d'une requête : celui de l'administration, sauf pour les hôtes exclus, sinon celui de l'environnement.
// Convient à http.Transport.Proxy.
func For(req *http.Request) (*url.URL, error) {
	c := Current()
	if c == nil {
		return http.ProxyFromEnvironment(req)
	}
	if Excluded(c.NoProxy, req.URL.Hostname()) {
		return nil, nil
	}
	u := *c.URL
	if c.User != "" {
		u.User = url.UserPassword(c.User, c.Password)
	}
	return &u, nil
}

// Parse vérifie l'adresse d'un proxy (http://hôte:port ou https://hôte:port) et la décompose. Les identifiants se règlent à
// part : une adresse qui en contient est refusée.
func Parse(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return nil, errors.New("l'adresse du proxy doit commencer par http:// ou https:// (exemple : http://proxy.entreprise.fr:3128)")
	}
	if u.User != nil {
		return nil, errors.New("l'adresse du proxy ne contient pas d'identifiants : ils se saisissent dans leurs propres champs")
	}
	if u.Path != "" && u.Path != "/" || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("l'adresse du proxy est de la forme http://hôte:port, sans chemin")
	}
	if u.Port() == "" {
		u.Host = net.JoinHostPort(u.Hostname(), map[string]string{"http": "80", "https": "443"}[u.Scheme])
	}
	u.Path = ""
	return u, nil
}

// Excluded : l'hôte ne passe pas par le proxy. La liste est séparée par des virgules, des espaces ou des retours à la ligne.
// Une entrée vaut pour un hôte (wiki.entreprise.fr), pour un domaine et ses sous-domaines (entreprise.fr ou .entreprise.fr),
// pour une adresse IP, pour un réseau (10.0.0.0/8) ou pour tout (*). Les adresses locales (localhost, 127.0.0.1) ne
// passent jamais par un proxy.
func Excluded(list, host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	ip := net.ParseIP(host)
	if ip != nil && ip.IsLoopback() {
		return true
	}
	for _, e := range strings.FieldsFunc(list, func(r rune) bool { return r == ',' || r == ';' || r == ' ' || r == '\n' }) {
		e = strings.ToLower(strings.TrimSpace(e))
		switch {
		case e == "*":
			return true
		case ip != nil:
			if _, n, err := net.ParseCIDR(e); err == nil && n.Contains(ip) {
				return true
			}
			if o := net.ParseIP(e); o != nil && o.Equal(ip) {
				return true
			}
		default:
			e = strings.TrimPrefix(e, "*")
			e = strings.TrimPrefix(e, ".")
			if host == e || strings.HasSuffix(host, "."+e) {
				return true
			}
		}
	}
	return false
}

// Result : ce que révèle un essai du proxy.
type Result struct {
	ConnectMs float64 // connexion TCP au proxy
	ProxyMs   float64 // de la connexion TCP à la fin des en-têtes de la réponse CONNECT (TLS avec un proxy https compris), comme dans les mesures
	Status    int     // code de la réponse du proxy (200 : le tunnel s'ouvre)
}

// Check essaie le proxy sans rien envoyer d'autre que sa demande CONNECT : il se connecte (en TLS pour un proxy https, avec
// vérification du certificat), demande un tunnel vers example.com:443 et lit la réponse. 200 : le proxy accepte. 407 :
// identifiants refusés. 403 : destination interdite.
func Check(ctx context.Context, c Config) (Result, error) {
	var r Result
	if c.URL == nil {
		return r, errors.New("adresse du proxy absente")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var d net.Dialer
	t0 := time.Now()
	conn, err := d.DialContext(ctx, "tcp", c.URL.Host)
	if err != nil {
		return r, fmt.Errorf("connexion au proxy impossible : %w", errors.New(cleanDial(err)))
	}
	defer conn.Close()
	r.ConnectMs = float64(time.Since(t0).Microseconds()) / 1000
	if dl, ok := ctx.Deadline(); ok {
		conn.SetDeadline(dl)
	}
	t1 := time.Now()
	if c.URL.Scheme == "https" {
		tc := tls.Client(conn, &tls.Config{ServerName: c.URL.Hostname()})
		if err := tc.HandshakeContext(ctx); err != nil {
			return r, fmt.Errorf("négociation TLS avec le proxy impossible : %w", errors.New(cleanDial(err)))
		}
		conn = tc
	}
	req := &http.Request{Method: http.MethodConnect, URL: &url.URL{Opaque: "example.com:443"}, Host: "example.com:443", Header: http.Header{}}
	if c.User != "" {
		req.SetBasicAuth(c.User, c.Password)
		req.Header.Set("Proxy-Authorization", req.Header.Get("Authorization"))
		req.Header.Del("Authorization")
	}
	if err := req.Write(conn); err != nil {
		return r, fmt.Errorf("envoi au proxy impossible : %w", errors.New(cleanDial(err)))
	}
	resp, err := http.ReadResponse(bufio.NewReader(conn), req)
	if err != nil {
		return r, errors.New("le proxy n'a pas répondu comme un proxy HTTP")
	}
	resp.Body.Close()
	r.ProxyMs = float64(time.Since(t1).Microseconds()) / 1000
	r.Status = resp.StatusCode
	return r, nil
}

// Explain : une phrase pour le code que renvoie le proxy à Check.
func Explain(status int) string {
	switch {
	case status >= 200 && status < 300:
		return "le proxy accepte la connexion"
	case status == 407:
		return "le proxy refuse les identifiants (407) : vérifiez l'utilisateur et le mot de passe"
	case status == 403:
		return "le proxy interdit cette destination (403) : ses règles de filtrage la refusent"
	case status == 502 || status == 503 || status == 504:
		return fmt.Sprintf("le proxy n'a pas pu joindre la destination (%d)", status)
	}
	return fmt.Sprintf("le proxy a répondu %d", status)
}

// cleanDial : l'erreur réseau sans l'adresse (le message ne doit rien révéler de plus que ce que l'utilisateur a saisi).
func cleanDial(err error) string {
	var op *net.OpError
	if errors.As(err, &op) && op.Err != nil {
		return op.Err.Error()
	}
	return err.Error()
}

// Addr : l'adresse hôte:port du proxy, avec le port par défaut de son schéma (80 en http, 443 en https).
func Addr(u *url.URL) string {
	if u.Port() != "" {
		return u.Host
	}
	if u.Scheme == "https" {
		return net.JoinHostPort(u.Hostname(), "443")
	}
	return net.JoinHostPort(u.Hostname(), "80")
}

// Tunnel ouvre un tunnel CONNECT vers target (hôte:port) à travers le proxy u, sur conn déjà connectée au proxy : TLS d'abord
// pour un proxy https (insecure : sans vérifier son certificat, comme la mesure quand « TLS ignoré » est coché), puis la
// demande, avec les identifiants de u, et la réponse. Renvoie la connexion du tunnel ; conn est fermée en cas d'échec.
func Tunnel(ctx context.Context, conn net.Conn, u *url.URL, target string, insecure bool) (net.Conn, error) {
	if dl, ok := ctx.Deadline(); ok {
		conn.SetDeadline(dl)
	}
	if u.Scheme == "https" {
		tc := tls.Client(conn, &tls.Config{ServerName: u.Hostname(), InsecureSkipVerify: insecure})
		if err := tc.HandshakeContext(ctx); err != nil {
			conn.Close()
			return nil, fmt.Errorf("négociation TLS avec le proxy impossible : %w", errors.New(cleanDial(err)))
		}
		conn = tc
	}
	req := &http.Request{Method: http.MethodConnect, URL: &url.URL{Opaque: target}, Host: target, Header: http.Header{}}
	if u.User != nil {
		pass, _ := u.User.Password()
		req.SetBasicAuth(u.User.Username(), pass)
		req.Header.Set("Proxy-Authorization", req.Header.Get("Authorization"))
		req.Header.Del("Authorization")
	}
	if err := req.Write(conn); err != nil {
		conn.Close()
		return nil, fmt.Errorf("envoi au proxy impossible : %w", errors.New(cleanDial(err)))
	}
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, req)
	if err != nil {
		conn.Close()
		return nil, errors.New("le proxy n'a pas répondu comme un proxy HTTP")
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		conn.Close()
		return nil, fmt.Errorf("proxy : %s", Explain(resp.StatusCode))
	}
	conn.SetDeadline(time.Time{})
	return &bufferedConn{Conn: conn, r: br}, nil
}

// bufferedConn : la connexion du tunnel, qui relit d'abord ce que la lecture de la réponse du proxy a déjà mis en mémoire.
type bufferedConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *bufferedConn) Read(p []byte) (int, error) { return c.r.Read(p) }
