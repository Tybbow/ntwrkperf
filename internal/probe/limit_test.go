package probe

import (
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"monitoring/internal/model"
	"monitoring/internal/netguard"
	"monitoring/internal/proxy"
)

// limitTo change le nombre maximal de redirections jusqu'à la fin du test.
func limitTo(t *testing.T, n int) {
	t.Helper()
	old := MaxRedirects()
	SetMaxRedirects(n)
	t.Cleanup(func() { SetMaxRedirects(old) })
}

func limitText(n int) string {
	return strings.Replace(fmt.Sprintf("le serveur a demandé une nouvelle redirection alors que la limite de %d redirections avait été atteinte", n), "1 redirections", "1 redirection", 1)
}

const loopText = "une boucle de redirections a été détectée"

// router : un serveur local qui choisit sa réponse d'après la requête et son rang (à partir de 1), et note ce qu'il reçoit. to vide :
// réponse finale, avec ce code.
type router struct {
	url  string
	port string
	mu   sync.Mutex
	got  []string // « MÉTHODE /chemin »
}

func newRouter(t *testing.T, secure bool, answer func(n int, r *http.Request) (code int, to string)) *router {
	t.Helper()
	s := &router{}
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.got = append(s.got, r.Method+" "+r.URL.Path)
		n := len(s.got)
		s.mu.Unlock()
		code, to := answer(n, r)
		if to != "" {
			w.Header()["Location"] = []string{to}
		}
		w.WriteHeader(code)
	})
	srv := httptest.NewUnstartedServer(h)
	if secure {
		srv.StartTLS()
	} else {
		srv.Start()
	}
	t.Cleanup(srv.Close)
	s.url = srv.URL
	_, s.port, _ = net.SplitHostPort(srv.Listener.Addr().String())
	return s
}

// received : les requêtes reçues depuis le dernier appel.
func (s *router) received() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.got
	s.got = nil
	return out
}

// refusedAt contrôle un parcours arrêté par le refus d'une redirection : l'étape, la phase, et ce que la mesure garde des étapes faites.
func refusedAt(t *testing.T, name string, c model.Check, r Response, followed int, text string) {
	t.Helper()
	verify(t, c, r)
	if c.Success || c.Error != text || c.FailedPhase != "redirect" || c.FailedStep != followed+1 || *c.Redirects != followed || len(r.Steps) != followed+1 {
		t.Errorf("%s : %d redirections suivies, %d étapes, arrêt %s/%d, erreur %q ; attendu %d, %d, redirect/%d, %q", name,
			*c.Redirects, len(r.Steps), c.FailedPhase, c.FailedStep, c.Error, followed, followed+1, followed+1, text)
	}
	for _, p := range model.TimedPhases {
		if st := c.PhaseStates[p.String()]; st == model.StateFailed || st == model.StateInterrupted {
			t.Errorf("%s : la phase %s n'est pas en cause, état %q", name, p, st)
		}
	}
	for i, s := range r.Steps {
		if s.StatusCode == 0 || s.TotalMs <= 0 {
			t.Errorf("%s : l'étape %d a reçu une réponse, ses mesures doivent rester : %+v", name, i+1, s)
		}
	}
}

// N redirections font une requête initiale et au plus N de plus : la redirection de trop n'est jamais demandée au réseau.
func TestMaxRedirects(t *testing.T) {
	redirects := 0
	s := newRouter(t, false, func(n int, _ *http.Request) (int, string) {
		if n > redirects {
			return 200, ""
		}
		return 302, fmt.Sprintf("/%d", n)
	})
	for _, limit := range []int{1, 2, 3, 9, 10} {
		limitTo(t, limit)
		for _, redirects = range []int{0, 1, limit - 1, limit, limit + 1, limit + 5} {
			for _, scope := range []string{model.MeasurePath, model.MeasureFinal} {
				m := monitor(s.url + "/")
				m.MeasureScope = scope
				c, r, events := journey(m, 5*time.Second)
				name := fmt.Sprintf("limite %d, %d redirections, %s", limit, redirects, scope)
				followed := min(redirects, limit)
				if got := len(s.received()); got != followed+1 {
					t.Errorf("%s : %d requêtes reçues par le serveur, attendu %d", name, got, followed+1)
				}
				if redirects > limit {
					refusedAt(t, name, c, r, limit, limitText(limit))
				} else if verify(t, c, r); !c.Success || c.StatusCode != 200 || *c.Redirects != redirects || c.FailedPhase != "" {
					t.Errorf("%s : %+v", name, c)
				}
				if got := arg(events, "http.started", "max_redirects"); got != fmt.Sprint(limit) {
					t.Errorf("%s : journal, limite %v", name, got)
				}
			}
		}
	}
}

