// Package probe exécute une requête HTTP/HTTPS et mesure chaque phase.
package probe

import (
	"cmp"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"maps"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"monitoring/internal/model"
	"monitoring/internal/netguard"
	"monitoring/internal/proxy"
	"monitoring/internal/redact"
)

// dnsAddr : serveur DNS imposé (« 1.1.1.1:53 »), ou la liste du principal et de ses secours séparés par des virgules ;
// vide pour le résolveur du système. Réglable pendant l'exécution
// (page Paramètres) : lu et écrit de plusieurs goroutines.
var dnsAddr atomic.Value

// SetDNSServer impose le serveur DNS interrogé (voir DNSServerFor). Vide : résolveur du système.
func SetDNSServer(addr string) { dnsAddr.Store(addr) }

// DNSAddr : le serveur DNS imposé en ce moment (« 1.1.1.1:53 », ou « 1.1.1.1:53,8.8.8.8:53 » avec un secours), vide
// pour le résolveur du système.
func DNSAddr() string { v, _ := dnsAddr.Load().(string); return v }

// UserAgent est celui d'un navigateur (Chrome sous Windows) ; la recherche des icônes l'utilise aussi.
const UserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/158.0.0.0 Safari/537.36"

// browserHeaders : en-têtes envoyés par défaut, ceux d'un navigateur (Chrome sous Windows). Beaucoup de sites refusent
// (403) ou limitent (429) les requêtes qui ne ressemblent pas à celles d'un navigateur. Les en-têtes propres à une URL
// (champ headers) les remplacent. Accept-Encoding n'y figure pas : Go négocie gzip et décompresse tout seul.
var browserHeaders = map[string]string{
	"User-Agent":                UserAgent,
	"Accept":                    "text/html,application/xhtml+xml,application/xml;q=0.9,image/jxl,image/avif,image/webp,image/apng,*/*;q=0.8,application/signed-exchange;v=b3;q=0.7",
	"Accept-Language":           "fr-FR,fr;q=0.9,en-US;q=0.8,en;q=0.7",
	"Sec-Ch-Ua":                 `"Chromium";v="158", "Not.A/Brand";v="24", "Google Chrome";v="158"`,
	"Sec-Ch-Ua-Full-Version":    `"158.0.8127.37"`,
	"Sec-Ch-Ua-Mobile":          "?0",
	"Sec-Ch-Ua-Platform":        `"Windows"`,
	"Sec-Fetch-Dest":            "document",
	"Sec-Fetch-Mode":            "navigate",
	"Sec-Fetch-Site":            "none",
	"Sec-Fetch-User":            "?1",
	"Upgrade-Insecure-Requests": "1",
}

// BrowserHeaders retourne une copie des en-têtes d'un navigateur envoyés par défaut ; la recherche des icônes s'en sert
// aussi : un site qui refuse (403) les requêtes sans eux refuserait aussi son icône.
func BrowserHeaders() map[string]string { return maps.Clone(browserHeaders) }

// bodyContentType : Content-Type ajouté selon le type du corps, sauf si l'URL en définit un.
var bodyContentType = map[string]string{
	"json": "application/json", "form": "application/x-www-form-urlencoded", "text": "text/plain; charset=utf-8",
}

// Run exécute le check d'un monitor et retourne toujours un Check (jamais nil).
// Les erreurs réseau sont consignées dans Check.Error.
func Run(ctx context.Context, m model.Monitor) model.Check { return run(ctx, m, nil, nil) }

// RunTrace fait comme Run et garde aussi la page reçue (en-têtes et début du corps) pour que le checker puisse la
// ranger : voir Trace. La page reste vide quand le serveur n'a rien répondu (délai dépassé, connexion refusée…).
func RunTrace(ctx context.Context, m model.Monitor) (model.Check, Trace) {
	var t Trace
	chk := run(ctx, m, nil, &t)
	return chk, t
}

// Inspect fait comme Run et rapporte aussi ce que la réponse contient (ses en-têtes et le titre de la page) et chaque étape du
// parcours. Réservé au test d'une URL dans l'administration : ces détails ne sont ni enregistrés ni montrés au public.
func Inspect(ctx context.Context, m model.Monitor) (model.Check, Response) {
	r := Response{Headers: []Header{}, Steps: []Step{}}
	chk := run(ctx, m, &r, nil)
	return chk, r
}

