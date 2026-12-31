package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/logging"
	"monitoring/internal/model"
	"monitoring/internal/probe"
)

// defaultMonitor : les valeurs d'origine d'une nouvelle URL. Elles s'appliquent à un champ absent du JSON tant que l'administrateur n'a
// pas enregistré les siennes (newMonitorBase). Le suivi des redirections est activé : une adresse qui en renvoie vers une autre est
// contrôlée jusqu'à sa destination, comme dans un navigateur.
func defaultMonitor() model.Monitor {
	return model.Monitor{
		Method: "GET", IntervalSeconds: 300, TimeoutSeconds: 10, MaxBodyBytes: 10 << 20,
		FollowRedirects: true, MeasureScope: model.MeasurePath, Enabled: true, AlertEnabled: true, FailureThreshold: 3, BrowserHeaders: true,
	}
}

// Méthodes de lecture ou d'écriture de données de test ; pas de DELETE : une sonde ne doit rien supprimer.
var validMethods = map[string]bool{"GET": true, "HEAD": true, "POST": true, "PUT": true, "PATCH": true}

// maxBodyLimit : taille maximale lue d'une réponse (max_body_bytes).
const maxBodyLimit = 100 << 20

var validBodyTypes = map[string]bool{"": true, "json": true, "form": true, "text": true}

func positive(name string, v *float64) error {
	if v != nil && *v <= 0 {
		return fmt.Errorf("%s doit être > 0 (ou null pour ne pas surveiller)", name)
	}
	return nil
}

// errMeasureScope : le réglage est vérifié même sans suivi des redirections, où il ne sert pas : il resservira si on le réactive.
var errMeasureScope = fmt.Errorf("measure_scope doit valoir %s (parcours complet) ou %s (dernière requête)", model.MeasurePath, model.MeasureFinal)

func validateAlert(a *model.AlertSettings) error {
	if a.FailureThreshold < 1 || a.FailureThreshold > model.MaxFailureThreshold {
		return fmt.Errorf("failure_threshold doit être entre 1 et %d", model.MaxFailureThreshold)
	}
	for name, v := range map[string]*float64{
		"max_dns_ms": a.MaxDNSMs, "max_connect_ms": a.MaxConnectMs, "max_tls_ms": a.MaxTLSMs,
		"max_ttfb_ms": a.MaxTTFBMs, "max_download_ms": a.MaxDownloadMs, "max_total_ms": a.MaxTotalMs,
	} {
		if err := positive(name, v); err != nil {
			return err
		}
	}
	return nil
}

func validateMonitor(m *model.Monitor) error {
	if m.Headers == nil {
		m.Headers = map[string]string{}
	}
	m.Method = strings.ToUpper(strings.TrimSpace(m.Method))
	m.URL = strings.TrimSpace(m.URL)
	if _, err := db.DomainOf(m.URL); err != nil {
		return errors.New("url invalide (http:// ou https:// et un hôte requis)")
	}
	if !validMethods[m.Method] {
		return errors.New("method invalide (GET, HEAD, POST, PUT ou PATCH)")
	}
	if m.IntervalSeconds < 5 || m.IntervalSeconds > 86400 {
		return errors.New("interval_seconds doit être entre 5 et 86400 (un jour)")
	}
	if m.TimeoutSeconds < 1 || m.TimeoutSeconds > 300 {
		return errors.New("timeout_seconds doit être entre 1 et 300")
	}
	if !model.ValidMeasureScope(m.MeasureScope) {
		return errMeasureScope
	}
	if !validBodyTypes[m.BodyType] {
		return errors.New("body_type invalide (json, form, text ou vide)")
	}
	if m.BodyType == "json" && m.Body != "" && !json.Valid([]byte(m.Body)) {
		return errors.New("le corps n'est pas du JSON valide")
	}
	if m.Body != "" && (m.Method == "GET" || m.Method == "HEAD") {
		return errors.New("un corps ne s'envoie qu'avec POST, PUT ou PATCH")
	}
	m.MaintenanceWord = strings.TrimSpace(m.MaintenanceWord)
	if len([]rune(m.MaintenanceWord)) > 200 {
		return errors.New("maintenance_word : 200 caractères au plus")
	}
	m.TargetIP = strings.TrimSpace(m.TargetIP)
	if m.TargetIP != "" {
		ip := net.ParseIP(m.TargetIP)
		if ip == nil {
			return errors.New("target_ip doit être une adresse IP (192.0.2.10 ou 2001:db8::1)")
		}
		if (m.IPVersion == "4" && ip.To4() == nil) || (m.IPVersion == "6" && ip.To4() != nil) {
			return errors.New("target_ip ne correspond pas à la version IP demandée")
		}
	}
	if m.IPVersion != "" && m.IPVersion != "4" && m.IPVersion != "6" {
		return errors.New("ip_version doit valoir 4, 6 ou rester vide")
	}
	m.Name = defaultName(m.Name, m.URL, m.TargetIP)
	for k := range m.Headers {
		if !db.ValidHeaderName(k) {
			return fmt.Errorf("nom d'en-tête invalide : « %s »", k)
		}
	}
	if err := probe.ValidateRequest(m); err != nil {
		return err
	}
	// Plafond : avec des vérifications du corps, la réponse est lue en mémoire jusqu'à cette taille.
	if m.MaxBodyBytes < 1 || m.MaxBodyBytes > maxBodyLimit {
		return fmt.Errorf("max_body_bytes doit être entre 1 et %d (100 Mo)", maxBodyLimit)
	}
	a := model.AlertSettings{FailureThreshold: m.FailureThreshold, MaxDNSMs: m.MaxDNSMs, MaxConnectMs: m.MaxConnectMs,
		MaxTLSMs: m.MaxTLSMs, MaxTTFBMs: m.MaxTTFBMs, MaxDownloadMs: m.MaxDownloadMs, MaxTotalMs: m.MaxTotalMs}
	return validateAlert(&a)
}