// L'exemple de la demande : une limite de 3, et trois redirections de codes différents.
func TestMaxRedirectsExample(t *testing.T) {
	limitTo(t, 3)
	for _, x := range []struct {
		codes []int
		ok    bool
	}{{[]int{301, 302, 307, 200}, true}, {[]int{301, 302, 307, 302, 200}, false}} {
		s := newRouter(t, false, func(n int, _ *http.Request) (int, string) {
			if code := x.codes[n-1]; code != 200 {
				return code, fmt.Sprintf("/%d", n)
			}
			return 200, ""
		})
		c, r, _ := journey(monitor(s.url+"/"), 5*time.Second)
		if got := len(s.received()); got != 4 {
			t.Errorf("%v : %d requêtes, 4 attendues", x.codes, got)
		}
		if x.ok {
			if verify(t, c, r); !c.Success || *c.Redirects != 3 || c.StatusCode != 200 {
				t.Errorf("%v : %+v", x.codes, c)
			}
			continue
		}
		refusedAt(t, "quatrième redirection", c, r, 3, limitText(3))
	}
}

func TestMaxRedirectsForEachCode(t *testing.T) {
	limitTo(t, 2)
	for _, code := range []int{301, 302, 303, 307, 308} {
		for _, method := range []string{"GET", "POST"} {
			for _, enough := range []bool{true, false} {
				s := newRouter(t, false, func(n int, r *http.Request) (int, string) {
					io.Copy(io.Discard, r.Body)
					if enough && n > 2 {
						return 200, ""
					}
					return code, fmt.Sprintf("/%d", n)
				})
				m := monitor(s.url + "/")
				if m.Method = method; method == "POST" {
					m.Body = "contenu"
				}
				c, r, _ := journey(m, 5*time.Second)
				after := method
				if method == "POST" && code < 307 {
					after = "GET" // comme un navigateur : seuls 307 et 308 gardent la méthode et le corps
				}
				if got, want := s.received(), []string{method + " /", after + " /1", after + " /2"}; !slices.Equal(got, want) {
					t.Errorf("%d %s : reçu %v, attendu %v", code, method, got, want)
				}
				if enough {
					if verify(t, c, r); !c.Success || *c.Redirects != 2 {
						t.Errorf("%d %s : %+v", code, method, c)
					}
				} else {
					refusedAt(t, fmt.Sprint(code, " ", method), c, r, 2, limitText(2))
				}
			}
		}
	}
}

