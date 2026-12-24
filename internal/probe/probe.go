// Package probe exécute une requête HTTP/HTTPS et mesure chaque phase.
package probe

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"maps"
	"mime"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"monitoring/internal/model"
	"monitoring/internal/netguard"
	"monitoring/internal/proxy"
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

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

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

// Inspect fait comme Run et rapporte aussi ce que la réponse contient : ses en-têtes et le titre de la page. Réservé
// au test d'une URL dans l'administration : ces détails ne sont ni enregistrés ni montrés au public.
func Inspect(ctx context.Context, m model.Monitor) (model.Check, Response) {
	r := Response{Headers: []Header{}}
	chk := run(ctx, m, &r, nil)
	return chk, r
}

// run : voir Run. out, s'il n'est pas nil, reçoit le détail de la réponse (le corps est alors lu en entier) ; tr, s'il
// n'est pas nil, reçoit la page à garder (le corps n'est gardé que jusqu'à traceCap : la mémoire reste bornée).
func run(ctx context.Context, m model.Monitor, out *Response, tr *Trace) model.Check {
	chk := model.Check{MonitorID: m.ID, CheckedAt: time.Now().UTC()}

	ctx, cancel := context.WithTimeout(ctx, m.Timeout())
	defer cancel()
	emit, watched := observer(ctx)

	var (
		mu                  sync.Mutex
		start               = time.Now()
		dnsStart, dnsDone   time.Time
		connStart, connDone time.Time
		tlsStart, tlsDone   time.Time
		wroteReq, firstByte time.Time
		tlsExpiry           *time.Time
		certSHA             string // empreinte SHA-256 du certificat du site (dernier saut)
		ip, dnsServer       string
	)
	// Redirections : chaque phase additionne tous les sauts, pour que la somme des phases fasse le temps total.
	// Le download d'un saut intermédiaire va de son premier octet au début du saut suivant (lecture de la réponse
	// de redirection).
	var dnsTotal, connTotal, tlsTotal, ttfbTotal, dlTotal time.Duration
	// Proxy : proxyTotal va de la fin de la connexion TCP au proxy (comptée dans connTotal) à la fin des en-têtes de sa
	// réponse à la demande CONNECT : envoi de la demande, travail du proxy (qui résout le nom et se connecte au site), réponse.
	// hopProxied / hopHTTPS décrivent le saut en cours ; waitingConnect : la demande est partie, la réponse du proxy n'est
	// pas revenue (si la requête échoue là, c'est le proxy qu'on attendait).
	//
	// Proxy en https : Go négocie d'abord TLS avec le proxy, puis envoie CONNECT, puis négocie TLS avec le site. Le premier
	// handshake (proxyHandshake) fait partie du temps passé avec le proxy : il est déjà dans proxyTotal quand un CONNECT suit,
	// il y est ajouté sinon (URL en http) ; il ne compte jamais dans le TLS du site, ni pour la date d'expiration du
	// certificat.
	//
	// Connexion : avec plusieurs adresses (IPv6 et IPv4), Go lance des tentatives qui se chevauchent. connPending compte
	// celles en cours : le temps de connexion va de la première tentative à la première réussie (ou à la dernière en échec),
	// une seule fois.
	var (
		proxyTotal                     time.Duration
		viaProxy, hopProxied, hopHTTPS bool
		proxyTLS, proxyHandshake       bool
		tlsIsProxy                     bool
		waitingConnect                 bool
		connPending                    int
		waitingSince                   time.Time // départ de la demande CONNECT, pour sa durée
		dnsFailed, connectRefused      bool
	)

	trace := &httptrace.ClientTrace{
		GetConn: func(string) { // début de chaque saut
			mu.Lock()
			if !firstByte.IsZero() {
				dlTotal += time.Since(firstByte)
			}
			wroteReq, firstByte = time.Time{}, time.Time{}
			waitingConnect = false
			mu.Unlock()
		},
		DNSStart: func(httptrace.DNSStartInfo) {
			mu.Lock()
			dnsStart = time.Now()
			mu.Unlock()
			emit("dns.started", "Résolution DNS lancée")
		},
		DNSDone: func(i httptrace.DNSDoneInfo) {
			mu.Lock()
			dnsDone = time.Now()
			took := dnsDone.Sub(dnsStart)
			dnsTotal += took
			dnsFailed = i.Err != nil
			mu.Unlock()
			if !watched {
				return
			}
			if i.Err != nil {
				emit("dns.failed", "Résolution DNS en échec", "duration_ms", took, "err", i.Err)
				return
			}
			fam := ""
			for _, a := range i.Addrs {
				f := family(a.IP.String())
				if fam != "" && fam != f {
					f = "mixed"
				}
				fam = f
			}
			emit("dns.completed", "Résolution DNS terminée", "duration_ms", took, "answer_count", len(i.Addrs), "family", fam)
		},
		ConnectStart: func(_, addr string) {
			mu.Lock()
			first := connPending == 0
			if first {
				connStart = time.Now()
			}
			connPending++
			proxied := hopProxied
			mu.Unlock()
			if !first {
				return
			}
			if proxied {
				emit("proxy.dial_started", "Connexion au proxy lancée", "family", family(addr))
			} else {
				emit("tcp.started", "Connexion TCP lancée", "family", family(addr))
			}
		},
		ConnectDone: func(_, addr string, err error) {
			mu.Lock()
			now := time.Now()
			connPending = max(connPending-1, 0)
			var took time.Duration
			ended := !connStart.IsZero() && (err == nil || connPending == 0)
			if ended {
				took = now.Sub(connStart)
				connTotal += took
				connStart = time.Time{}
			}
			if err == nil {
				connDone = now
				waitingConnect = hopProxied && hopHTTPS // l'étape suivante est la réponse du proxy au CONNECT
				proxyHandshake = hopProxied && proxyTLS
			}
			proxied := hopProxied
			connect := err == nil && waitingConnect && !proxyHandshake
			if connect {
				waitingSince = now
			}
			mu.Unlock()
			if !ended {
				return
			}
			switch {
			case err != nil && proxied:
				emit("proxy.failed", "Connexion au proxy en échec", "duration_ms", took, "family", family(addr), "err", err)
			case err != nil:
				emit("tcp.failed", "Connexion TCP en échec", "duration_ms", took, "family", family(addr), "err", err)
			case proxied:
				emit("proxy.connected", "Connexion au proxy établie", "duration_ms", took, "family", family(addr))
			default:
				emit("tcp.connected", "Connexion TCP établie", "duration_ms", took, "family", family(addr))
			}
			if connect {
				emit("proxy.connect_started", "Demande de tunnel envoyée au proxy")
			}
		},
		TLSHandshakeStart: func() {
			mu.Lock()
			tlsStart, tlsIsProxy = time.Now(), proxyHandshake
			proxyHandshake = false
			toProxy := tlsIsProxy
			mu.Unlock()
			if toProxy {
				emit("proxy.tls_started", "Négociation TLS avec le proxy lancée")
			} else {
				emit("tls.started", "Négociation TLS avec la cible lancée")
			}
		},
		TLSHandshakeDone: func(cs tls.ConnectionState, err error) {
			mu.Lock()
			tlsDone = time.Now()
			took, toProxy := tlsDone.Sub(tlsStart), tlsIsProxy
			connect := toProxy && err == nil && waitingConnect
			if connect {
				waitingSince = tlsDone
			}
			if watched {
				defer func() {
					done, failed, msg, ko := "tls.completed", "tls.failed", "Négociation TLS avec la cible terminée", "Négociation TLS avec la cible en échec"
					if toProxy {
						done, failed, msg, ko = "proxy.tls_completed", "proxy.tls_failed", "Négociation TLS avec le proxy terminée", "Négociation TLS avec le proxy en échec"
					}
					if err != nil {
						emit(failed, ko, "duration_ms", took, "err", err)
					} else {
						emit(done, msg, "duration_ms", took, "tls_version", strings.TrimPrefix(tls.VersionName(cs.Version), "TLS "))
					}
					if connect {
						emit("proxy.connect_started", "Demande de tunnel envoyée au proxy")
					}
				}()
			}
			if tlsIsProxy {
				if !waitingConnect {
					proxyTotal += tlsDone.Sub(tlsStart)
				}
				mu.Unlock()
				return
			}
			tlsTotal += tlsDone.Sub(tlsStart)
			if err == nil && len(cs.PeerCertificates) > 0 {
				t := cs.PeerCertificates[0].NotAfter.UTC()
				tlsExpiry = &t
				certSHA = Fingerprint(cs.PeerCertificates[0])
			}
			mu.Unlock()
		},
		GotConn: func(i httptrace.GotConnInfo) {
			if host, _, err := net.SplitHostPort(i.Conn.RemoteAddr().String()); err == nil {
				mu.Lock()
				ip = host // dernier saut en cas de redirection
				mu.Unlock()
			}
		},
		WroteRequest: func(i httptrace.WroteRequestInfo) {
			mu.Lock()
			wroteReq = time.Now()
			mu.Unlock()
			if i.Err != nil {
				emit("http.send_failed", "Envoi de la requête en échec", "err", i.Err)
			} else {
				emit("http.request_sent", "Requête envoyée")
			}
		},
		GotFirstResponseByte: func() {
			mu.Lock()
			firstByte = time.Now()
			var wait time.Duration
			if !wroteReq.IsZero() && firstByte.After(wroteReq) {
				wait = firstByte.Sub(wroteReq)
				ttfbTotal += wait
			}
			mu.Unlock()
			emit("http.first_byte", "Premier octet de la réponse reçu", "ttfb_ms", wait)
		},
	}

	fill := func() {
		mu.Lock()
		defer mu.Unlock()
		chk.DNSMs = ms(dnsTotal)
		chk.ConnectMs = ms(connTotal)
		chk.TLSMs = ms(tlsTotal)
		chk.TTFBMs = ms(ttfbTotal)
		chk.DownloadMs = ms(dlTotal)
		chk.ProxyMs = ms(proxyTotal)
		chk.ViaProxy = viaProxy
		chk.TLSExpiry = tlsExpiry
		chk.CertSHA256 = certSHA
		chk.IP = ip
		chk.DNSServer = dnsServer
	}

	method := strings.ToUpper(m.Method)
	if method == "" {
		method = http.MethodGet
	}
	var body io.Reader
	if m.Body != "" {
		body = strings.NewReader(m.Body)
	}
	req, err := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, trace), method, m.URL, body)
	if err != nil {
		chk.Error = err.Error()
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

	onServer := func(host string) { mu.Lock(); dnsServer = host; mu.Unlock() }
	dial, restricted := connDialer(m, req.URL.Hostname(), onServer)
	// Le proxy : celui de l'administration (ou de l'environnement). L'IP imposée est celle du serveur, pas celle d'un proxy.
	var viaProxyFunc func(*http.Request) (*url.URL, error)
	if m.TargetIP == "" && !restricted {
		viaProxyFunc = func(r *http.Request) (*url.URL, error) {
			u, err := proxy.For(r)
			mu.Lock()
			hopProxied, hopHTTPS = u != nil, r.URL.Scheme == "https"
			proxyTLS = u != nil && u.Scheme == "https"
			viaProxy = viaProxy || u != nil
			mu.Unlock()
			return u, err
		}
	}

	client := &http.Client{
		// Pas de keep-alive : chaque check mesure une connexion complète (DNS+TCP+TLS).
		Transport: &http.Transport{
			Proxy:       viaProxyFunc,
			DialContext: dial,
			OnProxyConnectResponse: func(_ context.Context, _ *url.URL, _ *http.Request, res *http.Response) error {
				mu.Lock()
				if waitingConnect && !connDone.IsZero() {
					proxyTotal += time.Since(connDone)
				}
				waitingConnect = false
				took := time.Since(waitingSince)
				mu.Unlock()
				if res.StatusCode == http.StatusOK {
					emit("proxy.connect_completed", "Tunnel CONNECT établi", "proxy_status", res.StatusCode, "duration_ms", took)
				} else {
					connectRefused = true
					emit("proxy.connect_refused", "Tunnel CONNECT refusé par le proxy", "proxy_status", res.StatusCode, "duration_ms", took)
				}
				if res.StatusCode != http.StatusOK { // le message de Go (« Proxy Authentication Required ») ne dit pas que c'est le proxy
					return fmt.Errorf("proxy : %s", proxy.Explain(res.StatusCode))
				}
				return nil
			},
			TLSClientConfig:   &tls.Config{InsecureSkipVerify: m.InsecureTLS},
			DisableKeepAlives: true,
			// Un transport personnalisé désactive HTTP/2 par défaut ; les navigateurs l'utilisent, et certains sites
			// (Instagram) répondent 429 en HTTP/1.1.
			ForceAttemptHTTP2:   true,
			TLSHandshakeTimeout: m.Timeout(),
		},
	}
	if !m.FollowRedirects {
		client.CheckRedirect = func(r *http.Request, _ []*http.Request) error {
			if r.Response != nil {
				emit("http.redirect_ignored", "Redirection non suivie, comme réglé", "http_status", r.Response.StatusCode)
			}
			return http.ErrUseLastResponse
		}
	} else {
		client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("trop de redirections")
			}
			// Go retire déjà Authorization (basic, bearer) quand la redirection mène à un autre site ; l'en-tête d'un
			// identifiant de type « header » doit suivre la même règle, sinon le site surveillé pourrait l'envoyer à
			// n'importe qui. Il revient si la redirection repasse par le site d'origine.
			if a := m.Auth; a != nil && a.Kind == "header" && !sameSite(req.URL.Hostname(), via[0].URL.Hostname()) {
				req.Header.Del(a.HeaderName)
			}
			if watched && req.Response != nil {
				emit("http.redirect", "Redirection suivie", "redirect_index", len(via), "http_status", req.Response.StatusCode,
					"same_site", sameSite(req.URL.Hostname(), via[0].URL.Hostname()), "scheme", req.URL.Scheme)
			}
			return nil
		}
	}

	if watched {
		proxied := false
		if viaProxyFunc != nil {
			u, perr := proxy.For(req)
			proxied = perr == nil && u != nil
		}
		emit("http.started", "Requête HTTP lancée", "method", method, "scheme", req.URL.Scheme, "proxy", proxied,
			"timeout_ms", m.Timeout(), "follow_redirects", m.FollowRedirects, "browser_headers", m.BrowserHeaders,
			"forced_ip", m.TargetIP != "", "insecure_tls", m.InsecureTLS, "auth", m.Auth != nil, "assertions_total", assertions(m))
	}
	resp, err := client.Do(req)
	if err != nil {
		chk.TotalMs = ms(time.Since(start))
		chk.Error = cleanErr(err)
		// Requête envoyée mais aucun octet reçu : l'attente est du TTFB. Sans cela, un serveur qui ne répond
		// pas ferait disparaître le temps passé à attendre, et on ne verrait pas où ça bloque.
		mu.Lock()
		if !wroteReq.IsZero() && firstByte.IsZero() {
			ttfbTotal += time.Since(wroteReq)
		}
		// Une phase commencée mais jamais terminée (connexion qui n'aboutit pas, handshake sans réponse…) :
		// le temps écoulé depuis son début est le temps passé à attendre dans cette phase.
		at := time.Now()
		// La phase où la requête s'est arrêtée : la dernière commencée et pas terminée.
		phase := "setup"
		switch {
		case !firstByte.IsZero():
			phase = "download"
		case !wroteReq.IsZero():
			phase = "response_wait"
		case waitingConnect, connectRefused:
			phase = "proxy_connect"
		case !tlsStart.IsZero() && !tlsDone.After(tlsStart):
			phase = "tls"
			if tlsIsProxy {
				phase = "proxy_tls"
			}
		case !connStart.IsZero():
			phase = "tcp"
			if hopProxied {
				phase = "proxy"
			}
		case !dnsStart.IsZero() && !dnsDone.After(dnsStart):
			phase = "dns"
		case !connDone.IsZero():
			phase = "tls"
		case dnsFailed: // résolution finie, mais sans adresse : aucune connexion n'a commencé
			phase = "dns"
		case !dnsStart.IsZero():
			phase = "tcp"
		}
		if !firstByte.IsZero() { // réponse reçue puis abandonnée (trop de redirections, coupure…)
			dlTotal += at.Sub(firstByte)
		}
		if !dnsStart.IsZero() && !dnsDone.After(dnsStart) {
			dnsTotal += at.Sub(dnsStart)
		}
		if !connStart.IsZero() {
			connTotal += at.Sub(connStart)
		}
		if waitingConnect && !connDone.IsZero() { // le proxy n'a pas répondu à la demande CONNECT
			proxyTotal += at.Sub(connDone)
		}
		if !tlsStart.IsZero() && !tlsDone.After(tlsStart) {
			switch {
			case !tlsIsProxy:
				tlsTotal += at.Sub(tlsStart)
			case !waitingConnect: // handshake avec un proxy https, sans CONNECT (déjà compté sinon)
				proxyTotal += at.Sub(tlsStart)
			}
		}
		mu.Unlock()
		fill()
		emit("http.failed", "Requête HTTP en échec", "phase", phase, "err", err, "probe_ms", chk.TotalMs)
		return chk
	}
	defer resp.Body.Close()
	var contentType string
	if watched {
		contentType, _, _ = mime.ParseMediaType(resp.Header.Get("Content-Type"))
		emit("http.headers_received", "En-têtes de réponse reçus", "http_status", resp.StatusCode, "protocol", resp.Proto,
			"content_type", contentType, "reused", false)
	}

	// Téléchargement : on lit tout le body (plafonné) et on chronomètre
	// depuis le premier octet reçu.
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
		tr.Proto, tr.Status, tr.Headers = resp.Proto, resp.StatusCode, traceHeaders(resp.Header)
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

	mu.Lock()
	chk.StatusCode = resp.StatusCode
	chk.SizeBytes = n
	chk.TotalMs = ms(end.Sub(start))
	if !firstByte.IsZero() {
		dlTotal += end.Sub(firstByte)
	}
	mu.Unlock()
	fill()

	if copyErr != nil {
		chk.Error = "lecture du body: " + cleanErr(copyErr)
		emit("http.interrupted", "Téléchargement interrompu", "bytes_read", n, "download_ms", chk.DownloadMs, "probe_ms", chk.TotalMs,
			"err", copyErr)
		return chk
	}
	emit("http.completed", "Téléchargement terminé", "http_status", resp.StatusCode, "bytes_read", n, "truncated", truncated,
		"download_ms", chk.DownloadMs, "probe_ms", chk.TotalMs)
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