func (s *Server) listMonitors(w http.ResponseWriter, r *http.Request) {
	domainID, ok := queryID(w, r, "domain_id")
	if !ok {
		return
	}
	var enabled *bool
	if v := r.URL.Query().Get("enabled"); v != "" {
		if b, err := strconv.ParseBool(v); err == nil { // valeur illisible : filtre ignoré
			enabled = &b
		}
	}
	ms, err := s.store.ListMonitors(r.Context(), domainID, enabled)
	if err != nil {
		dbErr(w, err)
		return
	}
	views, err := s.views(r.Context(), ms, false)
	if err != nil {
		dbErr(w, err)
		return
	}
	s.addCerts(r.Context(), views)
	if actorOf(r).admin() { // les actions groupées de l'administration ne visent que les URL du site
		for i := range views {
			views[i].Space = views[i].SpaceID
		}
	}
	sortViews(views)
	writeJSON(w, http.StatusOK, views)
}

// addCerts : la synthèse des certificats de chaque URL.
func (s *Server) addCerts(ctx context.Context, views []model.MonitorView) {
	ids := make([]model.ID, len(views))
	for i, v := range views {
		ids[i] = v.ID
	}
	certs := s.certSummaries(ctx, ids)
	for i := range views {
		views[i].TLS = certs.of(views[i].Monitor)
	}
}

// certSummaries : de quoi faire la synthèse des certificats d'une URL (model.TLSSummary) : les constats de l'inspection de son hôte, et
// la fin la plus proche parmi les destinations https que ses mesures rencontrent.
type certSummaries struct {
	reports map[model.TLSKey]model.TLSSummary
	nearest map[model.ID]model.DestCert
}

// certSummaries lit la synthèse de ces URL. Une erreur de lecture la laisse incomplète : la liste reste utile sans elle.
func (s *Server) certSummaries(ctx context.Context, ids []model.ID) certSummaries {
	var out certSummaries
	var err error
	if out.reports, err = s.store.TLSSummaries(ctx); err != nil {
		slog.Error("résumés des inspections TLS", "event", "tls.read_failed", "err", err)
	}
	if out.nearest, err = s.store.NearestCerts(ctx, ids); err != nil {
		slog.Error("certificats des destinations", "event", "tls.read_failed", "err", err)
	}
	return out
}

// of : la synthèse de l'URL m, nil si elle n'a ni inspection ni destination https connue. Le certificat vu par les mesures prime sur
// celui de l'inspection, qui peut dater de la veille.
func (c certSummaries) of(m model.Monitor) *model.TLSSummary {
	var out *model.TLSSummary
	if k, ok := model.TLSKeyOf(m); ok {
		if sum, found := c.reports[k]; found {
			sum.Host = model.HostName(k.Host, k.Port)
			out = &sum
		}
	}
	if near, found := c.nearest[m.ID]; found {
		if out == nil {
			out = &model.TLSSummary{}
		}
		out.NotAfter, out.Host = &near.NotAfter, near.Name()
		if near.Refused {
			out.Worst = "crit"
		}
	}
	return out
}

