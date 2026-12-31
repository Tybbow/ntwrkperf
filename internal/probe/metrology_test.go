package probe

// Métrologie : ce que la sonde mesure, comparé à des références qui ne viennent pas d'elle.
//
//   - serveur : les instants que le serveur d'essai note de son côté (question DNS reçue, connexion acceptée, requête lue, premier et
//     dernier octet écrits) ;
//   - Go : une seconde adresse est essayée après 300 ms sans réponse de la première (net.Dialer, RFC 6555) ;
//   - délai : l'échéance donnée à la mesure ;
//   - chronomètre : le temps écoulé autour de l'appel ;
//   - curl : un autre client, sur le même parcours.
//
// Tolérances. Entre l'instant où un serveur écrit et celui où la sonde lit, il y a le trajet local et le réveil de deux goroutines :
// quelques dizaines de microsecondes sur une machine au repos, mais plusieurs millisecondes si le système donne la main à un autre
// programme. Ce bruit ne fait qu'ajouter du temps, au hasard. Un scénario est donc répété, cinq fois au plus, jusqu'à ce qu'un
// passage tienne la tolérance : un défaut de la sonde, lui, serait là à chaque passage. Ce qui doit être vrai de toute mesure
// (étapes contiguës, phases sans chevauchement, sommes exactes) est vérifié à chaque passage, sans tolérance (voir verify).
//
// METROLOGY_REPORT=fichier.md écrit le tableau des relevés.

import (
	"bufio"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"monitoring/internal/model"
	"monitoring/internal/proxy"
)

// observed : ce que la sonde a relevé, en millisecondes ; NaN pour une grandeur absente.
type observed struct {
	dns, connect, proxy, tls, ttfb, download, total float64
	redirect, path, final                           float64
	residual, send, proxyTLS, proxyConnect          float64 // dernière étape
	steps                                           []float64
	around                                          float64 // chronomètre autour de l'appel
	check                                           model.Check
}

func observe(t *testing.T, m model.Monitor, limit time.Duration) observed {
	t.Helper()
	before := time.Now()
	c, r, _ := journey(m, limit)
	around := float64(time.Since(before).Nanoseconds()) / 1e6
	verify(t, c, r)
	opt := func(v *float64) float64 {
		if v == nil {
			return math.NaN()
		}
		return *v
	}
	o := observed{dns: c.DNSMs, connect: c.ConnectMs, proxy: c.ProxyMs, tls: c.TLSMs, ttfb: c.TTFBMs, download: c.DownloadMs, total: c.TotalMs,
		redirect: opt(c.RedirectMs), path: opt(c.PathMs), final: opt(c.FinalMs), around: around, check: c}
	for _, s := range r.Steps {
		o.steps = append(o.steps, s.TotalMs)
		o.residual, o.send, o.proxyTLS, o.proxyConnect = s.ResidualMs, opt(s.SendMs), opt(s.ProxyTLSMs), opt(s.ProxyConnectMs)
	}
	return o
}

// reading : une grandeur d'un scénario.
type reading struct {
	what      string
	want      float64
	source    string
	got       float64
	tolerance float64
	why       string // justification de la tolérance
}

func (r reading) ok() bool { return math.Abs(r.got-r.want) <= r.tolerance }

type scenario struct {
	name, behaviour string
	run             func(t *testing.T) []reading
}

const (
	local  = "trajet local et réveil des deux programmes"
	crypto = "plus le calcul des clés et la vérification du certificat"
)

