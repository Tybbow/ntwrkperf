// Package favicon trouve l'icône (favicon) d'un site.
//
// Un site déclare ses icônes de plusieurs façons : balises <link> de la page d'accueil, manifeste d'application web,
// chemins d'usage (/favicon.ico, /apple-touch-icon.png). On télécharge les candidates, la plus prometteuse d'abord, on
// vérifie que ce sont bien des images, et on garde la plus nette : une icône de 16 px floue une fois affichée en grand.
package favicon

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"monitoring/internal/model"
	"monitoring/internal/netguard"
	"monitoring/internal/probe"
	"monitoring/internal/proxy"
)

const (
	maxPage        = 1 << 20   // début de la page lu : les <link> sont dans <head>
	maxManifest    = 256 << 10 // manifeste d'application web
	maxIcon        = 512 << 10 // une image plus lourde est ignorée
	maxCandidates  = 8         // images téléchargées au plus pour un site
	sharp          = 128       // px : à partir de là, l'icône reste nette à 36 px, même sur un écran dense
	requestTimeout = 10 * time.Second
	vector         = 1 << 20 // « taille » d'une image vectorielle (SVG)
)

var (
	// ErrNotFound : le site n'a aucune icône exploitable.
	ErrNotFound = errors.New("aucune icône trouvée")
	// ErrNotImage : l'adresse ne renvoie pas une image utilisable (PNG, ICO, SVG, GIF, JPEG ou WebP de 512 Ko au plus).
	ErrNotImage = errors.New("l'adresse ne renvoie pas une image utilisable")
)

// StatusError : le serveur a répondu autre chose qu'un statut 2xx.
type StatusError struct{ Code int }

func (e StatusError) Error() string { return fmt.Sprintf("statut %d", e.Code) }

// NotFoundError : aucune icône, avec ce que la page d'accueil a répondu quand ce n'était pas une page (403 anti-robot,
// 404, 5xx : Status), ou qu'elle n'a pas répondu du tout (Unreachable : délai dépassé, DNS, connexion). Status vaut 0 quand
// la page a été lue : le site n'a simplement pas d'icône. Challenge nomme le service anti-robot (Imperva, Cloudflare…) quand
// le site a répondu par une page de défi au lieu de sa vraie page : rien ne peut alors y être cherché. Is(ErrNotFound) reste vrai.
type NotFoundError struct {
	Status      int
	Unreachable bool
	Challenge   string
}

func (e *NotFoundError) Error() string        { return ErrNotFound.Error() }
func (e *NotFoundError) Is(target error) bool { return target == ErrNotFound }

const (
	htmlAccept  = "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"
	imageAccept = "image/png,image/svg+xml,image/*;q=0.8,*/*;q=0.5" // sans avif ni webp : on ne sait pas lire tous les formats
)

// Find cherche l'icône du site qui sert pageURL : sa page d'accueil, puis ses chemins d'usage. Un sous-domaine sans
// icône (api.exemple.fr) prend celle de son domaine parent (exemple.fr).
func Find(ctx context.Context, pageURL string) (*model.Icon, error) {
	return findIcon(ctx, pageURL, false)
}

// FindRestricted : comme Find, pour le site d'une URL créée par un compte. Aucune connexion vers une adresse interne
// (la page, ses redirections et l'image trouvée), et pas de proxy, dont on ne maîtrise pas la destination.
func FindRestricted(ctx context.Context, pageURL string) (*model.Icon, error) {
	return findIcon(ctx, pageURL, true)
}

