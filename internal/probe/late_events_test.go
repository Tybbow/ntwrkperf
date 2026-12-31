package probe

// Ce que httptrace signale hors de propos : une panne attribuée à la mauvaise étape, un événement qui arrive après la fin de la
// sienne, une connexion qui n'est pas celle de la mesure.

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"monitoring/internal/model"
)

// watch : une mesure et les événements que la sonde a signalés. limit remplace le délai de l'URL, réglé en secondes entières.
func watch(m model.Monitor, limit time.Duration) (model.Check, []Event) {
	var (
		mu   sync.Mutex
		list []Event
	)
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	c := Run(WithObserver(ctx, func(e Event) { mu.Lock(); list = append(list, e); mu.Unlock() }), m)
	mu.Lock()
	defer mu.Unlock()
	return c, append([]Event(nil), list...)
}

// arg : la valeur d'un champ d'un événement ; nil si l'événement ou le champ manque.
func arg(events []Event, name, key string) any {
	for _, e := range events {
		if e.Name != name {
			continue
		}
		for i := 0; i+1 < len(e.Args); i += 2 {
			if e.Args[i] == key {
				return fmt.Sprint(e.Args[i+1])
			}
		}
	}
	return nil
}

// Étape 1 : une redirection complète, en https. Étape 2 : un nom inconnu. La panne est une panne de DNS, et l'adresse de la
// première étape n'est pas celle de la seconde. Les durées de la première restent dans le parcours.
func TestDNSFailureAfterARedirect(t *testing.T) {
	simulDNS(t, map[string]dnsAnswer{"depart.test": {v4: "127.0.0.1"}})
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(30 * time.Millisecond)
		http.Redirect(w, r, "http://inconnu.test/", http.StatusFound)
	}))
	defer srv.Close()
	_, port, _ := net.SplitHostPort(srv.Listener.Addr().String())
	m := monitor("https://depart.test:" + port + "/")
	m.InsecureTLS = true
	c, events := watch(m, 5*time.Second)
	if c.Success || !strings.Contains(c.Error, "no such host") {
		t.Fatalf("un nom inconnu était attendu à la seconde étape : %+v", c)
	}
	if got := arg(events, "http.failed", "phase"); got != "dns" {
		t.Errorf("phase en échec %v, attendu dns", got)
	}
	if c.IP != "" {
		t.Errorf("adresse %q : la seconde étape n'a joint aucun serveur, celle de la première ne la remplace pas", c.IP)
	}
	if c.TLSMs <= 0 || c.TTFBMs < 30 {
		t.Errorf("les phases de la première étape font partie du parcours : %+v", c)
	}
}

// Le serveur répond par une redirection sans lire le corps envoyé : la fin de l'envoi, en erreur, est signalée vers le début de
// l'étape suivante. Elle ne doit rien y changer. L'ordre exact varie d'une fois à l'autre : l'essai est répété.
func TestLateSendEventLeavesTheNextStepAlone(t *testing.T) {
	simulDNS(t, map[string]dnsAnswer{"muet.test": {silent: true}})
	addr := rawServer(t, func(c net.Conn) {
		if _, err := http.ReadRequest(bufio.NewReader(c)); err != nil {
			return
		}
		io.WriteString(c, "HTTP/1.1 302 Found\r\nLocation: http://muet.test/\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
		time.Sleep(50 * time.Millisecond)
	})
	m := monitor("http://" + addr + "/")
	m.Method, m.Body = "POST", strings.Repeat("x", 8<<20)
	for range 12 {
		c, events := watch(m, 200*time.Millisecond)
		if c.Error != "timeout" {
			t.Fatalf("le délai devait finir pendant la résolution de la seconde étape : %+v", c)
		}
		if got := arg(events, "http.failed", "phase"); got != "dns" {
			t.Fatalf("phase en échec %v, attendu dns : aucune requête n'est partie à la seconde étape", got)
		}
		if c.TTFBMs > 50 {
			t.Fatalf("ttfb_ms = %.1f : la seconde étape n'a rien attendu, elle n'a pas envoyé de requête", c.TTFBMs)
		}
		if c.DNSMs < 100 {
			t.Fatalf("dns_ms = %.1f, attendu presque tout le délai", c.DNSMs)
		}
	}
}

// Avec un serveur DNS de secours, c'est la sonde qui résout le nom : la connexion au serveur DNS n'est pas celle de la mesure.
func TestConnectionToTheDNSServerIsNotMeasured(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok") }))
	defer srv.Close()
	_, port, _ := net.SplitHostPort(srv.Listener.Addr().String())
	simulDNS(t, map[string]dnsAnswer{"site.test": {v4: "127.0.0.1", delay: 40 * time.Millisecond}})
	SetDNSServer(DNSAddr() + "," + DNSAddr())
	c, events := watch(monitor("http://site.test:"+port+"/"), 5*time.Second)
	if !c.Success {
		t.Fatalf("%+v", c)
	}
	var order []string
	for _, e := range events {
		if strings.HasPrefix(e.Name, "dns.") || strings.HasPrefix(e.Name, "tcp.") {
			order = append(order, e.Name)
		}
	}
	if got := strings.Join(order, " "); got != "dns.started dns.completed tcp.started tcp.connected" {
		t.Errorf("connexions signalées : %s ; une seule est attendue, après la résolution", got)
	}
	if c.DNSMs < 40 || c.ConnectMs > 20 {
		t.Errorf("dns_ms = %.1f, connect_ms = %.1f : l'attente du serveur DNS est du DNS", c.DNSMs, c.ConnectMs)
	}
}
