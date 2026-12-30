package db

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Une erreur de mesure, d'incident ou d'inspection se lit par safeError : une nouvelle requête qui la lirait directement rendrait
// le texte des anciennes mesures. Seule l'erreur d'envoi d'un connecteur y échappe : elle est écrite sans adresse (internal/channel).
func TestErrorsAreReadThroughSafeError(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	direct := regexp.MustCompile(`&\w+\.(?:Last)?Error\b`)
	reads := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(b), "\n") {
			for _, at := range direct.FindAllStringIndex(line, -1) {
				switch {
				case strings.HasSuffix(line[:at[0]], "safeError{"):
					reads++
				case line[at[0]:at[1]] == "&url.Error", strings.Contains(line, "&c.LastError, &c.CreatedAt"):
				default:
					t.Errorf("%s:%d lit une erreur sans la nettoyer : %s", f, i+1, strings.TrimSpace(line))
				}
			}
		}
	}
	if reads < 8 {
		t.Errorf("%d lectures trouvées, au moins 8 attendues : le motif ne reconnaît plus le code", reads)
	}
}
