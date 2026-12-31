package probe

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"monitoring/internal/model"
	"monitoring/internal/proxy"
)

// journey : une mesure, son parcours et ce que la sonde a signalé. limit remplace le délai de l'URL, qui se règle en secondes entières.
func journey(m model.Monitor, limit time.Duration) (model.Check, Response, []Event) {
	var (
		mu     sync.Mutex
		events []Event
	)
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	c, r := Inspect(WithObserver(ctx, func(e Event) { mu.Lock(); events = append(events, e); mu.Unlock() }), m)
	mu.Lock()
	defer mu.Unlock()
	return c, r, slices.Clone(events)
}

// verify contrôle ce qui doit être vrai de tout relevé, quelle que soit la charge de la machine. Rien ici ne passe par les calculs
// du moteur : les bornes brutes de chaque étape sont relues une à une.
func verify(t *testing.T, c model.Check, r Response) {
	t.Helper()
	rec := r.raw
	at := rec.start
	var path, final float64
	for i, h := range rec.hops {
		if !h.begin.Equal(at) {
			t.Errorf("étape %d : elle commence %v après la fin de la précédente", h.n, h.begin.Sub(at))
		}
		at = h.end
		list := slices.Clone(h.intervals)
		slices.SortStableFunc(list, func(a, b interval) int { return a.begin.Compare(b.begin) })
		until, sum := h.begin, time.Duration(0)
		for _, v := range list {
			if v.begin.Before(until) {
				t.Errorf("étape %d : %s commence %v avant la fin de ce qui précède", h.n, v.phase, until.Sub(v.begin))
			}
			if v.end.Before(v.begin) || v.end.After(h.end) {
				t.Errorf("étape %d : %s finit hors de l'étape", h.n, v.phase)
			}
			until, sum = v.end, sum+v.end.Sub(v.begin)
		}
		s := r.Steps[i]
		took := float64(h.end.Sub(h.begin).Nanoseconds()) / 1e6
		if d := s.TotalMs - took; d < -0.002 || d > 0.002 {
			t.Errorf("étape %d : durée %.3f ms, bornes %.3f ms", h.n, s.TotalMs, took)
		}
		rest := took - float64(sum.Nanoseconds())/1e6
		if d := s.ResidualMs - rest; d < -0.02 || d > 0.02 {
			t.Errorf("étape %d : temps hors phase %.3f ms, bornes %.3f ms", h.n, s.ResidualMs, rest)
		}
		path += s.TotalMs
		final = s.TotalMs
	}
	want := path
	if c.Scope == model.ScopeFinal {
		want = final
	}
	if d := c.TotalMs - want; d < -0.0005 || d > 0.0005 {
		t.Errorf("total %.3f ms, somme des étapes du périmètre %.3f ms", c.TotalMs, want)
	}
	if c.Redirects == nil || *c.Redirects != max(len(rec.hops)-1, 0) {
		t.Errorf("redirections suivies : %v pour %d requêtes", c.Redirects, len(rec.hops))
	}
	if _, ok := c.Phases(); !ok {
		t.Errorf("l'état des phases n'a pas pu être enregistré : %+v", c)
	}
}