func TestMetrology(t *testing.T) {
	const ms = time.Millisecond
	var report strings.Builder
	report.WriteString("| Scénario | Comportement simulé | Grandeur | Référence | Origine | Observé | Écart | Écart relatif | Tolérance | Justification | Verdict |\n|---|---|---|---:|---|---:|---:|---:|---:|---|---|\n")

	// handler : répond après un délai, en notant quand la requête est lue et quand la réponse commence et finit.
	handler := func(k *clock, wait time.Duration) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			k.mark("lue")
			time.Sleep(wait)
			k.mark("premier")
			io.WriteString(w, "ok")
			k.mark("dernier")
		}
	}
	secure := func(t *testing.T, k *clock, wait time.Duration, h http.Handler) *httptest.Server {
		srv := httptest.NewUnstartedServer(h)
		srv.TLS = &tls.Config{GetConfigForClient: func(*tls.ClientHelloInfo) (*tls.Config, error) {
			k.mark("tls début")
			time.Sleep(wait)
			k.mark("tls fin")
			return nil, nil
		}}
		srv.StartTLS()
		t.Cleanup(srv.Close)
		return srv
	}

	list := []scenario{
		{"DNS", "Le serveur DNS répond en 80 ms", func(t *testing.T) []reading {
			k := &clock{}
			simulDNS(t, map[string]dnsAnswer{"site.test": {v4: "127.0.0.1", delay: 80 * ms, clock: k}})
			srv := httptest.NewServer(handler(k, 0))
			defer srv.Close()
			_, port, _ := net.SplitHostPort(srv.Listener.Addr().String())
			o := observe(t, monitor("http://site.test:"+port+"/"), 5*time.Second)
			return []reading{{"DNS", k.ms("question", "réponse"), "serveur", o.dns, 3, local + ", plus la lecture de la configuration du résolveur"}}
		}},
		{"TCP", "La première demande de connexion est perdue, la suivante acceptée", func(t *testing.T) []reading {
			// Le noyau réémet la demande une seconde plus tard (RFC 6298), arrondie par pas de 26 à 80 ms selon son réglage : la
			// référence est l'instant où le serveur accepte la connexion, pas cette seconde.
			k := &clock{}
			addr, accept := fullPort(t, false)
			time.AfterFunc(300*ms, func() {
				if accept() && accept() { // la connexion qui occupait la file, puis celle de la sonde
					k.mark("acceptée")
				}
			})
			k.mark("départ")
			o := observe(t, monitor("http://"+addr+"/"), 1300*ms)
			return []reading{{"TCP", k.ms("départ", "acceptée"), "serveur", o.connect, 3, local + ", plus la préparation avant la connexion"}}
		}},
		{"TLS", "Le serveur attend 60 ms avant de négocier", func(t *testing.T) []reading {
			k := &clock{}
			m := monitor(secure(t, k, 60*ms, handler(k, 0)).URL)
			m.InsecureTLS = true
			o := observe(t, m, 5*time.Second)
			return []reading{{"TLS", k.ms("tls début", "tls fin"), "serveur", o.tls, 8, local + ", " + crypto}}
		}},
		{"TTFB", "La requête lue, la réponse commence 120 ms plus tard", func(t *testing.T) []reading {
			k := &clock{}
			srv := httptest.NewServer(handler(k, 120*ms))
			defer srv.Close()
			o := observe(t, monitor(srv.URL), 5*time.Second)
			return []reading{
				{"TTFB", k.ms("lue", "premier"), "serveur", o.ttfb, 1, local},
				{"Durée totale", o.around, "chronomètre", o.total, 1, "préparation avant le départ et lecture des résultats"},
			}
		}},
		{"Téléchargement progressif", "Cinq morceaux, un toutes les 30 ms", func(t *testing.T) []reading {
			k := &clock{}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				for i := range 5 {
					if i > 0 {
						time.Sleep(30 * ms)
					}
					k.mark("morceau")
					w.Write(make([]byte, 20_000))
					w.(http.Flusher).Flush()
				}
			}))
			defer srv.Close()
			o := observe(t, monitor(srv.URL), 5*time.Second)
			return []reading{{"Téléchargement", k.ms("morceau", "morceau"), "serveur", o.download, 1, local}}
		}},
		{"Proxy HTTP", "Le proxy répond à CONNECT en 70 ms, le site négocie TLS en 40 ms", func(t *testing.T) []reading {
			k := &clock{}
			srv := secure(t, k, 40*ms, handler(k, 0))
			addr, _ := fakeConnectProxy(t, srv.Listener.Addr().String(), 70*ms, "", "")
			useProxy(t, addr, "", "")
			m := monitor("https://cible.test/")
			m.InsecureTLS = true
			o := observe(t, m, 5*time.Second)
			return []reading{
				{"Proxy", 70, "délai du proxy", o.proxy, 3, local + ", et la connexion du proxy au site"},
				{"dont réponse CONNECT", 70, "délai du proxy", o.proxyConnect, 3, "la même"},
				{"TLS du site", k.ms("tls début", "tls fin"), "serveur", o.tls, 8, local + ", " + crypto},
			}
		}},
		{"Proxy HTTPS", "Le proxy négocie TLS en 50 ms, répond à CONNECT en 30 ms, le site négocie TLS en 40 ms", func(t *testing.T) []reading {
			site, px := &clock{}, &clock{}
			srv := secure(t, site, 40*ms, handler(site, 0))
			raw, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			ln := tls.NewListener(raw, &tls.Config{Certificates: srv.TLS.Certificates, GetConfigForClient: func(*tls.ClientHelloInfo) (*tls.Config, error) {
				px.mark("tls début")
				time.Sleep(50 * ms)
				px.mark("tls fin")
				return nil, nil
			}})
			addr, _ := serveConnectProxy(t, ln, srv.Listener.Addr().String(), 30*ms, "", "")
			u, _ := proxy.Parse("https://" + addr)
			proxy.Set(&proxy.Config{Enabled: true, URL: u})
			t.Cleanup(func() { proxy.Set(nil) })
			m := monitor("https://cible.test/")
			m.InsecureTLS = true
			o := observe(t, m, 5*time.Second)
			shake := px.ms("tls début", "tls fin")
			return []reading{
				{"Proxy", shake + 30, "serveur et délai du proxy", o.proxy, 11, local + ", " + crypto},
				{"dont TLS avec le proxy", shake, "serveur", o.proxyTLS, 8, "la même"},
				{"dont réponse CONNECT", 30, "délai du proxy", o.proxyConnect, 3, local + ", et la connexion du proxy au site"},
				{"TLS du site", site.ms("tls début", "tls fin"), "serveur", o.tls, 8, local + ", " + crypto},
			}
		}},
		{"Envoi d'un corps volumineux", "Le serveur lit 16 Mo en 120 ms, puis répond 40 ms après", func(t *testing.T) []reading {
			k := &clock{}
			addr := rawServer(t, func(c net.Conn) {
				k.mark("connexion")
				br := bufio.NewReader(c)
				req, err := http.ReadRequest(br)
				if err != nil {
					return
				}
				for range 4 {
					time.Sleep(30 * ms)
					io.CopyN(io.Discard, req.Body, 4<<20)
				}
				k.mark("lue")
				time.Sleep(40 * ms)
				k.mark("premier")
				io.WriteString(c, "HTTP/1.1 200 OK\r\nContent-Length: 0\r\n\r\n")
			})
			m := monitor("http://" + addr + "/")
			m.Method, m.Body = "POST", strings.Repeat("x", 16<<20)
			o := observe(t, m, 5*time.Second)
			return []reading{
				{"Envoi et TTFB réunis", k.ms("connexion", "premier"), "serveur", o.send + o.ttfb, 3, local + " ; la limite entre les deux est la remise au système, que le serveur ne voit pas"},
				{"Temps hors phase", o.send, "envoi, relevé à part", o.residual, 1, "le reste du temps hors phase"},
			}
		}},
		{"Redirections", "301 en 150 ms, 302 en 250 ms, 200 en 100 ms", func(t *testing.T) []reading {
			k := make([]clock, 3)
			n := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				x := &k[n]
				n++
				x.mark("lue")
				time.Sleep([]time.Duration{150 * ms, 250 * ms, 100 * ms}[n-1])
				x.mark("premier")
				if n < 3 {
					http.Redirect(w, r, "/"+strconv.Itoa(n), 300+n)
				}
			}))
			defer srv.Close()
			o := observe(t, monitor(srv.URL), 5*time.Second)
			var out []reading
			sum := 0.0
			for i, s := range o.steps {
				want := k[i].ms("lue", "premier")
				if i < 2 {
					sum += want
				}
				out = append(out, reading{fmt.Sprintf("Étape %d", i+1), want, "serveur", s, 2, "une connexion locale, " + local})
			}
			return append(out,
				reading{"Redirections", sum, "serveur", o.redirect, 4, "deux étapes"},
				reading{"Requête finale", k[2].ms("lue", "premier"), "serveur", o.final, 2, "une étape"},
				reading{"Parcours complet", o.around, "chronomètre", o.path, 1, "préparation avant le départ et lecture des résultats"},
				reading{"Part des redirections (%)", 100 * sum / (sum + k[2].ms("lue", "premier")), "serveur", 100 * o.redirect / o.path, 0.5, "calculée sur les deux durées"})
		}},
		{"Réponse intermédiaire 103", "103 en 30 ms, 200 en 100 ms", func(t *testing.T) []reading {
			k := &clock{}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				k.mark("lue")
				time.Sleep(30 * ms)
				k.mark("103")
				w.WriteHeader(http.StatusEarlyHints)
				time.Sleep(70 * ms)
				k.mark("200")
				io.WriteString(w, "ok")
			}))
			defer srv.Close()
			o := observe(t, monitor(srv.URL), 5*time.Second)
			return []reading{
				{"TTFB, arrêté au 103", k.ms("lue", "103"), "serveur", o.ttfb, 1, local},
				{"Téléchargement, attente du 200 comprise", k.ms("103", "200"), "serveur", o.download, 1, local},
			}
		}},
		{"Réponse intermédiaire 100", "100 Continue en 30 ms, 200 en 100 ms", func(t *testing.T) []reading {
			k := &clock{}
			addr := rawServer(t, func(c net.Conn) {
				br := bufio.NewReader(c)
				req, err := http.ReadRequest(br)
				if err != nil {
					return
				}
				io.Copy(io.Discard, req.Body)
				k.mark("lue")
				time.Sleep(30 * ms)
				k.mark("100")
				io.WriteString(c, "HTTP/1.1 100 Continue\r\n\r\n")
				time.Sleep(70 * ms)
				k.mark("200")
				io.WriteString(c, "HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\nok")
			})
			m := monitor("http://" + addr + "/")
			m.Method, m.Body, m.Headers = "POST", "a=1", map[string]string{"Expect": "100-continue"}
			o := observe(t, m, 5*time.Second)
			return []reading{
				{"TTFB, arrêté au 100", k.ms("lue", "100"), "serveur", o.ttfb, 1, local},
				{"Téléchargement, attente du 200 comprise", k.ms("100", "200"), "serveur", o.download, 1, local},
			}
		}},
		{"Délai dépassé", "Le serveur ne répond pas, la mesure est coupée à 300 ms", func(t *testing.T) []reading {
			k := &clock{}
			addr := rawServer(t, func(c net.Conn) {
				http.ReadRequest(bufio.NewReader(c))
				k.mark("lue")
				io.Copy(io.Discard, c) // jusqu'à ce que la sonde ferme
				k.mark("abandon")
			})
			o := observe(t, monitor("http://"+addr+"/"), 300*ms)
			time.Sleep(20 * ms)
			return []reading{
				{"Durée totale", 300, "délai", o.total, 3, "réveil au terme du délai"},
				{"TTFB interrompu", k.ms("lue", "abandon"), "serveur", o.ttfb, 3, local},
			}
		}},
		{"IPv6", "Le même serveur que TTFB, sur ::1", func(t *testing.T) []reading {
			ln, err := net.Listen("tcp", "[::1]:0")
			if err != nil {
				return nil
			}
			k := &clock{}
			srv := httptest.NewUnstartedServer(handler(k, 60*ms))
			srv.Listener.Close()
			srv.Listener = ln
			srv.Start()
			defer srv.Close()
			o := observe(t, monitor(srv.URL), 5*time.Second)
			if o.check.IP != "::1" {
				t.Errorf("adresse %q", o.check.IP)
			}
			return []reading{{"TTFB", k.ms("lue", "premier"), "serveur", o.ttfb, 1, local}}
		}},
		{"IPv6 muet, IPv4 répond", "L'adresse IPv6 ignore les connexions, Go essaie ensuite IPv4", func(t *testing.T) []reading {
			addr, _ := fullPort(t, true)
			_, port, _ := net.SplitHostPort(addr)
			ln, err := net.Listen("tcp", "127.0.0.1:"+port)
			if err != nil {
				return nil
			}
			k := &clock{}
			srv := httptest.NewUnstartedServer(handler(k, 0))
			srv.Listener.Close()
			srv.Listener = ln
			srv.Start()
			defer srv.Close()
			simulDNS(t, map[string]dnsAnswer{"deux.test": {v4: "127.0.0.1", v6: "::1"}})
			o := observe(t, monitor("http://deux.test:"+port+"/"), 5*time.Second)
			if o.check.IP != "127.0.0.1" {
				t.Errorf("adresse %q", o.check.IP)
			}
			return []reading{{"TCP, compté une fois", 300, "Go", o.connect, 5, "réveil au terme de l'attente, puis une connexion locale"}}
		}},
		{"Mesures simultanées", "60 mesures à la fois, réponse en 100 ms", func(t *testing.T) []reading {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { time.Sleep(100 * ms); io.WriteString(w, "ok") }))
			defer srv.Close()
			got, _ := many(t, srv.URL, 60, 60)
			return []reading{
				{"TTFB médian", 100, "délai du serveur", got[len(got)/2], 6, "60 réveils au même instant"},
				{"TTFB le plus long", 100, "délai du serveur", got[len(got)-1], 40, "le dernier réveillé attend les autres"},
			}
		}},
		{"Processeur saturé", "Deux calculs sans fin par cœur, réponse en 100 ms", func(t *testing.T) []reading {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { time.Sleep(100 * ms); io.WriteString(w, "ok") }))
			defer srv.Close()
			stop := make(chan struct{})
			var wg sync.WaitGroup
			for range 2 * runtime.GOMAXPROCS(0) {
				wg.Go(func() {
					for x := 1; ; x = x*31 + 7 {
						select {
						case <-stop:
							return
						default:
						}
					}
				})
			}
			got, rest := many(t, srv.URL, 12, 4)
			close(stop)
			wg.Wait()
			return []reading{
				{"TTFB médian", 100, "délai du serveur", got[len(got)/2], 120, "chaque réveil peut attendre son tour derrière des calculs de 10 ms"},
				{"Temps hors phase le plus long", 0, "aucun travail", rest, 250, "le même retard, entre deux événements"},
			}
		}},
	}
	if path, err := exec.LookPath("curl"); err == nil {
		list = append(list, scenario{"Comparaison avec curl", "301 en 60 ms, 302 en 90 ms, 200 en 40 ms ; médianes de cinq passages", func(t *testing.T) []reading {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/":
					time.Sleep(60 * ms)
					http.Redirect(w, r, "/2", http.StatusMovedPermanently)
				case "/2":
					time.Sleep(90 * ms)
					http.Redirect(w, r, "/3", http.StatusFound)
				default:
					time.Sleep(40 * ms)
					io.WriteString(w, "ok")
				}
			}))
			defer srv.Close()
			var redirect, total, probeRedirect, probeTotal []float64
			for range 5 {
				out, err := exec.Command(path, "-sS", "-L", "-o", os.DevNull, "--noproxy", "*", "-H", "Connection: close", "-w", "%{num_redirects} %{time_redirect} %{time_total}", srv.URL+"/").Output()
				f := strings.Fields(strings.ReplaceAll(string(out), ",", "."))
				if err != nil || len(f) != 3 || f[0] != "2" {
					t.Fatalf("curl : %q %v", out, err)
				}
				a, _ := strconv.ParseFloat(f[1], 64)
				b, _ := strconv.ParseFloat(f[2], 64)
				o := observe(t, monitor(srv.URL+"/"), 5*time.Second)
				redirect, total = append(redirect, a*1000), append(total, b*1000)
				probeRedirect, probeTotal = append(probeRedirect, o.redirect), append(probeTotal, o.path)
			}
			for _, l := range [][]float64{redirect, total, probeRedirect, probeTotal} {
				slices.Sort(l)
			}
			return []reading{
				{"Redirections", redirect[2], "curl", probeRedirect[2], 3, "deux programmes, qui préparent leurs requêtes autrement"},
				{"Parcours complet", total[2], "curl", probeTotal[2], 3, "la même"},
			}
		}})
	}

	for _, s := range list {
		t.Run(s.name, func(t *testing.T) {
			var kept []reading
			tries, gap := 0, math.Inf(1)
			for ; tries < 5 && gap > 1; tries++ {
				got := s.run(t)
				if len(got) == 0 {
					t.Skip("cette machine ne permet pas ce scénario")
				}
				worst := 0.0
				for _, r := range got {
					worst = max(worst, math.Abs(r.got-r.want)/r.tolerance)
				}
				if worst < gap || kept == nil {
					kept, gap = got, worst
				}
			}
			for _, r := range kept {
				verdict := "conforme"
				if !r.ok() {
					verdict = "NON CONFORME"
					t.Errorf("%s : %.3f relevé, %.3f attendu (%s), tolérance %.1f, après %d passages", r.what, r.got, r.want, r.source, r.tolerance, tries)
				}
				share := "—"
				if r.want > 0 {
					share = fmt.Sprintf("%+.1f %%", 100*(r.got-r.want)/r.want)
				}
				fmt.Fprintf(&report, "| %s | %s | %s | %.2f | %s | %.2f | %+.2f | %s | %.1f | %s | %s |\n", s.name, s.behaviour, r.what, r.want, r.source,
					r.got, r.got-r.want, share, r.tolerance, r.why, verdict)
			}
		})
	}
	if path := os.Getenv("METROLOGY_REPORT"); path != "" {
		if err := os.WriteFile(path, []byte(report.String()), 0o644); err != nil {
			t.Error(err)
		}
	}
}

