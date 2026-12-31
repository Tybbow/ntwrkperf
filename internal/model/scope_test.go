package model

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

// Le navigateur applique la même règle à ce qu'il calcule lui-même (web/app/utils/measureScope.ts) : ce tableau, écrit d'ici, est la
// référence de son test. Après un changement voulu : go test ./internal/model -run TestComparableTable -update, puis npm test dans web.
func TestComparableTable(t *testing.T) {
	const file = "../../web/tests/fixtures/scopes.json"
	type line struct {
		Check      map[string]any `json:"check"`
		Scope      string         `json:"scope"`
		Origin     string         `json:"origin,omitempty"` // absente : l'URL n'a jamais changé de périmètre
		Comparable bool           `json:"comparable"`
	}
	scopes := []Scope{ScopePath, ScopeFinal, ScopeFirst}
	checks := []Check{{StatusCode: 200}}
	for _, s := range scopes {
		checks = append(checks, check(s, 0, false))
		if s == ScopeFirst {
			checks = append(checks, check(s, 0, true))
		} else {
			checks = append(checks, check(s, 1, false), check(s, 9, false))
		}
	}
	var lines []line
	for _, c := range checks {
		c.Describe()
		seen := map[string]any{}
		if c.MeasureScope != "" {
			seen["measure_scope"], seen["redirects"] = c.MeasureScope, *c.Redirects
		}
		if c.RedirectIgnored {
			seen["redirect_ignored"] = true
		}
		for _, now := range scopes {
			for _, origin := range append([]Scope{ScopeUnknown}, scopes...) {
				lines = append(lines, line{seen, now.String(), origin.String(), now.Comparable(origin)&c.Class() != 0})
			}
		}
	}
	got, err := json.MarshalIndent(lines, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	if got = append(got, '\n'); *updateContracts {
		if err := os.WriteFile(file, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("%v (créez-le avec -update)", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("la règle a changé : si c'est voulu, relancez avec -update, puis npm test dans web")
	}
}

func TestScopeOf(t *testing.T) {
	for _, c := range []struct {
		follow  bool
		measure string
		want    Scope
		name    string
	}{
		{true, MeasurePath, ScopePath, "path"}, {true, "", ScopePath, "path"}, {true, MeasureFinal, ScopeFinal, "final"},
		{false, MeasurePath, ScopeFirst, "first_response"}, {false, MeasureFinal, ScopeFirst, "first_response"},
	} {
		m := Monitor{FollowRedirects: c.follow, MeasureScope: c.measure}
		if got := m.Scope(); got != c.want || got.String() != c.name {
			t.Errorf("suivi %v, réglage %q : %v (%q), attendu %v", c.follow, c.measure, got, got, c.want)
		}
	}
	for _, s := range []Scope{ScopeUnknown, -1, 4} {
		if s.String() != "" {
			t.Errorf("périmètre %d : %q, un périmètre inconnu n'a pas de nom", s, s)
		}
	}
}

func check(scope Scope, redirects int, ignored bool) Check {
	r := PhaseReport{RedirectIgnored: ignored}
	r.Run(PhaseDownload)
	set, _ := r.Encode()
	return Check{Scope: scope, Redirects: &redirects, PhaseSet: &set}
}

func TestClassOfACheck(t *testing.T) {
	for _, c := range []struct {
		name string
		chk  Check
		want ScopeClass
	}{
		{"mesure antérieure", Check{StatusCode: 200}, ClassUnknown},
		{"mesure antérieure, code 301 : son réglage ne se devine pas", Check{StatusCode: 301}, ClassUnknown},
		{"parcours, sans redirection", check(ScopePath, 0, false), ClassDirect},
		{"finale, sans redirection", check(ScopeFinal, 0, false), ClassDirect},
		{"première réponse, sans redirection", check(ScopeFirst, 0, false), ClassDirect},
		{"parcours", check(ScopePath, 2, false), ClassPath},
		{"finale", check(ScopeFinal, 1, false), ClassFinal},
		{"redirection non suivie", check(ScopeFirst, 0, true), ClassFirst},
	} {
		if got := c.chk.Class(); got != c.want {
			t.Errorf("%s : classe %d, attendu %d", c.name, got, c.want)
		}
	}
}

// Deux mesures se comparent si leurs durées couvrent la même chose. Une mesure antérieure à l'enregistrement du périmètre n'est
// comparée qu'à celui que l'URL avait alors.
func TestComparable(t *testing.T) {
	old, direct := Check{StatusCode: 200}, check(ScopeFirst, 0, false)
	path, final, first := check(ScopePath, 1, false), check(ScopeFinal, 1, false), check(ScopeFirst, 0, true)
	never := Monitor{FollowRedirects: true, MeasureScope: MeasurePath}
	toFinal := Monitor{FollowRedirects: true, MeasureScope: MeasureFinal, ScopeOrigin: ScopePath}
	back := Monitor{FollowRedirects: true, MeasureScope: MeasurePath, ScopeOrigin: ScopePath}
	off := Monitor{ScopeOrigin: ScopePath}
	for _, c := range []struct {
		name string
		m    Monitor
		yes  []Check
		no   []Check
	}{
		{"jamais changé", never, []Check{old, direct, path}, nil},
		{"passé à la requête finale", toFinal, []Check{direct, final}, []Check{old, path, first}},
		{"revenu au parcours complet", back, []Check{old, direct, path}, []Check{final, first}},
		{"suivi désactivé", off, []Check{direct, first}, []Check{old, path, final}},
	} {
		for i, chk := range c.yes {
			if !c.m.Comparable(chk) {
				t.Errorf("%s : la mesure %d devait être comparable", c.name, i)
			}
		}
		for i, chk := range c.no {
			if c.m.Comparable(chk) {
				t.Errorf("%s : la mesure %d ne devait pas être comparable", c.name, i)
			}
		}
	}
}

func TestPathTimes(t *testing.T) {
	redirect := 60.1
	c := check(ScopePath, 1, false)
	c.TotalMs, c.RedirectMs = 100, &redirect
	if path, final, ok := c.PathTimes(); !ok || path != 100 || final != 39.9 {
		t.Errorf("parcours : %v %v %v", path, final, ok)
	}
	c.Scope, c.TotalMs = ScopeFinal, 39.9
	if path, final, ok := c.PathTimes(); !ok || path != 100 || final != 39.9 {
		t.Errorf("finale : %v %v %v", path, final, ok)
	}
	if _, _, ok := (Check{TotalMs: 100}).PathTimes(); ok {
		t.Error("une mesure antérieure ne dit pas ce que couvre sa durée")
	}
}
