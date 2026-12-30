package redact

import (
	"math/rand/v2"
	"strings"
	"testing"
)

func TestURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://exemple.fr/":                                               "https://exemple.fr/",
		"https://exemple.fr":                                                "https://exemple.fr",
		"https://exemple.fr/connexion?ticket=ABC&lang=fr":                   "https://exemple.fr/connexion?ticket=[masqué]&lang=[masqué]",
		"https://jean:secret@exemple.fr:8443/a#jeton=1":                     "https://exemple.fr:8443/a",
		"https://exemple.fr/#access_token=1":                                "https://exemple.fr/",
		"https://exemple.fr/reset/5f2c9a7b1e4d4c0a9b7e":                     "https://exemple.fr/reset/[masqué]",
		"https://exemple.fr/i/3f2504e0-4f89-11d3-9a0c-0305e82c3301/ok":      "https://exemple.fr/i/[masqué]/ok",
		"https://exemple.fr/r/kLm-0pQ_rStUvWx9z-AbCd":                       "https://exemple.fr/r/[masqué]",
		"https://exemple.fr/v/eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOjF9.AbC-_x":     "https://exemple.fr/v/[masqué]",
		"https://exemple.fr/guide-2026-supervision-des-applications-metier": "https://exemple.fr/guide-2026-supervision-des-applications-metier",
		"https://exemple.fr/page;jsessionid=1A2B?x=1":                       "https://exemple.fr/page;jsessionid=[masqué]?x=[masqué]",
		"https://exemple.fr/token=ABC/fin":                                  "https://exemple.fr/token=[masqué]/fin",
		"https://exemple.fr/a%20b?x=1":                                      "https://exemple.fr/a%20b?x=[masqué]",
		"/login?next=%2Faccueil":                                            "/login?next=[masqué]",
		"//autre.fr/x?y=1":                                                  "//autre.fr/x?y=[masqué]",
		"?code=42":                                                          "?code=[masqué]",
		"https://exemple.fr/?wsdl":                                          "https://exemple.fr/?wsdl",
		"https://exemple.fr/?123456":                                        "https://exemple.fr/?[masqué]",
		"https://exemple.fr/?eyJhbGciOiJIUzI1NiJ9":                          "https://exemple.fr/?[masqué]",
		"https://exemple.fr/?a=&b=2":                                        "https://exemple.fr/?a=&b=[masqué]",
		"https://exemple.fr/desabonner/jean@exemple.fr":                     "https://exemple.fr/desabonner/[masqué]",
		"https://exemple.fr/@jean/article":                                  "https://exemple.fr/@jean/article",
		"mailto:jean@exemple.fr?subject=x":                                  "mailto:[masqué]",
		"https:/exemple.fr/x":                                               "https:[masqué]",
		"monapp://retour?code=42":                                           "monapp://retour?code=[masqué]",
		"http://[2001:db8::1]:8080/x?t=1":                                   "http://[2001:db8::1]:8080/x?t=[masqué]",
		// Adresses illisibles : seuls le protocole et l'hôte restent, s'ils sont sûrs.
		"https://exemple.fr/%zz?t=1":          "https://exemple.fr/[masqué]",
		"https://jean:mot/de%zz@exemple.fr/x": "[masqué]",
		"http://jean:1234@exemple.fr/%zz":     "[masqué]",
		"http://[::1/?t=secret":               "[masqué]",
		"":                                    "",
	} {
		if got := URL(in); got != want {
			t.Errorf("%s\n obtenu  %s\n attendu %s", in, got, want)
		} else if again := URL(got); again != got {
			t.Errorf("%s : une deuxième passe change le texte : %s", got, again)
		}
	}
}

