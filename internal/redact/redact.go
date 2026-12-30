// Package redact retire d'un texte ce qui peut porter un secret avant de l'enregistrer, de l'afficher ou de l'envoyer : un
// identifiant, la valeur des paramètres d'une adresse, un jeton dans un chemin, la valeur d'un cookie. La règle est la même à
// l'écriture et à la lecture : une mesure enregistrée avant elle est protégée aussi, sans réécrire la base. Appliquer la règle
// deux fois donne le même texte.
package redact

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// Mask remplace une valeur retirée. C'est le mot des journaux ; l'interface l'affiche dans la langue de la page.
const Mask = "[masqué]"

var (
	uuid      = regexp.MustCompile(`(?i)^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$`)
	run       = regexp.MustCompile(`[A-Za-z0-9]{16,}`)
	jwt       = regexp.MustCompile(`eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_.-]+`)
	flag      = regexp.MustCompile(`^[A-Za-z]{1,15}$`) // paramètre sans valeur : ?wsdl
	address   = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://[^\s"'<>]+`)
	hostname  = regexp.MustCompile(`^(?:[\p{L}\p{N}._*-]*|\[[0-9A-Fa-f:.]+(?:%[^\]]*)?\])(?::[0-9]*)?$`)
	plainHost = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*://[A-Za-z0-9.-]+(?::[0-9]+)?(?:[/?#]|$)`)
	quoted    = regexp.MustCompile(`"(?:[^"\\]|\\.)*"`)
	// before : ce qui précède une adresse entre guillemets dans un message de Go (« Get "…" », « parse "…" »).
	before = regexp.MustCompile(`(?:^(?:lecture du body: )?[A-Z][a-z]+|parse|Location header|proxy address) $`)
	// mimeLine : Go recopie sans guillemets la ligne d'en-tête qu'il n'a pas su lire.
	mimeLine = regexp.MustCompile(`(?s)(malformed MIME header(?: initial)? line): .*`)
	// jsonCond : une condition JSON non remplie, enregistrée avant que la valeur attendue soit retirée du message.
	jsonCond = regexp.MustCompile(`(?s)^(\$.*?)\s*(?:==|!=|<=|>=|<|>).* : (condition non remplie|valeur introuvable|valeur absente ou fausse)$`)
	link     = regexp.MustCompile(`<[^>]*>`)
	refresh  = regexp.MustCompile(`(?i)^(\s*[0-9.]*\s*[;,]?\s*url\s*=\s*['"]?)(.*)$`)
)

// URL nettoie une adresse : ni identifiant, ni fragment, la valeur de chaque paramètre masquée (son nom reste), et les éléments
// du chemin qui ressemblent à un jeton masqués. Une adresse illisible ne garde que son protocole et son hôte.
func URL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || !hostname.MatchString(u.Host) {
		if h := plainHost.FindString(raw); h != "" {
			return strings.TrimRight(h, "/?#") + "/" + Mask
		}
		return Mask
	}
	if u.Scheme != "" && u.Host == "" { // mailto:, data:, ou une adresse sans hôte
		return u.Scheme + ":" + Mask
	}
	path, query := u.EscapedPath(), u.RawQuery
	base := url.URL{Scheme: u.Scheme, Host: u.Host}
	segs := strings.Split(path, "/")
	for i, s := range segs {
		segs[i] = segment(s)
	}
	out := base.String() + strings.Join(segs, "/")
	if query != "" {
		parts := strings.Split(query, "&")
		for i, p := range parts {
			parts[i] = param(p)
		}
		out += "?" + strings.Join(parts, "&")
	}
	return out
}

// segment : un élément du chemin, avec ses paramètres éventuels (« page;jsessionid=… »).
func segment(s string) string {
	parts := strings.Split(s, ";")
	for i, p := range parts {
		switch name, value, eq := strings.Cut(p, "="); {
		case eq && value != "":
			parts[i] = param(p)
		case token(name):
			parts[i] = Mask
		}
	}
	return strings.Join(parts, ";")
}

// param : « nom=valeur » garde son nom. Sans nom, il n'est gardé que s'il ressemble à une option (« ?wsdl »).
func param(p string) string {
	name, value, eq := strings.Cut(p, "=")
	if !eq {
		if p == "" || flag.MatchString(p) {
			return p
		}
		return Mask
	}
	if token(name) {
		name = Mask
	}
	if value == "" {
		return name + "="
	}
	return name + "=" + Mask
}

