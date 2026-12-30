package probe

// Serveurs de simulation des tests : tout est local et déterministe, aucun service d'Internet n'est interrogé.

import (
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// dnsAnswer : ce que le serveur DNS simulé répond pour un nom.
type dnsAnswer struct {
	v4, v6 string        // adresses rendues ; vides : le nom existe mais n'a pas d'adresse de cette famille
	rcode  byte          // 0 : réponse ; 2 : serveur en échec ; 3 : nom inconnu
	delay  time.Duration // attente avant de répondre
	silent bool          // ne répond jamais
}

// simulDNS lance un serveur DNS local et l'impose à la sonde jusqu'à la fin du test. Un nom absent de la table est inconnu.
func simulDNS(t *testing.T, names map[string]dnsAnswer) {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	wg.Go(func() {
		buf := make([]byte, 512)
		for {
			n, from, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			q := append([]byte(nil), buf[:n]...)
			var labels []string
			i := 12
			for i < n && q[i] != 0 {
				labels = append(labels, string(q[i+1:i+1+int(q[i])]))
				i += int(q[i]) + 1
			}
			if i+5 > n {
				continue
			}
			qtype, end := q[i+2], i+5
			ans, known := names[strings.ToLower(strings.Join(labels, "."))]
			if !known {
				ans.rcode = 3
			}
			if ans.silent {
				continue
			}
			resp := append([]byte(nil), q[:end]...)
			resp[2], resp[3] = 0x81, 0x80|ans.rcode
			copy(resp[6:12], make([]byte, 6))
			var ip []byte
			switch {
			case ans.rcode != 0:
			case qtype == 1 && ans.v4 != "":
				ip = net.ParseIP(ans.v4).To4()
			case qtype == 28 && ans.v6 != "":
				ip = net.ParseIP(ans.v6).To16()
			}
			if ip != nil {
				resp[7] = 1
				resp = append(resp, 0xC0, 0x0C, 0, qtype, 0, 1, 0, 0, 0, 60, 0, byte(len(ip)))
				resp = append(resp, ip...)
			}
			wg.Go(func() {
				time.Sleep(ans.delay)
				pc.WriteTo(resp, from)
			})
		}
	})
	SetDNSServer(pc.LocalAddr().String())
	t.Cleanup(func() { SetDNSServer(""); pc.Close(); wg.Wait() })
}

// rawServer : un serveur TCP qui traite chaque connexion lui-même, pour les réponses qu'un vrai serveur HTTP n'écrirait pas.
func rawServer(t *testing.T, serve func(net.Conn)) (addr string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	wg.Go(func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			wg.Go(func() { defer c.Close(); serve(c) })
		}
	})
	t.Cleanup(func() { ln.Close(); wg.Wait() })
	return ln.Addr().String()
}

// closedPort : une adresse locale où rien n'écoute.
func closedPort(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().String()
}
