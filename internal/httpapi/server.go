// Package httpapi expose l'API REST JSON (protégée par une clé dans X-API-Key).
package httpapi

import (
	"bytes"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"monitoring/internal/auth"
	"monitoring/internal/db"
	"monitoring/internal/logging"
	"monitoring/internal/mail"
	"monitoring/internal/model"
)

type Server struct {
	store      *db.Store
	apiKey     string
	corsOrigin string
	hasher     *auth.Hasher // nil : PASSWORD_PEPPER n'est pas réglée, les comptes ne sont pas activés
	mailEnv    mail.Config  // réglages du .env : repli tant que rien n'est enregistré dans l'administration
	DNSEnv     string       // DNS_SERVER du .env : le réglage de repli quand rien n'est choisi dans Paramètres
	budget     mailBudget
	Logs       *logging.Controller // les journaux de l'API (nil dans les tests)

	regMu sync.Mutex
	regs  []time.Time // inscriptions récentes (plafond par heure)
	oidc  oidcRuntime

	inviteMu sync.Mutex
	invites  map[model.ID][]time.Time // invitations récentes de chaque espace (plafond par jour)

	modeMu      sync.Mutex
	modeAt      time.Time // dernière lecture du mode du site
	modePrivate bool      // le site est-il en mode privé (relu au plus toutes les 3 secondes)
	modeKnown   bool      // le mode a été lu au moins une fois

	review reviewState // abonnements par mail suspendus (voir subscriber_review.go)

	pollMu   sync.Mutex
	lastPoll map[model.ID]time.Time // dernier « Interroger maintenant » de chaque URL

	probeMu   sync.Mutex
	lastProbe map[model.ID]time.Time // dernier « Tester sans enregistrer » de chaque compte ordinaire

	tel *apiTelemetry // autosurveillance (voir telemetry.go)
}

// SetHasher active les comptes : il fabrique et vérifie les empreintes de mots de passe (variable PASSWORD_PEPPER).
func (s *Server) SetHasher(h *auth.Hasher) { s.hasher = h }

