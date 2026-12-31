package probe

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/binary"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// secret : ce qui ne doit jamais ressortir d'une mesure : ni de son erreur, ni des en-têtes gardés ou montrés.
const secret = "VALEUR-SECRETE"

func TestErrorsNeverCarrySecrets(t *testing.T) {
	simulDNS(t, map[string]dnsAnswer{"a.test": {v4: "127.0.0.1"}, "b.test": {v4: "127.0.0.1"}, "vide.test": {}})
	refused := closedPort(t)
	_, refusedPort, _ := net.SplitHostPort(refused)
	secure := httptest.NewUnstartedServer(http.NotFoundHandler())
	secure.Config.ErrorLog = log.New(io.Discard, "", 0)
	secure.StartTLS()
	defer secure.Close()
	_, securePort, _ := net.SplitHostPort(secure.Listener.Addr().String())

	var dest string // où la première étape redirige
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header()["Location"] = []string{dest}
		w.WriteHeader(http.StatusFound)
	}))
	defer first.Close()
	_, port, _ := net.SplitHostPort(first.Listener.Addr().String())

	q := "/connexion?ticket=" + secret + "&lang=fr"
	for _, c := range []struct{ name, dest, want string }{
		{"DNS, nom inconnu", "http://inconnu.test" + q, `Get "http://inconnu.test/connexion?ticket=[masqué]&lang=[masqué]": dial tcp: lookup inconnu.test on 127.0.0.1:`},
		{"TCP refusé", "http://b.test:" + refusedPort + q, "connect: connection refused"},
		{"certificat inconnu", "https://b.test:" + securePort + q, "x509: "},
		{"identifiant dans l'adresse", "http://jean:" + secret + "@b.test:" + refusedPort + "/", "connect: connection refused"},
		{"fragment", "http://b.test:" + refusedPort + "/#jeton=" + secret, "connect: connection refused"},
		{"adresse illisible", "http://[::1/?ticket=" + secret, "adresse de redirection invalide"},
		{"port illisible", "http://b.test:" + secret + "/", "adresse de redirection invalide"},
		{"adresse d'une application", "monapp://retour?code=" + secret, "protocole monapp non pris en charge"},
		{"sans hôte", "http:///x?ticket=" + secret, "adresse de redirection invalide"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dest = c.dest
			chk, resp := Inspect(context.Background(), monitor("http://a.test:"+port+"/?jeton="+secret))
			if chk.Success || strings.Contains(chk.Error, secret) || !strings.Contains(chk.Error, c.want) {
				t.Errorf("erreur = %s\nattendu : « %s », sans la valeur", chk.Error, c.want)
			}
			if s := fmt.Sprint(resp.Headers); strings.Contains(s, secret) {
				t.Errorf("la valeur ressort dans les en-têtes : %s", s)
			}
		})
	}
}

// Une réponse illisible est citée par Go dans son erreur : une ligne d'en-tête peut porter un cookie ou un jeton.
func TestMalformedAnswersAreNotQuoted(t *testing.T) {
	answer := func(raw string) string {
		return "http://" + rawServer(t, func(c net.Conn) {
			if _, err := http.ReadRequest(bufio.NewReader(c)); err == nil {
				io.WriteString(c, raw)
			}
		})
	}
	for name, raw := range map[string]string{
		"première ligne":      secret + "\r\n\r\n",
		"code":                "HTTP/1.1 " + secret + " OK\r\n\r\n",
		"version":             "HTTP/" + secret + " 200 OK\r\n\r\n",
		"ligne d'en-tête":     "HTTP/1.1 200 OK\r\nX-Jeton " + secret + "\r\n\r\n",
		"première en-tête":    "HTTP/1.1 200 OK\r\n X-Jeton: " + secret + "\r\n\r\n",
		"longueur":            "HTTP/1.1 200 OK\r\nContent-Length: " + secret + "\r\n\r\n",
		"deux longueurs":      "HTTP/1.1 200 OK\r\nContent-Length: 1\r\nContent-Length: 2" + secret + "\r\n\r\n",
		"codage du transfert": "HTTP/1.1 200 OK\r\nTransfer-Encoding: " + secret + "\r\n\r\n",
		"morceau":             "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n" + secret + "\r\n",
		"en-tête final":       "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\nTrailer: X-Fin\r\n\r\n0\r\n" + secret + "\r\n\r\n",
		"compression":         "HTTP/1.1 200 OK\r\nContent-Encoding: gzip\r\nContent-Length: 14\r\n\r\n" + secret,
	} {
		t.Run(name, func(t *testing.T) {
			chk := Run(context.Background(), monitor(answer(raw)+"/"))
			if chk.Error == "" || strings.Contains(chk.Error, secret) {
				t.Errorf("erreur = %q : une cause est attendue, sans ce que le serveur a répondu", chk.Error)
			}
		})
	}
}

