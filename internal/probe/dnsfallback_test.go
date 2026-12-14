package probe

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"monitoring/internal/model"
)

// fakeDNS : un serveur DNS en UDP. rcode 0 : répond 127.0.0.1 ; 3 : « le nom n'existe pas » ; -1 : ne répond jamais.
// Compte les questions reçues.
type fakeDNS struct {
	addr  string
	asked chan string
}

func startFakeDNS(t *testing.T, rcode int) *fakeDNS {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pc.Close() })
	f := &fakeDNS{addr: pc.LocalAddr().String(), asked: make(chan string, 64)}
	go func() {
		buf := make([]byte, 512)
		for {
			n, from, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			q := append([]byte(nil), buf[:n]...)
			f.asked <- "q"
			if rcode < 0 || n < 12 {
				continue
			}
			// Fin de la question : nom, puis type et classe.
			i := 12
			for i < n && q[i] != 0 {
				i += int(q[i]) + 1
			}
			end := i + 1 + 4
			if end > n {
				continue
			}
			qtype := int(q[i+1])<<8 | int(q[i+2])
			resp := append([]byte(nil), q[:end]...)
			resp[2], resp[3] = 0x81, 0x80|byte(rcode) // réponse, récursion disponible, code d'erreur
			resp[6], resp[7], resp[8], resp[9], resp[10], resp[11] = 0, 0, 0, 0, 0, 0
			if rcode == 0 && qtype == 1 { // A
				resp[7] = 1
				resp = append(resp, 0xC0, 0x0C, 0, 1, 0, 1, 0, 0, 0, 60, 0, 4, 127, 0, 0, 1)
			}
			pc.WriteTo(resp, from)
		}
	}()
	return f
}

func TestDNSServerForList(t *testing.T) {
	for in, want := range map[string]string{
		"cloudflare, google":        "1.1.1.1:53,8.8.8.8:53",
		"10.0.0.53,cloudflare":      "10.0.0.53:53,1.1.1.1:53",
		"systeme,google":            "systeme,8.8.8.8:53",
		"cloudflare,systeme,google": "1.1.1.1:53,systeme,8.8.8.8:53",
		"systeme":                   "",
	} {
		if got, err := DNSServerFor(in); err != nil || got != want {
			t.Errorf("DNSServerFor(%q) = %q, %v ; attendu %q", in, got, err, want)
		}
	}
	for _, in := range []string{"cloudflare,google,10.0.0.53,8.8.4.4", "cloudflare,,google,systeme,x", "cloudflare,quad9"} {
		if got, err := DNSServerFor(in); err == nil {
			t.Errorf("DNSServerFor(%q) = %q, une erreur était attendue", in, got)
		}
	}
}

func TestLookupFallsBackOnlyWhenTheServerFails(t *testing.T) {
	good := startFakeDNS(t, 0)
	silent := startFakeDNS(t, -1)
	missing := startFakeDNS(t, 3)
	ctx := context.Background()

	// Le principal ne répond pas : le secours donne l'adresse, et on sait lequel a répondu.
	// Le résolveur interroge A et AAAA en parallèle : le témoin est protégé comme dans probe.run.
	var (
		mu   sync.Mutex
		used string
	)
	start := time.Now()
	ips, err := lookupWithFallback(ctx, []string{silent.addr, good.addr}, "exemple.test", func(h string) { mu.Lock(); used = h; mu.Unlock() })
	if err != nil || len(ips) == 0 || !ips[0].IP.IsLoopback() {
		t.Fatalf("secours : %v %v", ips, err)
	}
	mu.Lock()
	got := used
	mu.Unlock()
	if got != "127.0.0.1" || time.Since(start) < fallbackAfter {
		t.Errorf("le secours aurait dû attendre le délai du principal : %v (%s)", time.Since(start), got)
	}

	// Le principal dit « ce nom n'existe pas » : réponse définitive, le secours n'est pas interrogé.
	for len(good.asked) > 0 {
		<-good.asked
	}
	_, err = lookupWithFallback(ctx, []string{missing.addr, good.addr}, "inconnu.test", nil)
	if err == nil || !strings.Contains(err.Error(), "no such host") {
		t.Fatalf("NXDOMAIN attendu : %v", err)
	}
	if len(good.asked) != 0 {
		t.Errorf("le secours a été interrogé pour un nom inexistant")
	}

	// Le principal répond : le secours n'est jamais interrogé.
	for len(silent.asked) > 0 {
		<-silent.asked
	}
	_, err = lookupWithFallback(ctx, []string{good.addr, silent.addr}, "exemple.test", nil)
	if err != nil || len(silent.asked) != 0 {
		t.Errorf("principal : %v, questions au secours : %d", err, len(silent.asked))
	}
}

func TestRunUsesTheFallbackDNS(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	defer srv.Close()
	_, port, _ := net.SplitHostPort(srv.Listener.Addr().String())
	silent := startFakeDNS(t, -1)
	good := startFakeDNS(t, 0)

	old := DNSAddr()
	SetDNSServer(silent.addr + "," + good.addr)
	defer SetDNSServer(old)

	m := model.Monitor{URL: "http://exemple.test:" + port + "/", Method: "GET", TimeoutSeconds: 20, MaxBodyBytes: 1 << 20}
	c := Run(context.Background(), m)
	if !c.Success {
		t.Fatalf("la mesure doit réussir avec le DNS de secours : %s", c.Error)
	}
	if c.DNSServer != "127.0.0.1" || c.IP != "127.0.0.1" {
		t.Errorf("serveur DNS %q, adresse %q", c.DNSServer, c.IP)
	}
	// Le temps perdu avec le principal est dans la phase DNS.
	if c.DNSMs < float64(fallbackAfter/time.Millisecond) {
		t.Errorf("DNS %.0f ms : le temps perdu avec le principal manque", c.DNSMs)
	}
}
