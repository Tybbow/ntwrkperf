package main

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/logging"
	"monitoring/internal/model"
	"monitoring/internal/probe"
	"monitoring/internal/proxy"
)

// journal : les journaux d'un essai, écrits comme en service (fichiers et sortie d'erreur), au niveau demandé.
type journal struct {
	t   *testing.T
	ctl *logging.Controller
	dir string
	err string // le fichier qui reçoit la sortie d'erreur
}

func captureJournal(t *testing.T, level string) *journal {
	t.Helper()
	dir := t.TempDir()
	errFile, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
	if err != nil {
		t.Fatal(err)
	}
	stderr, previous := os.Stderr, slog.Default()
	os.Stderr = errFile // lu à la création du contrôleur
	ctl := logging.New(logging.ServiceWorker, dir)
	os.Stderr = stderr
	cfg := logging.Default()
	cfg.Level, cfg.Files, cfg.MaxSizeMB = level, "split", 50
	ctl.Apply(cfg)
	slog.SetDefault(slog.New(ctl.Handler()))
	t.Cleanup(func() {
		slog.SetDefault(previous)
		ctl.Close()
		errFile.Close()
	})
	return &journal{t: t, ctl: ctl, dir: dir, err: errFile.Name()}
}

// files : tout ce que les fichiers ont reçu.
func (j *journal) files() string {
	names, err := filepath.Glob(filepath.Join(j.dir, "*.log*"))
	if err != nil {
		j.t.Fatal(err)
	}
	var all strings.Builder
	for _, n := range names {
		b, err := os.ReadFile(n)
		if err != nil {
			j.t.Fatal(err)
		}
		all.Write(b)
	}
	return all.String()
}

func (j *journal) stderr() string {
	b, err := os.ReadFile(j.err)
	if err != nil {
		j.t.Fatal(err)
	}
	return string(b)
}

var (
	reRun = regexp.MustCompile(` run_id=([0-9a-f]+)`)
	reSeq = regexp.MustCompile(` seq=(\d+)`)
)

// run : les lignes d'une exécution, tous fichiers confondus, dans l'ordre de seq.
func (j *journal) run(id string) []string {
	var lines []string
	for _, l := range strings.Split(j.files(), "\n") {
		if m := reRun.FindStringSubmatch(l); m != nil && m[1] == id {
			lines = append(lines, l)
		}
	}
	slices.SortFunc(lines, func(a, b string) int { return seqOf(a) - seqOf(b) })
	return lines
}

func seqOf(line string) int {
	m := reSeq.FindStringSubmatch(line)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

// expect vérifie que les fragments se suivent dans cet ordre (d'autres lignes peuvent les séparer), que la suite est entière
// (seq sans trou) et qu'elle n'a qu'une synthèse.
func expect(t *testing.T, name string, lines []string, want ...string) {
	t.Helper()
	at := 0
	for _, w := range want {
		parts := strings.Split(w, " ")
		for ; at < len(lines); at++ {
			if !slices.ContainsFunc(parts, func(p string) bool { return !strings.Contains(lines[at]+" ", " "+p+" ") }) {
				break
			}
		}
		if at == len(lines) {
			t.Errorf("%s : « %s » absent ou hors de sa place dans :\n%s", name, w, strings.Join(lines, "\n"))
			return
		}
		at++
	}
	finished := 0
	for i, l := range lines {
		if seqOf(l) != i+1 {
			t.Errorf("%s : suite incomplète, seq=%d à la place %d", name, seqOf(l), i+1)
			break
		}
		if strings.Contains(l, " event=check.finished ") {
			finished++
		}
	}
	if finished != 1 {
		t.Errorf("%s : %d synthèses, attendu 1", name, finished)
	}
}

// nxDomain : un serveur DNS qui répond « ce nom n'existe pas », sauf pour known, qu'il situe sur cette machine.
func nxDomain(t *testing.T, known ...string) string {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pc.Close() })
	go func() {
		buf := make([]byte, 512)
		for {
			n, from, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			i, name := 12, []string{}
			for i < n && buf[i] != 0 {
				name = append(name, string(buf[i+1:min(n, i+1+int(buf[i]))]))
				i += int(buf[i]) + 1
			}
			if end := i + 5; end <= n {
				resp := append([]byte(nil), buf[:end]...)
				resp[2], resp[3] = 0x81, 0x83
				resp[6], resp[7], resp[8], resp[9], resp[10], resp[11] = 0, 0, 0, 0, 0, 0
				if slices.Contains(known, strings.Join(name, ".")) {
					resp[3] = 0x80
					if resp[i+2] == 1 { // une adresse IPv4 : la question, puis 127.0.0.1 pour ce même nom
						resp[7] = 1
						resp = append(resp, 0xc0, 12, 0, 1, 0, 1, 0, 0, 0, 0, 0, 4, 127, 0, 0, 1)
					}
				}
				pc.WriteTo(resp, from)
			}
		}
	}()
	return pc.LocalAddr().String()
}