// Une boucle n'est annoncée que si la même requête a reçu deux fois la même redirection. Elle ne raccourcit pas le parcours : une
// adresse demandée de nouveau peut répondre autre chose.
func TestRedirectLoopIsNamed(t *testing.T) {
	to := func(next map[string]string) func(int, *http.Request) (int, string) {
		return func(_ int, r *http.Request) (int, string) { return 302, next[r.URL.Path] }
	}
	for _, x := range []struct {
		name     string
		limit    int
		answer   func(int, *http.Request) (int, string)
		post     bool
		requests int
		text     string // vide : le parcours aboutit
	}{
		{"une page vers elle-même", 9, to(map[string]string{"/a": "/a"}), false, 10, loopText},
		{"une page vers elle-même, limite 1", 1, to(map[string]string{"/a": "/a"}), false, 2, loopText},
		{"deux pages", 9, to(map[string]string{"/a": "/b", "/b": "/a"}), false, 10, loopText},
		{"trois pages", 9, to(map[string]string{"/a": "/b", "/b": "/c", "/c": "/a"}), false, 10, loopText},
		{"trois pages, un tour et une redirection", 3, to(map[string]string{"/a": "/b", "/b": "/c", "/c": "/a"}), false, 4, loopText},
		{"trois pages, un seul tour", 2, to(map[string]string{"/a": "/b", "/b": "/c", "/c": "/a"}), false, 3, limitText(2)},
		{"une boucle après une entrée", 9, to(map[string]string{"/a": "/b", "/b": "/c", "/c": "/b"}), false, 10, loopText},
		{"une adresse nouvelle à chaque fois", 9, func(n int, _ *http.Request) (int, string) { return 302, fmt.Sprintf("/a?ticket=%d", n) }, false, 10, limitText(9)},
		{"un POST puis des GET sur la même page", 1, func(int, *http.Request) (int, string) { return 303, "/a" }, true, 2, limitText(1)},
		{"un POST puis une boucle de GET", 9, func(int, *http.Request) (int, string) { return 303, "/a" }, true, 10, loopText},
		// Des adresses déjà demandées qui finissent par répondre : aucune ne doit être prise pour une boucle.
		{"une page d'attente", 9, func(n int, _ *http.Request) (int, string) {
			if n < 9 {
				return 302, "/a"
			}
			return 200, ""
		}, false, 9, ""},
		{"un retour au départ, qui répond la seconde fois", 9, func(n int, r *http.Request) (int, string) {
			switch {
			case r.URL.Path == "/b":
				return 302, "/a"
			case n == 1:
				return 302, "/b"
			}
			return 200, ""
		}, false, 3, ""},
	} {
		t.Run(x.name, func(t *testing.T) {
			limitTo(t, x.limit)
			s := newRouter(t, false, x.answer)
			m := monitor(s.url + "/a")
			if x.post {
				m.Method, m.Body = "POST", "contenu"
			}
			c, r, events := journey(m, 5*time.Second)
			if got := len(s.received()); got != x.requests {
				t.Errorf("%d requêtes, attendu %d", got, x.requests)
			}
			if x.text == "" {
				if verify(t, c, r); !c.Success || c.StatusCode != 200 || *c.Redirects != x.requests-1 {
					t.Errorf("%+v", c)
				}
				return
			}
			refusedAt(t, x.name, c, r, x.limit, x.text)
			if got := arg(events, "http.redirect_refused", "redirect_index"); got != fmt.Sprint(x.limit+1) {
				t.Errorf("journal : redirection refusée n° %v, attendu %d", got, x.limit+1)
			}
		})
	}
}

// Une adresse à laquelle aucune requête ne peut partir : la redirection est refusée, sans étape ni requête de plus, et la valeur de
// ses paramètres ne sort pas.
func TestInvalidRedirectAddress(t *testing.T) {
	const invalid = "adresse de redirection invalide"
	for to, text := range map[string]string{
		"ftp://b.test/f?ticket=" + secret:                                         invalid + " : protocole ftp non pris en charge",
		"mailto:" + secret + "@b.test":                                            invalid + " : protocole mailto non pris en charge",
		"javascript:alert('" + secret + "')":                                      invalid + " : protocole javascript non pris en charge",
		"un-protocole-bien-trop-long-pour-en-etre-un://b.test/f?ticket=" + secret: invalid,
		"http:///f?ticket=" + secret:                                              invalid,
		"https://:443/f?ticket=" + secret:                                         invalid,
		"http://[::1/f?ticket=" + secret:                                          invalid,
		"http://b.test:port/" + secret:                                            invalid,
		"http://b.test/%zz" + secret:                                              invalid,
		"://" + secret:                                                            invalid,
	} {
		s := newRouter(t, false, func(int, *http.Request) (int, string) { return 302, to })
		c, r, events := journey(monitor(s.url+"/"), 5*time.Second)
		if got := len(s.received()); got != 1 {
			t.Errorf("%q : %d requêtes, 1 attendue", to, got)
		}
		refusedAt(t, to, c, r, 0, text)
		if s := fmt.Sprintf("%+v", c) + fmt.Sprintf("%+v", r); strings.Contains(s, secret) {
			t.Errorf("%q : le secret de l'adresse ressort", to)
		}
		if got := arg(events, "http.failed", "phase"); got != "redirect" {
			t.Errorf("%q : journal, phase %v", to, got)
		}
	}
}