// En HTTP/2, le serveur joint un texte libre à la fermeture d'une connexion (GOAWAY).
func TestGoAwayTextIsNotQuoted(t *testing.T) {
	srv := httptest.NewUnstartedServer(nil)
	srv.StartTLS() // seulement pour son certificat
	cert := srv.TLS.Certificates
	srv.Close()
	addr := rawServer(t, func(raw net.Conn) {
		c := tls.Server(raw, &tls.Config{Certificates: cert, NextProtos: []string{"h2"}})
		if _, err := io.ReadFull(c, make([]byte, len("PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n"))); err != nil {
			return
		}
		frame := func(kind byte, payload []byte) {
			h := binary.BigEndian.AppendUint32(nil, uint32(len(payload)))[1:]
			c.Write(append(append(h, kind, 0, 0, 0, 0, 0), payload...))
		}
		frame(4, nil)                                                                 // SETTINGS
		frame(7, append([]byte{0, 0, 0, 1, 0, 0, 0, 11}, []byte("debug "+secret)...)) // GOAWAY, « ralentissez »
		c.SetReadDeadline(time.Now().Add(100 * time.Millisecond))                     // puis la connexion se ferme sans réponse
		io.Copy(io.Discard, c)
	})
	m := monitor("https://" + addr + "/")
	m.InsecureTLS = true
	chk := Run(context.Background(), m)
	if !strings.Contains(chk.Error, "GOAWAY") || strings.Contains(chk.Error, secret) {
		t.Errorf("erreur = %q : GOAWAY attendu, sans le texte du serveur", chk.Error)
	}
}

// Le détail d'une réponse masque ce qui peut porter un secret, dans le test d'une URL comme dans une page conservée.
func TestResponseHeadersAreMasked(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		h := w.Header()
		h.Set("Set-Cookie", "session="+secret+"; Path=/; HttpOnly")
		h.Set("X-Api-Key", secret)
		h.Set("WWW-Authenticate", `Digest realm="Zone", nonce="`+secret+`"`)
		h.Set("Location", "/suite?code="+secret)
		h.Set("Link", "</suivant?curseur="+secret+">; rel=next")
		h.Set("Server", "nginx")
		w.WriteHeader(http.StatusFound)
	}))
	defer srv.Close()
	m := monitor(srv.URL)
	m.FollowRedirects = false
	_, resp := Inspect(context.Background(), m)
	_, page := RunTrace(context.Background(), m)
	data, _, err := EncodeTrace(page)
	if err != nil {
		t.Fatal(err)
	}
	kept, err := DecodeTrace(data, false)
	if err != nil {
		t.Fatal(err)
	}
	for name, headers := range map[string][]Header{"test d'une URL": resp.Headers, "page conservée": kept.Headers} {
		got := map[string]string{}
		for _, h := range headers {
			got[h.Name] = h.Value
			if strings.Contains(h.Value, secret) {
				t.Errorf("%s : %s = %s", name, h.Name, h.Value)
			}
		}
		if got["Set-Cookie"] != "session=[masqué]; Path=/; HttpOnly" || got["Location"] != "/suite?code=[masqué]" || got["Server"] != "nginx" {
			t.Errorf("%s : ce qui sert au diagnostic doit rester : %v", name, got)
		}
	}
	// Une page gardée par une version précédente est masquée à la lecture.
	old, _, err := EncodeTrace(Trace{Proto: "HTTP/1.1", Status: 200, Headers: []Header{{"X-Api-Key", secret}, {"Location", "/?t=" + secret}}})
	if err != nil {
		t.Fatal(err)
	}
	if v, err := DecodeTrace(old, false); err != nil || strings.Contains(fmt.Sprint(v.Headers), secret) {
		t.Errorf("ancienne page conservée : %v, %v", v.Headers, err)
	}
}