func TestError(t *testing.T) {
	for in, want := range map[string]string{
		"timeout": "timeout", "statut 503": "statut 503", "statut 503 (attendu 200-299)": "statut 503 (attendu 200-299)", "": "",
		// Messages de Go : l'adresse est nettoyée, la cause reste entière.
		`Get "https://exemple.fr/a?ticket=VALEUR": dial tcp: lookup exemple.fr on 1.1.1.1:53: no such host`:                                                 `Get "https://exemple.fr/a?ticket=[masqué]": dial tcp: lookup exemple.fr on 1.1.1.1:53: no such host`,
		`Post "http://127.0.0.1:1/": dial tcp 127.0.0.1:1: connect: connection refused`:                                                                     `Post "http://127.0.0.1:1/": dial tcp 127.0.0.1:1: connect: connection refused`,
		`Get "https://exemple.fr/": stream error: stream ID 1; INTERNAL_ERROR; received from peer`:                                                          `Get "https://exemple.fr/": stream error: stream ID 1; INTERNAL_ERROR; received from peer`,
		`Get "https://exemple.fr/": tls: failed to verify certificate: x509: certificate is valid for a.fr, not b.fr`:                                       `Get "https://exemple.fr/": tls: failed to verify certificate: x509: certificate is valid for a.fr, not b.fr`,
		`Get "mailto:x@y.fr": unsupported protocol scheme "mailto"`:                                                                                         `Get "mailto:[masqué]": unsupported protocol scheme "mailto"`,
		`Get "/x?t=VALEUR": failed to parse Location header "http://[::1/?t=VALEUR": parse "http://[::1/?t=VALEUR": missing ']' in host`:                    `Get "/x?t=[masqué]": failed to parse Location header "[masqué]": parse "[masqué]": missing ']' in host`,
		`parse "http://jean:mo/t@exemple.fr": invalid port ":mo" after host`:                                                                                `parse "[masqué]": invalid port "[masqué]" after host`,
		`Get "https://exemple.fr/": invalid proxy address "http://jean:VAL%zz@proxy:3128": parse "http://jean:VAL%zz@proxy:3128": invalid URL escape "%zz"`: `Get "https://exemple.fr/": invalid proxy address "[masqué]": parse "[masqué]": invalid URL escape "[masqué]"`,
		// Ce que Go recopie de la réponse du serveur.
		`Get "http://exemple.fr/": net/http: HTTP/1.x transport connection broken: malformed HTTP response "VALEUR"`:             `Get "http://exemple.fr/": net/http: HTTP/1.x transport connection broken: malformed HTTP response "[masqué]"`,
		`Get "http://exemple.fr/": net/http: HTTP/1.x transport connection broken: malformed MIME header line: VALEUR`:           `Get "http://exemple.fr/": net/http: HTTP/1.x transport connection broken: malformed MIME header line`,
		`lecture du body: http2: server sent GOAWAY and closed the connection; LastStreamID=1, ErrCode=NO_ERROR, debug="VALEUR"`: `lecture du body: http2: server sent GOAWAY and closed the connection; LastStreamID=1, ErrCode=NO_ERROR, debug="[masqué]"`,
		`lecture du body: unexpected EOF`:      `lecture du body: unexpected EOF`,
		`erreur "VALEUR jamais refermée`:       `erreur "[masqué]"`,
		`voir https://exemple.fr/a?t=VALEUR.`:  `voir https://exemple.fr/a?t=[masqué].`,
		`voir https://exemple.fr/a?t=VALEUR).`: `voir https://exemple.fr/a?t=[masqué]).`,
		// Vérifications : le texte attendu est public, la valeur attendue d'une condition JSON ne l'est pas.
		`texte attendu introuvable dans la réponse: "https://exemple.fr/?v=3"`: `texte attendu introuvable dans la réponse: "https://exemple.fr/?v=3"`,
		`$.cle == "VALEUR" : condition non remplie`:                            `$.cle : condition non remplie`,
		`$["a"].n >= 12 : valeur introuvable`:                                  `$["a"].n : valeur introuvable`,
		`$.actif : valeur absente ou fausse`:                                   `$.actif : valeur absente ou fausse`,
	} {
		got := Error(in)
		if got != want {
			t.Errorf("%s\n obtenu  %s\n attendu %s", in, got, want)
		} else if again := Error(got); again != got {
			t.Errorf("%s : une deuxième passe change le texte : %s", got, again)
		}
	}
}