// Une destination interdite à une URL de compte : aucune connexion n'est tentée, et ni la phase TCP ni une autre n'est en cause.
func TestForbiddenRedirectDestination(t *testing.T) {
	simulDNS(t, map[string]dnsAnswer{"interne.test": {v4: "127.0.0.1"}, "deux.test": {v4: "127.0.0.1", v6: "::1"}})
	inside := newRouter(t, false, func(int, *http.Request) (int, string) { return 200, "" })
	for name, dest := range map[string]string{
		"une adresse": "http://127.0.0.1:" + inside.port + "/", "un nom": "http://interne.test:" + inside.port + "/", "un nom, deux adresses": "http://deux.test:" + inside.port + "/",
	} {
		// Dès la première requête, par le chemin d'une URL de compte.
		m := monitor(dest)
		m.SpaceID = 7
		c, r, events := journey(m, 5*time.Second)
		verify(t, c, r)
		if c.Success || c.Error != "adresse interne ou réservée : refusée pour une URL de compte" || c.FailedPhase != "setup" || c.FailedStep != 1 || c.ConnectMs != 0 ||
			c.PhaseStates["connect"] != model.StateSkipped {
			t.Errorf("%s : %+v", name, c)
		}
		if arg(events, "tcp.failed", "step") != nil || arg(events, "tcp.barred", "step") != "1" || arg(events, "http.failed", "phase") != "setup" {
			t.Errorf("%s : journal %+v", name, events)
		}

		// Après une redirection. Les serveurs d'essai sont tous en 127.0.0.1 : le premier est joint sans la garde, le second avec elle.
		first := newRouter(t, false, func(int, *http.Request) (int, string) { return 302, dest })
		free := &net.Dialer{}
		guarded := &net.Dialer{Control: netguard.Control, Resolver: resolverFor(primaryDNS())}
		rec := &recorder{start: time.Now(), emit: func(string, string, ...any) {}, detail: true, base: &http.Transport{
			DisableKeepAlives: true, DialContext: func(ctx context.Context, nw, addr string) (net.Conn, error) {
				if strings.HasSuffix(addr, ":"+first.port) {
					return free.DialContext(ctx, nw, addr)
				}
				return guarded.DialContext(ctx, nw, addr)
			}}}
		_, err := (&http.Client{Transport: rec}).Get(first.url)
		if !errors.Is(err, netguard.ErrInternal) {
			t.Fatalf("%s : %v", name, err)
		}
		c = model.Check{Scope: model.ScopePath, Error: rec.message(err)}
		rec.finish(context.Background(), &c, time.Now(), err)
		steps := rec.steps(c, m)
		if c.Error != "la redirection mène à une adresse interne ou réservée : refusée pour une URL de compte" || c.FailedPhase != "setup" || c.FailedStep != 2 ||
			steps[1].ConnectMs != 0 || steps[1].PhaseStates["connect"] != model.StateSkipped || steps[0].StatusCode != 302 || steps[0].TTFBMs <= 0 {
			t.Errorf("%s, après une redirection : %+v\n%+v", name, c, steps)
		}
		if n := len(first.received()); n != 1 {
			t.Errorf("%s : %d requêtes au premier serveur", name, n)
		}
	}
	if n := len(inside.received()); n != 0 {
		t.Errorf("le serveur interne a reçu %d requêtes", n)
	}
}

