package favicon

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// ---------- images de test ----------

func pngOf(px int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, px, px))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

// icoOf fabrique un ICO dont les images (de simples octets) ont les côtés donnés.
func icoOf(sides ...int) []byte {
	b := []byte{0, 0, 1, 0, byte(len(sides)), 0}
	off := 6 + 16*len(sides)
	for _, s := range sides {
		w := byte(s)
		if s == 256 {
			w = 0
		}
		b = append(b, w, w, 0, 0, 1, 0, 32, 0, 4, 0, 0, 0, byte(off), byte(off>>8), 0, 0)
		off += 4
	}
	return append(b, make([]byte, 4*len(sides))...)
}

const svgPlain = `<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><circle r="5"/></svg>`
const svgThemed = `<svg xmlns="http://www.w3.org/2000/svg"><style>@media (prefers-color-scheme: dark){path{fill:#fff}}</style><path d="M0 0h10v10z"/></svg>`

// ---------- reconnaissance des images ----------

func TestInspect(t *testing.T) {
	var jpg, gifb bytes.Buffer
	_ = jpeg.Encode(&jpg, image.NewRGBA(image.Rect(0, 0, 40, 30)), nil)
	_ = gif.Encode(&gifb, image.NewPaletted(image.Rect(0, 0, 24, 20), color.Palette{color.Black, color.White}), nil)
	webpX := append([]byte("RIFF\x00\x00\x00\x00WEBPVP8X\x0a\x00\x00\x00\x00\x00\x00\x00"), 0x7f, 0x01, 0x00, 0x1f, 0x01, 0x00) // 384 x 288
	webpX = append(webpX, make([]byte, 8)...)

	cases := []struct {
		name  string
		data  []byte
		ctype string
		px    int
	}{
		{"png", pngOf(180), "image/png", 180},
		{"ico", icoOf(16, 32, 48), "image/x-icon", 48},
		{"ico 256", icoOf(256), "image/x-icon", 256},
		{"jpeg", jpg.Bytes(), "image/jpeg", 40},
		{"gif", gifb.Bytes(), "image/gif", 24},
		{"webp", webpX, "image/webp", 384},
		{"svg", []byte(svgPlain), "image/svg+xml", 0},
		{"svg avec BOM, déclaration XML et commentaire", []byte("\xef\xbb\xbf<?xml version=\"1.0\"?>\n<!-- logo -->\n<svg xmlns=\"http://www.w3.org/2000/svg\"/>"), "image/svg+xml", 0},
	}
	for _, c := range cases {
		got, ok := inspect(c.data)
		if !ok || got.ctype != c.ctype || got.px != c.px {
			t.Errorf("%s : %+v, %v ; attendu %s %d px", c.name, got, ok, c.ctype, c.px)
		}
	}
	if got, _ := inspect([]byte(svgThemed)); !got.themed {
		t.Error("un SVG qui change avec le thème doit être signalé")
	}
	if got, _ := inspect([]byte(svgPlain)); got.themed {
		t.Error("un SVG ordinaire n'est pas lié au thème")
	}

	// Ce qui n'est pas une icône, même quand le serveur répond « 200 ».
	for name, b := range map[string][]byte{
		"page HTML":                  []byte("<!doctype html><html><body><svg></svg></body></html>"),
		"page HTML avec svg":         []byte("<html><head></head><body><svg xmlns='x'></svg></body></html>"),
		"texte":                      []byte("User-agent: *\nDisallow: /"),
		"vide":                       nil,
		"png tronqué":                pngOf(32)[:10],
		"ico sans image":             {0, 0, 1, 0, 0, 0},
		"ico aux positions absurdes": append([]byte{0, 0, 1, 0, 1, 0}, bytes.Repeat([]byte{16, 16, 0, 0, 1, 0, 32, 0, 4, 0, 0, 0, 0xff, 0xff, 0, 0}, 1)...),
	} {
		if got, ok := inspect(b); ok {
			t.Errorf("%s ne doit pas passer pour une image (reconnu : %+v)", name, got)
		}
	}
}

// ---------- faux site ----------

type site struct {
	pages map[string]func(w http.ResponseWriter, r *http.Request)
	hits  map[string]int
}

