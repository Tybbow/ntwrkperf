package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"runtime"
	"strings"

	"monitoring/internal/db"
	"monitoring/internal/model"
	"monitoring/internal/probe"
	"monitoring/internal/version"
)

// Réglages de la page Paramètres de l'administration : serveur DNS, valeurs par défaut des URL, informations système.

// ---------- serveur DNS ----------

type dnsView struct {
	Value   string `json:"value"`   // réglage en vigueur : un serveur ou une liste séparée par des virgules (systeme, cloudflare, google, IP)
	Source  string `json:"source"`  // interface : choisi dans Paramètres ; env : DNS_SERVER du .env (ou valeur par défaut)
	Env     string `json:"env"`     // ce que dit le .env
	Address string `json:"address"` // adresse réellement interrogée, vide : résolveur de la machine
}

func (s *Server) dnsView(stored string) dnsView {
	v := probe.EffectiveDNS(stored, s.DNSEnv)
	src := "env"
	if strings.TrimSpace(stored) != "" {
		src = "interface"
	}
	if strings.TrimSpace(v) == "" {
		v = "systeme"
	}
	return dnsView{Value: v, Source: src, Env: s.DNSEnv, Address: probe.DNSAddr()}
}

// getDNS : GET /api/settings/dns.
func (s *Server) getDNS(w http.ResponseWriter, r *http.Request) {
	stored, err := s.store.DNSSetting(r.Context())
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.dnsView(stored))
}