// token : ce morceau d'adresse est-il à masquer ? Un UUID, une adresse e-mail, au moins 16 lettres et chiffres mêlés à la suite, ou
// au moins 20 caractères avec des majuscules au milieu des mots, comme du base64. Un jeton court ne se distingue pas d'un mot.
func token(s string) bool {
	if v, err := url.PathUnescape(s); err == nil {
		s = v
	}
	if s == Mask || strings.Index(s, "@") > 0 || uuid.MatchString(s) {
		return true
	}
	for _, r := range run.FindAllString(s, -1) {
		if strings.ContainsFunc(r, unicode.IsDigit) && strings.ContainsFunc(r, unicode.IsLetter) {
			return true
		}
	}
	inner, prev := 0, ' '
	for _, r := range s {
		if unicode.IsUpper(r) && (unicode.IsLower(prev) || unicode.IsDigit(prev)) {
			inner++
		}
		prev = r
	}
	return len(s) >= 20 && inner >= 2
}

// Error nettoie le message d'erreur d'une mesure. Les adresses passent par URL. Ce que Go cite de la réponse du serveur, entre
// guillemets, est retiré : ce peut être une ligne d'en-tête ou un cookie. La valeur attendue d'une condition JSON aussi : seule
// l'administration la lit. Le texte attendu dans la page reste : la fiche publique de l'URL l'affiche.
func Error(s string) string {
	if !strings.ContainsAny(s, `"$`) && !strings.Contains(s, "://") && !strings.Contains(s, "MIME header") {
		return s // le cas courant : « timeout », « statut 503 »
	}
	switch {
	case strings.HasPrefix(s, "texte attendu introuvable"):
		return s
	case strings.HasPrefix(s, "$"):
		return jsonCond.ReplaceAllString(s, "$1 : $2")
	}
	s = mimeLine.ReplaceAllString(s, "$1")
	var out strings.Builder
	last := 0
	for _, at := range quoted.FindAllStringIndex(s, -1) {
		out.WriteString(plain(s[last:at[0]]))
		out.WriteString(quote(s[:at[0]], s[at[0]:at[1]]))
		last = at[1]
	}
	rest := s[last:]
	if i := strings.IndexByte(rest, '"'); i >= 0 { // guillemet jamais refermé
		out.WriteString(plain(rest[:i]) + `"` + Mask + `"`)
	} else {
		out.WriteString(plain(rest))
	}
	return out.String()
}

// quote : un texte entre guillemets, d'après ce qui le précède.
func quote(prefix, q string) string {
	v, err := strconv.Unquote(q)
	switch {
	case err == nil && (strings.Contains(v, "://") || before.MatchString(prefix)):
		return strconv.Quote(URL(v))
	case strings.HasSuffix(prefix, "unsupported protocol scheme "):
		return q
	}
	return `"` + Mask + `"`
}

// plain : un texte hors guillemets ; seules les adresses et les jetons JWT y sont nettoyés.
func plain(s string) string {
	s = address.ReplaceAllStringFunc(s, func(a string) string {
		body := strings.TrimRight(a, ".,;:)")
		return URL(body) + a[len(body):]
	})
	return jwt.ReplaceAllString(s, Mask)
}

// private : les mots qui désignent, dans le nom d'un en-tête de réponse, une valeur à ne pas montrer.
var private = []string{"auth", "cookie", "credential", "csrf", "jeton", "jwt", "key", "otp", "passw", "secret", "session", "signature",
	"token", "user", "xsrf"}

// Header nettoie la valeur d'un en-tête de réponse. Un cookie garde son nom et ses options, une demande d'authentification sa
// méthode, une adresse ce que garde URL.
func Header(name, value string) string {
	n := strings.ToLower(name)
	switch n {
	case "set-cookie", "set-cookie2":
		return cookie(value)
	case "www-authenticate", "proxy-authenticate":
		if method, rest, _ := strings.Cut(strings.TrimSpace(value), " "); rest != "" {
			return method + " " + Mask
		}
		return value
	case "location", "content-location":
		return URL(value)
	case "refresh":
		if m := refresh.FindStringSubmatch(value); m != nil {
			return m[1] + URL(m[2])
		}
	case "link":
		value = link.ReplaceAllStringFunc(value, func(a string) string { return "<" + URL(a[1:len(a)-1]) + ">" })
	}
	for _, w := range private {
		if strings.Contains(n, w) {
			return Mask
		}
	}
	return plain(value)
}

// cookieOptions : ce qu'un cookie dit de lui-même, sans secret.
var cookieOptions = map[string]bool{"path": true, "domain": true, "expires": true, "max-age": true, "secure": true, "httponly": true,
	"samesite": true, "priority": true, "partitioned": true}

func cookie(v string) string {
	parts := strings.Split(v, ";")
	name, _, _ := strings.Cut(strings.TrimSpace(parts[0]), "=")
	out := name + "=" + Mask
	for _, p := range parts[1:] {
		p = strings.TrimSpace(p)
		option, val, eq := strings.Cut(p, "=")
		switch {
		case !cookieOptions[strings.ToLower(option)]:
			continue
		case eq && strings.EqualFold(option, "path"):
			p = option + "=" + URL(val)
		}
		out += "; " + p
	}
	return out
}