func newSite(t *testing.T, routes map[string]func(w http.ResponseWriter, r *http.Request)) (*httptest.Server, *site) {
	t.Helper()
	s := &site{pages: routes, hits: map[string]int{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.hits[r.URL.Path]++
		if h, ok := s.pages[r.URL.Path]; ok {
			h(w, r)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv, s
}

func serve(ctype string, body []byte) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", ctype)
		w.Write(body)
	}
}

func home(head string) func(http.ResponseWriter, *http.Request) {
	return serve("text/html; charset=utf-8", []byte("<!doctype html><html><head><title>x</title>"+head+"</head><body>Bonjour</body></html>"))
}

func find(t *testing.T, srv *httptest.Server) (ctype string, data []byte, src string, err error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ic, err := Find(ctx, srv.URL+"/une/page?x=1")
	if err != nil {
		return "", nil, "", err
	}
	return ic.ContentType, ic.Data, ic.URL, nil
}

func TestFindPrefersSharpestSmallIcon(t *testing.T) {
	srv, _ := newSite(t, nil)
	small, touch, big := pngOf(32), pngOf(180), pngOf(512)
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			home(`<link rel="icon" sizes="32x32" href="/f32.png"><link rel="apple-touch-icon" href="/touch.png"><link rel="icon" sizes="512x512" href="/big.png">`)(w, r)
		case "/f32.png":
			serve("image/png", small)(w, r)
		case "/touch.png":
			serve("image/png", touch)(w, r)
		case "/big.png":
			serve("image/png", big)(w, r)
		default:
			http.NotFound(w, r)
		}
	})
	ctype, data, src, err := find(t, srv)
	if err != nil || ctype != "image/png" || !bytes.Equal(data, touch) || !strings.HasSuffix(src, "/touch.png") {
		t.Fatalf("attendu l'icône de 180 px (assez nette, la plus légère) : %s %d octets %s, %v", ctype, len(data), src, err)
	}
}

func TestFindSVGBeatsRaster(t *testing.T) {
	srv, _ := newSite(t, nil)
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			home(`<link rel="icon" href="/logo.png" sizes="192x192"><link rel="icon" href="/logo.svg?v=2" type="image/svg+xml">`)(w, r)
		case "/logo.png":
			serve("image/png", pngOf(192))(w, r)
		case "/logo.svg":
			serve("image/svg+xml", []byte(svgPlain))(w, r)
		default:
			http.NotFound(w, r)
		}
	})
	ctype, _, _, err := find(t, srv)
	if err != nil || ctype != "image/svg+xml" {
		t.Fatalf("attendu le SVG : %s, %v", ctype, err)
	}
}

func TestFindThemedSVGOnlyAsLastResort(t *testing.T) {
	touch := pngOf(180)
	srv, _ := newSite(t, nil)
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			home(`<link rel="icon" href="/logo.svg" type="image/svg+xml"><link rel="apple-touch-icon" href="/touch.png">`)(w, r)
		case "/logo.svg":
			serve("image/svg+xml", []byte(svgThemed))(w, r)
		case "/touch.png":
			serve("image/png", touch)(w, r)
		default:
			http.NotFound(w, r)
		}
	})
	if ctype, _, _, err := find(t, srv); err != nil || ctype != "image/png" {
		t.Fatalf("le SVG lié au thème doit céder la place au PNG : %s, %v", ctype, err)
	}

	alone, _ := newSite(t, nil)
	alone.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			home(`<link rel="icon" href="/logo.svg" type="image/svg+xml">`)(w, r)
		} else if r.URL.Path == "/logo.svg" {
			serve("image/svg+xml", []byte(svgThemed))(w, r)
		} else {
			http.NotFound(w, r)
		}
	})
	if ctype, _, _, err := find(t, alone); err != nil || ctype != "image/svg+xml" {
		t.Fatalf("seul, le SVG lié au thème vaut mieux que rien : %s, %v", ctype, err)
	}
}