// sameSite : dest est l'hôte d'origine ou l'un de ses sous-domaines (la règle de Go pour Authorization).
func sameSite(dest, origin string) bool {
	dest, origin = strings.ToLower(dest), strings.ToLower(origin)
	return dest == origin || strings.HasSuffix(dest, "."+origin)
}

func cleanErr(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	// Go cite le serveur DNS du système dans ses erreurs (« lookup x on 127.0.0.11:53 »), même quand la question
	// est partie vers le serveur imposé par DNS_SERVER : on remet le bon.
	var dnsErr *net.DNSError
	if a := primaryDNS(); a != "" && errors.As(err, &dnsErr) && dnsErr.Server != "" {
		dnsErr.Server = a
	}
	return err.Error()
}

// inMaintenance : la réponse contient le mot de maintenance (sans tenir compte des majuscules). Mot vide : jamais.
func inMaintenance(word string, body []byte) bool {
	word = strings.ToLower(strings.TrimSpace(word))
	return word != "" && strings.Contains(strings.ToLower(string(body)), word)
}

// connDialer fabrique la connexion d'une URL, la même pour la mesure et pour l'inspection du certificat :
//   - le résolveur Go, dont la fonction Dial reçoit l'adresse du serveur DNS réellement interrogé (onServer) ;
//   - restricted : une URL d'espace (créée par un compte) ne joint que des adresses publiques, vérifié à la connexion, donc
//     aussi après une redirection ou un changement de DNS ; elle ne passe pas par le proxy, dont on ne maîtrise pas la destination ;
//   - l'IP imposée : la connexion part vers cette adresse, mais l'URL garde son nom (Host et SNI), comme curl --resolve. Seul
//     l'hôte de l'URL (urlHost) est redirigé : une redirection vers un autre site se résout normalement ;
//   - les serveurs DNS de secours (voir lookupWithFallback).
func connDialer(m model.Monitor, urlHost string, onServer func(string)) (dial func(ctx context.Context, nw, addr string) (net.Conn, error), restricted bool) {
	if onServer == nil {
		onServer = func(string) {}
	}
	resolver := &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			if a := primaryDNS(); a != "" {
				address = a
			}
			if host, _, err := net.SplitHostPort(address); err == nil {
				onServer(host)
			}
			var d net.Dialer
			return d.DialContext(ctx, network, address)
		},
	}
	dialer := &net.Dialer{Timeout: 30 * time.Second, Resolver: resolver}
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
			return dialWithFallback(ctx, dialer, servers, nw, host, port, onServer)
		}
		return dialer.DialContext(ctx, nw, addr)
	}
	return dial, restricted
}