func New(store *db.Store, apiKey, corsOrigin string, mailCfg mail.Config) *Server {
	return &Server{store: store, apiKey: apiKey, corsOrigin: corsOrigin, mailEnv: mailCfg, tel: newAPITelemetry()}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		if err := s.store.DB.PingContext(r.Context()); err != nil {
			writeErr(w, http.StatusServiceUnavailable, "service indisponible")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	mux.HandleFunc("GET /api/overview", s.overview)
	mux.HandleFunc("POST /api/probe", s.probe)
	mux.HandleFunc("POST /api/favicon", s.findFavicon)

	mux.HandleFunc("GET /api/domains", s.listDomains)
	mux.HandleFunc("GET /api/domains/series", s.allDomainsSeries)
	mux.HandleFunc("GET /api/domains/stats", s.domainsStats)
	mux.HandleFunc("GET /api/domains/{id}", s.getDomain)
	mux.HandleFunc("GET /api/domains/{id}/stats", s.domainStats)
	mux.HandleFunc("GET /api/domains/{id}/series", s.domainSeries)
	mux.HandleFunc("GET /api/domains/{id}/icon", s.domainIcon)
	mux.HandleFunc("GET /api/domains/{id}/tls", s.domainTLS)

	mux.HandleFunc("GET /api/groups", s.listGroups)
	mux.HandleFunc("GET /api/groups/overview", s.groupsOverview)
	mux.HandleFunc("GET /api/groups/alerts", s.groupAlertsOverview)
	mux.HandleFunc("GET /api/groups/series", s.groupsSeries)
	mux.HandleFunc("GET /api/groups/incidents", s.listGroupIncidents)
	mux.HandleFunc("GET /api/groups/dependencies", s.listDependencies)
	mux.HandleFunc("POST /api/groups/dependencies", s.createDependency)
	mux.HandleFunc("PATCH /api/groups/dependencies/{id}", s.updateDependency)
	mux.HandleFunc("DELETE /api/groups/dependencies/{id}", s.deleteDependency)
	mux.HandleFunc("PUT /api/groups/{id}/alerts", s.putGroupAlerts)
	mux.HandleFunc("POST /api/groups", s.createGroup)
	mux.HandleFunc("PATCH /api/groups/{id}", s.renameGroup)
	mux.HandleFunc("DELETE /api/groups/{id}", s.deleteGroup)
	mux.HandleFunc("PUT /api/groups/{id}/domains", s.setGroupDomains)
	mux.HandleFunc("PUT /api/groups/{id}/parent", s.setGroupParent)

	mux.HandleFunc("GET /api/monitors", s.listMonitors)
	mux.HandleFunc("POST /api/monitors", s.createMonitor)
	mux.HandleFunc("GET /api/monitors/{id}", s.getMonitor)
	mux.HandleFunc("PATCH /api/monitors/{id}", s.patchMonitor)
	mux.HandleFunc("DELETE /api/monitors/{id}", s.deleteMonitor)
	mux.HandleFunc("POST /api/monitors/{id}/poll", s.pollNow)
	mux.HandleFunc("GET /api/monitors/{id}/checks", s.listChecks)
	mux.HandleFunc("GET /api/monitors/{id}/checks/{check}/trace", s.getTrace)
	mux.HandleFunc("GET /api/monitors/{id}/export", s.exportChecks)
	mux.HandleFunc("GET /api/monitors/{id}/stats", s.monitorStats)
	mux.HandleFunc("GET /api/monitors/{id}/series", s.monitorSeries)
	mux.HandleFunc("GET /api/monitors/{id}/errors", s.monitorErrors)
	mux.HandleFunc("GET /api/monitors/{id}/codes", s.monitorCodes)
	mux.HandleFunc("GET /api/monitors/{id}/tls", s.monitorTLS)
	mux.HandleFunc("GET /api/monitors/{id}/settings", s.monitorSettings)
	mux.HandleFunc("GET /api/monitors/{id}/alert", s.getAlert)
	mux.HandleFunc("PUT /api/monitors/{id}/alert", s.putAlert)
	mux.HandleFunc("GET /api/maintenance/next", s.nextMaintenances)
	mux.HandleFunc("GET /api/monitors/{id}/maintenance", s.maintenancePage)
	mux.HandleFunc("POST /api/monitors/{id}/maintenance", s.createMaintenance)
	mux.HandleFunc("POST /api/monitors/{id}/maintenance/preview", s.previewMaintenance)
	mux.HandleFunc("PATCH /api/monitors/{id}/maintenance/{series}", s.replaceMaintenance)
	mux.HandleFunc("DELETE /api/monitors/{id}/maintenance/{series}", s.cancelMaintenance)
	mux.HandleFunc("POST /api/monitors/{id}/maintenance/{series}/suspend", s.suspendMaintenance)
	mux.HandleFunc("POST /api/monitors/{id}/maintenance/{series}/resume", s.resumeMaintenance)
	mux.HandleFunc("POST /api/monitors/{id}/maintenance/{series}/stop", s.stopMaintenance)
	mux.HandleFunc("PATCH /api/monitors/{id}/maintenance/{series}/occurrences/{start}", s.patchOccurrence)

	mux.HandleFunc("GET /api/incidents", s.listIncidents)

	mux.HandleFunc("POST /api/subscriptions", s.subscribe)
	mux.HandleFunc("GET /api/subscription", s.getSubscription)
	mux.HandleFunc("POST /api/subscription/confirm", s.confirmSubscription)
	mux.HandleFunc("POST /api/subscription/unsubscribe", s.unsubscribe)
	mux.HandleFunc("POST /api/subscription/language", s.setSubscriptionLanguage)
	mux.HandleFunc("GET /api/subscribers", s.listSubscribers)
	mux.HandleFunc("PATCH /api/subscribers/{id}", s.patchSubscriber)
	mux.HandleFunc("DELETE /api/subscribers/{id}", s.deleteSubscriber)
	mux.HandleFunc("GET /api/settings/logs", s.logSettings)
	mux.HandleFunc("PUT /api/settings/logs", s.putLogs)
	mux.HandleFunc("DELETE /api/settings/logs", s.deleteLogs)
	mux.HandleFunc("GET /api/logs/preview", s.logPreview)
	mux.HandleFunc("GET /api/logs/download", s.logDownload)
	mux.HandleFunc("POST /api/logs/ingest", s.logIngest)
	mux.HandleFunc("GET /api/settings/proxy", s.proxySettings)
	mux.HandleFunc("PUT /api/settings/proxy", s.putProxy)
	mux.HandleFunc("DELETE /api/settings/proxy", s.deleteProxy)
	mux.HandleFunc("POST /api/settings/proxy/test", s.testProxy)
	mux.HandleFunc("GET /api/settings/mail", s.mailSettings)
	mux.HandleFunc("PUT /api/settings/mail", s.putMail)
	mux.HandleFunc("DELETE /api/settings/mail", s.deleteMail)
	mux.HandleFunc("POST /api/settings/mail/test", s.testMail)

	mux.HandleFunc("GET /api/credentials", s.listCredentials)
	mux.HandleFunc("POST /api/credentials", s.createCredential)
	mux.HandleFunc("PATCH /api/credentials/{id}", s.patchCredential)
	mux.HandleFunc("DELETE /api/credentials/{id}", s.deleteCredential)

	mux.HandleFunc("GET /api/channels", s.listChannels)
	mux.HandleFunc("POST /api/channels", s.createChannel)
	mux.HandleFunc("POST /api/channels/test", s.testChannel)
	mux.HandleFunc("PATCH /api/channels/{id}", s.patchChannel)
	mux.HandleFunc("DELETE /api/channels/{id}", s.deleteChannel)

	mux.HandleFunc("GET /api/site", s.siteInfo)
	mux.HandleFunc("PUT /api/settings/site", s.putSite)
	mux.HandleFunc("GET /api/admin/stats", s.adminStats)
	mux.HandleFunc("GET /api/admin/dashboard", s.adminDashboard)
	mux.HandleFunc("GET /api/admin/system", s.systemInfo)
	mux.HandleFunc("GET /api/admin/tables", s.adminTables)
	mux.HandleFunc("GET /api/admin/platform", s.platformHealth)
	mux.HandleFunc("GET /api/admin/usage", s.adminUsage)
	mux.HandleFunc("GET /api/admin/hidden-urls", s.hiddenURLs)
	mux.HandleFunc("PUT /api/admin/spaces/{id}/suspension", s.spaceSuspension)
	mux.HandleFunc("GET /api/settings/platform", s.getPlatformSettings)
	mux.HandleFunc("PUT /api/settings/platform", s.putPlatformSettings)
	mux.HandleFunc("GET /api/settings/dns", s.getDNS)
	mux.HandleFunc("PUT /api/settings/dns", s.putDNS)
	mux.HandleFunc("GET /api/settings/traces", s.getTraceSettings)
	mux.HandleFunc("PUT /api/settings/traces", s.putTraceSettings)
	mux.HandleFunc("GET /api/settings/retention", s.getRetention)
	mux.HandleFunc("PUT /api/settings/retention", s.putRetention)
	mux.HandleFunc("DELETE /api/settings/retention", s.deleteRetention)
	mux.HandleFunc("GET /api/settings/alerts", s.getAlertSettings)
	mux.HandleFunc("PUT /api/settings/alerts", s.putAlertSettings)
	mux.HandleFunc("DELETE /api/settings/alerts", s.deleteAlertSettings)
	mux.HandleFunc("POST /api/monitors/alerts", s.bulkAlerts)
	mux.HandleFunc("GET /api/settings/defaults", s.getDefaults)
	mux.HandleFunc("PUT /api/settings/defaults", s.putDefaults)
	mux.HandleFunc("DELETE /api/settings/defaults", s.deleteDefaults)

	mux.HandleFunc("GET /api/spaces", s.listSpaces)
	mux.HandleFunc("GET /api/spaces/{id}/members", s.spaceMembers)
	mux.HandleFunc("POST /api/spaces/{id}/members", s.addSpaceMember)
	mux.HandleFunc("PATCH /api/spaces/{id}/members/{user}", s.patchSpaceMember)
	mux.HandleFunc("DELETE /api/spaces/{id}/members/{user}", s.deleteSpaceMember)
	mux.HandleFunc("PATCH /api/domains/{id}", s.patchDomain)
	mux.HandleFunc("DELETE /api/domains/{id}", s.deleteDomain)
	mux.HandleFunc("POST /api/auth/login", s.login)
	mux.HandleFunc("POST /api/auth/register", s.register)
	mux.HandleFunc("POST /api/auth/oidc/start", s.oidcStart)
	mux.HandleFunc("POST /api/auth/oidc/callback", s.oidcCallback)
	mux.HandleFunc("GET /api/auth/account", s.getAccount)
	mux.HandleFunc("GET /api/auth/keys", s.getAPIKeys)
	mux.HandleFunc("POST /api/auth/keys", s.createAPIKey)
	mux.HandleFunc("DELETE /api/auth/keys/{id}", s.deleteAPIKey)
	mux.HandleFunc("POST /api/auth/password", s.changePassword)
	mux.HandleFunc("POST /api/auth/profile", s.setProfile)
	mux.HandleFunc("GET /api/auth/subscriptions", s.getAccountSubs)
	mux.HandleFunc("PUT /api/auth/subscriptions", s.putAccountSubs)
	mux.HandleFunc("POST /api/auth/preferences", s.setPreferences)
	mux.HandleFunc("POST /api/auth/views", s.setHiddenViews)
	mux.HandleFunc("DELETE /api/auth/account", s.deleteAccount)
	mux.HandleFunc("GET /api/settings/accounts", s.getAccountSettings)
	mux.HandleFunc("PUT /api/settings/accounts", s.putAccountSettings)
	mux.HandleFunc("POST /api/auth/logout", s.logout)
	mux.HandleFunc("GET /api/auth/me", s.me)
	mux.HandleFunc("GET /api/auth/invite", s.getInvite)
	mux.HandleFunc("POST /api/auth/invite/accept", s.acceptInvite)
	mux.HandleFunc("GET /api/users", s.listUsers)
	mux.HandleFunc("POST /api/users", s.createUser)
	mux.HandleFunc("PATCH /api/users/{id}", s.patchUser)
	mux.HandleFunc("DELETE /api/users/{id}", s.deleteUser)
	mux.HandleFunc("POST /api/users/{id}/invite", s.resendInvite)
	mux.HandleFunc("GET /api/user-groups", s.listUserGroups)
	mux.HandleFunc("POST /api/user-groups", s.createUserGroup)
	mux.HandleFunc("PATCH /api/user-groups/{id}", s.patchUserGroup)
	mux.HandleFunc("DELETE /api/user-groups/{id}", s.deleteUserGroup)

	return s.telemetryMW(s.accessLog(mux, s.cors(s.auth(s.identify(s.reviewRights(mux))))))
}

// ---------- middlewares ----------

func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			key := r.Header.Get("X-API-Key")
			if subtle.ConstantTimeCompare([]byte(key), []byte(s.apiKey)) != 1 {
				writeErr(w, http.StatusUnauthorized, "non autorisé")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.corsOrigin != "" {
			h := w.Header()
			h.Set("Access-Control-Allow-Origin", s.corsOrigin)
			h.Set("Access-Control-Allow-Headers", "X-API-Key, X-User-Token, X-User-Key, Content-Type")
			h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
	bytes  int64 // octets du corps transmis
}

func (w *statusWriter) Write(b []byte) (int, error) {
	n, err := w.ResponseWriter.Write(b)
	w.bytes += int64(n)
	return n, err
}

func (w *statusWriter) WriteHeader(code int) { w.status = code; w.ResponseWriter.WriteHeader(code) }

// Unwrap : http.ResponseController (délai d'écriture d'un export, Flush) atteint ainsi la vraie réponse.
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// En-têtes de corrélation posés par le serveur web. Ils ne sont écoutés qu'avec la clé d'API, et ne partent vers aucune cible.
const (
	requestIDHeader = "X-Request-ID"
	loadIDHeader    = "X-Load-ID"   // un chargement logique de l'interface, fait de plusieurs requêtes
	loadPageHeader  = "X-Load-Page" // le rang de la requête dans ce chargement
)

var correlationID = regexp.MustCompile(`^[A-Za-z0-9-]{16,64}$`)

// accessLog donne à chaque requête son identifiant et écrit sa fin. mux sert à nommer la route (« /api/monitors/{id} »),
// jamais le chemin reçu.
func (s *Server) accessLog(mux *http.ServeMux, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		route := "/<unknown>"
		if _, pattern := mux.Handler(r); pattern != "" {
			if _, path, ok := strings.Cut(pattern, " "); ok {
				route = path
			}
		}
		internal := subtle.ConstantTimeCompare([]byte(r.Header.Get("X-API-Key")), []byte(s.apiKey)) == 1
		id := r.Header.Get(requestIDHeader)
		if !internal || !correlationID.MatchString(id) {
			id = logging.NewID()
		}
		base := []any{}
		if load := r.Header.Get(loadIDHeader); internal && correlationID.MatchString(load) {
			base = append(base, "load_id", load)
			if page, err := strconv.Atoi(r.Header.Get(loadPageHeader)); err == nil && page >= 0 {
				base = append(base, "page", page)
			}
		}
		op := logging.NewOpID("request_id", id, base...)
		r = r.WithContext(logging.WithOp(r.Context(), op))
		w.Header().Set(requestIDHeader, id) // pour les erreurs écrites pendant le traitement (voir dbErr)
		// Le relais des journaux du serveur web ne se journalise pas lui-même : une ligne en entraînerait une autre.
		quiet := route == "/api/logs/ingest" || (internal && route == "/api/settings/logs" && r.Method == http.MethodGet && r.Header.Get("X-Log-Poll") == "1")
		if !quiet {
			logging.Trace(r.Context(), "", "request.started", "Requête reçue", "method", r.Method, "route", route)
		}
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		// Chaque appel est une ligne de debug. Une réponse en erreur du serveur est une erreur, et une écriture de réglage une
		// info : « modifié » si elle a réussi, « refusé » sinon (la route dit lequel, jamais sa valeur).
		level, msg, event := slog.LevelDebug, "requête", "request.finished"
		setting := r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions && strings.HasPrefix(r.URL.Path, "/api/settings/")
		switch {
		case sw.status >= 500:
			level, msg = slog.LevelError, "requête en erreur"
		case setting && sw.status < 300:
			level, msg, event = slog.LevelInfo, "réglage modifié", "config.changed"
		case setting:
			level, msg, event = slog.LevelInfo, "réglage refusé", "config.refused"
		case quiet:
			return
		}
		op.Log(r.Context(), time.Time{}, level, "", event, msg, "method", r.Method, "route", route, "http_status", sw.status,
			"bytes", sw.bytes, "duration_ms", time.Since(start))
	})
}