func TestFindUsesManifestOnlyWhenNeeded(t *testing.T) {
	srv, s := newSite(t, nil)
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.hits[r.URL.Path]++
		switch r.URL.Path {
		case "/":
			home(`<link rel="icon" sizes="16x16" href="/f16.png"><link rel="manifest" href="/static/app.webmanifest">`)(w, r)
		case "/f16.png":
			serve("image/png", pngOf(16))(w, r)
		case "/static/app.webmanifest":
			serve("application/manifest+json", []byte(`{"icons":[
				{"src":"i512.png","sizes":"512x512"},{"src":"i192.png","sizes":"192x192"},{"src":"mono.png","sizes":"256x256","purpose":"monochrome"}]}`))(w, r)
		case "/static/i192.png":
			serve("image/png", pngOf(192))(w, r)
		case "/static/i512.png":
			serve("image/png", pngOf(512))(w, r)
		default:
			http.NotFound(w, r)
		}
	})
	ctype, data, src, err := find(t, srv)
	if err != nil || ctype != "image/png" || !strings.HasSuffix(src, "/static/i192.png") || len(data) == 0 {
		t.Fatalf("attendu l'icône de 192 px du manifeste (relative au manifeste) : %s %s, %v", ctype, src, err)
	}
	if s.hits["/static/i512.png"] != 0 || s.hits["/static/mono.png"] != 0 {
		t.Errorf("la 192 px suffit, les autres ne sont pas téléchargées : %v", s.hits)
	}

	// Une icône déjà assez nette sur la page : le manifeste n'est pas lu.
	srv2, s2 := newSite(t, nil)
	srv2.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s2.hits[r.URL.Path]++
		switch r.URL.Path {
		case "/":
			home(`<link rel="apple-touch-icon" href="/t.png"><link rel="manifest" href="/m.json">`)(w, r)
		case "/t.png":
			serve("image/png", pngOf(180))(w, r)
		default:
			http.NotFound(w, r)
		}
	})
	if _, _, _, err := find(t, srv2); err != nil || s2.hits["/m.json"] != 0 {
		t.Errorf("manifeste lu pour rien : %v, %v", err, s2.hits)
	}
}

func TestFindDefaultPathsAndSoftErrors(t *testing.T) {
	// Aucune balise : /favicon.ico (ICO de 48 px) et /apple-touch-icon.png.
	srv, _ := newSite(t, nil)
	ico := icoOf(16, 48)
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			home("")(w, r)
		case "/favicon.ico":
			serve("image/vnd.microsoft.icon", ico)(w, r)
		default:
			http.NotFound(w, r)
		}
	})
	if ctype, data, _, err := find(t, srv); err != nil || ctype != "image/x-icon" || !bytes.Equal(data, ico) {
		t.Fatalf("favicon.ico attendu : %s, %v", ctype, err)
	}

	// Le site répond 200 avec sa page d'accueil à toutes les adresses (cas de beaucoup d'applications) : pas d'icône.
	soft, _ := newSite(t, nil)
	soft.Config.Handler = http.HandlerFunc(home(`<link rel="icon" href="/missing.png">`))
	if _, _, _, err := find(t, soft); !errors.Is(err, ErrNotFound) {
		t.Fatalf("une page HTML n'est pas une icône : %v", err)
	}
}

func TestFindPageRefusedStillTriesDefaultPaths(t *testing.T) {
	srv, _ := newSite(t, nil)
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/favicon.ico":
			serve("image/x-icon", icoOf(32))(w, r)
		default:
			http.Error(w, "robot", http.StatusForbidden) // anti-robot : la page d'accueil est refusée
		}
	})
	if ctype, _, _, err := find(t, srv); err != nil || ctype != "image/x-icon" {
		t.Fatalf("favicon.ico attendu malgré la page refusée : %s, %v", ctype, err)
	}
}

func TestFindBaseAndEscapes(t *testing.T) {
	srv, _ := newSite(t, nil)
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			home(`<base href="/assets/"><link rel='shortcut icon' href=img/f.png?a=1&amp;b=2>`)(w, r)
		case "/assets/img/f.png":
			if r.URL.RawQuery != "a=1&b=2" {
				http.Error(w, "paramètres", http.StatusBadRequest)
				return
			}
			serve("image/png", pngOf(64))(w, r)
		default:
			http.NotFound(w, r)
		}
	})
	if ctype, _, src, err := find(t, srv); err != nil || ctype != "image/png" || !strings.Contains(src, "/assets/img/f.png") {
		t.Fatalf("<base>, guillemets simples, valeur sans guillemets et &amp; : %s %s, %v", ctype, src, err)
	}
}

