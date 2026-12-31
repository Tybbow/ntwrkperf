package probe

// Serveurs de simulation des tests : tout est local et déterministe, aucun service d'Internet n'est interrogé.

import (
	"errors"
	"math"
	"net"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// dnsAnswer : ce que le serveur DNS simulé répond pour un nom.
type dnsAnswer struct {
	v4, v6 string        // adresses rendues ; vides : le nom existe mais n'a pas d'adresse de cette famille
	rcode  byte          // 0 : réponse ; 2 : serveur en échec ; 3 : nom inconnu
	delay  time.Duration // attente avant de répondre
	silent bool          // ne répond jamais
	clock  *clock        // note les questions reçues et les réponses envoyées
}

// clock : ce qu'un serveur d'essai note de son côté, avec sa propre lecture de l'heure. Sert de référence aux mesures de la sonde.
type clock struct {
	mu sync.Mutex
	at map[string][]time.Time
}

func (c *clock) mark(name string) {
	now := time.Now()
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.at == nil {
		c.at = map[string][]time.Time{}
	}
	c.at[name] = append(c.at[name], now)
}

// ms : de la première marque from à la dernière marque to, en millisecondes.
func (c *clock) ms(from, to string) float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	a, b := c.at[from], c.at[to]
	if len(a) == 0 || len(b) == 0 {
		return math.NaN()
	}
	return float64(b[len(b)-1].Sub(a[0]).Nanoseconds()) / 1e6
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
			ans.clock.mark("question")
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
				ans.clock.mark("réponse")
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

// fullPort : une adresse locale qui ne répond pas aux demandes de connexion, comme une machine derrière un pare-feu : la file
// d'attente du port est pleine, le noyau ignore les suivantes. accept prend la première connexion de la file, ou attend la
// prochaine deux secondes au plus, puis la ferme : une place se libère.
func fullPort(t *testing.T, v6 bool) (addr string, accept func() bool) {
	t.Helper()
	family, sa := syscall.AF_INET, syscall.Sockaddr(&syscall.SockaddrInet4{Addr: [4]byte{127, 0, 0, 1}})
	if v6 {
		family, sa = syscall.AF_INET6, &syscall.SockaddrInet6{Addr: [16]byte{15: 1}}
	}
	fd, err := syscall.Socket(family, syscall.SOCK_STREAM, 0)
	if err != nil {
		t.Skip("famille d'adresses absente :", err)
	}
	t.Cleanup(func() { syscall.Close(fd) })
	if err := errors.Join(syscall.Bind(fd, sa), syscall.Listen(fd, 0),
		syscall.SetsockoptTimeval(fd, syscall.SOL_SOCKET, syscall.SO_RCVTIMEO, &syscall.Timeval{Sec: 2})); err != nil {
		t.Skip("port d'essai impossible :", err)
	}
	got, _ := syscall.Getsockname(fd)
	switch a := got.(type) {
	case *syscall.SockaddrInet4:
		addr = net.JoinHostPort("127.0.0.1", strconv.Itoa(a.Port))
	case *syscall.SockaddrInet6:
		addr = net.JoinHostPort("::1", strconv.Itoa(a.Port))
	}
	for range 4 {
		c, err := net.DialTimeout("tcp", addr, 100*time.Millisecond)
		if err != nil {
			return addr, func() bool {
				n, _, err := syscall.Accept(fd)
				if err == nil {
					syscall.Close(n)
				}
				return err == nil
			}
		}
		t.Cleanup(func() { c.Close() })
	}
	t.Skip("ce système accepte plus de connexions que la file n'en contient")
	return "", nil
}