func findIcon(ctx context.Context, pageURL string, restricted bool) (*model.Icon, error) {
	u, err := url.Parse(strings.TrimSpace(pageURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return nil, ErrNotFound
	}
	f := newFinder(restricted)
	defer f.client.CloseIdleConnections()
	ic, pageErr := f.site(ctx, &url.URL{Scheme: u.Scheme, Host: u.Host, Path: "/"})
	if ic != nil {
		return ic, nil
	}
	challenge := f.challenge
	if parent := parentOf(u); parent != nil {
		if ic, _ := f.site(ctx, parent); ic != nil {
			return ic, nil
		}
	}
	// Rien trouvé : on dit ce que la page du site a répondu, c'est souvent la raison (403 anti-robot).
	nf := &NotFoundError{Challenge: challenge}
	var se StatusError
	switch {
	case errors.As(pageErr, &se):
		nf.Status = se.Code
	case pageErr != nil:
		nf.Unreachable = true
	}
	return nil, nf
}

// Saver enregistre le résultat d'une recherche (voir db.Store).
type Saver interface {
	SaveIcon(ctx context.Context, domainID model.ID, ic model.Icon, manual bool) error
	IconNotFound(ctx context.Context, domainID model.ID) error
}

// Refresh cherche l'icône d'un domaine à partir de l'adresse d'une de ses pages et l'enregistre. Rien trouvé : la
// recherche est notée (réessayée plus tard) et l'ancienne icône éventuelle est gardée. Retourne l'icône trouvée, ou nil.
func Refresh(ctx context.Context, s Saver, domainID model.ID, pageURL string) (*model.Icon, error) {
	ic, err := Find(ctx, pageURL)
	if err != nil {
		return nil, s.IconNotFound(ctx, domainID)
	}
	return ic, s.SaveIcon(ctx, domainID, *ic, false)
}

// RefreshRestricted : Refresh pour un domaine d'espace (voir FindRestricted).
func RefreshRestricted(ctx context.Context, s Saver, domainID model.ID, pageURL string) (*model.Icon, error) {
	ic, err := FindRestricted(ctx, pageURL)
	if err != nil {
		return nil, s.IconNotFound(ctx, domainID)
	}
	return ic, s.SaveIcon(ctx, domainID, *ic, false)
}

// Fetch télécharge l'image dont l'adresse est donnée (saisie par l'utilisateur).
func Fetch(ctx context.Context, rawURL string) (*model.Icon, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return nil, ErrNotImage
	}
	f := newFinder(false)
	defer f.client.CloseIdleConnections()
	body, _, err := f.fetch(ctx, u.String(), imageAccept, maxIcon)
	var se StatusError
	if errors.As(err, &se) {
		return nil, fmt.Errorf("%w : %w", ErrNotImage, se) // reste ErrNotImage, et l'appelant peut dire le statut reçu
	}
	if err != nil || len(body) > maxIcon {
		return nil, ErrNotImage
	}
	img, ok := inspect(body)
	if !ok {
		return nil, ErrNotImage
	}
	return &model.Icon{URL: u.String(), ContentType: img.ctype, Data: body}, nil
}

type finder struct {
	client    *http.Client
	challenge string // le service anti-robot rencontré sur une page d'accueil, s'il y en a un
}

func newFinder(restricted bool) *finder {
	// Cookies gardés le temps d'une recherche : beaucoup de sites (salle d'attente, consentement, session) redirigent
	// en boucle tant que le cookie qu'ils posent n'est pas renvoyé.
	jar, _ := cookiejar.New(nil)
	dialer := probe.Dialer() // même DNS que les checks
	tr := &http.Transport{
		Proxy:               proxy.For, // celui de l'administration, sinon celui de l'environnement
		DialContext:         dialer.DialContext,
		ForceAttemptHTTP2:   true,
		TLSHandshakeTimeout: requestTimeout,
	}
	if restricted {
		dialer.Control = netguard.Control // vérifié à chaque connexion : aussi après une redirection
		tr.Proxy = nil
	}
	return &finder{client: &http.Client{
		Jar:       jar,
		Timeout:   requestTimeout,
		Transport: tr,
		CheckRedirect: func(_ *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("trop de redirections")
			}
			return nil
		},
	}}
}

// fetch télécharge une adresse (statut 2xx exigé) et retourne au plus limit+1 octets, plus que limit = trop gros.
// En cas de lecture interrompue, les octets déjà reçus sont retournés avec l'erreur.
func (f *finder) fetch(ctx context.Context, rawURL, accept string, limit int) (body []byte, final *url.URL, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, nil, err
	}
	// Mêmes en-têtes que les checks (ceux d'un navigateur) : beaucoup de sites refusent le reste, y compris leurs images.
	for k, v := range probe.BrowserHeaders() {
		req.Header.Set(k, v)
	}
	req.Header.Set("Accept", accept)
	resp, err := f.client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, nil, StatusError{Code: resp.StatusCode}
	}
	body, err = io.ReadAll(io.LimitReader(resp.Body, int64(limit)+1))
	return body, resp.Request.URL, err
}

