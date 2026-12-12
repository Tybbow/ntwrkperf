package netguard

import (
	"context"
	"net/netip"
	"testing"
)

func TestPublic(t *testing.T) {
	for addr, want := range map[string]bool{
		"8.8.8.8": true, "1.1.1.1": true, "93.184.216.34": true, "2606:4700:4700::1111": true,
		"127.0.0.1": false, "::1": false, "10.0.0.5": false, "172.16.3.4": false, "192.168.1.1": false,
		"169.254.169.254": false, "fe80::1": false, "fd00::1": false, "100.64.0.1": false, "0.0.0.0": false,
		"224.0.0.1": false, "240.0.0.1": false, "::ffff:127.0.0.1": false, "::ffff:10.1.2.3": false, "192.0.2.10": false,
	} {
		if got := Public(netip.MustParseAddr(addr)); got != want {
			t.Errorf("Public(%s) = %v, attendu %v", addr, got, want)
		}
	}
}

func TestCheckHost(t *testing.T) {
	for _, h := range []string{"localhost", "127.0.0.1", "10.0.0.1", "[::1]", "169.254.169.254", "intranet", "api.internal", "box.local", "foo.localhost", ""} {
		if err := CheckHost(context.Background(), h); err == nil {
			t.Errorf("CheckHost(%q) accepté", h)
		}
	}
	for _, h := range []string{"8.8.8.8", "1.1.1.1"} {
		if err := CheckHost(context.Background(), h); err != nil {
			t.Errorf("CheckHost(%q) refusé : %v", h, err)
		}
	}
}

func TestControl(t *testing.T) {
	if err := Control("tcp", "127.0.0.1:80", nil); err == nil {
		t.Error("loopback accepté")
	}
	if err := Control("tcp", "8.8.8.8:443", nil); err != nil {
		t.Errorf("adresse publique refusée : %v", err)
	}
	if err := Control("tcp", "nom-sans-ip:80", nil); err == nil {
		t.Error("un nom non résolu doit être refusé à la connexion")
	}
}
