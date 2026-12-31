package logging

import (
	"net/url"
	"regexp"
	"strings"
)

// HiddenMark remplace, dans les journaux remis à l'administration, un hôte qu'elle n'a pas à connaître.
const HiddenMark = "[espace privé]"

// Hidden retire des lignes les hôtes d'un espace privé, et les adresses qui y mènent, que l'archive soit anonymisée ou non. Les
// fichiers gardés sur le serveur ne changent pas.
type Hidden struct {
	hosts   *regexp.Regexp
	visible map[string]bool // des hôtes visibles qui sont des sous-domaines d'un hôte retiré
}

// NewHidden : hidden les hôtes à retirer, visible ceux qui restent écrits. nil quand il n'y a rien à retirer.
func NewHidden(hidden, visible []string) *Hidden {
	h := &Hidden{visible: map[string]bool{}}
	for _, v := range visible {
		h.visible[strings.ToLower(v)] = true
	}
	var parts []string
	for _, v := range hidden {
		if v != "" && !h.visible[strings.ToLower(v)] {
			parts = append(parts, regexp.QuoteMeta(v))
		}
	}
	if len(parts) == 0 {
		return nil
	}
	// Un hôte et ses sous-domaines (« www. » devant le nom du domaine).
	h.hosts = regexp.MustCompile(`(?i)\b(?:[a-z0-9_-]+\.)*(?:` + strings.Join(parts, "|") + `)\b`)
	return h
}

// Line rend la ligne sans les hôtes retirés. Une adresse qui mène à l'un d'eux est retirée entière, chemin compris.
func (h *Hidden) Line(s string) string {
	if h == nil {
		return s
	}
	s = reURL.ReplaceAllStringFunc(s, func(m string) string {
		if u, err := url.Parse(strings.TrimRight(m, `.,;)\`)); err == nil && !h.visible[strings.ToLower(u.Hostname())] && h.hosts.MatchString(u.Hostname()) {
			return HiddenMark
		}
		return m
	})
	return h.hosts.ReplaceAllStringFunc(s, func(m string) string {
		if h.visible[strings.ToLower(m)] {
			return m
		}
		return HiddenMark
	})
}
