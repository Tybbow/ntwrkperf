package probe

// Les étapes d'une mesure : une par requête du parcours, la première puis une par redirection suivie. Un enregistreur placé devant
// le transport ouvre une étape quand le client HTTP envoie une requête, et la finit à l'instant où la suivante commence.
//
// Chaque étape a son propre suivi. Les rappels de httptrace ne font que dater des débuts et des fins : les durées, l'état des phases
// et l'endroit d'une panne en sont tirés une fois l'étape finie (voir recorder.finish). Un événement qui arrive après la fin de son
// étape ne compte plus : le transport de Go continue d'ouvrir une connexion après le délai maximum, et peut signaler la fin d'un
// envoi quand la réponse est déjà lue. Les bornes de chaque phase et les limites de httptrace sont dans docs/mesure.md.

import (
	"cmp"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/textproto"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"monitoring/internal/model"
	"monitoring/internal/netguard"
	"monitoring/internal/proxy"
)

// interval : une phase, de son début à sa fin. Une étape peut avoir plusieurs fois la même : un serveur DNS de secours, une adresse
// injoignable puis une autre.
type interval struct {
	phase      model.Phase
	begin, end time.Time // end nul : en cours
	err        error
	cut        bool // encore en cours quand l'étape a fini
}

// hop : une étape.
type hop struct {
	n       int
	method  string
	url     *url.URL
	begin   time.Time
	emit    emitFunc
	watched bool
	detail  bool // garder de quoi décrire l'étape (voir Step)

	mu        sync.Mutex
	end       time.Time  // non nul : l'étape est finie, plus rien ne la change
	intervals []interval // dans l'ordre où les phases ont commencé

	// La connexion. Avec plusieurs adresses (IPv6 et IPv4), Go lance des tentatives qui se chevauchent : la phase va de la première à
	// celle qui réussit, une seule fois, et la fin des autres ne compte pas.
	dialing   int
	connected bool
	secured   bool      // négociation TLS avec le site réussie
	refused   bool      // le site a présenté un certificat que la vérification a refusé (cert)
	ready     time.Time // connexion prête à servir
	reused    bool
	ip        string // adresse jointe : celle du proxy s'il y en a un
	dnsServer string

	// Le proxy. Sa phase va de la fin de la connexion TCP à la fin des en-têtes de sa réponse à la demande CONNECT : négociation TLS
	// avec lui s'il est en https, envoi de la demande, travail du proxy (qui résout le nom et joint le site), réponse. Pour une
	// adresse en http, il n'y a pas de CONNECT : il ne reste que la négociation TLS avec un proxy en https.
	proxied, proxyTLS bool
	proxyNext         bool // la prochaine négociation TLS est celle du proxy
	withProxy         bool // la négociation en cours est celle du proxy
	shake, asked      time.Time
	proxyShake        time.Duration // part de la phase : négociation TLS avec le proxy
	proxyAnswer       time.Duration // part de la phase : réponse à la demande CONNECT

	// L'envoi et la réponse. Ces instants viennent de deux goroutines de Go : leur ordre se lit dans les dates, pas dans l'ordre des
	// appels.
	wrote, first time.Time // requête envoyée ; premier octet de la réponse
	read         time.Time // corps lu, ou fermé après une redirection
	ttfbUnknown  bool      // la réponse a commencé avant la fin de l'envoi

	status        int
	proto         string
	location      string
	header        http.Header
	informational []int
	answers       int
	cert          *model.CertInfo
	tlsVersion    string
}

type hopKey struct{}

// hopOf : l'étape à laquelle appartient un contexte. Le transport le transmet à ses connexions, même quand elles lui survivent.
func hopOf(ctx context.Context) *hop { h, _ := ctx.Value(hopKey{}).(*hop); return h }