// site cherche l'icône d'un site à partir de sa page d'accueil. Retourne aussi l'erreur de la page d'accueil (nil quand
// elle a répondu), pour dire pourquoi il n'y a rien quand c'est le cas.
func (f *finder) site(ctx context.Context, home *url.URL) (*model.Icon, error) {
	var (
		cands    []candidate
		manifest string
		root     = home // origine des chemins d'usage : celle de la page après d'éventuelles redirections
	)
	page, final, pageErr := f.fetch(ctx, home.String(), htmlAccept, maxPage)
	if c := challengeOf(page); c != "" && f.challenge == "" {
		f.challenge = c
	}
	if len(page) > 0 {
		// Une page illisible (403 anti-robot, hôte injoignable) n'empêche pas d'essayer les chemins d'usage.
		cands, manifest = parsePage(page[:min(len(page), maxPage)], final)
		root = &url.URL{Scheme: final.Scheme, Host: final.Host, Path: "/"}
	}
	cands = append(cands,
		candidate{url: root.ResolveReference(&url.URL{Path: "/favicon.ico"}).String()},
		candidate{url: root.ResolveReference(&url.URL{Path: "/apple-touch-icon.png"}).String()})

	best := f.pick(ctx, cands, nil)
	if manifest != "" && (best == nil || best.score() < goodEnough) {
		best = f.pick(ctx, f.manifestIcons(ctx, manifest), best)
	}
	if best == nil {
		return nil, pageErr
	}
	return &model.Icon{URL: best.url, ContentType: best.img.ctype, Data: best.data}, nil
}

// candidate : une adresse d'image trouvée sur le site, avec la taille déclarée (0 = inconnue, vector = vectoriel).
type candidate struct {
	url  string // adresse absolue ou data:
	size int
}

// found : une candidate téléchargée et reconnue comme image.
type found struct {
	url  string
	data []byte
	img  picture
}

const goodEnough = 800_000 // score à partir duquel on cesse de chercher

// score classe les images : vectoriel d'abord ; puis, parmi les images assez grandes pour rester nettes, la plus petite
// (moins lourde) ; puis les plus grandes des images trop petites. Un SVG qui change de couleurs selon le thème du
// système n'est qu'un dernier recours : sur la tuile claire de l'interface, il peut devenir invisible.
func (f found) score() int {
	switch {
	case f.img.svg && f.img.themed:
		return 1_000
	case f.img.svg:
		return 1_000_000
	case f.img.px >= sharp:
		return 900_000 - min(f.img.px, 8192)
	case f.img.px >= 64:
		return 500_000 + f.img.px
	default:
		return 100_000 + f.img.px
	}
}

// pick télécharge les candidates dans l'ordre le plus prometteur et retourne la meilleure image (ou best si rien ne la bat).
func (f *finder) pick(ctx context.Context, cands []candidate, best *found) *found {
	for i, c := range order(cands) {
		if i >= maxCandidates || ctx.Err() != nil || (best != nil && best.score() >= goodEnough) {
			break
		}
		data, err := f.download(ctx, c.url)
		if err != nil {
			continue
		}
		img, ok := inspect(data)
		if !ok {
			continue
		}
		src := c.url
		if strings.HasPrefix(src, "data:") {
			src = "data:" + img.ctype // image intégrée à la page : pas d'adresse à montrer
		}
		if got := (found{url: src, data: data, img: img}); best == nil || got.score() > best.score() {
			best = &got
		}
	}
	return best
}