// Les chemins que peut prendre un parcours, avec le nombre maximal de redirections puis une de trop : ce que chaque serveur reçoit.
func TestMaxRedirectsOnEveryPath(t *testing.T) {
	const limit = 3
	limitTo(t, limit)
	simulDNS(t, map[string]dnsAnswer{"a.test": {v4: "127.0.0.1"}, "b.test": {v4: "127.0.0.1"}, "www.a.test": {v4: "127.0.0.1"}})
	var (
		redirects int
		next      func(n int) string
		mu        sync.Mutex
		served    int
		allowed   []bool // l'identifiant de l'URL est arrivé avec cette requête
	)
	answer := func(_ int, r *http.Request) (int, string) {
		mu.Lock()
		defer mu.Unlock()
		served++
		allowed = append(allowed, r.Header.Get("Authorization") != "")
		if served > redirects {
			return 200, ""
		}
		return 302, next(served)
	}
	plain, secure := newRouter(t, false, answer), newRouter(t, true, answer)
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(plain.url, "http://"))
	tunnel, connects := fakeConnectProxy(t, "127.0.0.1:"+secure.port, 0, "ana", "secret")
	page := func(base string) func(int) string { return func(n int) string { return fmt.Sprintf("%s/%d", base, n) } }

	for _, x := range []struct {
		name    string
		start   string
		next    func(n int) string
		set     func(m *model.Monitor)
		proxy   string
		tunnels int    // demandes CONNECT par requête en https
		auth    []bool // identifiant attendu à chaque étape
	}{
		{name: "adresses relatives", start: plain.url + "/", next: page("")},
		{name: "http vers https", start: plain.url + "/", next: page(secure.url)},
		{name: "un domaine puis d'autres", start: "http://a.test:" + port + "/", next: func(n int) string {
			return fmt.Sprintf("http://%s:%s/%d", []string{"www.a.test", "b.test", "a.test", "b.test"}[n-1], port, n)
		}},
		{name: "IP imposée", start: "http://impose.example:" + port + "/", next: page(""), set: func(m *model.Monitor) { m.TargetIP = "127.0.0.1" }},
		{name: "identifiant, même origine", start: plain.url + "/", next: page(""), auth: []bool{true, true, true, true},
			set: func(m *model.Monitor) { m.Auth = &model.Auth{Kind: "basic", Username: "robot", Secret: "s3cret"} }},
		{name: "identifiant, autre origine", start: plain.url + "/", next: page(secure.url), auth: []bool{true, false, false, false},
			set: func(m *model.Monitor) { m.Auth = &model.Auth{Kind: "basic", Username: "robot", Secret: "s3cret"} }},
		{name: "proxy, site en https", start: "https://cible.example/", next: page(""), proxy: tunnel, tunnels: 1},
		{name: "proxy, site en http", start: "http://cible.example/", next: page(""), proxy: strings.TrimPrefix(plain.url, "http://")},
	} {
		if x.proxy != "" {
			u, err := proxy.Parse("http://" + x.proxy)
			if err != nil {
				t.Fatal(err)
			}
			proxy.Set(&proxy.Config{Enabled: true, URL: u, User: "ana", Password: "secret"})
		}
		for _, redirects = range []int{limit, limit + 1} {
			next, served, allowed = x.next, 0, nil
			connects.Store(0)
			m := monitor(x.start)
			if m.InsecureTLS = true; x.set != nil {
				x.set(&m)
			}
			c, r, _ := journey(m, 5*time.Second)
			if served != limit+1 || int(connects.Load()) != x.tunnels*(limit+1) {
				t.Errorf("%s, %d redirections : %d requêtes et %d demandes CONNECT, attendu %d et %d", x.name, redirects, served, connects.Load(), limit+1, x.tunnels*(limit+1))
			}
			if redirects > limit {
				refusedAt(t, x.name, c, r, limit, limitText(limit))
			} else if verify(t, c, r); !c.Success || *c.Redirects != limit || c.StatusCode != 200 {
				t.Errorf("%s : %+v", x.name, c)
			}
			if x.auth != nil && !slices.Equal(allowed, x.auth) {
				t.Errorf("%s : identifiant reçu %v, attendu %v", x.name, allowed, x.auth)
			}
		}
		proxy.Set(nil)
	}
}

// Le délai maximum protège tout le parcours : il ne repart pas à chaque redirection, et il l'emporte sur la limite s'il est dépassé avant.
func TestTimeoutBeforeTheLimit(t *testing.T) {
	limitTo(t, 10)
	s := newRouter(t, false, func(n int, _ *http.Request) (int, string) {
		time.Sleep(80 * time.Millisecond)
		return 302, fmt.Sprintf("/%d", n)
	})
	for _, scope := range []string{model.MeasurePath, model.MeasureFinal} {
		m := monitor(s.url + "/")
		m.MeasureScope = scope
		before := time.Now()
		c, r, events := journey(m, 200*time.Millisecond)
		took := time.Since(before)
		verify(t, c, r)
		if took < 200*time.Millisecond || took > 400*time.Millisecond {
			t.Errorf("%s : contrôle arrêté après %v, délai de 200 ms", scope, took)
		}
		if got := len(s.received()); got != 3 || c.Error != "timeout" || c.FailedPhase != "ttfb" || c.FailedStep != 3 || *c.Redirects != 2 || c.PhaseStates["ttfb"] != model.StateInterrupted {
			t.Errorf("%s : %d requêtes, %+v", scope, got, c)
		}
		if *c.PathMs < 199 || (scope == model.MeasureFinal) != (c.TotalMs < 100) {
			t.Errorf("%s : durée %.1f ms, parcours %.1f ms", scope, c.TotalMs, *c.PathMs)
		}
		if arg(events, "http.failed", "kind") != "interrupted" || arg(events, "http.failed", "step") != "3" {
			t.Errorf("%s : journal %v / %v", scope, arg(events, "http.failed", "kind"), arg(events, "http.failed", "step"))
		}
	}
}

// Sans suivi, une seule requête, quelle que soit la limite.
func TestLimitWithoutFollowing(t *testing.T) {
	limitTo(t, 10)
	s := newRouter(t, false, func(n int, _ *http.Request) (int, string) { return 301, fmt.Sprintf("/%d", n) })
	m := monitor(s.url + "/")
	m.FollowRedirects = false
	c, r, events := journey(m, 5*time.Second)
	verify(t, c, r)
	if got := len(s.received()); got != 1 || c.StatusCode != 301 || *c.Redirects != 0 || !c.RedirectIgnored || c.FailedPhase != "" {
		t.Errorf("%d requêtes, %+v", got, c)
	}
	if got := arg(events, "http.started", "max_redirects"); got != "0" {
		t.Errorf("journal : %v redirections permises, aucune attendue", got)
	}
}