func TestFindDataURI(t *testing.T) {
	emoji := `<svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 10 10'><text y='8'>x</text></svg>`
	b64 := base64.StdEncoding.EncodeToString(pngOf(64))
	for name, href := range map[string]string{
		"svg encodé":                        "data:image/svg+xml," + url.PathEscape(emoji),
		"png base64":                        "data:image/png;base64," + b64,
		"svg non encodé (> dans la valeur)": "data:image/svg+xml," + emoji,
	} {
		srv, _ := newSite(t, nil)
		srv.Config.Handler = http.HandlerFunc(home(fmt.Sprintf(`<link rel="icon" href="%s">`, href)))
		ctype, _, src, err := find(t, srv)
		if err != nil || !strings.HasPrefix(src, "data:") || ctype == "" {
			t.Errorf("%s : %s %s, %v", name, ctype, src, err)
		}
	}
	// « data:, » : l'astuce des pages qui suppriment la requête de favicon.
	srv, _ := newSite(t, nil)
	srv.Config.Handler = http.HandlerFunc(home(`<link rel="icon" href="data:,">`))
	if _, _, _, err := find(t, srv); !errors.Is(err, ErrNotFound) {
		t.Errorf("data:, n'est pas une icône : %v", err)
	}
}

func TestFindLimits(t *testing.T) {
	// Image trop lourde ignorée au profit de la suivante.
	heavy := append(pngOf(512), make([]byte, maxIcon)...)
	srv, _ := newSite(t, nil)
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			home(`<link rel="icon" href="/heavy.png" sizes="512x512"><link rel="icon" href="/ok.png" sizes="192x192">`)(w, r)
		case "/heavy.png":
			serve("image/png", heavy)(w, r)
		case "/ok.png":
			serve("image/png", pngOf(192))(w, r)
		default:
			http.NotFound(w, r)
		}
	})
	if _, data, src, err := find(t, srv); err != nil || !strings.HasSuffix(src, "/ok.png") || len(data) > maxIcon {
		t.Fatalf("l'image de plus de %d octets doit être ignorée : %s, %v", maxIcon, src, err)
	}
}

func TestFetch(t *testing.T) {
	srv, _ := newSite(t, map[string]func(http.ResponseWriter, *http.Request){
		"/logo.png":  serve("application/octet-stream", pngOf(48)), // mauvais type MIME : on lit le contenu
		"/page":      home(""),
		"/heavy.png": serve("image/png", append(pngOf(64), make([]byte, maxIcon)...)),
	})
	ctx := context.Background()
	if ic, err := Fetch(ctx, srv.URL+"/logo.png"); err != nil || ic.ContentType != "image/png" || ic.URL != srv.URL+"/logo.png" {
		t.Errorf("PNG : %+v, %v", ic, err)
	}
	for name, u := range map[string]string{
		"page HTML":       srv.URL + "/page",
		"introuvable":     srv.URL + "/absent.png",
		"trop lourde":     srv.URL + "/heavy.png",
		"autre schéma":    "file:///etc/passwd",
		"sans hôte":       "https://",
		"pas une adresse": "nimportequoi",
		"vide":            "",
	} {
		if _, err := Fetch(ctx, u); !errors.Is(err, ErrNotImage) {
			t.Errorf("%s : %v ; attendu ErrNotImage", name, err)
		}
	}
}

func TestFindRejectsOtherSchemesAndBadInput(t *testing.T) {
	for _, u := range []string{"", "ftp://exemple.fr/", "https://", "::::"} {
		if _, err := Find(context.Background(), u); !errors.Is(err, ErrNotFound) {
			t.Errorf("Find(%q) = %v ; attendu ErrNotFound", u, err)
		}
	}
}

