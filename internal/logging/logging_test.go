package logging

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func newTest(t *testing.T, service string, dir string, cfg Config) (*Controller, *bytes.Buffer) {
	t.Helper()
	c := New(service, dir)
	var buf bytes.Buffer
	c.stderr = &buf
	c.Apply(cfg)
	t.Cleanup(c.Close)
	return c, &buf
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestLevelsAndFileLayout(t *testing.T) {
	dir := t.TempDir()
	cfg := Default()
	cfg.Level = LevelWarn
	c, stderr := newTest(t, ServiceAPI, dir, cfg)
	log := slog.New(c.Handler())
	log.Debug("détail")
	log.Info("info")
	log.Warn("avertissement", "domain_id", "Ab12Cd34Ef")
	log.Error("erreur")
	got := read(t, filepath.Join(dir, "ntwrkperf.log"))
	if strings.Contains(got, "détail") || strings.Contains(got, "msg=info") || !strings.Contains(got, "msg=avertissement") || !strings.Contains(got, "msg=erreur") {
		t.Fatalf("niveau warn :\n%s", got)
	}
	if !strings.Contains(got, "service=api") || !strings.Contains(got, "domain_id=Ab12Cd34Ef") || got != stderr.String() {
		t.Fatalf("service et champs : %q (la sortie d'erreur doit recevoir les mêmes lignes)", got)
	}
	// Plus bavard : debug. Plus muet : none, qui n'écrit rien nulle part.
	cfg.Level = LevelDebug
	c.Apply(cfg)
	log.Debug("détail")
	if !strings.Contains(read(t, filepath.Join(dir, "ntwrkperf.log")), "msg=détail") {
		t.Fatal("niveau debug")
	}
	cfg.Level = LevelNone
	c.Apply(cfg)
	before := stderr.Len()
	log.Error("jamais écrit")
	if stderr.Len() != before {
		t.Fatal("niveau none : rien ne doit être écrit")
	}

	// Un fichier par service : « service » choisit le fichier, bdd compris.
	split, _ := newTest(t, ServiceWorker, dir, Config{Level: LevelInfo, Files: FilesSplit, MaxSizeMB: 10, MaxFiles: 5, MinFreeUnit: "percent", MinFree: 1})
	l := slog.New(split.Handler())
	l.Info("une mesure")
	l.With("service", ServiceDB).Info("purge", "deleted", 12)
	split.Write(ServiceWeb, slog.LevelInfo, time.Now(), "page servie")
	for name, want := range map[string]string{"worker.log": "msg=\"une mesure\"", "bdd.log": "msg=purge", "web.log": "msg=\"page servie\""} {
		if !strings.Contains(read(t, filepath.Join(dir, name)), want) {
			t.Errorf("%s sans %s", name, want)
		}
	}
	if strings.Contains(read(t, filepath.Join(dir, "bdd.log")), "service=worker") {
		t.Error("une ligne bdd ne porte pas le service du processus")
	}
}

func TestSecretsAreNeverWritten(t *testing.T) {
	dir := t.TempDir()
	c, _ := newTest(t, ServiceAPI, dir, Default())
	slog.New(c.Handler()).Info("connexion", "password", "S3cret!", "api_key", "abc", "Authorization", "Bearer x", "task", "purge", "jeton", "t")
	got := read(t, filepath.Join(dir, "ntwrkperf.log"))
	for _, secret := range []string{"S3cret!", "abc", "Bearer x", "msg=connexion t"} {
		if strings.Contains(got, secret) {
			t.Errorf("%q ne doit jamais être écrit :\n%s", secret, got)
		}
	}
	if !strings.Contains(got, "task=purge") || strings.Count(got, "[masqué]") != 4 {
		t.Errorf("champs masqués :\n%s", got)
	}
}

// La rotation : base.log devient base.log.1, … ; seuls MaxFiles fichiers sont gardés.
func TestRotation(t *testing.T) {
	dir := t.TempDir()
	cfg := Default()
	cfg.MaxFiles = 3
	c, _ := newTest(t, ServiceAPI, dir, cfg)
	c.Apply(Config{Level: LevelInfo, Files: FilesSingle, MaxSizeMB: 1, MaxFiles: 3, MinFreeUnit: "percent", MinFree: 1})
	log := slog.New(c.Handler())
	chunk := strings.Repeat("x", 1000)
	for i := 0; i < 16000; i++ { // environ 4,5 Mo : plusieurs rotations
		log.Info("ligne "+chunk, "count", i)
	}
	files := map[string]int64{}
	for _, f := range listFiles(dir) {
		files[f.Name] = f.Size
	}
	for _, name := range []string{"ntwrkperf.log", "ntwrkperf.log.1", "ntwrkperf.log.2"} {
		if files[name] == 0 {
			t.Errorf("%s absent : %v", name, files)
		}
		if files[name] > 1<<20+2000 {
			t.Errorf("%s fait %d octets, au-delà de la taille réglée", name, files[name])
		}
	}
	if _, ok := files["ntwrkperf.log.3"]; ok {
		t.Errorf("seuls 3 fichiers sont gardés : %v", files)
	}
	// Le plus récent est dans le fichier courant.
	if !strings.Contains(read(t, filepath.Join(dir, "ntwrkperf.log")), "count=15999") {
		t.Error("la dernière ligne doit être dans le fichier courant")
	}
}

// Deux processus (ici deux contrôleurs) écrivent dans le même fichier sans rien perdre ni casser la rotation.
func TestTwoWritersOneFile(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{Level: LevelInfo, Files: FilesSingle, MaxSizeMB: 1, MaxFiles: 4, MinFreeUnit: "percent", MinFree: 1}
	a, _ := newTest(t, ServiceAPI, dir, cfg)
	b, _ := newTest(t, ServiceWorker, dir, cfg)
	chunk := strings.Repeat("y", 400)
	var wg sync.WaitGroup
	for _, c := range []*Controller{a, b} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			l := slog.New(c.Handler())
			for i := 0; i < 3000; i++ {
				l.Info("ligne "+chunk, "count", i)
			}
		}()
	}
	wg.Wait()
	total := 0
	for _, f := range listFiles(dir) {
		if f.Size > 1<<20+2000 {
			t.Errorf("%s : %d octets", f.Name, f.Size)
		}
		total += strings.Count(read(t, filepath.Join(dir, f.Name)), `msg="ligne `)
	}
	// 6000 lignes de 450 octets = 2,7 Mo, pour 4 fichiers de 1 Mo : tout doit tenir.
	if total != 6000 {
		t.Fatalf("%d lignes retrouvées, attendu 6000 (aucune ne doit se perdre)", total)
	}
}