// Une panne à la seconde étape, dans chaque phase : la même phase et la même étape partout, rien de la première étape dans ce qui
// décrit la seconde, et les mesures de la première gardées dans le parcours.
func TestFailureInEachPhaseOfTheSecondStep(t *testing.T) {
	simulDNS(t, map[string]dnsAnswer{"depart.test": {v4: "127.0.0.1"}, "muet.test": {silent: true}, "refuse.test": {v4: "127.0.0.1"}})
	var next atomic.Value
	first := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(20 * time.Millisecond)
		w.Header().Set("Location", next.Load().(string))
		w.WriteHeader(http.StatusFound)
	}))
	defer first.Close()
	_, port, _ := net.SplitHostPort(first.Listener.Addr().String())
	start := "https://depart.test:" + port + "/"

	hold := make(chan struct{})
	defer close(hold)
	closed := closedPort(t)
	_, closedTo, _ := net.SplitHostPort(closed)
	full, _ := fullPort(t, false)
	plain := httptest.NewServer(http.NotFoundHandler())
	defer plain.Close()
	silent := rawServer(t, func(c net.Conn) { <-hold })
	reads := func(reply string, wait bool) string {
		return rawServer(t, func(c net.Conn) {
			http.ReadRequest(bufio.NewReader(c))
			io.WriteString(c, reply)
			if wait {
				<-hold
			}
		})
	}
	hangsUp, never := reads("", false), reads("", true)
	short := reads("HTTP/1.1 200 OK\r\nContent-Length: 100\r\n\r\nabc", false)
	slow := reads("HTTP/1.1 200 OK\r\nContent-Length: 100\r\n\r\nabc", true)
	// Un serveur qui renvoie un POST à lui-même, puis ne lit plus rien : il coupe, ou il attend.
	upload := func(wait bool) string {
		var n atomic.Int32
		return rawServer(t, func(c net.Conn) {
			br := bufio.NewReader(c)
			req, err := http.ReadRequest(br)
			if err != nil {
				return
			}
			if n.Add(1)%2 == 1 {
				io.Copy(io.Discard, req.Body)
				time.Sleep(20 * time.Millisecond)
				io.WriteString(c, "HTTP/1.1 307 Temporary Redirect\r\nLocation: /suite\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
				return
			}
			if wait {
				<-hold
				return
			}
			c.(*net.TCPConn).SetLinger(0) // coupure franche : le client apprend en écrivant que plus personne ne lit
		})
	}
	refusing, _ := fakeConnectProxy(t, "127.0.0.1:1", 15*time.Millisecond, "ana", "secret")

	const limit = 200 * time.Millisecond
	for _, x := range []struct {
		name  string
		to    string // adresse de la seconde étape
		post  string // ou : adresse qui renvoie un corps à elle-même
		proxy string
		phase model.Phase
		cut   bool // coupée par le délai maximum
		ip    string
		text  string
	}{
		{name: "nom inconnu", to: "http://inconnu.test/", phase: model.PhaseDNS, text: "no such host"},
		{name: "serveur DNS muet", to: "http://muet.test/", phase: model.PhaseDNS, cut: true, text: "timeout"},
		{name: "connexion refusée", to: "http://refuse.test:" + closedTo + "/", phase: model.PhaseConnect, text: "connection refused"},
		{name: "connexion sans réponse", to: "http://" + full + "/", phase: model.PhaseConnect, cut: true, text: "timeout"},
		{name: "proxy injoignable", to: "https://cible.test/", proxy: "http://" + closed, phase: model.PhaseConnect, text: "connection refused"},
		{name: "proxy qui refuse", to: "https://cible.test/", proxy: "http://" + refusing, phase: model.PhaseProxy, ip: "127.0.0.1", text: "(407)"},
		{name: "proxy muet", to: "https://cible.test/", proxy: "http://" + silent, phase: model.PhaseProxy, cut: true, ip: "127.0.0.1", text: "timeout"},
		{name: "proxy https sans TLS", to: "https://cible.test/", proxy: "https://" + plain.Listener.Addr().String(), phase: model.PhaseProxy, ip: "127.0.0.1", text: "TLS handshake"},
		{name: "proxy https sans TLS, site en http", to: "http://cible.test/", proxy: "https://" + plain.Listener.Addr().String(), phase: model.PhaseProxy, ip: "127.0.0.1", text: "TLS handshake"},
		{name: "TLS refusé", to: "https://" + plain.Listener.Addr().String() + "/", phase: model.PhaseTLS, ip: "127.0.0.1", text: "HTTP response to HTTPS client"},
		{name: "TLS sans réponse", to: "https://" + silent + "/", phase: model.PhaseTLS, cut: true, ip: "127.0.0.1", text: "timeout"},
		{name: "envoi coupé", post: upload(false), phase: model.PhaseSend, ip: "127.0.0.1", text: ""},
		{name: "envoi bloqué", post: upload(true), phase: model.PhaseSend, cut: true, ip: "127.0.0.1", text: "timeout"},
		{name: "connexion fermée sans réponse", to: "http://" + hangsUp + "/", phase: model.PhaseTTFB, ip: "127.0.0.1", text: "EOF"},
		{name: "aucune réponse", to: "http://" + never + "/", phase: model.PhaseTTFB, cut: true, ip: "127.0.0.1", text: "timeout"},
		{name: "corps tronqué", to: "http://" + short + "/", phase: model.PhaseDownload, ip: "127.0.0.1", text: "lecture du body: unexpected EOF"},
		{name: "corps interrompu", to: "http://" + slow + "/", phase: model.PhaseDownload, cut: true, ip: "127.0.0.1", text: "lecture du body: timeout"},
		{name: "protocole inconnu", to: "ftp://refuse.test/", phase: model.PhaseSetup, text: "unsupported protocol scheme"},
	} {
		t.Run(x.name, func(t *testing.T) {
			if x.proxy != "" {
				u, err := proxy.Parse(x.proxy)
				if err != nil {
					t.Fatal(err)
				}
				proxy.Set(&proxy.Config{Enabled: true, URL: u, User: "ana", Password: "mauvais", NoProxy: "depart.test"})
				defer proxy.Set(nil)
			}
			next.Store(x.to)
			state := model.StateFailed
			if x.cut {
				state = model.StateInterrupted
			}
			for _, scope := range []string{model.MeasurePath, model.MeasureFinal} {
				m := monitor(start)
				m.InsecureTLS, m.MeasureScope = true, scope
				if x.post != "" {
					m.URL, m.Method, m.Body = "http://"+x.post+"/", "POST", strings.Repeat("x", 16<<20)
				}
				c, r, events := journey(m, limit)
				verify(t, c, r)
				phase, step := c.Failed()
				if c.Success || phase != x.phase || step != 2 || c.FailedPhase != x.phase.String() || c.FailedStep != 2 {
					t.Fatalf("%s : arrêt en %q à l'étape %d (%+v), attendu %q à l'étape 2", scope, phase, step, c, x.phase)
				}
				if got := c.PhaseStates[x.phase.String()]; got != state {
					t.Errorf("%s : état %q, attendu %q", scope, got, state)
				}
				if !strings.Contains(c.Error, x.text) {
					t.Errorf("%s : erreur %q, attendu « %s »", scope, c.Error, x.text)
				}
				if c.IP != x.ip {
					t.Errorf("%s : adresse %q, attendu %q : elle décrit la seconde étape seule", scope, c.IP, x.ip)
				}
				name := "http.failed"
				if x.phase == model.PhaseDownload {
					name = "http.interrupted"
				}
				if arg(events, name, "phase") != x.phase.String() || arg(events, name, "step") != "2" || arg(events, name, "kind") != string(state) {
					t.Errorf("%s : journal %v / %v / %v", scope, arg(events, name, "phase"), arg(events, name, "step"), arg(events, name, "kind"))
				}
				// Dans le détail, la première étape a réussi et la seconde porte la panne.
				one, two := r.Steps[0], r.Steps[1]
				if one.FailedPhase != "" || one.StatusCode == 0 || one.TTFBMs < 20 || one.IP != "127.0.0.1" {
					t.Errorf("%s : la première étape a réussi : %+v", scope, one)
				}
				if two.FailedPhase != x.phase.String() || two.PhaseStates[x.phase.String()] != state || two.Error != c.Error || two.IP != x.ip {
					t.Errorf("%s : seconde étape : %+v", scope, two)
				}
				if x.cut {
					if ran := duration(two, x.phase); x.phase.Timed() && ran < 60 {
						t.Errorf("%s : une phase interrompue garde le temps écoulé : %.1f ms", scope, ran)
					}
				}
				// Les phases qui suivent la panne n'ont pas eu lieu, et ne valent pas 0.
				for _, p := range model.TimedPhases {
					if x.phase.Timed() && p > x.phase && two.PhaseStates[p.String()] != model.StateSkipped && (p != model.PhaseProxy || two.ViaProxy) {
						t.Errorf("%s : %s après la panne : %q", scope, p, two.PhaseStates[p.String()])
					}
				}
				if *c.RedirectMs < 20 || *c.PathMs < *c.RedirectMs {
					t.Errorf("%s : redirections %.1f ms, parcours %.1f ms", scope, *c.RedirectMs, *c.PathMs)
				}
				if scope == model.MeasurePath {
					if c.TTFBMs < 20 {
						t.Errorf("les mesures de la première étape restent dans le parcours : %+v", c)
					}
				} else if c.TotalMs != two.TotalMs || c.TTFBMs != two.TTFBMs || c.TLSMs != two.TLSMs || c.DownloadMs != two.DownloadMs {
					t.Errorf("la requête finale ne compte que la seconde étape : %+v / %+v", c, two)
				}
			}
		})
	}
}

