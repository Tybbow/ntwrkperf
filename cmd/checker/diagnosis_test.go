package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/i18n"
	"monitoring/internal/logging"
	"monitoring/internal/mail"
	"monitoring/internal/model"
	"monitoring/internal/probe"
	"monitoring/internal/proxy"
)

// Une panne après une redirection réussie, dans chaque phase du réseau : la base, l'API, les alertes, les tickets et le journal donnent la
// phase et l'étape relevées par le moteur de mesure, et rien de la première étape n'y passe pour un trait de la seconde.
func TestFailureDiagnosisIsTheSameEverywhere(t *testing.T) {
	store, exec := journalStore(t)
	probe.SetDNSServer(nxDomain(t, "depart.test"))
	// Les serveurs de la seconde étape ont une autre adresse que celui de la première : on voit laquelle est enregistrée.
	const there = "127.0.0.2"
	serve := func(h http.HandlerFunc) *httptest.Server {
		srv := httptest.NewUnstartedServer(h)
		srv.Listener.Close()
		var err error
		if srv.Listener, err = net.Listen("tcp", there+":0"); err != nil {
			t.Fatal(err)
		}
		srv.Config.ErrorLog = slogDiscard()
		srv.Start()
		t.Cleanup(srv.Close)
		return srv
	}
	refusing := serve(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) })
	proxyURL, _ := url.Parse(refusing.URL)
	proxy.Set(&proxy.Config{Enabled: true, URL: proxyURL, NoProxy: "depart.test,absent.test,127.0.0.1," + there})
	t.Cleanup(func() { proxy.Set(nil); probe.SetDNSServer("") })

	free, err := net.Listen("tcp", "127.0.0.1:0") // un port que plus personne n'écoute
	if err != nil {
		t.Fatal(err)
	}
	closed := free.Addr().String()
	free.Close()
	bad := serve(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/tronquee" {
			w.Header().Set("Content-Length", "1000")
			fmt.Fprint(w, "debut")
			return
		}
		if conn, _, err := w.(http.Hijacker).Hijack(); err == nil {
			conn.Close()
		}
	})

	const wait = 25 * time.Millisecond
	var next string
	first := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(wait)
		w.Header().Set("Location", next)
		w.WriteHeader(http.StatusFound)
	}))
	defer first.Close()
	first.Config.ErrorLog = slogDiscard()
	_, port, _ := net.SplitHostPort(first.Listener.Addr().String())

	m := model.Monitor{Name: "Parcours", URL: "https://depart.test:" + port + "/", Method: "GET", IntervalSeconds: 60, TimeoutSeconds: 5, Enabled: true,
		FollowRedirects: true, InsecureTLS: true, AlertEnabled: true, FailureThreshold: 1}
	if err := store.CreateMonitor(t.Context(), &m); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { exec(`DELETE FROM domains WHERE id = $1`, m.DomainID) })
	j := captureJournal(t, "trace")
	s := NewScheduler(store, time.Second)
	s.guard.configure(false, "") // sinon un échec fait tester Internet

	for _, tc := range []struct {
		next, phase, at string
		ip              string // de la seconde étape
	}{
		{"http://absent.test/", "dns", "phase DNS", ""},
		{"http://" + closed + "/", "connect", "phase TCP", ""},
		{"https://cible.test/", "proxy", "phase Proxy", there}, // derrière un proxy, l'adresse contactée est la sienne
		{"https" + strings.TrimPrefix(bad.URL, "http") + "/", "tls", "phase TLS", there},
		{bad.URL + "/coupee", "ttfb", "phase TTFB", there},
		{bad.URL + "/tronquee", "download", "phase Téléchargement", there},
	} {
		t.Run(tc.phase, func(t *testing.T) {
			next = tc.next
			exec(`DELETE FROM incidents WHERE monitor_id = $1`, m.ID)
			exec(`DELETE FROM checks WHERE monitor_id = $1`, m.ID)
			op := logging.NewOp("run_id", "monitor_id", m.ID)
			s.check(logging.WithOp(context.Background(), op), m)

			last, err := store.RecentChecks(t.Context(), []model.ID{m.ID}, 1) // ce que lisent aussi l'API et les alertes
			if err != nil || len(last[m.ID]) != 1 {
				t.Fatalf("mesure enregistrée : %+v %v", last, err)
			}
			c := last[m.ID][0]
			if p, step := c.Failed(); p.String() != tc.phase || step != 2 {
				t.Errorf("base : phase %s, étape %d", p, step)
			}
			if c.IP != tc.ip {
				t.Errorf("base : adresse %q, attendu %q pour la seconde étape", c.IP, tc.ip)
			}
			if c.TTFBMs < float64(wait.Milliseconds()) || c.TLSMs == 0 || c.RedirectMs == nil || *c.RedirectMs < float64(wait.Milliseconds()) {
				t.Errorf("les mesures de la première étape manquent au parcours : %+v", c)
			}
			var api struct {
				Phase string `json:"failed_phase"`
				Step  int    `json:"failed_step"`
			}
			b, err := json.Marshal(c)
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(b, &api); err != nil || api.Phase != tc.phase || api.Step != 2 {
				t.Errorf("API : %+v %v", api, err)
			}

			all, err := store.PendingNotices(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			var opens []db.Notice
			for _, n := range all {
				if n.MonitorID == m.ID {
					opens = append(opens, n)
				}
			}
			if len(opens) != 1 {
				t.Fatalf("un incident attendu : %+v", opens)
			}
			for _, lang := range []string{"fr", "en", "de", "es", "pt"} {
				cfg := mail.Config{Location: time.UTC, Lang: lang}
				at := i18n.T(lang, "at.phase", phaseName(lang, tc.phase)) + ", " + i18n.T(lang, "at.step", 2)
				if lang == "fr" {
					at = tc.at + ", étape 2"
				}
				msg := composeChannel(cfg, opens, nil, nil, last, false, 0, 0)
				a := msg.Alerts[0]
				if !strings.HasSuffix(a.Cause, ", "+at) || a.FailedPhase != tc.phase || a.FailedStep != 2 {
					t.Errorf("%s, canal : %+v", lang, a)
				}
				for what, text := range map[string]string{"canal": msg.Text, "mail et ticket": alertBody(cfg, opens, nil, nil, last, false, 0, 0)} {
					if !strings.Contains(text, ", "+at+"\n") {
						t.Errorf("%s, %s : « %s » absent :\n%s", lang, what, at, text)
					}
				}
			}
			expect(t, "journal", j.run(op.ID()), "event=http.step_completed http_status=302 step=1", "event=http.step_failed step=2 phase="+tc.phase,
				"event=check.finished phase="+tc.phase+" step=2 redirects=1")
			for _, l := range j.run(op.ID()) {
				if strings.Contains(l, "event=http.failed ") || strings.Contains(l, "event=http.interrupted ") {
					if !strings.Contains(l, " phase="+tc.phase+" ") || !strings.Contains(l, " step=2") {
						t.Errorf("journal : %s", l)
					}
				}
			}
		})
	}
}