// marker : présent dans tout ce qui ne doit jamais être journalisé.
const marker = "zzsecret"

func journalTarget(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Set-Cookie", "session="+marker)
		switch strings.TrimPrefix(r.URL.Path, "/"+marker+"/") {
		case "indisponible":
			w.WriteHeader(http.StatusServiceUnavailable)
			fmt.Fprint(w, "contenu "+marker)
		case "redirige":
			http.Redirect(w, r, "/"+marker+"/ok?jeton="+marker, http.StatusFound)
		case "perdue":
			http.Redirect(w, r, "http://"+marker+".introuvable.test/", http.StatusFound)
		case "lente":
			time.Sleep(1500 * time.Millisecond)
		case "tronquee":
			w.Header().Set("Content-Length", "1000")
			fmt.Fprint(w, "debut "+marker)
		case "coupee":
			conn, _, err := w.(http.Hijacker).Hijack()
			if err == nil {
				conn.Close()
			}
		default:
			fmt.Fprint(w, "contenu "+marker+" en travaux-"+marker)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func journalStore(t *testing.T) (*db.Store, func(string, ...any)) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL non défini (PostgreSQL requis)")
	}
	conn, err := db.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := model.UseIDKey([]byte("une-clé-de-test-assez-longue")); err != nil {
		t.Fatal(err)
	}
	exec := func(q string, args ...any) {
		if _, err := conn.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	return db.NewStore(conn), exec
}

// Chaque issue d'un contrôle se reconstitue par son run_id, les exécutions se mêlant dans les fichiers : mêmes noms d'URL,
// même hôte, en même temps. Aucune valeur saisie ou reçue ne sort.
func TestJournalScenarios(t *testing.T) {
	store, exec := journalStore(t)
	srv := journalTarget(t)
	tlsSrv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	tlsSrv.Config.ErrorLog = slogDiscard()
	t.Cleanup(tlsSrv.Close)
	refusing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) }))
	t.Cleanup(refusing.Close)
	proxyURL, _ := url.Parse(refusing.URL)
	proxy.Set(&proxy.Config{Enabled: true, URL: proxyURL, User: marker, Password: marker, NoProxy: marker + ".introuvable.test"})
	probe.SetDNSServer(nxDomain(t))
	t.Cleanup(func() { proxy.Set(nil); probe.SetDNSServer("") })

	base := srv.URL + "/" + marker + "/"
	scenarios := []struct {
		name string
		url  string
		set  func(*model.Monitor)
		want []string
	}{
		{"200", base + "ok", nil, []string{"event=http.started", "event=tcp.connected", "event=http.headers_received http_status=200",
			"event=http.completed", "event=check.evaluated expected_status=true", "event=db.check.started", "event=db.check.completed raw_write=confirmed",
			"event=trace.skipped reason=policy", "event=incident.evaluated decision=unchanged", "level=DEBUG event=check.finished target_result=success raw_write=confirmed"}},
		{"503", base + "indisponible", nil, []string{"event=http.headers_received http_status=503", "event=db.check.completed raw_write=confirmed",
			"event=trace.stored", "event=incident.evaluated decision=deferred consecutive_failures=1 threshold=3",
			"event=check.finished target_result=unexpected_status raw_write=confirmed incident=deferred http_status=503"}},
		{"maintenance", base + "ok?cas=maintenance", func(m *model.Monitor) { m.MaintenanceWord = "travaux-" + marker }, []string{
			"event=check.evaluated maintenance=true", "event=check.finished target_result=maintenance raw_write=confirmed"}},
		{"assertion", base + "ok?cas=assertion", func(m *model.Monitor) { m.ExpectedBody = "motif-" + marker }, []string{
			"event=check.evaluated failed_rule=body", "event=check.finished target_result=check_failed raw_write=confirmed http_status=200"}},
		{"dns", "http://" + marker + ".introuvable.test/", nil, []string{"event=dns.failed", "event=http.failed phase=dns kind=failed step=1",
			"event=check.finished target_result=no_response err_code=dns_not_found raw_write=confirmed phase=dns step=1"}},
		{"tls", tlsSrv.URL + "/" + marker, nil, []string{"event=tls.failed", "event=http.failed phase=tls",
			"event=check.finished target_result=no_response err_code=tls_certificate"}},
		{"délai", base + "lente", func(m *model.Monitor) { m.TimeoutSeconds = 1 }, []string{"event=http.failed phase=ttfb kind=interrupted step=1",
			"event=check.finished target_result=no_response err_code=timeout raw_write=confirmed phase=ttfb"}},
		{"proxy", "https://cible.test/" + marker, nil, []string{"event=proxy.connect_started", "event=proxy.connect_refused proxy_status=403",
			"event=http.failed phase=proxy kind=failed step=1", "event=check.finished target_result=no_response raw_write=confirmed phase=proxy"}},
		{"redirection", base + "redirige", nil, []string{"event=tcp.connected step=1", "event=http.redirect redirect_index=1 http_status=302 step=1",
			"event=http.step_completed http_status=302 step=1", "event=tcp.connected step=2", "event=http.step_completed http_status=200 step=2",
			"event=http.completed measure_scope=path redirects=1", "event=check.finished target_result=success http_status=200 redirects=1"}},
		{"redirection vers un nom introuvable", base + "perdue", nil, []string{"event=http.step_completed http_status=302 step=1",
			"event=dns.failed step=2", "event=http.step_failed step=2 phase=dns", "event=http.failed phase=dns kind=failed step=2",
			"event=check.finished target_result=no_response err_code=dns_not_found phase=dns step=2 redirects=1"}},
		{"corps tronqué", base + "tronquee", nil, []string{"event=http.headers_received http_status=200", "event=http.interrupted phase=download kind=failed",
			"event=check.finished target_result=interrupted raw_write=confirmed http_status=200 phase=download"}},
		{"coupure", base + "coupee", nil, []string{"event=http.failed phase=ttfb kind=failed", "event=check.finished target_result=no_response raw_write=confirmed phase=ttfb"}},
	}

	monitors := make([]model.Monitor, len(scenarios))
	for i, sc := range scenarios {
		m := model.Monitor{Name: "Nom " + marker, URL: sc.url, Method: "GET", IntervalSeconds: 60, TimeoutSeconds: 5, Enabled: true, FollowRedirects: true,
			AlertEnabled: true, FailureThreshold: 3, Headers: map[string]string{"Authorization": "Bearer " + marker}}
		if sc.set != nil {
			sc.set(&m)
		}
		if err := store.CreateMonitor(t.Context(), &m); err != nil {
			t.Fatal(sc.name, err)
		}
		t.Cleanup(func() { exec(`DELETE FROM domains WHERE id=$1`, m.DomainID) })
		monitors[i] = m
	}

	j := captureJournal(t, "trace")
	s := NewScheduler(store, time.Second)
	s.guard.configure(false, "") // sinon un échec fait tester Internet

	ids := make([]string, len(scenarios))
	var wg sync.WaitGroup
	for i, m := range monitors {
		op := logging.NewOp("run_id", "monitor_id", m.ID)
		ids[i] = op.ID()
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.check(logging.WithOp(context.Background(), op), m)
		}()
	}
	wg.Wait()

	for i, sc := range scenarios {
		lines := j.run(ids[i])
		expect(t, sc.name, lines, sc.want...)
		for _, l := range lines {
			if !strings.Contains(l, " monitor_id="+monitors[i].ID.String()) {
				t.Errorf("%s : ligne sans son monitor_id : %s", sc.name, l)
			}
			if strings.Contains(l, " fields_dropped=") {
				t.Errorf("%s : un champ n'est pas dans la liste de logging/fields.go : %s", sc.name, l)
			}
			// Une cible en échec n'est pas une erreur du service.
			if strings.Contains(l, "level=ERROR") {
				t.Errorf("%s : erreur interne inattendue : %s", sc.name, l)
			}
			// Sans réponse, il n'y a pas de code HTTP (le 0 interne ne s'écrit pas).
			if strings.Contains(l, "event=check.finished target_result=no_response") && strings.Contains(l, " http_status=") {
				t.Errorf("%s : code HTTP sans réponse : %s", sc.name, l)
			}
		}
	}

	// Contrôle annulé par un changement de configuration : ni écriture, ni résultat.
	slow := monitors[6]
	slow.TimeoutSeconds = 5
	op := logging.NewOp("run_id", "monitor_id", slow.ID)
	ctx, cancel := context.WithTimeout(logging.WithOp(context.Background(), op), 200*time.Millisecond)
	defer cancel()
	s.check(ctx, slow)
	expect(t, "annulation", j.run(op.ID()), "event=check.discarded reason=reconfigured", "event=check.finished target_result=discarded reason=reconfigured raw_write=not_attempted")

	// Rien de ce qui a été saisi ou reçu ne sort : fichiers, sortie d'erreur, aperçu et archive non anonymisée.
	var zipped strings.Builder
	if err := logging.Archive(&zipped, j.dir, "test", nil, nil); err != nil {
		t.Fatal(err)
	}
	outputs := map[string]string{"fichiers": j.files(), "sortie d'erreur": j.stderr(), "aperçu": strings.Join(logging.Preview(j.dir, nil, nil, 500), "\n"),
		"archive": unzip(t, zipped.String())}
	for where, content := range outputs {
		if content == "" {
			t.Errorf("%s : vide", where)
		}
		for _, forbidden := range []string{marker, "127.0.0.1", "cible.test", "introuvable.test", "http://", "https://"} {
			if at := strings.Index(content, forbidden); at >= 0 {
				t.Errorf("%s contient %q : …%s…", where, forbidden, content[max(0, at-200):min(len(content), at+80)])
			}
		}
	}

	// Au niveau Débogage : la synthèse seule, aucune étape. Au niveau Informations : la seule ouverture de l'incident, au
	// troisième échec. Au niveau Aucun : rien.
	for _, c := range []struct {
		level string
		lines []string
	}{{"debug", []string{"event=check.finished"}}, {"info", []string{"event=incident.opened"}}, {"none", nil}} {
		cfg := j.ctl.Config()
		cfg.Level = c.level
		j.ctl.Apply(cfg) // sans redémarrage
		before := len(j.stderr())
		op := logging.NewOp("run_id", "monitor_id", monitors[1].ID) // le 503
		s.check(logging.WithOp(context.Background(), op), monitors[1])
		lines := j.run(op.ID())
		ok := len(lines) == len(c.lines)
		for i := 0; ok && i < len(lines); i++ {
			ok = strings.Contains(lines[i], " "+c.lines[i]+" ")
		}
		if !ok {
			t.Errorf("niveau %s : attendu %q, reçu :\n%s", c.level, c.lines, strings.Join(lines, "\n"))
		}
		if c.level == "none" && len(j.stderr()) != before {
			t.Errorf("niveau none : la sortie d'erreur a reçu %q", j.stderr()[before:])
		}
	}
}