func duration(s Step, p model.Phase) float64 {
	return map[model.Phase]float64{model.PhaseDNS: s.DNSMs, model.PhaseConnect: s.ConnectMs, model.PhaseProxy: s.ProxyMs, model.PhaseTLS: s.TLSMs,
		model.PhaseTTFB: s.TTFBMs, model.PhaseDownload: s.DownloadMs}[p]
}

// chain : un serveur qui enchaîne des réponses, une par requête : code et délai avant de répondre.
type chain struct {
	addr  string
	calls atomic.Int32
	mu    sync.Mutex
	seen  []string // « MÉTHODE /chemin »
}

func newChain(t *testing.T, steps ...struct {
	code int
	wait time.Duration
}) *chain {
	t.Helper()
	s := &chain{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := int(s.calls.Add(1)) - 1
		s.mu.Lock()
		s.seen = append(s.seen, r.Method+" "+r.URL.Path)
		s.mu.Unlock()
		x := steps[min(n, len(steps)-1)]
		time.Sleep(x.wait)
		if x.code >= 300 && x.code < 400 {
			w.Header().Set("Location", fmt.Sprintf("/%d", n+2)) // une destination relative
		}
		w.WriteHeader(x.code)
	}))
	t.Cleanup(srv.Close)
	s.addr = srv.URL + "/"
	return s
}

