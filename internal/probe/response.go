package probe

import (
	"html"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"monitoring/internal/redact"
)

// Header : un en-tête de la réponse.
type Header struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Response : le détail d'une réponse, pour le test d'une URL (voir Inspect).
type Response struct {
	Proto   string   `json:"proto"`   // HTTP/1.1, HTTP/2.0…
	Title   string   `json:"title"`   // contenu de <title>, vide si la page n'en a pas
	Headers []Header `json:"headers"` // tous les en-têtes, par ordre alphabétique ; un par valeur (Set-Cookie…), voir headerList
	Steps   []Step   `json:"-"`       // le parcours, réponse finale comprise ; l'API le donne à côté de la réponse

	raw *recorder // le relevé brut, que les tests vérifient sans passer par ses calculs
}

// headerList range les en-têtes par nom : une carte Go n'a pas d'ordre, et l'ordre d'origine du serveur est perdu. Les valeurs qui
// peuvent porter un secret (cookie du site surveillé, jeton, paramètre d'une adresse) sont masquées.
func headerList(h http.Header) []Header {
	names := make([]string, 0, len(h))
	for k := range h {
		names = append(names, k)
	}
	sort.Strings(names)
	out := []Header{}
	for _, k := range names {
		for _, v := range h[k] {
			out = append(out, Header{Name: k, Value: redact.Header(k, v)})
		}
	}
	return out
}

// traceCap : taille maximale d'une page gardée (avant compression). Au-delà, elle est coupée.
const traceCap = 1 << 20

// Trace : ce que le serveur a répondu, pour le garder (voir RunTrace).
type Trace struct {
	Proto     string
	Status    int
	Headers   []Header
	Body      []byte // les traceCap premiers octets au plus
	Truncated bool   // la page était plus longue
}

// capWriter garde les premiers octets écrits et compte tous les autres : une page se garde sans être lue en entier.
type capWriter struct {
	buf   []byte
	limit int
	n     int64 // octets reçus au total
}

func (w *capWriter) Write(p []byte) (int, error) {
	w.n += int64(len(p))
	if room := w.limit - len(w.buf); room > 0 {
		w.buf = append(w.buf, p[:min(room, len(p))]...)
	}
	return len(p), nil
}

var titleTag = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)

// pageTitle lit le titre d'une page HTML dans ses 256 premiers Ko ; vide pour tout autre type de contenu.
func pageTitle(body []byte, contentType string) string {
	if ct := strings.ToLower(contentType); ct != "" && !strings.Contains(ct, "html") {
		return ""
	}
	if len(body) > 256<<10 {
		body = body[:256<<10]
	}
	m := titleTag.FindSubmatch(body)
	if m == nil {
		return ""
	}
	raw := m[1]
	if !utf8.Valid(raw) { // page en ISO-8859-1 : chaque octet est un caractère
		runes := make([]rune, len(raw))
		for i, b := range raw {
			runes[i] = rune(b)
		}
		raw = []byte(string(runes))
	}
	t := strings.Join(strings.Fields(html.UnescapeString(string(raw))), " ")
	if r := []rune(t); len(r) > 300 {
		t = string(r[:300]) + "…"
	}
	return t
}
