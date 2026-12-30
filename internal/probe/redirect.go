package probe

// Redirections : ce que reçoit chaque étape. Tout ce qui est saisi pour une URL (en-têtes, identifiant, corps) n'est destiné qu'à
// son origine : le protocole, le nom d'hôte et le port de son adresse. Un sous-domaine, un autre port ou le même nom en https
// est une autre origine. Le client HTTP de Go est plus large : il recopie tous les en-têtes partout, sauf Authorization et Cookie,
// qu'il garde vers un sous-domaine, un autre port et un autre protocole.

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"

	"monitoring/internal/model"
)

// maxRequests : les requêtes d'un même contrôle, la première comprise.
const maxRequests = 10

// redirectError : une redirection que ntwrkperf refuse de suivre. Son texte est complet : l'adresse que Go ajoute autour n'est pas gardée.
type redirectError struct{ text string }

func (e *redirectError) Error() string { return e.text }

var errTooManyRedirects = &redirectError{"trop de redirections"}

// credentialHeaders : les en-têtes que Go traite comme un identifiant.
var credentialHeaders = []string{"Authorization", "Cookie", "Cookie2", "Proxy-Authorization"}

// port d'une adresse, celui du protocole s'il n'est pas écrit.
func portOf(u *url.URL) string {
	if p := u.Port(); p != "" {
		return p
	}
	return map[string]string{"http": "80", "https": "443"}[strings.ToLower(u.Scheme)]
}

// sameOrigin : même protocole, même nom d'hôte et même port.
func sameOrigin(a, b *url.URL) bool {
	return strings.EqualFold(a.Scheme, b.Scheme) && strings.EqualFold(a.Hostname(), b.Hostname()) && portOf(a) == portOf(b)
}

// originText : l'origine d'une adresse, pour un message (« https://exemple.fr », « http://exemple.fr:8080 »).
func originText(u *url.URL) string {
	host, port := strings.ToLower(u.Hostname()), u.Port()
	switch {
	case port != "" && port != portOf(&url.URL{Scheme: u.Scheme}):
		host = net.JoinHostPort(host, port)
	case strings.Contains(host, ":"):
		host = "[" + host + "]"
	}
	return strings.ToLower(u.Scheme) + "://" + host
}

// redirector décide de ce qu'emporte chaque étape d'un contrôle. Il sert à un seul contrôle.
type redirector struct {
	m    model.Monitor
	left bool // le parcours est déjà passé par une autre origine
}

// follow prépare l'étape suivante, ou refuse la redirection. Go a déjà rempli req : ses en-têtes sont ceux de la première requête.
func (r *redirector) follow(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRequests {
		return errTooManyRedirects
	}
	first, prev := via[0].URL, via[len(via)-1].URL
	same := sameOrigin(req.URL, first)
	switch {
	case !same && req.Body != nil && req.Body != http.NoBody:
		// 307 et 308 demandent de renvoyer le corps. Le remplacer par un GET mesurerait autre chose que ce qui est réglé.
		return &redirectError{fmt.Sprintf("redirection %d vers %s non suivie : le corps de la requête n'est envoyé qu'au même protocole, hôte et port",
			req.Response.StatusCode, originText(req.URL))}
	case !same:
		r.left = true
		req.Header, req.Host = strangerHeaders(r.m), ""
	case r.left:
		// De retour à l'origine, l'identifiant n'est pas renvoyé : l'autre site a choisi l'adresse demandée.
		for _, k := range credentialHeaders {
			req.Header.Del(k)
		}
		if a := r.m.Auth; a != nil && a.Kind == "header" {
			req.Header.Del(a.HeaderName)
		}
	default:
		// Go les retire quand le nom d'hôte n'est pas écrit avec les mêmes majuscules : c'est pourtant la même origine.
		for _, k := range credentialHeaders {
			if v := via[0].Header[k]; v != nil {
				req.Header[k] = v
			}
		}
	}
	if same && ownHeader(r.m, "Referer") {
		return nil
	}
	req.Header.Del("Referer")
	if ref := referer(prev, req.URL); ref != "" {
		req.Header.Set("Referer", ref)
	}
	return nil
}

// strangerHeaders : les en-têtes d'une étape d'une autre origine. Des en-têtes saisis pour l'URL, il ne reste que le choix du format
// et de la langue et le contournement du cache : ils changent la page mesurée et ne portent pas de secret. Un User-Agent saisi peut
// servir de clé d'accès : celui d'un navigateur le remplace.
func strangerHeaders(m model.Monitor) http.Header {
	h := http.Header{}
	if m.BrowserHeaders {
		for k, v := range browserHeaders {
			h.Set(k, v)
		}
	}
	for k, v := range m.Headers {
		switch http.CanonicalHeaderKey(k) {
		case "Accept", "Accept-Encoding", "Accept-Language", "Cache-Control", "Pragma":
			h.Set(k, v)
		case "User-Agent":
			h.Set(k, UserAgent)
		}
	}
	return h
}

func ownHeader(m model.Monitor, name string) bool {
	for k := range m.Headers {
		if strings.EqualFold(k, name) {
			return true
		}
	}
	return false
}

// referer : la page précédente, comme un navigateur l'indique (strict-origin-when-cross-origin) : son adresse complète à la même
// origine, son origine seule à une autre, rien de https vers http.
func referer(prev, next *url.URL) string {
	switch {
	case strings.EqualFold(prev.Scheme, "https") && !strings.EqualFold(next.Scheme, "https"):
		return ""
	case !sameOrigin(prev, next):
		return originText(prev) + "/"
	}
	u := *prev
	u.User, u.Fragment, u.RawFragment = nil, "", ""
	return u.String()
}