// putDNS : PUT /api/settings/dns {value} : change le serveur DNS tout de suite (API et, à sa prochaine relecture, le
// checker). Une valeur vide revient au réglage du .env.
func (s *Server) putDNS(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Value *string `json:"value"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if in.Value == nil {
		writeErr(w, http.StatusBadRequest, "value requis")
		return
	}
	v := strings.TrimSpace(*in.Value)
	if v != "" {
		if _, err := probe.DNSServerFor(v); err != nil {
			writeErr(w, http.StatusBadRequest, "serveur DNS invalide : systeme, cloudflare, google ou l'adresse IP d'un serveur DNS, au plus 3 séparés par des virgules (le principal, puis deux de secours)")
			return
		}
	}
	if err := s.store.SetDNSSetting(r.Context(), v); err != nil {
		dbErr(w, err)
		return
	}
	addr, _ := probe.DNSServerFor(probe.EffectiveDNS(v, s.DNSEnv))
	probe.SetDNSServer(addr)
	s.getDNS(w, r)
}

// ---------- valeurs par défaut des URL ----------

// builtinDefaults : les valeurs d'origine, tant que rien n'est enregistré. Elles viennent de defaultMonitor : l'administration, les
// espaces et l'API partent des mêmes. Le site en garde une copie, qu'un test compare (ORIGINAL_DEFAULTS, web/app/utils/alertForm.ts).
func builtinDefaults() model.MonitorDefaults {
	m := defaultMonitor()
	return model.MonitorDefaults{
		IntervalSeconds: m.IntervalSeconds, TimeoutSeconds: m.TimeoutSeconds, FollowRedirects: m.FollowRedirects, MeasureScope: m.MeasureScope,
		MaxRedirects:   model.DefaultMaxRedirects,
		BrowserHeaders: m.BrowserHeaders, AlertEnabled: m.AlertEnabled, AlertSlow: m.AlertSlow, FailureThreshold: m.FailureThreshold,
	}
}

func validateDefaults(d *model.MonitorDefaults) error {
	if d.IntervalSeconds < 5 || d.IntervalSeconds > 86400 {
		return errors.New("interval_seconds doit être entre 5 et 86400 (un jour)")
	}
	if d.TimeoutSeconds < 1 || d.TimeoutSeconds > 300 {
		return errors.New("timeout_seconds doit être entre 1 et 300")
	}
	if !model.ValidMeasureScope(d.MeasureScope) {
		return errMeasureScope
	}
	if d.MaxRedirects < 1 || d.MaxRedirects > model.TopMaxRedirects {
		return fmt.Errorf("max_redirects doit être entre 1 et %d", model.TopMaxRedirects)
	}
	return validateAlert(&model.AlertSettings{
		AlertEnabled: d.AlertEnabled, AlertSlow: d.AlertSlow, FailureThreshold: d.FailureThreshold, MaxDNSMs: d.MaxDNSMs, MaxConnectMs: d.MaxConnectMs,
		MaxTLSMs: d.MaxTLSMs, MaxTTFBMs: d.MaxTTFBMs, MaxDownloadMs: d.MaxDownloadMs, MaxTotalMs: d.MaxTotalMs,
	})
}

type defaultsView struct {
	model.MonitorDefaults
	Stored bool `json:"stored"` // faux : valeurs d'origine, rien n'a été enregistré
}

func defaultsOf(d model.MonitorDefaults, found bool) defaultsView {
	if !found {
		d = builtinDefaults()
	}
	return defaultsView{MonitorDefaults: d, Stored: found}
}

// getDefaults : GET /api/settings/defaults.
func (s *Server) getDefaults(w http.ResponseWriter, r *http.Request) {
	d, found, err := s.store.MonitorDefaults(r.Context())
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, defaultsOf(d, found))
}

// putDefaults : PUT /api/settings/defaults : enregistre les valeurs proposées à l'ajout d'une URL, et le nombre maximal de redirections.
// Un champ absent prend sa valeur d'origine, sauf les trois champs des redirections, qui gardent la valeur enregistrée : un programme
// écrit avant eux, ou quand le suivi était désactivé d'origine, ne doit pas les changer sans le savoir.
func (s *Server) putDefaults(w http.ResponseWriter, r *http.Request) {
	old, found, err := s.store.MonitorDefaults(r.Context())
	if err != nil {
		dbErr(w, err)
		return
	}
	d := builtinDefaults()
	if found {
		d.FollowRedirects, d.MeasureScope, d.MaxRedirects = old.FollowRedirects, old.MeasureScope, old.MaxRedirects
	}
	if !decodeBody(w, r, &d) {
		return
	}
	if err := validateDefaults(&d); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.SetMonitorDefaults(r.Context(), d); err != nil {
		dbErr(w, err)
		return
	}
	probe.SetMaxRedirects(d.MaxRedirects) // les contrôles demandés à l'API ; le service de collecte relit la base
	s.getDefaults(w, r)
}

// deleteDefaults : DELETE /api/settings/defaults : revient aux valeurs d'origine.
func (s *Server) deleteDefaults(w http.ResponseWriter, r *http.Request) {
	if err := s.store.ResetMonitorDefaults(r.Context()); err != nil {
		dbErr(w, err)
		return
	}
	probe.SetMaxRedirects(model.DefaultMaxRedirects)
	s.getDefaults(w, r)
}

// newMonitorBase : le monitor de départ d'un ajout ou d'un test : les valeurs enregistrées, sinon celles d'origine. Un champ présent dans
// la requête les remplace, même à false ou à zéro.
func (s *Server) newMonitorBase(r *http.Request) (model.Monitor, error) {
	m := defaultMonitor()
	d, found, err := s.store.MonitorDefaults(r.Context())
	if err != nil || !found {
		return m, err
	}
	m.IntervalSeconds, m.TimeoutSeconds = d.IntervalSeconds, d.TimeoutSeconds
	m.FollowRedirects, m.MeasureScope, m.BrowserHeaders = d.FollowRedirects, d.MeasureScope, d.BrowserHeaders
	m.AlertEnabled, m.AlertSlow, m.FailureThreshold = d.AlertEnabled, d.AlertSlow, d.FailureThreshold
	m.MaxDNSMs, m.MaxConnectMs, m.MaxTLSMs = d.MaxDNSMs, d.MaxConnectMs, d.MaxTLSMs
	m.MaxTTFBMs, m.MaxDownloadMs, m.MaxTotalMs = d.MaxTTFBMs, d.MaxDownloadMs, d.MaxTotalMs
	return m, nil
}

// ---------- informations système ----------

type systemInfo struct {
	Version        string        `json:"version"`
	GoVersion      string        `json:"go_version"`
	SecretsKey     bool          `json:"secrets_key"` // SECRETS_KEY valide : les identifiants peuvent être chiffrés
	MailConfigured bool          `json:"mail_configured"`
	Accounts       bool          `json:"accounts"` // PASSWORD_PEPPER valide : les comptes sont activés
	Checker        *db.Heartbeat `json:"checker"`  // dernier battement du checker, null s'il n'a jamais battu
}

// systemInfo : GET /api/admin/system.
func (s *Server) systemInfo(w http.ResponseWriter, r *http.Request) {
	hb, err := s.store.LastHeartbeat(r.Context())
	if err != nil {
		dbErr(w, err)
		return
	}
	if hb != nil {
		hb.Telemetry = nil // le détail est dans GET /api/admin/platform : cette réponse garde sa forme d'avant
	}
	writeJSON(w, http.StatusOK, systemInfo{
		Version: version.Version, GoVersion: runtime.Version(),
		SecretsKey: s.store.Secrets != nil, MailConfigured: s.mailCfg(r.Context()).Configured(), Accounts: s.hasher != nil, Checker: hb,
	})
}

// adminTables : GET /api/admin/tables : la taille de chaque table de la base.
func (s *Server) adminTables(w http.ResponseWriter, r *http.Request) {
	t, err := s.store.TableSizes(r.Context())
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}