func (s *Server) getMonitor(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	m, err := s.store.GetMonitor(r.Context(), id)
	if err != nil {
		dbErr(w, err)
		return
	}
	views, err := s.views(r.Context(), []model.Monitor{m}, true)
	if err != nil {
		dbErr(w, err)
		return
	}
	s.addCerts(r.Context(), views)
	writeJSON(w, http.StatusOK, views[0])
}

// defaultName donne le nom d'une URL : l'URL elle-même, suivie de l'IP imposée entre parenthèses (« https://a.fr/ (192.0.2.10) »).
// Un nom saisi à la main n'est jamais touché ; un nom automatique suit les changements d'IP.
func defaultName(name, url, ip string) string {
	name = strings.TrimSpace(name)
	auto := name == "" || name == url
	if rest, ok := strings.CutPrefix(name, url+" ("); ok && strings.HasSuffix(rest, ")") {
		auto = auto || net.ParseIP(strings.TrimSuffix(rest, ")")) != nil
	}
	if !auto {
		return name
	}
	if ip == "" {
		return url
	}
	return url + " (" + ip + ")"
}

// rejectDuplicate répond 409 si la même URL (même méthode, même corps, même IP imposée) est déjà surveillée ; false = réponse envoyée.
func (s *Server) rejectDuplicate(w http.ResponseWriter, r *http.Request, m *model.Monitor) bool {
	id, name, found, err := s.store.FindDuplicate(r.Context(), m)
	if err == nil && found {
		err = &db.DuplicateError{ID: id, Name: name}
	}
	if err != nil {
		dbErr(w, err)
		return false
	}
	return true
}

// rejectSecondHome : un domaine n'a qu'une page d'accueil ; pour en choisir une autre, il faut d'abord retirer la première.
func (s *Server) rejectSecondHome(w http.ResponseWriter, r *http.Request, m *model.Monitor) bool {
	if !m.IsHome {
		return true
	}
	id, name, found, err := s.store.FindOtherHome(r.Context(), m)
	if err != nil {
		dbErr(w, err)
		return false
	}
	if found {
		writeErr(w, http.StatusConflict, fmt.Sprintf("Ce domaine a déjà une page d'accueil : « %s » (n° %s). Retirez-lui d'abord ce statut.", name, id))
		return false
	}
	return true
}

// rejectUnknownCredential répond 400 si l'identifiant choisi n'existe pas ; false = réponse envoyée.
func (s *Server) rejectUnknownCredential(w http.ResponseWriter, r *http.Request, m *model.Monitor) bool {
	if m.CredentialID == nil {
		return true
	}
	ok, err := s.store.CredentialExists(r.Context(), *m.CredentialID)
	if err != nil {
		dbErr(w, err)
		return false
	}
	if !ok {
		writeErr(w, http.StatusBadRequest, "credential_id : identifiant inconnu")
	}
	return ok
}