// run : voir Run. out, s'il n'est pas nil, reçoit le détail de la réponse (le corps est alors lu en entier) ; tr, s'il
// n'est pas nil, reçoit la page à garder (le corps n'est gardé que jusqu'à traceCap : la mémoire reste bornée).
func run(ctx context.Context, m model.Monitor, out *Response, tr *Trace) (chk model.Check) {
	chk = model.Check{MonitorID: m.ID, CheckedAt: time.Now().UTC(), Scope: m.Scope()}

	ctx, cancel := context.WithTimeout(ctx, m.Timeout())
	defer cancel()
	emit, watched := observer(ctx)

	rec := &recorder{start: time.Now(), emit: emit, watched: watched, detail: out != nil}
	if out != nil {
		defer func() { out.Steps, out.raw = rec.steps(chk, m), rec }()
	}

	method := strings.ToUpper(m.Method)
	if method == "" {
		method = http.MethodGet
	}
	var body io.Reader
	if m.Body != "" {
		body = strings.NewReader(m.Body)
	}
	req, err := http.NewRequestWithContext(ctx, method, m.URL, body)
	if err != nil {
		chk.Error = cleanErr(err)
		rec.finish(ctx, &chk, rec.start, err)
		emit("http.not_sent", "Requête impossible à préparer", "err", err)
		return chk
	}
	if m.BrowserHeaders {
		for k, v := range browserHeaders {
			req.Header.Set(k, v)
		}
	}
	for k, v := range m.Headers {
		if strings.EqualFold(k, "Host") { // Go lit le Host dans la requête, pas dans les en-têtes
			req.Host = v
			continue
		}
		req.Header.Set(k, v)
	}
	if ct := bodyContentType[m.BodyType]; ct != "" && m.Body != "" && req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", ct)
	}
	if m.AuthErr != "" { // identifiant illisible : on n'envoie rien plutôt que d'envoyer sans authentification
		chk.Error = m.AuthErr
		rec.finish(ctx, &chk, rec.start, errors.New(m.AuthErr))
		emit("http.not_sent", "Requête non envoyée : identifiant illisible", "err", m.AuthErr)
		return chk
	}
	if a := m.Auth; a != nil {
		switch a.Kind {
		case "basic":
			req.SetBasicAuth(a.Username, a.Secret)
		case "bearer":
			req.Header.Set("Authorization", "Bearer "+a.Secret)
		case "header":
			req.Header.Set(a.HeaderName, a.Secret)
		}
	}

	dial, restricted := connDialer(m, req.URL.Hostname())
	// Le proxy : celui de l'administration (ou de l'environnement). L'IP imposée est celle du serveur, pas celle d'un proxy.
	var viaProxyFunc func(*http.Request) (*url.URL, error)
	if m.TargetIP == "" && !restricted {
		viaProxyFunc = func(r *http.Request) (*url.URL, error) {
			u, err := proxy.For(r)
			if h := hopOf(r.Context()); h != nil {
				h.note(func(time.Time) { h.proxied, h.proxyTLS = u != nil, u != nil && u.Scheme == "https" })
			}
			return u, err
		}
	}

	rec.base = &http.Transport{
		// Pas de keep-alive : chaque check mesure une connexion complète (DNS+TCP+TLS).
		Proxy:       viaProxyFunc,
		DialContext: dial,
		OnProxyConnectResponse: func(ctx context.Context, _ *url.URL, _ *http.Request, res *http.Response) error {
			return hopOf(ctx).tunnel(res.StatusCode)
		},
		TLSClientConfig:   &tls.Config{InsecureSkipVerify: m.InsecureTLS},
		DisableKeepAlives: true,
		// Un transport personnalisé désactive HTTP/2 par défaut ; les navigateurs l'utilisent, et certains sites
		// (Instagram) répondent 429 en HTTP/1.1.
		ForceAttemptHTTP2:   true,
		TLSHandshakeTimeout: m.Timeout(),
	}
	client := &http.Client{Transport: rec}
	limit := 0 // redirections que ce contrôle peut suivre
	if !m.FollowRedirects {
		client.CheckRedirect = func(r *http.Request, _ []*http.Request) error {
			rec.ignored = true
			rec.last().say("http.redirect_ignored", "Redirection non suivie, comme réglé", "http_status", r.Response.StatusCode)
			return http.ErrUseLastResponse
		}
	} else {
		limit = MaxRedirects()
		rd := &redirector{m: m, limit: limit}
		client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
			err := rd.follow(req, via)
			if watched {
				name, msg := "http.redirect", "Redirection suivie"
				if err != nil {
					name, msg = "http.redirect_refused", "Redirection refusée"
				}
				rec.last().say(name, msg, "redirect_index", len(via), "http_status", req.Response.StatusCode,
					"same_origin", sameOrigin(req.URL, via[0].URL), "scheme", req.URL.Scheme, "err", err)
			}
			return err
		}
	}

	if watched {
		proxied := false
		if viaProxyFunc != nil {
			u, perr := proxy.For(req)
			proxied = perr == nil && u != nil
		}
		emit("http.started", "Requête HTTP lancée", "method", method, "scheme", req.URL.Scheme, "proxy", proxied,
			"timeout_ms", m.Timeout(), "follow_redirects", m.FollowRedirects, "max_redirects", limit,
			"browser_headers", m.BrowserHeaders, "forced_ip", m.TargetIP != "", "insecure_tls", m.InsecureTLS, "auth", m.Auth != nil, "assertions_total", assertions(m))
	}
	resp, err := client.Do(req)
	if err != nil {
		rec.finish(ctx, &chk, time.Now(), err)
		chk.Error = rec.message(err)
		emit("http.failed", "Requête HTTP en échec", "phase", chk.FailedPhase, "kind", stopKind(chk), "step", chk.FailedStep, "err", err,
			"probe_ms", chk.TotalMs)
		return chk
	}
	defer resp.Body.Close()
	var contentType string
	if watched {
		contentType, _, _ = mime.ParseMediaType(resp.Header.Get("Content-Type"))
		rec.last().say("http.headers_received", "En-têtes de réponse reçus", "http_status", resp.StatusCode, "protocol", resp.Proto,
			"content_type", contentType, "reused", rec.last().reused)
	}

	// Téléchargement : on lit tout le body (plafonné), chronométré depuis le premier octet reçu.
	maxBody := m.MaxBodyBytes
	if maxBody <= 0 {
		maxBody = 10 << 20
	}
	var (
		n         int64
		copyErr   error
		data      []byte
		truncated bool
	)
	var kept *capWriter
	// moreThanMax : la réponse dépasse maxBody (un octet de plus est lu pour le savoir, sans être gardé). Cette lecture n'est
	// pas chronométrée : la mesure s'arrête au plafond, avec ou sans vérification du contenu, sinon changer un réglage de
	// contenu changerait la durée mesurée.
	moreThanMax := func() bool {
		if copyErr != nil || n != maxBody {
			return false
		}
		var one [1]byte
		k, _ := resp.Body.Read(one[:])
		return k > 0
	}
	if needsBody(m) || out != nil {
		// Les vérifications ne portent que sur les maxBody premiers octets.
		data, copyErr = io.ReadAll(io.LimitReader(resp.Body, maxBody))
		n = int64(len(data))
	} else {
		var w io.Writer = io.Discard
		if tr != nil {
			kept = &capWriter{limit: traceCap}
			w = kept
		}
		n, copyErr = io.Copy(w, io.LimitReader(resp.Body, maxBody))
	}
	end := time.Now()
	if needsBody(m) || out != nil || tr != nil {
		truncated = moreThanMax()
	}
	if tr != nil {
		tr.Proto, tr.Status, tr.Headers = resp.Proto, resp.StatusCode, headerList(resp.Header)
		if kept != nil {
			tr.Body, tr.Truncated = kept.buf, truncated || kept.n > int64(len(kept.buf))
		} else {
			tr.Body, tr.Truncated = data, truncated
			if len(data) > traceCap {
				tr.Body, tr.Truncated = data[:traceCap], true
			}
		}
	}
	if out != nil {
		out.Proto, out.Headers = resp.Proto, headerList(resp.Header)
		out.Title = pageTitle(data, resp.Header.Get("Content-Type"))
	}

	chk.StatusCode = resp.StatusCode
	chk.SizeBytes = n
	rec.finish(ctx, &chk, end, copyErr)

	if copyErr != nil {
		chk.Error = "lecture du body: " + cleanErr(copyErr)
		emit("http.interrupted", "Téléchargement interrompu", "phase", chk.FailedPhase, "kind", stopKind(chk), "step", chk.FailedStep,
			"bytes_read", n, "download_ms", chk.DownloadMs, "probe_ms", chk.TotalMs, "err", copyErr)
		return chk
	}
	if watched {
		args := []any{"http_status", resp.StatusCode, "bytes_read", n, "truncated", truncated, "download_ms", chk.DownloadMs,
			"probe_ms", chk.TotalMs, "measure_scope", chk.MeasureScope, "redirects", *chk.Redirects}
		if chk.RedirectMs != nil {
			args = append(args, "redirect_ms", *chk.RedirectMs, "path_ms", *chk.PathMs)
		}
		emit("http.completed", "Téléchargement terminé", args...)
	}
	// Maintenance : le mot est dans la réponse, quel que soit le code. Ni échec ni lenteur : le site dit lui-même qu'il
	// est en maintenance, et les autres vérifications (code, texte attendu…) n'ont plus de sens.
	if inMaintenance(m.MaintenanceWord, data) {
		chk.Maintenance, chk.Success = true, true
		emit("check.evaluated", "Page de maintenance détectée", "http_status", resp.StatusCode, "maintenance", true,
			"assertions_total", assertions(m))
		return chk
	}
	msg, rule, passed := evaluate(m, resp.StatusCode, resp.Header, data, truncated)
	if chk.Error = msg; chk.Error == "" {
		chk.Success = true
	}
	if watched {
		label := "Réponse conforme aux règles du contrôle"
		if rule != "" {
			label = "Réponse non conforme aux règles du contrôle"
		}
		emit("check.evaluated", label, "http_status", resp.StatusCode, "expected_status", rule != "status", "maintenance", false,
			"assertions_passed", passed, "assertions_total", assertions(m), "failed_rule", rule)
	}
	return chk
}

