package proxy

import (
	"bufio"
	"context"
	"encoding/base64"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	u, err := Parse(" http://proxy.example:3128 ")
	if err != nil || u.Host != "proxy.example:3128" {
		t.Fatalf("adresse valide : %v %v", u, err)
	}
	if u, _ := Parse("https://proxy.example"); u == nil || u.Host != "proxy.example:443" {
		t.Errorf("port par défaut : %v", u)
	}
	for _, bad := range []string{"", "proxy.example:3128", "socks5://p.example:1080", "http://a:b@p.example:3128", "http://p.example:3128/chemin", "http://:3128"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("%q devrait être refusée", bad)
		}
	}
}

// Le compte d'un mot de passe enregistré : protocole, hôte, port et identifiant. Le port par défaut et la casse ne le changent pas.
func TestSameAccount(t *testing.T) {
	account := func(raw, user string) Config {
		u, err := Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		return Config{URL: u, User: user}
	}
	saved := account("http://proxy.example", "ana")
	for _, c := range []struct {
		raw, user string
		want      bool
	}{
		{"http://proxy.example", "ana", true},
		{"HTTP://Proxy.Example:80/", "ana", true},
		{"http://proxy.example:3128", "ana", false},
		{"https://proxy.example:80", "ana", false},
		{"http://autre.proxy.example", "ana", false},
		{"http://proxy.example", "Ana", false},
		{"http://proxy.example", "", false},
	} {
		if got := account(c.raw, c.user).SameAccount(saved); got != c.want {
			t.Errorf("%s (%s) : %v, attendu %v", c.raw, c.user, got, c.want)
		}
	}
	if (Config{User: "ana"}).SameAccount(Config{User: "ana"}) {
		t.Error("sans adresse, aucun compte")
	}
}

func TestExcluded(t *testing.T) {
	list := "wiki.entreprise.fr, .interne.example\n10.0.0.0/8 192.168.1.5 ; autre.org"
	for host, want := range map[string]bool{
		"wiki.entreprise.fr": true, "entreprise.fr": false, "a.interne.example": true, "interne.example": true,
		"10.2.3.4": true, "11.2.3.4": false, "192.168.1.5": true, "192.168.1.6": false, "autre.org": true, "x.autre.org": true,
		"localhost": true, "127.0.0.1": true, "::1": true, "example.com": false, "WIKI.Entreprise.FR": true,
	} {
		if got := Excluded(list, host); got != want {
			t.Errorf("%q : %v, attendu %v", host, got, want)
		}
	}
	if !Excluded("*", "example.com") {
		t.Error("« * » exclut tout")
	}
	if Excluded("", "example.com") {
		t.Error("liste vide : rien d'exclu")
	}
}

func TestFor(t *testing.T) {
	defer Set(nil)
	req, _ := http.NewRequest("GET", "https://www.example.com/", nil)
	u, _ := Parse("http://proxy.example:3128")
	Set(&Config{Enabled: true, URL: u, User: "ana", Password: "p@ss:/", NoProxy: "interne.example"})
	got, err := For(req)
	if err != nil || got == nil || got.Host != "proxy.example:3128" || got.User.Username() != "ana" {
		t.Fatalf("proxy choisi : %v %v", got, err)
	}
	if pw, _ := got.User.Password(); pw != "p@ss:/" {
		t.Errorf("mot de passe : %q", pw)
	}
	if got, _ := For(&http.Request{URL: &url.URL{Scheme: "https", Host: "wiki.interne.example"}}); got != nil {
		t.Errorf("hôte exclu : %v", got)
	}
	Set(&Config{Enabled: false, URL: u})
	if Current() != nil {
		t.Error("désactivé : le proxy de l'administration ne s'applique pas")
	}
}

// Un faux proxy : répond au CONNECT selon les identifiants reçus.
func fakeProxy(t *testing.T, user, pass string) string {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				req, err := http.ReadRequest(bufio.NewReader(c))
				if err != nil {
					return
				}
				want := "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+pass))
				status := "200 Connection established"
				if user != "" && req.Header.Get("Proxy-Authorization") != want {
					status = "407 Proxy Authentication Required"
				}
				c.Write([]byte("HTTP/1.1 " + status + "\r\n\r\n"))
			}()
		}
	}()
	return ln.Addr().String()
}

func TestCheck(t *testing.T) {
	addr := fakeProxy(t, "ana", "secret")
	u, _ := Parse("http://" + addr)
	r, err := Check(context.Background(), Config{URL: u, User: "ana", Password: "secret"})
	if err != nil || r.Status != 200 || r.ConnectMs <= 0 {
		t.Fatalf("identifiants valides : %+v %v", r, err)
	}
	r, err = Check(context.Background(), Config{URL: u, User: "ana", Password: "mauvais"})
	if err != nil || r.Status != 407 || !strings.Contains(Explain(r.Status), "identifiants") {
		t.Fatalf("mauvais mot de passe : %+v %v", r, err)
	}
	// Audit métrologique (M03) : un proxy https se joint en TLS, avec vérification du certificat (celui du test n'est
	// signé par aucune autorité connue), comme dans les mesures.
	tlsProxy := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(407) }))
	defer tlsProxy.Close()
	su, _ := Parse(tlsProxy.URL)
	if _, err := Check(context.Background(), Config{URL: su}); err == nil || !strings.Contains(err.Error(), "négociation TLS") ||
		!strings.Contains(err.Error(), "certificate") {
		t.Fatalf("proxy https au certificat inconnu : %v", err)
	}
	dead, _ := Parse("http://127.0.0.1:1")
	if _, err := Check(context.Background(), Config{URL: dead}); err == nil || strings.Contains(err.Error(), "127.0.0.1") {
		t.Fatalf("proxy injoignable : %v (l'erreur ne recopie pas l'adresse)", err)
	}
}