func (s *Server) createMonitor(w http.ResponseWriter, r *http.Request) {
	base, err := s.newMonitorBase(r)
	if err != nil {
		dbErr(w, err)
		return
	}
	// group_ids : les groupes que le domaine de l'URL rejoint (propre à l'ajout : une URL ne porte pas de groupe).
	in := struct {
		model.Monitor
		GroupIDs []model.ID `json:"group_ids"`
		SpaceID  model.ID   `json:"space_id"`  // l'espace où ajouter l'URL (par défaut, l'espace personnel d'un compte)
		Public   *bool      `json:"is_public"` // espace seulement : le domaine est visible de tous (privé par défaut)
		// FetchIcon : espace seulement, chercher l'icône du site. Une recherche qui ne touche que des adresses publiques.
		FetchIcon *bool `json:"fetch_icon"`
	}{Monitor: base}
	if !decodeBody(w, r, &in) {
		return
	}
	m := in.Monitor
	space, ok := s.spaceOf(w, r, in.SpaceID)
	if !ok {
		return
	}
	if space != 0 && len(in.GroupIDs) > 0 {
		writeErr(w, http.StatusBadRequest, "Un domaine d'espace ne rejoint pas les groupes du site.")
		return
	}
	m.SpaceID = space
	if err := s.store.GroupsExist(r.Context(), in.GroupIDs); err != nil {
		dbErr(w, err)
		return
	}
	m.ID, m.ScopeOrigin = 0, model.ScopeUnknown
	if err := validateMonitor(&m); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.spaceRules(r.Context(), &m, true); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if !s.rejectDuplicate(w, r, &m) || !s.rejectSecondHome(w, r, &m) || !s.rejectUnknownCredential(w, r, &m) {
		return
	}
	icon, ok := manualIcon(r.Context(), w, m.IconURL) // vérifiée avant de rien créer
	if !ok {
		return
	}
	// L'URL, la visibilité de son domaine, ses groupes et l'icône saisie s'écrivent ensemble ; les recherches réseau (icône
	// automatique) viennent après.
	x := db.NewMonitorExtras{Public: in.Public, GroupIDs: in.GroupIDs, Icon: icon}
	if m.SpaceID != 0 {
		lim, err := s.store.AccountSettings(r.Context())
		if err != nil {
			dbErr(w, err)
			return
		}
		x.MaxURLs = lim.MaxURLs
	}
	if err := s.store.CreateMonitorWith(r.Context(), &m, x); err != nil {
		dbErr(w, err)
		return
	}
	if len(in.GroupIDs) > 0 { // le domaine rejoint des groupes : leurs comptes le voient désormais
		s.ReviewSubscribers(r.Context())
	}
	if icon == nil {
		s.searchIcon(m.DomainID, m.URL)
	}
	if m.SpaceID != 0 && in.FetchIcon != nil && *in.FetchIcon {
		s.searchSpaceIcon(m.DomainID, m.URL)
	}
	views, err := s.views(r.Context(), []model.Monitor{m}, false)
	if err != nil {
		dbErr(w, err)
		return
	}
	w.Header().Set("Location", "/api/monitors/"+m.ID.String())
	writeJSON(w, http.StatusCreated, views[0])
}

// patchMonitor applique uniquement les champs présents dans le JSON.
// requestDef : ce qui décide où part une requête et ce qu'elle envoie. L'identifiant et les en-têtes y sont copiés : le JSON reçu se
// décode par-dessus l'URL lue, dont une simple copie partage la table et le pointeur.
type requestDef struct {
	URL, Method, TargetIP, IPVersion, Body, BodyType string
	InsecureTLS, BrowserHeaders                      bool
	Credential                                       model.ID // 0 : aucun
	Headers                                          map[string]string
}

func requestOf(m model.Monitor) requestDef {
	d := requestDef{URL: m.URL, Method: m.Method, TargetIP: m.TargetIP, IPVersion: m.IPVersion, Body: m.Body, BodyType: m.BodyType,
		InsecureTLS: m.InsecureTLS, BrowserHeaders: m.BrowserHeaders, Headers: make(map[string]string, len(m.Headers))}
	if m.CredentialID != nil {
		d.Credential = *m.CredentialID
	}
	maps.Copy(d.Headers, m.Headers)
	return d
}

// reserved : la requête envoie un identifiant (enregistré, ou écrit dans l'adresse), des en-têtes ou un corps. Seul un administrateur
// la définit.
func (d requestDef) reserved() bool {
	u, err := url.Parse(d.URL)
	return d.Credential != 0 || len(d.Headers) > 0 || d.Body != "" || err != nil || u.User != nil
}