// recorder : les étapes d'une mesure. Il ne change rien aux requêtes et n'en ajoute aucune.
type recorder struct {
	base    http.RoundTripper
	start   time.Time
	emit    emitFunc
	watched bool
	detail  bool
	hops    []*hop // rempli par client.Do, dans une seule goroutine
	ignored bool   // la réponse demandait une redirection, l'URL ne les suit pas
}

func (r *recorder) last() *hop {
	if len(r.hops) == 0 {
		return nil
	}
	return r.hops[len(r.hops)-1]
}

// RoundTrip ouvre une étape et finit la précédente au même instant : aucun temps ne se perd entre les deux.
func (r *recorder) RoundTrip(req *http.Request) (*http.Response, error) {
	now := time.Now()
	h := &hop{n: len(r.hops) + 1, method: req.Method, url: req.URL, begin: now, emit: r.emit, watched: r.watched, detail: r.detail}
	if prev := r.last(); prev != nil {
		prev.seal(now)
		r.report(prev, nil)
	} else {
		h.begin = r.start // la préparation de la première requête en fait partie
	}
	r.hops = append(r.hops, h)
	ctx := context.WithValue(req.Context(), hopKey{}, h)
	resp, err := r.base.RoundTrip(req.WithContext(httptrace.WithClientTrace(ctx, h.trace())))
	if err != nil {
		return resp, err
	}
	h.mu.Lock()
	h.status, h.proto = resp.StatusCode, resp.Proto
	if h.detail {
		h.location, h.header = resp.Header.Get("Location"), resp.Header
	}
	h.mu.Unlock()
	resp.Body = &hopBody{resp.Body, h}
	return resp, nil
}

// hopBody date la fermeture d'une réponse. Le client HTTP lit et ferme celle d'une redirection avant de la suivre : c'est la fin de
// son téléchargement.
type hopBody struct {
	io.ReadCloser
	h *hop
}

func (b *hopBody) Close() error {
	err := b.ReadCloser.Close()
	b.h.note(func(now time.Time) { b.h.read = now })
	return err
}

// note exécute f avec l'heure de l'événement, sauf si l'étape est finie : elle rend alors false et rien ne change.
func (h *hop) note(f func(now time.Time)) bool {
	now := time.Now()
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.end.IsZero() {
		return false
	}
	f(now)
	return true
}

func (h *hop) say(name, msg string, args ...any) {
	if h.watched {
		h.emit(name, msg, append(args, "step", h.n)...)
	}
}

func (h *hop) open(p model.Phase, at time.Time) {
	h.intervals = append(h.intervals, interval{phase: p, begin: at})
}

// close finit la phase en cours et rend sa durée ; ok est faux si elle ne l'était pas.
func (h *hop) close(p model.Phase, at time.Time, err error) (took time.Duration, ok bool) {
	for i := len(h.intervals) - 1; i >= 0; i-- {
		if v := &h.intervals[i]; v.phase == p && v.end.IsZero() {
			v.end, v.err = at, err
			return at.Sub(v.begin), true
		}
	}
	return 0, false
}

