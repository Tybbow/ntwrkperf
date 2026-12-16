package probe

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"monitoring/internal/proxy"
)

// fakeConnectProxy : un proxy HTTP qui ouvre des tunnels (CONNECT) vers upstream, après une pause de `delay` (le temps
// de réponse qu'on veut mesurer). Avec user, il exige l'authentification et répond 407 sinon. Il compte les CONNECT reçus.
func fakeConnectProxy(t *testing.T, upstream string, delay time.Duration, user, pass string) (addr string, connects *atomic.Int32) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return serveConnectProxy(t, ln, upstream, delay, user, pass)
}

// serveConnectProxy : le même proxy sur un listener donné (en TLS pour un proxy https).
func serveConnectProxy(t *testing.T, ln net.Listener, upstream string, delay time.Duration, user, pass string) (addr string, connects *atomic.Int32) {
	t.Cleanup(func() { ln.Close() })
	connects = &atomic.Int32{}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				br := bufio.NewReader(c)
				req, err := http.ReadRequest(br)
				if err != nil || req.Method != http.MethodConnect {
					return
				}
				connects.Add(1)
				time.Sleep(delay)
				want := "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+pass))
				if user != "" && req.Header.Get("Proxy-Authorization") != want {
					c.Write([]byte("HTTP/1.1 407 Proxy Authentication Required\r\nContent-Length: 0\r\n\r\n"))
					return
				}
				up, err := net.Dial("tcp", upstream) // quelle que soit la destination demandée : le test n'a qu'un serveur
				if err != nil {
					c.Write([]byte("HTTP/1.1 502 Bad Gateway\r\nContent-Length: 0\r\n\r\n"))
					return
				}
				defer up.Close()
				c.Write([]byte("HTTP/1.1 200 Connection established\r\n\r\n"))
				go io.Copy(up, br)
				io.Copy(c, up)
			}()
		}
	}()
	return ln.Addr().String(), connects
}

func useProxy(t *testing.T, addr, user, pass string) {
	u, err := proxy.Parse("http://" + addr)
	if err != nil {
		t.Fatal(err)
	}
	proxy.Set(&proxy.Config{Enabled: true, URL: u, User: user, Password: pass})
	t.Cleanup(func() { proxy.Set(nil) })
}

// En HTTPS via un proxy : la connexion TCP au proxy reste dans connect_ms, la réponse du proxy au CONNECT va dans proxy_ms,
// et la somme des phases rejoint le temps total (le CONNECT ne se perd plus entre la connexion et le TLS).
func TestRunViaProxyMeasuresConnect(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	defer srv.Close()
	addr, connects := fakeConnectProxy(t, strings.TrimPrefix(srv.URL, "https://"), 80*time.Millisecond, "", "")
	useProxy(t, addr, "", "")

	m := monitor("https://cible.example/") // un nom qui n'est pas local : une adresse locale ne passe jamais par un proxy
	m.InsecureTLS = true
	c := Run(context.Background(), m)
	if !c.Success || c.StatusCode != 200 {
		t.Fatalf("attendu un succès via le proxy : %+v", c)
	}
	if !c.ViaProxy || connects.Load() != 1 {
		t.Fatalf("via_proxy = %v, CONNECT reçus : %d", c.ViaProxy, connects.Load())
	}
	if c.ProxyMs < 70 || c.ProxyMs > 400 {
		t.Errorf("proxy_ms = %.1f, attendu environ 80", c.ProxyMs)
	}
	if c.ConnectMs >= c.ProxyMs {
		t.Errorf("connect_ms = %.1f doit rester la connexion TCP, bien plus courte que la réponse du proxy (%.1f)", c.ConnectMs, c.ProxyMs)
	}
	sum := c.DNSMs + c.ConnectMs + c.ProxyMs + c.TLSMs + c.TTFBMs + c.DownloadMs
	if d := c.TotalMs - sum; d < -1 || d > 30 {
		t.Errorf("somme des phases %.1f, total %.1f : le CONNECT doit être compté (écart %.1f)", sum, c.TotalMs, d)
	}
}