// stopKind : ce qui a arrêté une requête, en un mot pour les journaux : une erreur (failed) ou le délai maximum (interrupted).
func stopKind(c model.Check) string {
	if r, _ := c.Phases(); r.Interrupted {
		return string(model.StateInterrupted)
	}
	return string(model.StateFailed)
}

// message : ce qui a arrêté la mesure, tel qu'il est enregistré et affiché.
func (r *recorder) message(err error) string {
	if len(r.hops) > 1 && errors.Is(err, netguard.ErrInternal) {
		return "la redirection mène à une " + cleanErr(err)
	}
	return cleanErr(err)
}

// cleanErr : le message d'une erreur. Il se lit sans compte : voir redact.Error pour ce qui en est retiré.
func cleanErr(err error) string {
	var refused *redirectError
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.As(err, &refused):
		return refused.text
	case errors.Is(err, netguard.ErrInternal): // sans l'adresse IP que Go ajoute : un compte apprendrait celle d'un nom interne
		return netguard.ErrInternal.Error()
	case strings.Contains(err.Error(), "failed to parse Location header"): // Go s'arrête avant d'appeler redirector.follow
		return errRedirectAddress.text
	}
	// Go cite le serveur DNS du système dans ses erreurs (« lookup x on 127.0.0.11:53 »), même quand la question
	// est partie vers le serveur imposé par DNS_SERVER : on remet le bon.
	var dnsErr *net.DNSError
	if a := primaryDNS(); a != "" && errors.As(err, &dnsErr) && dnsErr.Server != "" {
		dnsErr.Server = a
	}
	return redact.Error(err.Error())
}