// ---------- helpers ----------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// dbErr traduit une erreur de base en réponse HTTP (le détail interne n'est pas exposé).
func dbErr(w http.ResponseWriter, err error) {
	var dup *db.DuplicateError
	switch {
	case errors.As(err, &dup), errors.Is(err, db.ErrMonitorChanged):
		writeErr(w, http.StatusConflict, err.Error())
	case errors.Is(err, sql.ErrNoRows):
		writeErr(w, http.StatusNotFound, "introuvable")
	case errors.Is(err, db.ErrInvalid):
		writeErr(w, http.StatusBadRequest, err.Error())
	case strings.Contains(err.Error(), "idx_monitors_one_home"): // deux requêtes simultanées : l'index unique tranche
		writeErr(w, http.StatusConflict, "Ce domaine a déjà une page d'accueil.")
	default:
		slog.Error("erreur base de données", "event", "db.request_failed", "request_id", w.Header().Get(requestIDHeader), "err", err)
		writeErr(w, http.StatusInternalServerError, "erreur interne")
	}
}

// pathID lit l'identifiant du chemin ; un texte qui n'est pas un identifiant (dont tout nombre) désigne une
// ressource introuvable (404).
func pathID(w http.ResponseWriter, r *http.Request) (model.ID, bool) {
	id, ok := model.ParseID(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "introuvable")
		return 0, false
	}
	return id, true
}

func readBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "corps de requête illisible ou trop volumineux")
		return nil, false
	}
	return raw, true
}

// decodeStrict remplit v depuis du JSON ; un champ inconnu est refusé (détecte les fautes de frappe).
func decodeStrict(raw []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return errors.New("requête invalide") // le détail du décodeur n'est pas exposé
	}
	if dec.More() {
		return errors.New("requête invalide")
	}
	return nil
}

func decodeBody(w http.ResponseWriter, r *http.Request, v any) bool {
	raw, ok := readBody(w, r)
	if !ok {
		return false
	}
	if err := decodeStrict(raw, v); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return false
	}
	return true
}

func queryInt(r *http.Request, key string, def, max int) int {
	if v, err := strconv.Atoi(r.URL.Query().Get(key)); err == nil && v > 0 {
		if v > max {
			return max
		}
		return v
	}
	return def
}

// queryID lit un paramètre id optionnel (0 = absent). Un identifiant mal formé est refusé : filtrer sur autre chose
// que ce qu'on a demandé donnerait un résultat trompeur.
func queryID(w http.ResponseWriter, r *http.Request, key string) (model.ID, bool) {
	v := r.URL.Query().Get(key)
	if v == "" {
		return 0, true
	}
	id, ok := model.ParseID(v)
	if !ok {
		writeErr(w, http.StatusBadRequest, "identifiant invalide : "+key)
		return 0, false
	}
	return id, true
}
