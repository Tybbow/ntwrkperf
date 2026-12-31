package probe

import (
	"net"
	"net/http"
	"strings"

	"monitoring/internal/model"
	"monitoring/internal/redact"
)

// Step : une étape du parcours, pour le test d'une URL (voir Inspect) : ce qui a été observé pendant la mesure, sans requête de plus.
// Adresses, en-têtes et erreur sont masqués comme partout ailleurs.
type Step struct {
	Step       int    `json:"step"` // 1 : la première requête
	Method     string `json:"method"`
	URL        string `json:"url"`
	StatusCode int    `json:"status_code"`        // 0 : aucune réponse
	Location   string `json:"location,omitempty"` // la destination que la réponse demande, telle qu'elle l'écrit
	Proto      string `json:"proto,omitempty"`
	IP         string `json:"ip,omitempty"` // l'adresse jointe : celle du proxy s'il y en a un
	DNSServer  string `json:"dns_server,omitempty"`
	ViaProxy   bool   `json:"via_proxy,omitempty"`

	DNSMs      float64 `json:"dns_ms"`
	ConnectMs  float64 `json:"connect_ms"`
	ProxyMs    float64 `json:"proxy_ms,omitempty"`
	TLSMs      float64 `json:"tls_ms"`
	TTFBMs     float64 `json:"ttfb_ms"`
	DownloadMs float64 `json:"download_ms"`
	TotalMs    float64 `json:"total_ms"`
	ResidualMs float64 `json:"residual_ms"` // total_ms moins la somme des phases ; négatif : un temps compté deux fois

	// Des parts d'une durée déjà donnée : elles ne s'ajoutent à rien.
	SendMs         *float64 `json:"send_ms,omitempty"`          // envoi de la requête, compris dans residual_ms
	ProxyTLSMs     *float64 `json:"proxy_tls_ms,omitempty"`     // négociation TLS avec le proxy, comprise dans proxy_ms
	ProxyConnectMs *float64 `json:"proxy_connect_ms,omitempty"` // réponse à la demande CONNECT, comprise dans proxy_ms

	PhaseStates   map[string]model.PhaseState `json:"phase_states,omitempty"`  // voir model.CheckDetail
	SkipReasons   map[string]string           `json:"skip_reasons,omitempty"`  // pourquoi une phase n'a pas eu lieu (voir skipReason)
	FailedPhase   string                      `json:"failed_phase,omitempty"`  // la mesure s'est arrêtée dans cette étape, ici
	Error         string                      `json:"error,omitempty"`         // et pour cette raison
	Informational []int                       `json:"informational,omitempty"` // codes des réponses intermédiaires (1xx) ; la première arrête le TTFB
	TLSVersion    string                      `json:"tls_version,omitempty"`
	Cert          *model.CertInfo             `json:"cert,omitempty"` // le certificat du site
	Headers       []Header                    `json:"headers,omitempty"`
}

// Raisons d'une phase non exécutée.
const (
	skipAddress    = "address"        // l'adresse est écrite en chiffres : rien à résoudre
	skipForcedIP   = "forced_ip"      // l'IP est imposée dans les réglages de l'URL
	skipProxyDNS   = "proxy_resolves" // c'est le proxy qui résout le nom du site
	skipPlainHTTP  = "plain_http"     // adresse en http : ni TLS avec le site, ni demande CONNECT
	skipReused     = "reused"         // la connexion d'une requête précédente a servi de nouveau
	skipNotReached = "not_reached"    // la requête s'est arrêtée avant
)

// Les en-têtes d'une étape : bien assez pour comprendre une réponse, et une taille bornée pour onze étapes.
const (
	stepHeaders     = 60
	stepHeaderBytes = 500
)

// steps décrit les étapes d'une mesure finie.
func (r *recorder) steps(chk model.Check, m model.Monitor) []Step {
	out := make([]Step, 0, len(r.hops))
	for i, h := range r.hops {
		total, phases, _ := r.spent(h)
		s := Step{Step: h.n, Method: h.method, URL: redact.URL(h.url.String()), StatusCode: h.status, Proto: h.proto, IP: h.ip,
			DNSServer: h.dnsServer, ViaProxy: h.proxied, DNSMs: fromUS(phases[0]), ConnectMs: fromUS(phases[1]), ProxyMs: fromUS(phases[2]),
			TLSMs: fromUS(phases[3]), TTFBMs: fromUS(phases[4]), DownloadMs: fromUS(phases[5]), TotalMs: fromUS(total),
			ResidualMs: fromUS(residual(total, phases)), Informational: h.informational, TLSVersion: h.tlsVersion, Cert: h.cert,
			Headers: shortHeaders(h.header)}
		if h.location != "" {
			s.Location = redact.Header("Location", h.location)
		}
		part := func(ms float64, known bool) *float64 {
			if !known {
				return nil
			}
			return &ms
		}
		send, sent := h.sending()
		s.SendMs = part(fromUS(send.Microseconds()), sent)
		s.ProxyTLSMs = part(fromUS(h.proxyShake.Microseconds()), h.proxyShake > 0)
		s.ProxyConnectMs = part(fromUS(h.proxyAnswer.Microseconds()), h.proxyAnswer > 0)

		rep := model.PhaseReport{TTFBUnavailable: h.ttfbUnknown}
		for _, v := range h.intervals {
			rep.Run(v.phase)
		}
		if whole, ok := chk.Phases(); ok && whole.Stop != model.PhaseNone && i == len(r.hops)-1 {
			rep.Stop, rep.Interrupted = whole.Stop, whole.Interrupted
			s.FailedPhase, s.Error = rep.Stop.String(), chk.Error
		}
		s.PhaseStates = rep.States(h.proxied)
		for _, p := range model.TimedPhases {
			if s.PhaseStates[p.String()] != model.StateSkipped {
				continue
			}
			if s.SkipReasons == nil {
				s.SkipReasons = map[string]string{}
			}
			s.SkipReasons[p.String()] = h.skipReason(p, m.TargetIP != "" && strings.EqualFold(h.url.Hostname(), r.hops[0].url.Hostname()))
		}
		out = append(out, s)
	}
	return out
}

// skipReason : pourquoi cette phase n'a pas eu lieu. forced : l'IP du site est imposée.
func (h *hop) skipReason(p model.Phase, forced bool) string {
	switch {
	case p == model.PhaseTLS && h.url.Scheme != "https", p == model.PhaseProxy && h.url.Scheme != "https":
		return skipPlainHTTP
	case h.reused && p < model.PhaseTTFB:
		return skipReused
	case p != model.PhaseDNS || len(h.intervals) == 0: // arrêtée avant même d'ouvrir une connexion
		return skipNotReached
	case forced:
		return skipForcedIP
	case h.proxied:
		return skipProxyDNS
	case net.ParseIP(h.url.Hostname()) != nil:
		return skipAddress
	}
	return skipNotReached
}

// shortHeaders : les en-têtes d'une réponse, en nombre et en longueur bornés.
func shortHeaders(h http.Header) []Header {
	list := headerList(h)
	if len(list) > stepHeaders {
		list = list[:stepHeaders]
	}
	for i, x := range list {
		if r := []rune(x.Value); len(r) > stepHeaderBytes {
			list[i].Value = string(r[:stepHeaderBytes]) + "…"
		}
	}
	return list
}