// Audit métrologique (M02) : avec un proxy https, Go négocie TLS avec le proxy, puis envoie CONNECT, puis négocie TLS avec le
// site. Le premier handshake (50 ms ici) est du temps passé avec le proxy : il va dans proxy_ms, pas dans le TLS du site, et
// la somme des phases rejoint le total (il était compté deux fois).
func TestRunViaHTTPSProxyKeepsTargetTLS(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	defer srv.Close()
	raw, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ln := tls.NewListener(raw, &tls.Config{Certificates: srv.TLS.Certificates,
		GetConfigForClient: func(*tls.ClientHelloInfo) (*tls.Config, error) { time.Sleep(50 * time.Millisecond); return nil, nil }})
	addr, connects := serveConnectProxy(t, ln, strings.TrimPrefix(srv.URL, "https://"), 25*time.Millisecond, "", "")
	u, err := proxy.Parse("https://" + addr)
	if err != nil {
		t.Fatal(err)
	}
	proxy.Set(&proxy.Config{Enabled: true, URL: u})
	t.Cleanup(func() { proxy.Set(nil) })

	m := monitor("https://cible.example/")
	m.InsecureTLS = true // le certificat de test du proxy comme celui du site
	c := Run(context.Background(), m)
	if !c.Success || connects.Load() != 1 {
		t.Fatalf("attendu un succès via le proxy https : %+v (CONNECT reçus : %d)", c, connects.Load())
	}
	if c.ProxyMs < 70 {
		t.Errorf("proxy_ms = %.1f : TLS avec le proxy (50) et réponse au CONNECT (25) attendus", c.ProxyMs)
	}
	if c.TLSMs > 40 {
		t.Errorf("tls_ms = %.1f : le TLS du site seul, sans celui du proxy", c.TLSMs)
	}
	sum := c.DNSMs + c.ConnectMs + c.ProxyMs + c.TLSMs + c.TTFBMs + c.DownloadMs
	if d := c.TotalMs - sum; d < -1 || d > 15 {
		t.Errorf("somme des phases %.1f, total %.1f (écart %.1f) : rien ne doit compter deux fois", sum, c.TotalMs, d)
	}
}

// Identifiants refusés : l'erreur dit que c'est le proxy, et le temps d'attente est celui du proxy.
func TestRunViaProxyAuthRefused(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	defer srv.Close()
	addr, _ := fakeConnectProxy(t, strings.TrimPrefix(srv.URL, "https://"), 30*time.Millisecond, "ana", "secret")

	useProxy(t, addr, "ana", "secret")
	m := monitor("https://cible.example/")
	m.InsecureTLS = true
	if c := Run(context.Background(), m); !c.Success {
		t.Fatalf("bons identifiants : %+v", c)
	}
	useProxy(t, addr, "ana", "mauvais")
	c := Run(context.Background(), m)
	if c.Success || !strings.Contains(c.Error, "proxy : le proxy refuse les identifiants (407)") || !c.ViaProxy {
		t.Fatalf("mauvais identifiants : %+v", c)
	}
	if strings.Contains(c.Error, "mauvais") || strings.Contains(c.Error, "secret") {
		t.Errorf("l'erreur ne doit contenir aucun mot de passe : %q", c.Error)
	}
	if c.ProxyMs < 25 {
		t.Errorf("proxy_ms = %.1f : l'attente de la réponse du proxy doit être comptée même quand il refuse", c.ProxyMs)
	}
}

// En HTTP simple, il n'y a pas de CONNECT : la mesure passe par le proxy, sans temps propre.
func TestRunViaProxyPlainHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	defer srv.Close()
	// Un « proxy » HTTP sans tunnel : c'est le serveur lui-même, qui reçoit la requête en forme absolue.
	addr := strings.TrimPrefix(srv.URL, "http://")
	useProxy(t, addr, "", "")
	m := monitor("http://site-inconnu.example/")
	c := Run(context.Background(), m)
	if !c.Success || !c.ViaProxy || c.ProxyMs != 0 {
		t.Fatalf("HTTP via proxy : %+v", c)
	}
}

// Un hôte exclu part en direct, sans proxy.
func TestRunExcludedHostBypassesProxy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	defer srv.Close()
	addr, connects := fakeConnectProxy(t, "127.0.0.1:1", 0, "", "")
	u, _ := proxy.Parse("http://" + addr)
	proxy.Set(&proxy.Config{Enabled: true, URL: u, NoProxy: "*"})
	defer proxy.Set(nil)
	if c := Run(context.Background(), monitor(srv.URL)); !c.Success || c.ViaProxy || connects.Load() != 0 {
		t.Fatalf("hôte exclu : %+v, %d CONNECT", c, connects.Load())
	}
}
