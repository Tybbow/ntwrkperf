package i18n

import (
	"strings"
	"testing"
)

// Chaque texte existe dans les cinq langues, et un texte à arguments garde les mêmes verbes de mise en forme partout.
func TestMessagesComplete(t *testing.T) {
	if miss := Missing(); len(miss) > 0 {
		t.Fatalf("textes manquants : %v", miss)
	}
	for k, row := range messages {
		want := verbs(row[0])
		for i, s := range row[1:] {
			if got := verbs(s); got != want {
				t.Errorf("%s (%s) : %q a les arguments %q, le français %q", k, langs[i+1], s, got, want)
			}
		}
	}
}

// verbs : la suite des verbes « %d / %s » d'un texte (les pluriels « un|plusieurs » comptent chaque côté).
func verbs(s string) string {
	var out []byte
	for i := 0; i+1 < len(s); i++ {
		if s[i] == '%' && (s[i+1] == 'd' || s[i+1] == 's') {
			out = append(out, s[i+1])
		}
	}
	return string(out)
}

func TestTranslate(t *testing.T) {
	if got := T("en", "label.down"); got != "Outage" {
		t.Errorf("en : %q", got)
	}
	if got := T("xx", "label.down"); got != "Panne" {
		t.Errorf("langue inconnue : %q, attendu le français", got)
	}
	if got := T("fr", "pas.une.cle"); got != "pas.une.cle" {
		t.Errorf("clé inconnue : %q", got)
	}
	if got := T("de", "head", "Ausfall", "a.example"); got != "Ausfall: a.example" {
		t.Errorf("de : %q", got)
	}
	if got := T("fr", "head", "Panne", "a.example"); got != "Panne : a.example" {
		t.Errorf("le français garde l'espace avant les deux-points : %q", got)
	}
}

func TestPlural(t *testing.T) {
	cases := []struct {
		lang string
		n    int
		want string
	}{
		{"fr", 0, "0 échec consécutif"}, {"fr", 1, "1 échec consécutif"}, {"fr", 2, "2 échecs consécutifs"},
		{"en", 0, "0 consecutive failures"}, {"en", 1, "1 consecutive failure"}, {"en", 3, "3 consecutive failures"},
		{"de", 1, "1 aufeinanderfolgender Fehlschlag"}, {"de", 2, "2 aufeinanderfolgende Fehlschläge"},
		{"es", 1, "1 fallo consecutivo"}, {"pt", 2, "2 falhas consecutivas"},
	}
	for _, c := range cases {
		if got := N(c.lang, "n.failures", c.n); got != c.want {
			t.Errorf("%s %d : %q, attendu %q", c.lang, c.n, got, c.want)
		}
	}
	if !strings.Contains(N("en", "n.days", 5), "days") {
		t.Error("pluriel anglais des jours")
	}
}
