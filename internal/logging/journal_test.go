package logging

import (
	"context"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func testController(t *testing.T, cfg Config) (*Controller, *strings.Builder) {
	t.Helper()
	ctl := New(ServiceWorker, t.TempDir())
	var stderr strings.Builder
	ctl.stderr = &stderr
	ctl.Apply(cfg)
	stderr.Reset()
	previous := slog.Default()
	slog.SetDefault(slog.New(ctl.Handler()))
	t.Cleanup(func() { slog.SetDefault(previous); ctl.Close() })
	return ctl, &stderr
}

func everything(t *testing.T, dir string) string {
	t.Helper()
	names, _ := filepath.Glob(filepath.Join(dir, "*.log*"))
	var all strings.Builder
	for _, n := range names {
		b, err := os.ReadFile(n)
		if err != nil {
			t.Fatal(err)
		}
		all.Write(b)
	}
	return all.String()
}

// Les six niveaux, cumulatifs, sur les deux sorties. TRACE porte son nom, jamais « DEBUG-4 ».
func TestSixLevels(t *testing.T) {
	op := NewOp("run_id")
	for level, want := range map[string]string{"none": "", "error": "ERROR", "warn": "WARN ERROR", "info": "INFO WARN ERROR",
		"debug": "DEBUG INFO WARN ERROR", "trace": "TRACE DEBUG INFO WARN ERROR"} {
		cfg := Default()
		cfg.Level = level
		ctl, stderr := testController(t, cfg)
		ctx := WithOp(context.Background(), op)
		// La ligne qui note le changement de niveau précède l'essai : le fichier repart de zéro.
		ctl.sink.close()
		os.Remove(filepath.Join(ctl.Dir(), "ntwrkperf.log"))
		Trace(ctx, "", "check.started", "étape")
		Debug(ctx, "", "check.finished", "synthèse")
		Info(ctx, "", "incident.opened", "incident")
		Warn(ctx, "", "purge.skipped", "anomalie")
		Error(ctx, "", "trace.failed", "erreur")
		for where, out := range map[string]string{"sortie d'erreur": stderr.String(), "fichier": everything(t, ctl.Dir())} {
			var got []string
			for _, m := range regexp.MustCompile(` level=(\S+)`).FindAllStringSubmatch(out, -1) {
				got = append(got, m[1])
			}
			if strings.Join(got, " ") != want {
				t.Errorf("%s, %s : %q, attendu %q", level, where, got, want)
			}
		}
	}
	bad := Default()
	bad.Level = "bavard"
	if bad.Validate() == nil {
		t.Error("un niveau inconnu doit être refusé")
	}
}

// Ni un message ni une valeur ne peuvent forger une seconde ligne.
func TestNoForgedLine(t *testing.T) {
	ctl, stderr := testController(t, Default())
	slog.Info("a\nlevel=ERROR msg=forge\r\u2028b", "reason", "x\nlevel=ERROR", "err", os.ErrNotExist, "inconnu\nlevel=ERROR", 1)
	for _, out := range []string{stderr.String(), everything(t, ctl.Dir())} {
		if strings.Count(out, "\n") != 1 || strings.Contains(out, "\r") || !strings.Contains(out, "reason=[masqué]") || !strings.Contains(out, "fields_dropped=1") {
			t.Errorf("ligne forgée : %q", out)
		}
	}
}

// Disque presque plein (simulé) : les fichiers s'arrêtent, les lignes manquées sont comptées et annoncées au retour.
func TestDiskLowIsCounted(t *testing.T) {
	free := uint64(50)
	previous := statDisk
	statDisk = func(string) (uint64, uint64, error) { return free << 30, 100 << 30, nil }
	t.Cleanup(func() { statDisk = previous })
	ctl, stderr := testController(t, Default())
	slog.Info("avant", "count", 1)
	free = 5 // sous les 10 %
	ctl.sink.lastDisk = time.Time{}
	for i := range 7 {
		slog.Info("pendant", "count", i)
	}
	if st := ctl.Status(); !st.Low || st.Lost != 7 {
		t.Fatalf("disque plein : %+v", st)
	}
	if out := stderr.String(); strings.Count(out, "event=log.disk_low") != 1 || strings.Count(out, "msg=pendant") != 7 {
		t.Errorf("sortie d'erreur :\n%s", out)
	}
	free = 50
	ctl.sink.lastDisk = time.Time{}
	slog.Info("après", "count", 2)
	out := everything(t, ctl.Dir())
	if ctl.Status().Low || strings.Contains(out, "msg=pendant") || !strings.Contains(out, "event=log.lines_lost lost=7") || !strings.Contains(out, "msg=après") {
		t.Errorf("reprise :\n%s", out)
	}
	if !strings.Contains(stderr.String(), "event=log.disk_ok") {
		t.Error("le retour de l'espace doit être dit")
	}
}

// Aux réglages de référence (15 Mo, 5 fichiers, 10 % libres) : des exécutions simultanées se reconstituent à travers la
// rotation, et une suite dont le début a été effacé se reconnaît à son premier seq.
func TestRotationKeepsSequences(t *testing.T) {
	if testing.Short() {
		t.Skip("écrit environ 90 Mo")
	}
	previous := statDisk
	statDisk = func(string) (uint64, uint64, error) { return 50 << 30, 100 << 30, nil }
	t.Cleanup(func() { statDisk = previous })
	cfg := Default()
	cfg.Level, cfg.MaxSizeMB, cfg.MaxFiles, cfg.MinFree = "trace", 15, 5, 10
	ctl, _ := testController(t, cfg)
	ctl.stderr = io.Discard

	old := WithOp(context.Background(), NewOp("run_id"))
	for range 3 {
		Trace(old, "", "check.started", "étape ancienne")
	}
	long := strings.Repeat("mesure ", 28)
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 2400 {
				ctx := WithOp(context.Background(), NewOp("run_id"))
				for range 12 {
					Trace(ctx, "", "check.started", long, "duration_ms", 1.5, "bytes_read", 123456)
				}
			}
		}()
	}
	wg.Wait()
	last := []string{}
	var ops []context.Context
	for range 4 {
		op := NewOp("run_id")
		last = append(last, op.ID())
		ops = append(ops, WithOp(context.Background(), op))
	}
	for range 6 {
		for _, ctx := range ops {
			Trace(ctx, "", "check.started", long)
		}
	}

	names, _ := filepath.Glob(filepath.Join(ctl.Dir(), "*.log*"))
	if len(names) != 5 {
		t.Fatalf("5 fichiers attendus : %v", names)
	}
	for _, n := range names {
		if st, _ := os.Stat(n); st.Size() > 15<<20+1024 { // la ligne qui déclenche la rotation peut dépasser
			t.Errorf("%s : %d octets", n, st.Size())
		}
	}
	all := everything(t, ctl.Dir())
	seqs := map[string][]int{}
	for _, m := range regexp.MustCompile(` run_id=(\S+) seq=(\d+)`).FindAllStringSubmatch(all, -1) {
		n, _ := strconv.Atoi(m[2])
		seqs[m[1]] = append(seqs[m[1]], n)
	}
	for _, id := range last {
		if len(seqs[id]) != 6 {
			t.Errorf("exécution %s : %v", id, seqs[id])
		}
	}
	if len(seqs[OpFrom(old).ID()]) != 0 {
		t.Error("la plus ancienne exécution aurait dû sortir avec la rotation")
	}
	if ctl.Status().Lost != 0 {
		t.Errorf("lignes perdues : %d", ctl.Status().Lost)
	}
}