type answer = struct {
	code int
	wait time.Duration
}

// L'exemple de référence : 301 en 150 ms, 302 en 250 ms, 200 en 100 ms, dans les trois périmètres.
func TestScopesOfTheReferenceExample(t *testing.T) {
	const ms = time.Millisecond
	for _, x := range []struct {
		name             string
		follow           bool
		scope            string
		code, calls      int
		total, redirects float64 // délais des serveurs, en ms
	}{
		{"redirections non suivies", false, model.MeasurePath, 301, 1, 150, 0},
		{"parcours complet", true, model.MeasurePath, 200, 3, 500, 400},
		{"requête finale", true, model.MeasureFinal, 200, 3, 100, 400},
	} {
		s := newChain(t, answer{301, 150 * ms}, answer{302, 250 * ms}, answer{200, 100 * ms})
		m := monitor(s.addr)
		m.FollowRedirects, m.MeasureScope = x.follow, x.scope
		c, r, _ := journey(m, 5*time.Second)
		verify(t, c, r)
		if c.StatusCode != x.code || int(s.calls.Load()) != x.calls || len(r.Steps) != x.calls {
			t.Errorf("%s : code %d, %d requêtes reçues, %d étapes ; attendu %d et %d", x.name, c.StatusCode, s.calls.Load(), len(r.Steps), x.code, x.calls)
		}
		if c.TotalMs < x.total || c.TotalMs > x.total+60 {
			t.Errorf("%s : %.1f ms retenues, attendu %.0f", x.name, c.TotalMs, x.total)
		}
		if x.redirects == 0 {
			if c.RedirectMs != nil || c.PathMs != nil || *c.Redirects != 0 {
				t.Errorf("%s : aucune redirection n'a été suivie : %+v", x.name, c)
			}
			if rep, _ := c.Phases(); !rep.RedirectIgnored {
				t.Errorf("%s : la redirection reçue et non suivie doit être notée", x.name)
			}
			continue
		}
		if *c.RedirectMs < x.redirects || *c.RedirectMs > x.redirects+60 || *c.PathMs < 500 || *c.FinalMs < 100 || *c.FinalMs > 160 {
			t.Errorf("%s : redirections %.1f, parcours %.1f, finale %.1f", x.name, *c.RedirectMs, *c.PathMs, *c.FinalMs)
		}
		if d := *c.PathMs - *c.RedirectMs - *c.FinalMs; d < -0.0005 || d > 0.0005 {
			t.Errorf("%s : le parcours est exactement la somme des redirections et de la requête finale (écart %.4f)", x.name, d)
		}
	}
}