func TestParentOf(t *testing.T) {
	for in, want := range map[string]string{
		"https://api.kraken.com/0/public": "https://kraken.com/",
		"https://www.exemple.fr/":         "https://exemple.fr/",
		"https://a.b.exemple.fr/":         "https://b.exemple.fr/",
		"https://exemple.fr/":             "", // pas de sous-domaine
		"https://data.gouv.fr/":           "", // gouv.fr est un suffixe public
		"https://monsite.co.uk/":          "", // co.uk aussi
		"https://www.monsite.co.uk/":      "https://monsite.co.uk/",
		"https://app.interne.local:8443/": "", // service interne avec port
		"http://192.168.1.10/":            "", // adresse IP
		"https://localhost/":              "",
	} {
		u, _ := url.Parse(in)
		got := ""
		if p := parentOf(u); p != nil {
			got = p.String()
		}
		if got != want {
			t.Errorf("parentOf(%s) = %q ; attendu %q", in, got, want)
		}
	}
}

func TestOrder(t *testing.T) {
	got := order([]candidate{
		{"a16", 16}, {"a512", 512}, {"inconnue", 0}, {"svg", vector}, {"a192", 192}, {"a32", 32}, {"a192", 192},
	})
	var names []string
	for _, c := range got {
		names = append(names, c.url)
	}
	want := "svg a192 a512 inconnue a32 a16" // vectoriel, plus petite assez grande, taille inconnue, trop petites par taille décroissante
	if strings.Join(names, " ") != want {
		t.Errorf("ordre = %v ; attendu %s", names, want)
	}
}

// Un site qui redirige en boucle tant que le cookie qu'il pose n'est pas renvoyé (salle d'attente, consentement).
func TestFindKeepsCookies(t *testing.T) {
	touch := pngOf(180)
	srv, _ := newSite(t, nil)
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/touch.png" {
			serve("image/png", touch)(w, r)
			return
		}
		if _, err := r.Cookie("session"); err != nil {
			http.SetCookie(w, &http.Cookie{Name: "session", Value: "1", Path: "/"})
			http.Redirect(w, r, r.URL.Path, http.StatusFound) // boucle tant que le cookie manque
			return
		}
		if r.URL.Path == "/" {
			home(`<link rel="apple-touch-icon" href="/touch.png">`)(w, r)
			return
		}
		http.NotFound(w, r)
	})
	if _, data, _, err := find(t, srv); err != nil || !bytes.Equal(data, touch) {
		t.Fatalf("le cookie doit être renvoyé : %v", err)
	}
}

// Un site qui refuse (403) toute requête sans les en-têtes d'un navigateur, page comme image.
func TestFindSendsBrowserHeaders(t *testing.T) {
	touch := pngOf(180)
	srv, _ := newSite(t, nil)
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Sec-Fetch-Mode") == "" || !strings.HasPrefix(r.Header.Get("User-Agent"), "Mozilla/5.0") {
			http.Error(w, "interdit", http.StatusForbidden)
			return
		}
		switch r.URL.Path {
		case "/":
			home(`<link rel="apple-touch-icon" href="/touch.png">`)(w, r)
		case "/touch.png":
			serve("image/png", touch)(w, r)
		default:
			http.NotFound(w, r)
		}
	})
	if _, data, _, err := find(t, srv); err != nil || !bytes.Equal(data, touch) {
		t.Fatalf("les en-têtes de navigateur doivent être envoyés : %v", err)
	}
	if ic, err := Fetch(context.Background(), srv.URL+"/touch.png"); err != nil || ic == nil {
		t.Fatalf("saisie manuelle : mêmes en-têtes : %v", err)
	}
}