func (s *Server) patchMonitor(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	raw, ok := readBody(w, r)
	if !ok {
		return
	}
	// La lecture, la fusion des champs envoyés et l'écriture se refont si l'URL a changé entre-temps (une pause depuis un
	// autre onglet, par exemple) : les champs envoyés s'appliquent à la version à jour, sans effacer l'autre modification.
	var (
		m, orig        model.Monitor
		err            error
		icon           *model.Icon
		hasIcon, reset bool
	)
	for attempt := 1; ; attempt++ {
		m, err = s.store.GetMonitor(r.Context(), id)
		if err != nil {
			dbErr(w, err)
			return
		}
		orig = m
		before := requestOf(m)
		var keys map[string]json.RawMessage
		if err := json.Unmarshal(raw, &keys); err != nil {
			writeErr(w, http.StatusBadRequest, "requête invalide")
			return
		}
		if _, present := keys["headers"]; present {
			m.Headers = nil // remplacement complet, pas de fusion
		}
		if err := decodeStrict(raw, &m); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		m.ID, m.DomainID, m.Domain, m.CreatedAt, m.SpaceID, m.ScopeOrigin = orig.ID, orig.DomainID, orig.Domain, orig.CreatedAt, orig.SpaceID, orig.ScopeOrigin
		if err := validateMonitor(&m); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		// Ni modifier une telle requête, ni en faire une d'une URL ordinaire.
		if after := requestOf(m); !actorOf(r).admin() && (before.reserved() || after.reserved()) && !reflect.DeepEqual(before, after) {
			writeErr(w, http.StatusForbidden, "Cette modification est réservée aux administrateurs : la requête contient un identifiant, des en-têtes ou un corps.")
			return
		}
		if err := s.spaceRules(r.Context(), &m, false); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if !s.rejectDuplicate(w, r, &m) || !s.rejectSecondHome(w, r, &m) || !s.rejectUnknownCredential(w, r, &m) {
			return
		}
		// Icône du domaine : champ absent = inchangée ; égal à l'adresse actuelle = inchangée ; vide = recherche automatique
		// (même quand rien n'avait été trouvé : on réessaie) ; autre adresse = icône saisie.
		_, hasIcon = keys["icon_url"]
		reset = false
		if hasIcon {
			cur, err := s.store.IconInfos(r.Context(), []model.ID{orig.DomainID})
			if err != nil {
				dbErr(w, err)
				return
			}
			switch want := strings.TrimSpace(m.IconURL); {
			case want != "" && want == cur[orig.DomainID].URL:
				hasIcon = false
			case want == "":
				reset = true
			default:
				if icon, ok = manualIcon(r.Context(), w, want); !ok {
					return
				}
			}
		}
		err = s.store.UpdateMonitor(r.Context(), &m)
		if errors.Is(err, db.ErrMonitorChanged) && attempt < 3 {
			continue
		}
		if err != nil {
			dbErr(w, err)
			return
		}
		break
	}
	switch {
	case hasIcon:
		if reset {
			if err := s.store.ClearIcon(r.Context(), m.DomainID); err != nil {
				dbErr(w, err)
				return
			}
		}
		if err := s.setIcon(r.Context(), m.DomainID, m.URL, icon); err != nil {
			dbErr(w, err)
			return
		}
	case m.DomainID != orig.DomainID: // l'URL a changé de domaine : il n'a pas encore d'icône
		s.searchIcon(m.DomainID, m.URL)
	}
	views, err := s.views(r.Context(), []model.Monitor{m}, true)
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, views[0])
}