// La méthode de chaque étape, comme les navigateurs : 301, 302 et 303 passent un POST en GET, 307 et 308 le gardent avec son corps.
func TestMethodOfEachStep(t *testing.T) {
	for code, want := range map[int]string{301: "GET", 302: "GET", 303: "GET", 307: "POST", 308: "POST"} {
		s := newChain(t, answer{code: code}, answer{code: 200})
		m := monitor(s.addr)
		m.Method, m.Body = "POST", "a=1"
		c, r, _ := journey(m, 5*time.Second)
		verify(t, c, r)
		if len(r.Steps) != 2 || r.Steps[0].Method != "POST" || r.Steps[1].Method != want || s.seen[1] != want+" /2" {
			t.Errorf("%d : %v, étapes %+v ; attendu %s", code, s.seen, r.Steps, want)
		}
		if r.Steps[0].Location != "/2" || !strings.HasSuffix(r.Steps[1].URL, "/2") {
			t.Errorf("%d : destination %q, adresse suivie %q", code, r.Steps[0].Location, r.Steps[1].URL)
		}
	}
}

// Une réponse finale en erreur, ou une page de maintenance, est la requête finale comme une autre : jamais une réponse 200 choisie.
func TestTheFinalRequestIsTheLastOne(t *testing.T) {
	s := newChain(t, answer{302, 60 * time.Millisecond}, answer{503, 20 * time.Millisecond})
	m := monitor(s.addr)
	m.MeasureScope = model.MeasureFinal
	c, r, _ := journey(m, 5*time.Second)
	verify(t, c, r)
	if c.Success || c.StatusCode != 503 || c.TotalMs < 20 || c.TotalMs >= 60 || c.FailedPhase != "" {
		t.Errorf("302 puis 503 : %+v", c)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/travaux", http.StatusFound)
			return
		}
		io.WriteString(w, "Site en maintenance")
	}))
	defer srv.Close()
	m = monitor(srv.URL + "/")
	m.MeasureScope, m.MaintenanceWord = model.MeasureFinal, "maintenance"
	if c, _, _ := journey(m, 5*time.Second); !c.Maintenance || !c.Success || c.StatusCode != 200 || *c.Redirects != 1 {
		t.Errorf("maintenance après une redirection : %+v", c)
	}
}

// Une boucle s'arrête à la dixième requête : neuf redirections suivies, et la dixième réponse en demandait une de trop.
func TestRedirectLoop(t *testing.T) {
	s := newChain(t, answer{code: 302})
	c, r, _ := journey(monitor(s.addr), 5*time.Second)
	verify(t, c, r)
	if c.Error != "trop de redirections" || s.calls.Load() != 10 || *c.Redirects != 9 || c.FailedPhase != "redirect" || c.FailedStep != 10 {
		t.Errorf("%d requêtes, %+v", s.calls.Load(), c)
	}
	if last := r.Steps[9]; last.StatusCode != 302 || last.PhaseStates["redirect"] != model.StateFailed || last.Error != c.Error {
		t.Errorf("dernière étape : %+v", last)
	}
}

