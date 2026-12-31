package httpapi

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"monitoring/internal/model"
)

func TestValidateMonitorRequestFields(t *testing.T) {
	ok := func() model.Monitor {
		m := defaultMonitor()
		m.URL = "https://exemple.fr/api"
		return m
	}
	good := ok()
	good.Method, good.Body, good.BodyType = "POST", `{"a":1}`, "json"
	good.TargetIP, good.IPVersion = "192.0.2.10", "4"
	good.Headers = map[string]string{"X-Test": "1", "Host": "vhost.exemple"}
	good.ExpectedStatus, good.JSONChecks = "200,204", `$.status == "ok"`
	if err := validateMonitor(&good); err != nil {
		t.Fatalf("réglages valides refusés : %v", err)
	}

	bad := map[string]func(*model.Monitor){
		"corps avec GET":          func(m *model.Monitor) { m.Body = "x" },
		"json invalide":           func(m *model.Monitor) { m.Method, m.Body, m.BodyType = "POST", "{pas du json", "json" },
		"format inconnu":          func(m *model.Monitor) { m.BodyType = "xml" },
		"ip invalide":             func(m *model.Monitor) { m.TargetIP = "pas-une-ip" },
		"ip v6 avec version 4":    func(m *model.Monitor) { m.TargetIP, m.IPVersion = "2001:db8::1", "4" },
		"version ip inconnue":     func(m *model.Monitor) { m.IPVersion = "5" },
		"en-tête invalide":        func(m *model.Monitor) { m.Headers = map[string]string{"mauvais nom": "x"} },
		"méthode DELETE":          func(m *model.Monitor) { m.Method = "DELETE" },
		"code attendu invalide":   func(m *model.Monitor) { m.ExpectedStatus = "abc" },
		"fréquence trop courte":   func(m *model.Monitor) { m.IntervalSeconds = 4 },
		"fréquence trop longue":   func(m *model.Monitor) { m.IntervalSeconds = 86401 },
		"regex invalide":          func(m *model.Monitor) { m.BodyRegex = "([" },
		"condition json invalide": func(m *model.Monitor) { m.JSONChecks = "a.b" },
		"corps lu trop grand":     func(m *model.Monitor) { m.MaxBodyBytes = maxBodyLimit + 1 },
		"corps lu nul":            func(m *model.Monitor) { m.MaxBodyBytes = 0 },
	}
	for name, edit := range bad {
		m := ok()
		edit(&m)
		if err := validateMonitor(&m); err == nil {
			t.Errorf("%s : devrait être refusé", name)
		} else if strings.TrimSpace(err.Error()) == "" {
			t.Errorf("%s : message vide", name)
		}
	}
}

func TestDefaultNameFollowsTargetIP(t *testing.T) {
	const u = "https://exemple.fr/api"
	for _, c := range []struct{ name, ip, want string }{
		{"", "", u},
		{"", "192.0.2.10", u + " (192.0.2.10)"},
		{u, "192.0.2.10", u + " (192.0.2.10)"},
		{u + " (192.0.2.10)", "192.0.2.11", u + " (192.0.2.11)"}, // nom automatique : suit l'IP
		{u + " (192.0.2.10)", "", u},
		{"API interne", "192.0.2.10", "API interne"}, // nom saisi : jamais touché
		{u + " (prod)", "192.0.2.10", u + " (prod)"},
	} {
		if got := defaultName(c.name, u, c.ip); got != c.want {
			t.Errorf("defaultName(%q, %q) = %q ; attendu %q", c.name, c.ip, got, c.want)
		}
	}
}