// inMaintenance : la réponse contient le mot de maintenance (sans tenir compte des majuscules). Mot vide : jamais.
func inMaintenance(word string, body []byte) bool {
	word = strings.ToLower(strings.TrimSpace(word))
	return word != "" && strings.Contains(strings.ToLower(string(body)), word)
}

// connDialer fabrique la connexion d'une URL, la même pour la mesure et pour l'inspection du certificat :
//   - le résolveur Go, dont l'étape en cours retient le serveur DNS réellement interrogé (voir resolverFor) ;
//   - restricted : une URL d'espace (créée par un compte) ne joint que des adresses publiques, vérifié à la connexion, donc
//     aussi après une redirection ou un changement de DNS ; elle ne passe pas par le proxy, dont on ne maîtrise pas la destination ;
//   - l'IP imposée : la connexion part vers cette adresse, mais l'URL garde son nom (Host et SNI), comme curl --resolve. Seul
//     l'hôte de l'URL (urlHost) est redirigé : une redirection vers un autre site se résout normalement ;
//   - les serveurs DNS de secours (voir lookupWithFallback).
func connDialer(m model.Monitor, urlHost string) (dial func(ctx context.Context, nw, addr string) (net.Conn, error), restricted bool) {
	dialer := &net.Dialer{Timeout: 30 * time.Second, Resolver: resolverFor(cmp.Or(primaryDNS(), systemDNS))}
	restricted = m.SpaceID != 0
	if restricted {
		dialer.Control = netguard.Control
	}
	servers := DNSAddrs()
	urlHost = strings.ToLower(urlHost)
	network := map[string]string{"4": "tcp4", "6": "tcp6"}[m.IPVersion]
	dial = func(ctx context.Context, nw, addr string) (net.Conn, error) {
		if network != "" {
			nw = network
		}
		host, port, err := net.SplitHostPort(addr)
		if err == nil && m.TargetIP != "" && strings.ToLower(host) == urlHost {
			addr = net.JoinHostPort(m.TargetIP, port)
		} else if err == nil && len(servers) > 1 && net.ParseIP(host) == nil {
			return dialWithFallback(ctx, dialer, servers, nw, host, port)
		}
		return dialer.DialContext(ctx, nw, addr)
	}
	return dial, restricted
}