// Une étape finie ne change plus, quoi que Go signale encore : ses événements ne touchent ni ses mesures, ni l'étape suivante, ni le
// journal.
func TestSealedStepIgnoresEverything(t *testing.T) {
	said := 0
	h := &hop{n: 1, url: &url.URL{Scheme: "https", Host: "a.test"}, begin: time.Now(), emit: func(string, string, ...any) { said++ }, watched: true, detail: true}
	tr := h.trace()
	tr.GetConn("a.test:443")
	tr.DNSStart(httptrace.DNSStartInfo{Host: "a.test"})
	h.seal(time.Now())
	before, was := slices.Clone(h.intervals), said
	tr.DNSDone(httptrace.DNSDoneInfo{Err: errors.New("trop tard")})
	tr.ConnectStart("tcp", "10.0.0.1:443")
	tr.ConnectDone("tcp", "10.0.0.1:443", nil)
	tr.TLSHandshakeStart()
	tr.TLSHandshakeDone(tls.ConnectionState{}, nil)
	h.tunnel(200)
	tr.WroteRequest(httptrace.WroteRequestInfo{Err: errors.New("use of closed network connection")})
	tr.WroteRequest(httptrace.WroteRequestInfo{})
	tr.GotFirstResponseByte()
	tr.Got1xxResponse(103, nil)
	tr.GetConn("a.test:443")
	if !slices.Equal(h.intervals, before) || said != was || h.ip != "" || !h.wrote.IsZero() || !h.first.IsZero() || h.informational != nil {
		t.Errorf("l'étape finie a changé : %+v", h)
	}
	if h.stop() != model.PhaseDNS {
		t.Errorf("arrêt en %q, attendu dns", h.stop())
	}
}

// L'ordre des appels n'est pas celui des événements : la fin de l'envoi et le premier octet viennent de deux goroutines.
func TestOrderIsReadInTheDates(t *testing.T) {
	at := time.Now()
	for _, x := range []struct {
		name         string
		wrote, first time.Duration
		ttfb         time.Duration
		unknown      bool
	}{
		{"envoi puis réponse", 10, 30, 20, false},
		{"au même instant", 10, 10, 0, false},
		{"réponse avant la fin de l'envoi", 30, 10, 0, true},
	} {
		h := &hop{n: 1, url: &url.URL{Scheme: "http"}, begin: at, first: at.Add(x.first), wrote: at.Add(x.wrote), read: at.Add(50)}
		h.seal(at.Add(60))
		var got time.Duration
		ran := false
		for _, v := range h.intervals {
			if v.phase == model.PhaseTTFB {
				ran, got = true, v.end.Sub(v.begin)
			}
		}
		if h.ttfbUnknown != x.unknown || ran == x.unknown || got != x.ttfb {
			t.Errorf("%s : ttfb %v (mesuré : %v, indisponible : %v)", x.name, got, ran, h.ttfbUnknown)
		}
	}
}

// Deux adresses à l'essai en même temps : une seule phase de connexion, et l'abandon de la perdante ne compte pas.
func TestParallelConnectionsCountOnce(t *testing.T) {
	h := &hop{n: 1, url: &url.URL{Scheme: "http"}, begin: time.Now(), emit: func(string, string, ...any) {}}
	tr := h.trace()
	tr.GetConn("")
	tr.ConnectStart("tcp", "[2001:db8::1]:80")
	tr.ConnectStart("tcp", "192.0.2.1:80")
	tr.ConnectDone("tcp", "192.0.2.1:80", nil)
	tr.ConnectDone("tcp", "[2001:db8::1]:80", nil) // réussie trop tard, elle est abandonnée elle aussi
	tr.ConnectStart("tcp", "192.0.2.2:80")
	tr.ConnectDone("tcp", "192.0.2.2:80", errors.New("operation was canceled"))
	if len(h.intervals) != 1 || h.intervals[0].end.IsZero() || h.intervals[0].err != nil || h.ip != "192.0.2.1" {
		t.Errorf("%+v", h.intervals)
	}
	// Une seconde connexion demandée dans la même étape (HTTP/2) s'ajoute à la première.
	tr.WroteRequest(httptrace.WroteRequestInfo{})
	tr.GetConn("")
	tr.ConnectStart("tcp", "192.0.2.1:80")
	tr.ConnectDone("tcp", "192.0.2.1:80", nil)
	h.seal(time.Now())
	if len(h.intervals) != 2 || h.stop() != model.PhaseSend {
		t.Errorf("%+v, arrêt en %q", h.intervals, h.stop())
	}
}