// order range les candidates pour le téléchargement et retire les doublons : vectorielles, puis la plus petite des
// assez grandes, puis celles de taille inconnue (/favicon.ico), puis les plus grandes des trop petites.
func order(cands []candidate) []candidate {
	rank := func(c candidate) int {
		switch {
		case c.size >= vector:
			return 0
		case c.size >= sharp:
			return 1_000 + c.size
		case c.size == 0:
			return 100_000
		default:
			return 200_000 - c.size
		}
	}
	var out []candidate
	seen := map[string]bool{}
	for _, c := range cands {
		if !seen[c.url] {
			seen[c.url] = true
			out = append(out, c)
		}
	}
	slices.SortStableFunc(out, func(a, b candidate) int { return rank(a) - rank(b) })
	return out
}

func (f *finder) download(ctx context.Context, src string) ([]byte, error) {
	if strings.HasPrefix(src, "data:") {
		return decodeData(src)
	}
	body, _, err := f.fetch(ctx, src, imageAccept, maxIcon)
	if err != nil {
		return nil, err
	}
	if len(body) > maxIcon {
		return nil, errors.New("image trop lourde")
	}
	return body, nil
}

// decodeData lit une adresse data: (image intégrée à la page), en base64 ou en texte.
func decodeData(src string) ([]byte, error) {
	meta, payload, ok := strings.Cut(strings.TrimPrefix(src, "data:"), ",")
	if !ok {
		return nil, errors.New("data: invalide")
	}
	var (
		data []byte
		err  error
	)
	if strings.HasSuffix(meta, ";base64") {
		data, err = base64.StdEncoding.DecodeString(strings.TrimSpace(payload))
	} else {
		var text string
		if text, err = url.PathUnescape(payload); err == nil {
			data = []byte(text)
		}
	}
	if err != nil || len(data) > maxIcon {
		return nil, errors.New("data: invalide")
	}
	return data, nil
}

// ---------- lecture de la page ----------