func TestHeader(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		{"Set-Cookie", "session=abc; Path=/; HttpOnly; Secure; SameSite=Lax; Max-Age=60", "session=[masqué]; Path=/; HttpOnly; Secure; SameSite=Lax; Max-Age=60"},
		{"Set-Cookie", "session=(valeur non gardée)", "session=[masqué]"}, // page gardée par une version précédente
		{"Set-Cookie", "a=b; jeton=c; path=/x/5f2c9a7b1e4d4c0a9b7e", "a=[masqué]; path=/x/[masqué]"},
		{"X-Api-Key", "abc", Mask},
		{"X-CSRF-Token", "abc", Mask},
		{"X-Username", "jean", Mask},
		{"WWW-Authenticate", `Digest realm="Zone", nonce="abc"`, "Digest " + Mask},
		{"WWW-Authenticate", "Negotiate", "Negotiate"},
		{"Location", "https://jean:x@exemple.fr/cb?code=42", "https://exemple.fr/cb?code=[masqué]"},
		{"Location", "/cb?code=42", "/cb?code=[masqué]"},
		{"Refresh", "0; url=/cb?t=1", "0; url=/cb?t=[masqué]"},
		{"Refresh", "5", "5"},
		{"Link", "</style.css?v=1>; rel=preload, <https://exemple.fr/?t=1>; rel=next", "</style.css?v=[masqué]>; rel=preload, <https://exemple.fr/?t=[masqué]>; rel=next"},
		{"Content-Security-Policy", "default-src 'self' https://*.exemple.fr; report-uri https://r.exemple.fr/x?token=abc; sandbox", "default-src 'self' https://*.exemple.fr; report-uri https://r.exemple.fr/x?token=[masqué]; sandbox"},
		{"X-Debug", "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOjF9.AbC", Mask},
		// Ce qui sert au diagnostic reste entier.
		{"Server", "nginx/1.27", "nginx/1.27"},
		{"X-Request-Id", "3f2504e0-4f89-11d3-9a0c-0305e82c3301", "3f2504e0-4f89-11d3-9a0c-0305e82c3301"},
		{"ETag", `"5f2c9a7b1e4d4c0a9b7e"`, `"5f2c9a7b1e4d4c0a9b7e"`},
		{"Access-Control-Allow-Headers", "Authorization, X-Api-Key", "Authorization, X-Api-Key"},
		{"Keep-Alive", "timeout=5", "timeout=5"},
	} {
		got := Header(c.name, c.in)
		if got != c.want {
			t.Errorf("%s: %s\n obtenu  %s\n attendu %s", c.name, c.in, got, c.want)
		} else if again := Header(c.name, got); again != got {
			t.Errorf("%s : une deuxième passe change le texte : %s", got, again)
		}
	}
}

// Quelle que soit l'adresse, une valeur de paramètre, un mot de passe ou un fragment ne ressort jamais, et une deuxième passe ne
// change rien. Les adresses sont tirées au hasard, bien formées ou non ; la valeur cherchée est un mot qu'aucune règle ne connaît.
func TestNoValueEverComesOut(t *testing.T) {
	const secret = "Zorglub"
	r := rand.New(rand.NewPCG(1, 2))
	pick := func(list ...string) string { return list[r.IntN(len(list))] }
	for range 20000 {
		addr := pick("https://", "http://", "//", "", "monapp://", "https:/", "ftp://") +
			pick("", "", "jean:"+secret+"@", "jean:mo/"+secret+"@", secret+"@", "a%zz:"+secret+"@") +
			pick("exemple.fr", "exemple.fr:8080", "[::1]", "exem ple.fr", "", "exemple.fr:port", "été.fr") +
			pick("", "/", "/a b", "/a/b", "/%zz", "/é", "/x;s="+secret, "/k="+secret) +
			pick("?a="+secret, "?a=1&b="+secret+"&c", "?a[]="+secret, "?a="+secret+"=;x", "?a=%zz"+secret, "?a=\""+secret+"\"", "") +
			pick("", "#"+secret, "#a="+secret)
		clean := URL(addr)
		if strings.Contains(clean, secret) {
			t.Fatalf("adresse %q : la valeur ressort dans %q", addr, clean)
		}
		if again := URL(clean); again != clean {
			t.Fatalf("adresse %q : %q puis %q", addr, clean, again)
		}
	}
}