// Sans icône, l'erreur dit ce que la page d'accueil a répondu : 403 anti-robot, 5xx, ou une page lue sans icône.
func TestFindNotFoundReportsPageStatus(t *testing.T) {
	for _, c := range []struct {
		name   string
		status int // statut de toutes les adresses
		want   int
	}{{"403 anti-robot", 403, 403}, {"erreur du serveur", 503, 503}, {"page introuvable", 404, 404}} {
		t.Run(c.name, func(t *testing.T) {
			srv, _ := newSite(t, nil)
			srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "non", c.status) })
			_, _, _, err := find(t, srv)
			var nf *NotFoundError
			if !errors.Is(err, ErrNotFound) || !errors.As(err, &nf) || nf.Status != c.want || nf.Unreachable {
				t.Fatalf("erreur %v (%+v), attendu un NotFoundError de statut %d", err, nf, c.want)
			}
		})
	}

	t.Run("page lue, sans icône", func(t *testing.T) {
		srv, _ := newSite(t, map[string]func(http.ResponseWriter, *http.Request){"/": home("")})
		_, _, _, err := find(t, srv)
		var nf *NotFoundError
		if !errors.As(err, &nf) || nf.Status != 0 || nf.Unreachable {
			t.Fatalf("erreur %v (%+v), attendu un NotFoundError sans statut", err, nf)
		}
	})

	t.Run("site injoignable", func(t *testing.T) {
		srv, _ := newSite(t, nil)
		addr := srv.URL
		srv.Close() // plus rien n'écoute
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_, err := Find(ctx, addr+"/")
		var nf *NotFoundError
		if !errors.As(err, &nf) || !nf.Unreachable || nf.Status != 0 {
			t.Fatalf("erreur %v (%+v), attendu un site injoignable", err, nf)
		}
	})
}

// Une adresse d'icône qui répond autre chose que 200 reste « pas une image », et le statut reçu se retrouve.
func TestFetchReportsStatus(t *testing.T) {
	srv, _ := newSite(t, nil)
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "non", http.StatusForbidden) })
	_, err := Fetch(context.Background(), srv.URL+"/logo.png")
	var se StatusError
	if !errors.Is(err, ErrNotImage) || !errors.As(err, &se) || se.Code != 403 {
		t.Fatalf("erreur %v, attendu ErrNotImage avec le statut 403", err)
	}
}

// Un site derrière une page anti-robot (Imperva ici) répond 200 avec une petite page HTML, y compris pour /favicon.ico :
// l'erreur nomme le service, pour que l'administration sache qu'il faut saisir l'adresse de l'image.
func TestFindReportsChallenge(t *testing.T) {
	wall := serve("text/html", []byte(`<html><head><META NAME="robots" CONTENT="noindex,nofollow"><script src="/_Incapsula_Resource?SWJIYLWA=5074a744"></script></head><body></body></html>`))
	srv, _ := newSite(t, map[string]func(http.ResponseWriter, *http.Request){"/": wall, "/une/page": wall, "/favicon.ico": wall})
	_, _, _, err := find(t, srv)
	var nf *NotFoundError
	if !errors.As(err, &nf) || nf.Challenge != "Imperva" {
		t.Fatalf("erreur %v (%+v), attendu une page anti-robot Imperva", err, nf)
	}

	// Une vraie page longue qui cite le mot au passage n'est pas une page anti-robot.
	long := home(strings.Repeat("<!-- remplissage -->", 4000) + "<p>incapsula incident</p>")
	srv2, _ := newSite(t, map[string]func(http.ResponseWriter, *http.Request){"/": long})
	_, _, _, err = find(t, srv2)
	if !errors.As(err, &nf) || nf.Challenge != "" {
		t.Fatalf("erreur %v (%+v), une page longue ne doit pas compter comme anti-robot", err, nf)
	}
}

// Le site d'une URL créée par un compte ne joint jamais d'adresse interne : ici le serveur de test est sur 127.0.0.1,
// la recherche restreinte ne le contacte pas, alors que la recherche ordinaire y trouve l'icône.
func TestFindRestrictedRefusesInternal(t *testing.T) {
	hit := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hit++
		switch r.URL.Path {
		case "/":
			home(`<link rel="icon" href="/f.png">`)(w, r)
		case "/f.png":
			serve("image/png", pngOf(32))(w, r)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, err := Find(ctx, srv.URL); err != nil {
		t.Fatalf("recherche ordinaire : %v", err)
	}
	hit = 0
	_, err := FindRestricted(ctx, srv.URL)
	var nf *NotFoundError
	if !errors.As(err, &nf) || !nf.Unreachable {
		t.Fatalf("recherche restreinte vers 127.0.0.1 : %v", err)
	}
	if hit != 0 {
		t.Fatalf("le serveur interne a reçu %d requête(s)", hit)
	}
}