// Les formulaires du site partent de ces valeurs en attendant la réponse de l'API : ce fichier est la référence de leur test
// (web/tests/newUrlDefaults.test.ts).
func TestOriginalDefaultsAreShared(t *testing.T) {
	const file = "../../web/tests/fixtures/defaults.json"
	want, err := json.MarshalIndent(builtinDefaults(), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(file); err != nil || string(got) != string(want)+"\n" {
		t.Errorf("%s ne contient plus les valeurs d'origine de l'API (%v). Contenu attendu :\n%s", file, err, want)
	}
}

func TestValidateDefaults(t *testing.T) {
	good := builtinDefaults()
	if err := validateDefaults(&good); err != nil {
		t.Fatalf("valeurs d'origine refusées : %v", err)
	}
	for name, edit := range map[string]func(*model.MonitorDefaults){
		"fréquence trop courte":  func(d *model.MonitorDefaults) { d.IntervalSeconds = 4 },
		"délai nul":              func(d *model.MonitorDefaults) { d.TimeoutSeconds = 0 },
		"seuil d'incident nul":   func(d *model.MonitorDefaults) { d.FailureThreshold = 0 },
		"seuil de temps négatif": func(d *model.MonitorDefaults) { v := -1.0; d.MaxTotalMs = &v },
		"aucune redirection":     func(d *model.MonitorDefaults) { d.MaxRedirects = 0 },
		"redirections, plafond":  func(d *model.MonitorDefaults) { d.MaxRedirects = 11 },
	} {
		d := builtinDefaults()
		edit(&d)
		if validateDefaults(&d) == nil {
			t.Errorf("%s : refus attendu", name)
		}
	}
}

func TestParseStatusFilter(t *testing.T) {
	f, err := parseStatusFilter("2xx,404,0xx,500")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.Classes, []int{2, 0}) || !slices.Equal(f.Codes, []int{404, 500}) {
		t.Errorf("filtre = %+v", f)
	}
	if f, err := parseStatusFilter(""); err != nil || len(f.Classes)+len(f.Codes) != 0 {
		t.Errorf("vide : %+v, %v", f, err)
	}
	for _, bad := range []string{"abc", "2x", "2xx,", "1000", "-1", "2xx;3xx", "2XX"} {
		if _, err := parseStatusFilter(bad); err == nil {
			t.Errorf("%q accepté", bad)
		}
	}
}

// Le CSV exporté est public et s'ouvre dans un tableur : un texte qui commence comme une formule y reste du texte.
func TestCSVTextNeutralizesFormulas(t *testing.T) {
	for in, want := range map[string]string{
		"=HYPERLINK(\"http://x\")": "'=HYPERLINK(\"http://x\")",
		"+33":                      "'+33",
		"-1":                       "'-1",
		"@SUM(A1)":                 "'@SUM(A1)",
		"\tx":                      "'\tx",
		"timeout":                  "timeout",
		"":                         "",
		"192.0.2.10":               "192.0.2.10",
	} {
		if got := csvText(in); got != want {
			t.Errorf("csvText(%q) = %q, attendu %q", in, got, want)
		}
	}
	row := exportRow(model.Check{Error: "=1+1", IP: "@x", DNSServer: "1.1.1.1"})
	if row[3] != "'=1+1" || row[11] != "'@x" || row[12] != "1.1.1.1" {
		t.Errorf("ligne exportée : %q", row)
	}
}

// Le nom du fichier exporté porte l'identifiant public (10 caractères), jamais le numéro interne de la base.
func TestExportNameUsesPublicID(t *testing.T) {
	if err := model.UseIDKey([]byte("une-clé-de-test-assez-longue")); err != nil {
		t.Fatal(err)
	}
	id := model.ID(4242)
	name := exportName(id, time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC), "csv", "")
	if name != "requetes-"+id.String()+"-2026-12-06.csv" || strings.Contains(name, strconv.Itoa(int(id))) {
		t.Errorf("nom du fichier : %q", name)
	}
}

// Exports simultanés plafonnés : au-delà, 429 tout de suite, sans toucher à la base.
func TestExportLimit(t *testing.T) {
	if err := model.UseIDKey([]byte("une-clé-de-test-assez-longue")); err != nil {
		t.Fatal(err)
	}
	for range maxExports {
		exportSlots <- struct{}{}
	}
	defer func() {
		for range maxExports {
			<-exportSlots
		}
	}()
	r := httptest.NewRequest("GET", "/api/monitors/x/export", nil)
	r.SetPathValue("id", model.ID(1).String())
	w := httptest.NewRecorder()
	(&Server{}).exportChecks(w, r) // sans base : la réponse doit partir avant toute lecture
	if w.Code != 429 || w.Header().Get("Retry-After") == "" {
		t.Errorf("exports pleins : code %d, Retry-After %q", w.Code, w.Header().Get("Retry-After"))
	}
}