// Une phase qui n'a pas eu lieu dit pourquoi, et une phase de moins d'une microseconde reste une phase mesurée.
func TestSkippedPhasesSayWhy(t *testing.T) {
	simulDNS(t, map[string]dnsAnswer{"site.test": {v4: "127.0.0.1"}})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok") }))
	defer srv.Close()
	secure := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok") }))
	defer secure.Close()
	_, port, _ := net.SplitHostPort(srv.Listener.Addr().String())
	forced := monitor("http://site.test:" + port + "/")
	forced.TargetIP = "127.0.0.1"
	direct := monitor(secure.URL)
	direct.InsecureTLS = true
	for _, x := range []struct {
		name string
		m    model.Monitor
		want map[string]string
	}{
		{"adresse en chiffres, http", monitor(srv.URL), map[string]string{"dns": "address", "tls": "plain_http"}},
		{"nom, http", monitor("http://site.test:" + port + "/"), map[string]string{"tls": "plain_http"}},
		{"IP imposée", forced, map[string]string{"dns": "forced_ip", "tls": "plain_http"}},
		{"adresse en chiffres, https", direct, map[string]string{"dns": "address"}},
	} {
		c, r, _ := journey(x.m, 5*time.Second)
		verify(t, c, r)
		if fmt.Sprint(r.Steps[0].SkipReasons) != fmt.Sprint(x.want) {
			t.Errorf("%s : %v, attendu %v", x.name, r.Steps[0].SkipReasons, x.want)
		}
		for p := range x.want {
			if c.PhaseStates[p] != model.StateSkipped {
				t.Errorf("%s : %s %q, attendu non exécutée", x.name, p, c.PhaseStates[p])
			}
		}
	}
	addr, _ := fakeConnectProxy(t, srv.Listener.Addr().String(), 0, "", "")
	useProxy(t, addr, "", "")
	_, r, _ := journey(monitor("https://cible.test/"), 5*time.Second)
	if got := r.Steps[0]; !got.ViaProxy || got.SkipReasons["dns"] != "proxy_resolves" {
		t.Errorf("par un proxy : %+v", got)
	}
}

// Une requête qui ne part pas : rien n'a été mesuré, et l'arrêt est avant toute phase.
func TestRequestNeverSent(t *testing.T) {
	m := monitor("http://127.0.0.1:1/")
	m.AuthErr = "identifiant illisible"
	c, r, _ := journey(m, time.Second)
	if c.FailedPhase != "setup" || c.FailedStep != 1 || c.TotalMs != 0 || len(r.Steps) != 0 || c.PhaseStates["connect"] != model.StateSkipped {
		t.Errorf("%+v", c)
	}
	m = monitor("http://127.0.0.1:1/")
	m.Headers = map[string]string{"X-Test": "a\nb"}
	if c, _, _ := journey(m, time.Second); c.FailedPhase != "setup" || c.FailedStep != 1 {
		t.Errorf("en-tête refusé : %+v", c)
	}
}

// Rien de secret dans le détail des étapes : ni paramètre, ni cookie, ni identifiant.
func TestStepsHideSecrets(t *testing.T) {
	const secret = "jeton-tres-secret"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Set-Cookie", "session="+secret)
		w.Header().Set("X-Api-Key", secret)
		if r.URL.Path == "/" {
			w.Header().Set("Location", "/fin?code="+secret)
			w.WriteHeader(http.StatusFound)
		}
	}))
	defer srv.Close()
	m := monitor(srv.URL + "/?acces=" + secret)
	m.Headers = map[string]string{"Authorization": "Bearer " + secret}
	_, r, events := journey(m, 5*time.Second)
	if len(r.Steps) != 2 || len(r.Steps[0].Headers) == 0 {
		t.Fatalf("%+v", r.Steps)
	}
	if text := fmt.Sprintf("%+v %+v", r.Steps, events); strings.Contains(text, secret) {
		t.Errorf("un secret est lisible dans le détail : %s", text)
	}
	if got := r.Steps[0]; !strings.Contains(got.Location, "code=") || !strings.Contains(got.URL, "acces=") {
		t.Errorf("le nom des paramètres reste lisible : %+v", got)
	}
}