// L'anonymisation de l'archive ne doit abîmer ni les noms d'événements ni les identifiants : ils servent à reconstituer.
func TestAnonymizerKeepsEvents(t *testing.T) {
	events := map[string]bool{}
	re := regexp.MustCompile(`"([a-z_]+(?:\.[a-z_]+)+)"`)
	call := regexp.MustCompile(`(logging\.|webLog\(|\.Log\(|event)`)
	for _, root := range []string{"../../cmd", "../../internal", "../../web/server"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || strings.HasSuffix(path, "_test.go") || !(strings.HasSuffix(path, ".go") || strings.HasSuffix(path, ".ts")) {
				return err
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, line := range strings.Split(string(b), "\n") {
				if !call.MatchString(line) {
					continue
				}
				for _, m := range re.FindAllStringSubmatch(strings.ReplaceAll(line, "'", `"`), -1) {
					events[m[1]] = true
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(events) < 80 {
		t.Fatalf("%d événements relevés seulement", len(events))
	}
	a := NewAnonymizer(Known{})
	for e := range events {
		line := "time=2026-12-24T10:00:00.123456Z level=TRACE service=bdd event=" + e + " run_id=0123456789abcdef monitor_id=3oQFUmRxAi seq=1 route=/api/monitors/{id}"
		if got := a.Line(line); got != line {
			t.Errorf("%s : %s", e, got)
		}
	}
}