func TestRemoveOldestKeepsCurrentFiles(t *testing.T) {
	dir := t.TempDir()
	for i, n := range []string{"ntwrkperf.log.2", "ntwrkperf.log.1", "ntwrkperf.log"} {
		p := filepath.Join(dir, n)
		os.WriteFile(p, []byte("x"), 0o640)
		os.Chtimes(p, time.Now().Add(time.Duration(i)*time.Hour), time.Now().Add(time.Duration(i)*time.Hour))
	}
	s := &sink{dir: dir}
	if !s.removeOldest() || !s.removeOldest() || s.removeOldest() {
		t.Fatal("deux fichiers tournés à supprimer, jamais le courant")
	}
	if _, err := os.Stat(filepath.Join(dir, "ntwrkperf.log")); err != nil {
		t.Fatal("le fichier courant doit rester")
	}
}

func TestConfigValidate(t *testing.T) {
	if err := Default().Validate(); err != nil {
		t.Fatal(err)
	}
	for name, mod := range map[string]func(*Config){
		"niveau":      func(c *Config) { c.Level = "bavard" },
		"fichiers":    func(c *Config) { c.Files = "trois" },
		"taille":      func(c *Config) { c.MaxSizeMB = 0 },
		"nombre":      func(c *Config) { c.MaxFiles = 1 },
		"unité":       func(c *Config) { c.MinFreeUnit = "mo" },
		"pourcentage": func(c *Config) { c.MinFree = 95 },
	} {
		c := Default()
		mod(&c)
		if c.Validate() == nil {
			t.Errorf("%s : refusé attendu", name)
		}
	}
}