// Un changement de limite vaut pour les contrôles qui commencent ensuite : celui qui est en cours finit avec la sienne.
func TestLimitChangesForTheNextCheck(t *testing.T) {
	limitTo(t, 4)
	s := newRouter(t, false, func(n int, _ *http.Request) (int, string) {
		if n == 2 {
			SetMaxRedirects(1)
		}
		return 302, fmt.Sprintf("/%d", n)
	})
	for _, limit := range []int{4, 1} {
		c, r, _ := journey(monitor(s.url+"/"), 5*time.Second)
		if got := len(s.received()); got != limit+1 {
			t.Errorf("%d requêtes, attendu %d", got, limit+1)
		}
		refusedAt(t, "limite changée", c, r, limit, limitText(limit))
	}
	for in, want := range map[int]int{-3: 1, 0: 1, 1: 1, 7: 7, 10: 10, 11: 10, 5000: 10} {
		if SetMaxRedirects(in); MaxRedirects() != want {
			t.Errorf("SetMaxRedirects(%d) : %d, attendu %d", in, MaxRedirects(), want)
		}
	}
}

// En HTTP/1.1, une requête ne part qu'une fois : le transport de Go ne renvoie que sur une connexion réutilisée, et chaque étape
// ouvre la sienne.
func TestHTTP1RequestIsNeverSentAgain(t *testing.T) {
	for name, reply := range map[string]string{"fermée sans réponse": "", "réponse coupée": "HTTP/1.1 200 OK\r\nContent-Le", "corps coupé": "HTTP/1.1 200 OK\r\nContent-Length: 9\r\n\r\nabc"} {
		var got atomic.Int32
		addr := rawServer(t, func(c net.Conn) {
			got.Add(1)
			c.Read(make([]byte, 4096))
			io.WriteString(c, reply)
		})
		if c := Run(context.Background(), monitor("http://"+addr+"/")); c.Success || got.Load() != 1 {
			t.Errorf("connexion %s : %d requêtes, %+v", name, got.Load(), c)
		}
	}
}

// En HTTP/2, un serveur peut refuser une requête avant de la traiter. Go la renvoie sur une autre connexion : le parcours compte plus
// de requêtes que d'étapes (voir docs/mesure.md, « Nombre de requêtes »).
func TestHTTP2RefusedRequestIsSentAgain(t *testing.T) {
	cert := httptest.NewUnstartedServer(nil)
	cert.StartTLS()
	keys := cert.TLS.Certificates
	cert.Close()
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: keys, NextProtos: []string{"h2"}})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	var requests atomic.Int32
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				frame := func(kind, flags byte, stream uint32, p ...byte) {
					h := binary.BigEndian.AppendUint32(nil, uint32(len(p)))[1:]
					c.Write(append(binary.BigEndian.AppendUint32(append(h, kind, flags), stream), p...))
				}
				io.CopyN(io.Discard, c, int64(len("PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n")))
				frame(4, 0, 0) // SETTINGS
				for h := make([]byte, 9); ; {
					if _, err := io.ReadFull(c, h); err != nil {
						return
					}
					io.CopyN(io.Discard, c, int64(binary.BigEndian.Uint32(append([]byte{0}, h[:3]...))))
					if h[3] != 1 { // HEADERS : une requête
						continue
					}
					stream := binary.BigEndian.Uint32(h[5:])
					if requests.Add(1) == 1 {
						frame(3, 0, stream, 0, 0, 0, 7) // RST_STREAM, REFUSED_STREAM
					} else {
						frame(1, 5, stream, 0x88) // « :status 200 », et rien d'autre
					}
				}
			}()
		}
	}()
	m := monitor("https://" + ln.Addr().String() + "/")
	m.InsecureTLS = true
	c, r, _ := journey(m, 5*time.Second)
	verify(t, c, r)
	if !c.Success || c.StatusCode != 200 || requests.Load() != 2 || len(r.Steps) != 1 || *c.Redirects != 0 {
		t.Errorf("%d requêtes pour %d étape, %+v", requests.Load(), len(r.Steps), c)
	}
}