// many fait n mesures de la même adresse, wide à la fois : les TTFB dans l'ordre croissant, et le plus long temps hors phase.
func many(t *testing.T, url string, n, wide int) (ttfb []float64, rest float64) {
	t.Helper()
	var (
		mu sync.Mutex
		wg sync.WaitGroup
	)
	slot := make(chan struct{}, wide)
	for range n {
		wg.Go(func() {
			slot <- struct{}{}
			defer func() { <-slot }()
			o := observe(t, monitor(url), 10*time.Second)
			mu.Lock()
			defer mu.Unlock()
			ttfb, rest = append(ttfb, o.ttfb), max(rest, o.residual)
		})
	}
	wg.Wait()
	slices.Sort(ttfb)
	return ttfb, rest
}

// Le délai maximum protège le parcours entier, quel que soit le périmètre des durées.
func TestTimeoutCoversTheWholePath(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(400 * time.Millisecond):
			http.Redirect(w, r, "/suite"+r.URL.Path, http.StatusFound)
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	m := monitor(srv.URL + "/")
	m.MeasureScope, m.TimeoutSeconds = model.MeasureFinal, 1
	before := time.Now()
	c, r := Inspect(context.Background(), m)
	if took := time.Since(before); took < time.Second || took > 1300*time.Millisecond {
		t.Errorf("mesure coupée après %v, le délai est d'une seconde pour tout le parcours", took)
	}
	verify(t, c, r)
	if c.Error != "timeout" || c.FailedPhase != "ttfb" || c.FailedStep != 3 || *c.Redirects != 2 || c.TotalMs > 300 || *c.PathMs < 1000 {
		t.Errorf("%+v", c)
	}
}