// Une mesure plus longue que la fréquence fait manquer des créneaux : ils le disent, sans prétendre qu'une requête est partie.
func TestJournalMissedSlot(t *testing.T) {
	store, exec := journalStore(t)
	srv := journalTarget(t)
	m := model.Monitor{Name: "lente", URL: srv.URL + "/" + marker + "/lente", Method: "GET", IntervalSeconds: 60, TimeoutSeconds: 5, Enabled: true}
	if err := store.CreateMonitor(t.Context(), &m); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { exec(`DELETE FROM domains WHERE id=$1`, m.DomainID) })
	m.IntervalSeconds = 1 // la boucle seule : la base n'a pas à accepter une fréquence d'une seconde

	j := captureJournal(t, "trace")
	s := NewScheduler(store, time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 5500*time.Millisecond)
	defer cancel()
	s.loop(ctx, m)

	all := j.files()
	var missed, started []string
	for _, l := range strings.Split(all, "\n") {
		if strings.Contains(l, " event=check.missed ") {
			missed = append(missed, l)
		}
		if strings.Contains(l, " event=check.started ") {
			started = append(started, l)
		}
	}
	if len(missed) == 0 || len(started) < 2 || !strings.Contains(started[0], "origin=scheduled") || !strings.Contains(started[0], "queue_ms=") {
		t.Fatalf("créneaux manqués : %d, contrôles : %d\n%s", len(missed), len(started), all)
	}
	for _, l := range missed {
		id := reRun.FindStringSubmatch(l)
		if id == nil || len(j.run(id[1])) != 1 || !strings.Contains(l, "reason=previous_run_too_long") {
			t.Errorf("un créneau manqué a son propre identifiant et une seule ligne : %s", l)
		}
	}
}

func slogDiscard() *log.Logger { return log.New(io.Discard, "", 0) }

// unzip : le contenu de toutes les entrées d'une archive.
func unzip(t *testing.T, data string) string {
	zr, err := zip.NewReader(strings.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var all strings.Builder
	for _, f := range zr.File {
		if f.Name == "LISEZMOI.txt" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		_, err = io.Copy(&all, rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	return all.String()
}