var (
	// <link> et <base>, en tolérant un « > » dans une valeur entre guillemets (adresse data: non encodée).
	tagRe  = regexp.MustCompile(`(?is)<(?:link|base)\b(?:[^>"']|"[^"]*"|'[^']*')*>`)
	attrRe = regexp.MustCompile(`(?is)([a-z][-a-z0-9_:.]*)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)
	sizeRe = regexp.MustCompile(`(\d+)\s*x\s*(\d+)`)
)

func attrs(tag string) map[string]string {
	m := map[string]string{}
	for _, a := range attrRe.FindAllStringSubmatch(tag, -1) {
		v := a[2] + a[3] + a[4] // un seul des trois groupes est renseigné
		if k := strings.ToLower(a[1]); m[k] == "" {
			m[k] = html.UnescapeString(strings.TrimSpace(v))
		}
	}
	return m
}

// declared lit la taille annoncée d'une icône : 32x32, « 16x16 32x32 » (la plus grande), « any » ou un type SVG (vectoriel).
func declared(a map[string]string) int {
	if strings.EqualFold(a["sizes"], "any") || strings.Contains(strings.ToLower(a["type"]), "svg") ||
		strings.HasSuffix(strings.ToLower(strings.SplitN(a["href"], "?", 2)[0]), ".svg") {
		return vector
	}
	size := 0
	for _, m := range sizeRe.FindAllStringSubmatch(a["sizes"], -1) {
		var w, h int
		fmt.Sscan(m[1], &w)
		fmt.Sscan(m[2], &h)
		size = max(size, w, h)
	}
	return size
}

// absolute résout une adresse relative à base ; seules les adresses http, https et data: sont gardées.
func absolute(base *url.URL, ref string) string {
	if strings.HasPrefix(strings.ToLower(ref), "data:") {
		return ref
	}
	u, err := base.Parse(ref)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	u.Fragment = ""
	return u.String()
}

// challenges : la trace que laisse dans sa page chaque service anti-robot quand il répond par un défi (un script à exécuter,
// une case à cocher) au lieu de la vraie page. Un robot sans navigateur ne passe pas ces défis : il n'y a rien à lire.
var challenges = []struct{ marker, name string }{
	{"_incapsula_resource", "Imperva"},
	{"incapsula incident", "Imperva"},
	{"cf-chl-", "Cloudflare"},
	{"challenge-platform", "Cloudflare"},
	{"<title>just a moment...</title>", "Cloudflare"},
	{"captcha-delivery.com", "DataDome"},
	{"px-captcha", "HUMAN (PerimeterX)"},
	{"sucuri_cloudproxy", "Sucuri"},
	{"/_sec/cp_challenge", "Akamai"},
}

// challengeOf : le service anti-robot dont la page porte la trace, ou "". Seules les pages courtes sont examinées : une vraie
// page peut citer ces services dans un article.
func challengeOf(page []byte) string {
	if len(page) == 0 || len(page) > 64<<10 {
		return ""
	}
	low := strings.ToLower(string(page))
	for _, c := range challenges {
		if strings.Contains(low, c.marker) {
			return c.name
		}
	}
	return ""
}

// parsePage relève les icônes déclarées par les balises <link> et l'adresse du manifeste d'application web.
func parsePage(page []byte, pageURL *url.URL) (cands []candidate, manifest string) {
	tags := tagRe.FindAllString(string(page), -1)
	base := pageURL
	for _, t := range tags { // <base href> change la résolution des adresses relatives
		if strings.HasPrefix(strings.ToLower(t), "<base") {
			if h := attrs(t)["href"]; h != "" {
				if b, err := pageURL.Parse(h); err == nil {
					base = b
				}
			}
			break
		}
	}
	for _, t := range tags {
		if !strings.HasPrefix(strings.ToLower(t), "<link") {
			continue
		}
		a := attrs(t)
		href := a["href"]
		if href == "" {
			continue
		}
		rel := strings.Fields(strings.ToLower(a["rel"]))
		src := absolute(base, href)
		if src == "" {
			continue
		}
		switch {
		case slices.Contains(rel, "manifest"):
			manifest = src
		case slices.Contains(rel, "apple-touch-icon"), slices.Contains(rel, "apple-touch-icon-precomposed"):
			cands = append(cands, candidate{src, cmp.Or(declared(a), 180)}) // 180 px par défaut chez Apple
		case slices.Contains(rel, "icon"): // « icon » et « shortcut icon » ; « mask-icon » (silhouette) est écarté
			cands = append(cands, candidate{src, declared(a)})
		}
	}
	return cands, manifest
}

// manifestIcons lit les icônes d'un manifeste d'application web.
func (f *finder) manifestIcons(ctx context.Context, manifestURL string) []candidate {
	body, final, err := f.fetch(ctx, manifestURL, "application/manifest+json,application/json,*/*;q=0.5", maxManifest)
	if err != nil || len(body) > maxManifest {
		return nil
	}
	var mf struct {
		Icons []struct{ Src, Sizes, Type, Purpose string }
	}
	if json.Unmarshal(body, &mf) != nil {
		return nil
	}
	var out []candidate
	for _, ic := range mf.Icons {
		if ic.Src == "" || strings.Contains(strings.ToLower(ic.Purpose), "monochrome") {
			continue
		}
		if src := absolute(final, ic.Src); src != "" {
			out = append(out, candidate{src, declared(map[string]string{"sizes": ic.Sizes, "type": ic.Type, "href": ic.Src})})
		}
	}
	return out
}

// parentOf retourne la page d'accueil du domaine parent d'un sous-domaine (api.exemple.fr donne exemple.fr), ou nil.
// Ni pour une adresse IP, ni avec un port (service interne), ni quand le parent est un suffixe public (co.uk, gouv.fr).
func parentOf(u *url.URL) *url.URL {
	host := u.Hostname()
	if u.Port() != "" || net.ParseIP(host) != nil {
		return nil
	}
	labels := strings.Split(host, ".")
	if len(labels) < 3 {
		return nil
	}
	if len(labels) == 3 && len(labels[2]) == 2 && slices.Contains(genericSLD, labels[1]) {
		return nil
	}
	return &url.URL{Scheme: "https", Host: strings.Join(labels[1:], "."), Path: "/"}
}

var genericSLD = []string{"co", "com", "org", "net", "gov", "gouv", "edu", "ac", "asso", "or", "ne", "go", "gob", "nom", "mil"}