// trace : le suivi de cette étape.
func (h *hop) trace() *httptrace.ClientTrace {
	t := &httptrace.ClientTrace{
		// Appelé une seconde fois dans la même étape quand un serveur HTTP/2 refuse une requête avant de la traiter : Go rouvre une
		// connexion et la renvoie. L'attente de la première n'est pas celle de la réponse reçue.
		GetConn: func(string) {
			h.note(func(time.Time) {
				h.dialing, h.connected, h.secured, h.proxyNext = 0, false, false, false
				h.ready, h.wrote, h.first = time.Time{}, time.Time{}, time.Time{}
			})
		},
		DNSStart: func(httptrace.DNSStartInfo) {
			if h.note(func(now time.Time) { h.open(model.PhaseDNS, now) }) {
				h.say("dns.started", "Résolution DNS lancée")
			}
		},
		DNSDone: func(i httptrace.DNSDoneInfo) {
			var took time.Duration
			if !h.note(func(now time.Time) { took, _ = h.close(model.PhaseDNS, now, i.Err) }) || !h.watched {
				return
			}
			if i.Err != nil {
				h.say("dns.failed", "Résolution DNS en échec", "duration_ms", took, "err", i.Err)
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
			h.say("dns.completed", "Résolution DNS terminée", "duration_ms", took, "answer_count", len(i.Addrs), "family", fam)
		},
		ConnectStart: func(_, addr string) {
			first := false
			h.note(func(now time.Time) {
				if h.connected {
					return
				}
				if first = h.dialing == 0; first {
					h.open(model.PhaseConnect, now)
				}
				h.dialing++
			})
			switch {
			case !first:
			case h.proxied:
				h.say("proxy.dial_started", "Connexion au proxy lancée", "family", family(addr))
			default:
				h.say("tcp.started", "Connexion TCP lancée", "family", family(addr))
			}
		},
		ConnectDone: func(_, addr string, err error) {
			var (
				took        time.Duration
				ended, asks bool
				barred      = errors.Is(err, netguard.ErrInternal) // adresse écartée par ntwrkperf : aucune connexion n'a été tentée
			)
			h.note(func(now time.Time) {
				if h.connected {
					return
				}
				h.dialing = max(h.dialing-1, 0)
				if err != nil && h.dialing > 0 {
					return // une autre adresse est encore à l'essai
				}
				if took, ended = h.close(model.PhaseConnect, now, err); ended && barred {
					h.intervals = h.intervals[:len(h.intervals)-1]
				}
				if err != nil {
					return
				}
				h.connected, h.proxyNext = true, h.proxied && h.proxyTLS
				if host, _, e := net.SplitHostPort(addr); e == nil {
					h.ip = host
				}
				if h.proxied && h.url.Scheme == "https" { // la suite est la réponse du proxy à la demande CONNECT
					h.open(model.PhaseProxy, now)
					if asks = !h.proxyNext; asks {
						h.asked = now
					}
				}
			})
			if !ended {
				return
			}
			args := []any{"duration_ms", took, "family", family(addr)}
			switch {
			case barred:
				h.say("tcp.barred", "Connexion non tentée : adresse interne ou réservée", "family", family(addr), "err", err)
			case err != nil && h.proxied:
				h.say("proxy.failed", "Connexion au proxy en échec", append(args, "err", err)...)
			case err != nil:
				h.say("tcp.failed", "Connexion TCP en échec", append(args, "err", err)...)
			case h.proxied:
				h.say("proxy.connected", "Connexion au proxy établie", args...)
			default:
				h.say("tcp.connected", "Connexion TCP établie", args...)
			}
			if asks {
				h.say("proxy.connect_started", "Demande de tunnel envoyée au proxy")
			}
		},
		TLSHandshakeStart: func() {
			toProxy := false
			if !h.note(func(now time.Time) {
				toProxy, h.proxyNext = h.proxyNext, false
				h.withProxy, h.shake = toProxy, now
				switch {
				case !toProxy:
					h.open(model.PhaseTLS, now)
				case h.url.Scheme != "https": // sans demande CONNECT, la négociation est toute la phase
					h.open(model.PhaseProxy, now)
				}
			}) {
				return
			}
			if toProxy {
				h.say("proxy.tls_started", "Négociation TLS avec le proxy lancée")
			} else {
				h.say("tls.started", "Négociation TLS avec la cible lancée")
			}
		},
		TLSHandshakeDone: func(cs tls.ConnectionState, err error) {
			var (
				took          time.Duration
				toProxy, asks bool
			)
			if !h.note(func(now time.Time) {
				took, toProxy = now.Sub(h.shake), h.withProxy
				if !toProxy {
					h.close(model.PhaseTLS, now, err)
					var refused *tls.CertificateVerificationError
					if h.secured = err == nil; h.secured && len(cs.PeerCertificates) > 0 {
						ci := certInfo(cs.PeerCertificates[0])
						h.cert, h.tlsVersion = &ci, tls.VersionName(cs.Version)
					} else if errors.As(err, &refused) && len(refused.UnverifiedCertificates) > 0 { // présenté, mais refusé
						ci := certInfo(refused.UnverifiedCertificates[0])
						h.cert, h.refused = &ci, true
					}
					return
				}
				h.proxyShake = took
				if err != nil || h.url.Scheme != "https" {
					h.close(model.PhaseProxy, now, err)
				} else {
					h.asked, asks = now, true
				}
			}) || !h.watched {
				return
			}
			done, failed, msg, ko := "tls.completed", "tls.failed", "Négociation TLS avec la cible terminée", "Négociation TLS avec la cible en échec"
			if toProxy {
				done, failed, msg, ko = "proxy.tls_completed", "proxy.tls_failed", "Négociation TLS avec le proxy terminée", "Négociation TLS avec le proxy en échec"
			}
			if err != nil {
				h.say(failed, ko, "duration_ms", took, "err", err)
				return
			}
			h.say(done, msg, "duration_ms", took, "tls_version", strings.TrimPrefix(tls.VersionName(cs.Version), "TLS "))
			if asks {
				h.say("proxy.connect_started", "Demande de tunnel envoyée au proxy")
			}
		},
		GotConn: func(i httptrace.GotConnInfo) {
			h.note(func(now time.Time) {
				h.ready, h.reused = now, i.Reused
				if host, _, err := net.SplitHostPort(i.Conn.RemoteAddr().String()); err == nil {
					h.ip = host
				}
			})
		},
		// La fin de l'envoi vaut remise de la requête au système, pas sa réception par le serveur.
		WroteRequest: func(i httptrace.WroteRequestInfo) {
			if !h.note(func(now time.Time) {
				if i.Err == nil {
					h.wrote = now
				}
			}) {
				return
			}
			if i.Err != nil {
				h.say("http.send_failed", "Envoi de la requête en échec", "err", i.Err)
			} else {
				h.say("http.request_sent", "Requête envoyée")
			}
		},
		// Le premier octet peut être celui d'une réponse intermédiaire (100, 102, 103) : c'est aussi la fin du TTFB.
		GotFirstResponseByte: func() {
			var wait time.Duration
			known := false
			if !h.note(func(now time.Time) {
				h.first = now
				if known = !h.wrote.IsZero() && !now.Before(h.wrote); known {
					wait = now.Sub(h.wrote)
				}
			}) {
				return
			}
			if known {
				h.say("http.first_byte", "Premier octet de la réponse reçu", "ttfb_ms", wait)
			} else {
				h.say("http.first_byte", "Premier octet de la réponse reçu avant la fin de l'envoi")
			}
		},
	}
	if h.detail {
		// Posé seulement pour décrire l'étape : Go laisse alors à l'appelant le soin de limiter le nombre de ces réponses.
		t.Got1xxResponse = func(code int, _ textproto.MIMEHeader) error {
			h.note(func(time.Time) {
				if h.answers++; len(h.informational) < 20 {
					h.informational = append(h.informational, code)
				}
			})
			if h.answers > 1000 {
				return errors.New("trop de réponses intermédiaires")
			}
			return nil
		}
	}
	return t
}

// tunnel : la réponse du proxy à la demande CONNECT.
func (h *hop) tunnel(status int) error {
	var err error
	if status != http.StatusOK { // le message de Go (« Proxy Authentication Required ») ne dit pas que c'est le proxy
		err = fmt.Errorf("proxy : %s", proxy.Explain(status))
	}
	if !h.note(func(now time.Time) {
		h.proxyAnswer = now.Sub(h.asked)
		h.close(model.PhaseProxy, now, err)
	}) {
		return err
	}
	if err == nil {
		h.say("proxy.connect_completed", "Tunnel CONNECT établi", "proxy_status", status, "duration_ms", h.proxyAnswer)
	} else {
		h.say("proxy.connect_refused", "Tunnel CONNECT refusé par le proxy", "proxy_status", status, "duration_ms", h.proxyAnswer)
	}
	return err
}

// seal finit l'étape : ses phases en cours sont coupées là, et ce qui arrive ensuite est ignoré.
func (h *hop) seal(now time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.end.IsZero() {
		return
	}
	h.end = now
	if h.ttfbUnknown = !h.first.IsZero() && (h.wrote.IsZero() || h.first.Before(h.wrote)); !h.ttfbUnknown && !h.wrote.IsZero() {
		h.open(model.PhaseTTFB, h.wrote)
		if !h.first.IsZero() {
			h.close(model.PhaseTTFB, h.first, nil)
		}
	}
	if !h.first.IsZero() {
		h.open(model.PhaseDownload, h.first)
		if !h.read.IsZero() {
			h.close(model.PhaseDownload, h.read, nil)
		}
	}
	for i := range h.intervals {
		if v := &h.intervals[i]; v.end.IsZero() {
			v.end, v.cut = now, true
		}
	}
}

// stop : où une étape finie s'est arrêtée sur err, d'après ses événements. La phase qui était en cours ; sinon la dernière, si elle a
// fini sur une erreur ; sinon ce qui devait suivre le dernier événement. Une destination interdite n'est la faute d'aucune phase.
func (h *hop) stop(err error) model.Phase {
	if errors.Is(err, netguard.ErrInternal) {
		return model.PhaseSetup
	}
	n := len(h.intervals)
	for i := n - 1; i >= 0; i-- {
		if h.intervals[i].cut {
			return h.intervals[i].phase
		}
	}
	switch {
	case n > 0 && h.intervals[n-1].err != nil:
		return h.intervals[n-1].phase
	case !h.read.IsZero():
		return model.PhaseRedirect
	case !h.ready.IsZero(), h.secured, h.connected && h.url.Scheme == "http" && !h.proxyNext:
		return model.PhaseSend
	case n > 0: // un nom résolu, mais sans adresse utilisable
		return h.intervals[n-1].phase
	}
	return model.PhaseSetup
}

// us : un instant, en microsecondes depuis le départ de la mesure. Toutes les durées sont des différences de ces instants : la somme
// des étapes fait exactement le total, et le temps hors phase est exactement ce qui manque à la somme des phases.
func (r *recorder) us(t time.Time) int64 { return t.Sub(r.start).Microseconds() }

func fromUS(v int64) float64 { return float64(v) / 1000 }

// spent : la durée d'une étape finie, celle de chaque phase, et le temps que deux phases ont compté toutes les deux. Ce
// chevauchement se calcule à part, d'après les bornes : un temps hors phase positif ne prouve pas à lui seul qu'il n'y en a pas.
func (r *recorder) spent(h *hop) (total int64, phases [6]int64, overlap int64) {
	list := slices.Clone(h.intervals)
	slices.SortStableFunc(list, func(a, b interval) int { return a.begin.Compare(b.begin) })
	covered := r.us(h.begin)
	for _, v := range list {
		from, to := r.us(v.begin), r.us(v.end)
		phases[v.phase-1] += to - from
		overlap += max(0, min(to, covered)-from)
		covered = max(covered, to)
	}
	return r.us(h.end) - r.us(h.begin), phases, overlap
}

func residual(total int64, phases [6]int64) int64 {
	for _, d := range phases {
		total -= d
	}
	return total
}

// report écrit la fin d'une étape dans le journal.
func (r *recorder) report(h *hop, err error) {
	if !r.watched {
		return
	}
	total, phases, overlap := r.spent(h)
	args := []any{"duration_ms", fromUS(total), "residual_ms", fromUS(residual(total, phases)), "overlap_ms", fromUS(overlap)}
	if h.status != 0 {
		args = append(args, "http_status", h.status)
	}
	if d, ok := h.sending(); ok {
		args = append(args, "send_ms", d)
	}
	if err != nil {
		h.say("http.step_failed", "Étape interrompue", append(args, "phase", h.stop(err).String())...)
		return
	}
	h.say("http.step_completed", "Étape terminée", args...)
}

// sending : le temps d'envoi de la requête, corps compris. Aucune phase ne le compte : il fait partie du temps hors phase.
func (h *hop) sending() (time.Duration, bool) {
	if h.ready.IsZero() || h.wrote.IsZero() {
		return 0, false
	}
	return h.wrote.Sub(h.ready), true
}

// finish clôt la mesure à l'instant end et remplit chk selon son périmètre. err : ce qui l'a arrêtée ; nil si la réponse a été lue
// jusqu'au bout.
func (r *recorder) finish(ctx context.Context, chk *model.Check, end time.Time, err error) {
	var (
		rep       model.PhaseReport
		phases    [6]int64
		redirects = max(len(r.hops)-1, 0)
		last      = r.last()
	)
	chk.Redirects = &redirects
	rep.RedirectIgnored = r.ignored
	if err != nil {
		rep.Stop = model.PhaseSetup
	}
	if last != nil {
		if err == nil {
			last.note(func(time.Time) { last.read = end })
		}
		last.seal(end)
		r.report(last, err)
		if err != nil {
			rep.Stop = last.stop(err)
		}
		in, from := r.hops, r.start // le parcours complet
		if redirects > 0 {
			d := fromUS(r.us(last.begin))
			chk.RedirectMs = &d
			if chk.Scope == model.ScopeFinal {
				in, from = r.hops[redirects:], last.begin
			}
		}
		chk.TotalMs = fromUS(r.us(end) - r.us(from))
		for _, h := range in {
			_, own, _ := r.spent(h)
			for i, d := range own {
				phases[i] += d
			}
			for _, v := range h.intervals {
				rep.Run(v.phase)
			}
			rep.TTFBUnavailable = rep.TTFBUnavailable || h.ttfbUnknown
			chk.ViaProxy = chk.ViaProxy || h.proxied
		}
		chk.IP, chk.DNSServer = last.ip, last.dnsServer
		for _, h := range r.hops { // le dernier site joint en https
			if h.cert != nil && h.secured {
				chk.TLSExpiry = &h.cert.NotAfter
			}
		}
		chk.Certs = r.certs()
	}
	rep.Interrupted = rep.Stop != model.PhaseNone && rep.Stop != model.PhaseRedirect && stopped(ctx, err)
	if set, ok := rep.Encode(); ok {
		chk.PhaseSet = &set
	}
	chk.DNSMs, chk.ConnectMs, chk.ProxyMs = fromUS(phases[0]), fromUS(phases[1]), fromUS(phases[2])
	chk.TLSMs, chk.TTFBMs, chk.DownloadMs = fromUS(phases[3]), fromUS(phases[4]), fromUS(phases[5])
	chk.Describe()
}

// certs : le certificat de chaque destination https du parcours, dans l'ordre. Une destination rencontrée deux fois ne compte qu'une
// fois, avec son dernier certificat.
func (r *recorder) certs() []model.DestCert {
	var out []model.DestCert
	for i, h := range r.hops {
		if h.cert == nil {
			continue
		}
		c := model.DestCert{Step: i + 1, Host: strings.ToLower(h.url.Hostname()), Port: cmp.Or(h.url.Port(), "443"),
			Issuer: h.cert.IssuerName(), NotAfter: h.cert.NotAfter, SHA256: h.cert.SHA256, Refused: h.refused}
		if at := slices.IndexFunc(out, func(o model.DestCert) bool { return o.Host == c.Host && o.Port == c.Port }); at >= 0 {
			c.Step = out[at].Step
			out[at] = c
			continue
		}
		out = append(out, c)
	}
	return out
}

// stopped : la mesure a été arrêtée par son délai maximum, ou abandonnée, et non par une réponse du réseau ou du serveur.
func stopped(ctx context.Context, err error) bool {
	return ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled)
}