// deleteDomain : DELETE /api/domains/{id} : le domaine, toutes ses URL et leurs mesures, en une fois.
func (s *Server) deleteDomain(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.store.DeleteDomain(r.Context(), id); err != nil {
		dbErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) deleteMonitor(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.store.DeleteMonitor(r.Context(), id); err != nil {
		dbErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// probe exécute une requête de test sans rien enregistrer.
func (s *Server) probe(w http.ResponseWriter, r *http.Request) {
	s.tel.probes.Add(1)
	// Le même corps et les mêmes valeurs par défaut que l'ajout d'une URL, avec un délai maximum que le test accepte. group_ids est
	// accepté et ignoré : un test ne range rien dans un groupe.
	base, err := s.newMonitorBase(r)
	if err != nil {
		dbErr(w, err)
		return
	}
	base.TimeoutSeconds = min(base.TimeoutSeconds, maxManualTimeout)
	in := struct {
		model.Monitor
		GroupIDs []model.ID `json:"group_ids"`
		SpaceID  model.ID   `json:"space_id"` // test d'une URL d'espace : mêmes restrictions qu'à l'ajout
	}{Monitor: base}
	if !decodeBody(w, r, &in) {
		return
	}
	m := in.Monitor
	// Un compte ordinaire teste toujours une URL d'espace (le sien par défaut) : ni adresse interne, ni POST, ni en-tête.
	space, ok := s.spaceOf(w, r, in.SpaceID)
	if !ok {
		return
	}
	m.ID, m.SpaceID = 0, space
	if at, err := s.store.SpaceSuspendedSince(r.Context(), space); err != nil {
		dbErr(w, err)
		return
	} else if at != nil {
		writeErr(w, http.StatusConflict, spaceSuspendedError)
		return
	}
	if err := validateMonitor(&m); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.spaceRules(r.Context(), &m, false); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if m.TimeoutSeconds > maxManualTimeout {
		writeErr(w, http.StatusBadRequest, fmt.Sprintf("timeout_seconds limité à %d pour un test", maxManualTimeout))
		return
	}
	if a := actorOf(r); !a.admin() && a.user != nil && !s.allowProbe(w, a.user.ID) {
		return
	}
	s.store.ResolveAuth(r.Context(), &m)
	// Un test n'enregistre rien : ses étapes ont leur propre run_id, rattaché à la requête.
	ctx := logging.WithOp(r.Context(), logging.NewOp("run_id", "parent_id", logging.OpFrom(r.Context()).ID()))
	start := time.Now()
	logging.Trace(ctx, "", "check.started", "Test d'une URL démarré", "origin", "test")
	pctx, flush := probe.Journal(ctx)
	chk, resp := probe.Inspect(pctx, m)
	flush()
	logging.Debug(ctx, "", "check.finished", "Test d'une URL terminé", "origin", "test", "target_result", probe.TargetResult(m, chk),
		"raw_write", "not_attempted", "pipeline_ms", time.Since(start))
	writeJSON(w, http.StatusOK, probeResult{Check: chk, Response: resp, Steps: resp.Steps})
}

// probeGap : écart minimal entre deux tests d'un compte ordinaire : le serveur ne sert pas à marteler un site.
const probeGap = 5 * time.Second

func (s *Server) allowProbe(w http.ResponseWriter, user model.ID) bool {
	s.probeMu.Lock()
	defer s.probeMu.Unlock()
	if wait := probeGap - time.Since(s.lastProbe[user]); wait > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		writeErr(w, http.StatusTooManyRequests, fmt.Sprintf("Un test vient d'être fait : réessayez dans %d s.", int(wait.Seconds())+1))
		return false
	}
	if s.lastProbe == nil {
		s.lastProbe = map[model.ID]time.Time{}
	}
	for k, at := range s.lastProbe {
		if time.Since(at) >= probeGap {
			delete(s.lastProbe, k)
		}
	}
	s.lastProbe[user] = time.Now()
	return true
}

// monitorSettings : GET /api/monitors/{id}/settings : tous les réglages d'une URL, pour le formulaire de modification. Les listes
// et les fiches masquent les réglages privés aux comptes (HidePrivate) : sans cette route, les enregistrer les effacerait. Un
// compte ne la lit que pour une URL d'espace qu'il gère (droit vérifié par identify) : elle ne porte ni en-tête ni identifiant.
func (s *Server) monitorSettings(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	m, err := s.store.GetMonitor(r.Context(), id)
	if err != nil {
		dbErr(w, err)
		return
	}
	if !actorOf(r).admin() && m.SpaceID == 0 {
		writeErr(w, http.StatusForbidden, "droits insuffisants")
		return
	}
	writeJSON(w, http.StatusOK, m)
}

// probeResult : la réponse de « Tester sans enregistrer » : la mesure, ce que la réponse contenait (en-têtes, titre de la page) et
// chaque étape du parcours, telle que mesurée. Ce détail n'est ni enregistré ni montré au public.
type probeResult struct {
	model.Check
	Response probe.Response `json:"response"`
	Steps    []probe.Step   `json:"steps"`
}

// maxManualTimeout : le plus long délai d'une mesure faite pendant une requête (test, « Interroger maintenant ») : le serveur
// web abandonne une réponse après 70 s, l'API après 90 s.
const maxManualTimeout = 60

// pollGap : écart minimal entre deux « Interroger maintenant » de la même URL.
const pollGap = 10 * time.Second

// pollNow mesure l'URL tout de suite et enregistre la mesure comme une mesure normale. L'ouverture ou la fermeture
// d'un incident reste décidée par le checker, à partir des mesures enregistrées.
func (s *Server) pollNow(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	m, err := s.store.GetMonitor(r.Context(), id)
	if err != nil {
		dbErr(w, err)
		return
	}
	// Une mesure immédiate attend sa réponse dans la requête : au-delà de 60 s, le serveur web aurait abandonné avant elle.
	if m.TimeoutSeconds > maxManualTimeout {
		writeErr(w, http.StatusBadRequest, fmt.Sprintf("Le délai maximum de cette URL est de %d s : c'est trop long pour un contrôle immédiat (%d s au plus). Le prochain contrôle planifié mesurera l'URL.", m.TimeoutSeconds, maxManualTimeout))
		return
	}
	if m.Suspended {
		writeErr(w, http.StatusConflict, spaceSuspendedError)
		return
	}
	if m.Planned != nil && m.Planned.Mode == model.ModeSuspend {
		writeErr(w, http.StatusConflict, "Maintenance planifiée : les contrôles de cette URL sont suspendus jusqu'à la fin de la plage.")
		return
	}
	s.pollMu.Lock()
	if wait := pollGap - time.Since(s.lastPoll[id]); wait > 0 {
		s.pollMu.Unlock()
		w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		writeErr(w, http.StatusTooManyRequests, fmt.Sprintf("Une mesure vient d'être faite : réessayez dans %d s.", int(wait.Seconds())+1))
		return
	}
	if s.lastPoll == nil {
		s.lastPoll = map[model.ID]time.Time{}
	}
	for k, at := range s.lastPoll { // seules les mesures récentes comptent : la liste ne grossit pas avec le temps
		if time.Since(at) >= pollGap {
			delete(s.lastPoll, k)
		}
	}
	s.lastPoll[id] = time.Now()
	s.pollMu.Unlock()

	s.store.ResolveAuth(r.Context(), &m)
	s.tel.manual.Add(1) // hors des créneaux du checker : compté à part (voir telemetry.SlotCounts)
	// Le contrôle manuel est une exécution comme une autre : son run_id, rattaché à la requête par parent_id.
	ctx := logging.WithOp(r.Context(), logging.NewOp("run_id", "monitor_id", m.ID, "parent_id", logging.OpFrom(r.Context()).ID()))
	start := time.Now()
	logging.Trace(ctx, "", "check.started", "Contrôle manuel démarré", "origin", "manual")
	pctx, flush := probe.Journal(ctx)
	c := probe.Run(pctx, m)
	flush()
	if m.Planned != nil {
		c.PlannedID = m.Planned.OccurrenceID
	}
	finished := func(rawWrite, result string, args ...any) {
		args = append([]any{"origin", "manual", "target_result", result, "raw_write", rawWrite}, args...)
		if c.StatusCode != 0 {
			args = append(args, "http_status", c.StatusCode)
		}
		logging.Debug(ctx, "", "check.finished", "Contrôle manuel terminé", append(args, "probe_ms", c.TotalMs, "pipeline_ms", time.Since(start))...)
	}
	if r.Context().Err() != nil { // navigateur parti : résultat à ne pas enregistrer
		finished("not_attempted", "discarded", "reason", "client_gone")
		return
	}
	if err := s.store.InsertCheck(ctx, &c); err != nil {
		finished(db.WriteOutcome(err), probe.TargetResult(m, c))
		dbErr(w, err)
		return
	}
	finished("confirmed", probe.TargetResult(m, c), "check_id", c.ID)
	if len(c.Certs) > 0 { // un certificat tout juste renouvelé se lit sans attendre le contrôle suivant
		if err := s.store.SaveCerts(ctx, m, c.Certs, time.Now()); err != nil {
			logging.Error(ctx, "", "cert.save_failed", "enregistrement des certificats rencontrés", "err", err)
		}
	}
	writeJSON(w, http.StatusOK, c)
}

// ---------- checks & stats ----------

func (s *Server) listChecks(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := s.store.GetMonitor(r.Context(), id); err != nil {
		dbErr(w, err)
		return
	}
	var from, to, before *time.Time
	for key, dst := range map[string]**time.Time{"from": &from, "to": &to, "before": &before} {
		if v := r.URL.Query().Get(key); v != "" {
			if t, err := time.Parse(time.RFC3339Nano, v); err == nil { // date illisible : paramètre ignoré
				*dst = &t
			}
		}
	}
	// range : durée (5m, 24h, 7d), yesterday ou week (voir period) ; incompatible avec from et to.
	if r.URL.Query().Get("range") != "" {
		if from != nil || to != nil {
			writeErr(w, http.StatusBadRequest, "utiliser range ou from/to, pas les deux")
			return
		}
		f, t := period(r)
		from, to = &f, &t
	}
	// before_id : l'identifiant du dernier reçu, avec before = sa date : la page suivante ne saute aucune mesure de même date.
	var beforeID model.ID
	if v := r.URL.Query().Get("before_id"); v != "" && before != nil {
		beforeID, _ = model.ParseID(v) // illisible : 0, before reste une simple borne
	}
	started := time.Now()
	limit := queryInt(r, "limit", 100, 1000)
	checks, err := s.store.ListChecks(r.Context(), id, from, to, before, beforeID, limit)
	if err == nil && logging.Tracing() {
		args := []any{"monitor_id", id, "rows", len(checks), "count", limit, "source", "raw", "duration_ms", time.Since(started)}
		for key, t := range map[string]*time.Time{"from_utc": from, "to_utc": to} {
			if t != nil {
				args = append(args, key, *t)
			}
		}
		logging.Trace(r.Context(), "", "data.checks", "Page de mesures brutes lue", args...)
	}
	if err != nil {
		dbErr(w, err)
		return
	}
	ids := make([]model.ID, len(checks))
	for i, c := range checks {
		ids[i] = c.ID
	}
	kept, err := s.store.TracedChecks(r.Context(), ids)
	if err != nil {
		dbErr(w, err)
		return
	}
	for i := range checks {
		checks[i].Trace = kept[checks[i].ID]
	}
	shapeChecks(checks, s.proxyDisplay(r.Context()))
	writeJSON(w, http.StatusOK, checks)
}

func (s *Server) monitorStats(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	from, to := period(r)
	if _, err := s.store.GetMonitor(r.Context(), id); err != nil {
		dbErr(w, err)
		return
	}
	st, err := s.store.MonitorStats(r.Context(), id, from, to)
	if err != nil {
		dbErr(w, err)
		return
	}
	shapeStats(&st, s.proxyDisplay(r.Context()))
	writeJSON(w, http.StatusOK, st)
}

// monitorTLS : GET /api/monitors/{id}/tls. L'inspection TLS de l'hôte de l'URL (report null tant qu'aucune n'a réussi, ou pour
// une adresse http), ses derniers changements de certificat, et le certificat de chaque destination https de son parcours. Lisible
// comme la page de l'URL : le certificat d'un site est public, n'importe qui peut le lire en s'y connectant.
func (s *Server) monitorTLS(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	m, err := s.store.GetMonitor(r.Context(), id)
	if err != nil {
		dbErr(w, err)
		return
	}
	var out struct {
		db.MonitorTLS
		Destinations []model.DestCert `json:"destinations"`
	}
	if out.MonitorTLS, err = s.store.MonitorTLS(r.Context(), m); err != nil {
		dbErr(w, err)
		return
	}
	certs, err := s.store.MonitorCerts(r.Context(), []model.ID{id})
	if err != nil {
		dbErr(w, err)
		return
	}
	if out.Destinations = certs[id]; out.Destinations == nil {
		out.Destinations = []model.DestCert{}
	}
	writeJSON(w, http.StatusOK, out)
}

// ---------- alertes ----------

func (s *Server) getAlert(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	a, err := s.store.GetAlert(r.Context(), id)
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, a)
}

// putAlert remplace l'ensemble des réglages d'alerte de l'URL.
func (s *Server) putAlert(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	a := model.AlertSettings{AlertEnabled: true, FailureThreshold: 3}
	if !decodeBody(w, r, &a) {
		return
	}
	if err := validateAlert(&a); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.SetAlert(r.Context(), id, a); err != nil {
		dbErr(w, err)
		return
	}
	out, err := s.store.GetAlert(r.Context(), id)
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) listIncidents(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	if status != "open" && status != "resolved" {
		status = "" // liste blanche : open, resolved ; sinon tous les incidents (défaut)
	}
	monitorID, ok := queryID(w, r, "monitor_id")
	if !ok {
		return
	}
	domainID, ok := queryID(w, r, "domain_id")
	if !ok {
		return
	}
	var since, until *time.Time
	if r.URL.Query().Get("range") != "" {
		f, t := period(r)
		since, until = &f, &t
	}
	list, err := s.store.ListIncidents(r.Context(), status, monitorID, domainID, since, until, queryInt(r, "limit", 100, 1000))
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}
