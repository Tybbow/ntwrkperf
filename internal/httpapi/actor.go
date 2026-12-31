package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"monitoring/internal/auth"
	"monitoring/internal/db"
	"monitoring/internal/model"
)

// Qui fait la requête ? Le serveur web ajoute la clé d'API à toutes ses requêtes. Quand le visiteur est un compte connecté, il ajoute
// aussi son jeton de session (en-tête X-User-Token) : l'API retrouve le compte et son périmètre (les domaines des groupes de domaines
// ouverts à ses groupes d'utilisateurs). Sans jeton, la requête vient d'un script ou de l'administration de secours : elle administre le
// site. Un compte du groupe administrateur a les mêmes droits. Aucun des trois ne voit le contenu des espaces privés (voir
// db.AdminPerimeter) : un administrateur ne lit et ne gère un espace que s'il en est membre.
//
// Quand un script présente la clé d'API personnelle d'un compte, le serveur web la transmet (en-tête X-User-Key) : la requête lit ce
// que voit ce compte, et rien d'autre. Elle n'écrit jamais et ne lit ni le compte, ni ses espaces, ni les réglages, même pour un
// administrateur.
//
// Un visiteur sans compte (en-tête X-Visitor posé par le serveur web) ne voit que les domaines publics : ceux du site, et ceux des
// espaces rendus publics. Un compte ordinaire :
//  - lit (listes d'URL, mesures, incidents…) : ces domaines publics et les siens en mode public ou interne, ses seuls domaines en
//    mode privé ; ses domaines sont ceux de ses espaces et des groupes de domaines ouverts à ses groupes d'utilisateurs ;
//  - gère (modifier, mettre en pause, interroger, supprimer une URL) les domaines ouverts en « manage » et ceux de ses espaces où il
//    est admin ; il ajoute des URL dans ses espaces (voir spaces.go) ;
//  - ne fait rien d'autre : réglages, comptes, abonnés, connecteurs lui sont refusés.

const (
	userTokenHeader = "X-User-Token"
	visitorHeader   = "X-Visitor"  // « 1 » : la requête vient d'un visiteur sans compte (posé par le serveur web)
	userKeyHeader   = "X-User-Key" // la clé d'API personnelle présentée par un script
)

// actor : l'auteur d'une requête.
type actor struct {
	user      *model.User // nil : script, administration de secours, ou visiteur
	visitor   bool        // visiteur sans compte
	key       bool        // clé d'API personnelle : lecture seule
	perimeter db.Perimeter
}

// admin : peut tout faire (compte administrateur, ou requête sans compte qui n'est pas un visiteur).
func (a *actor) admin() bool { return !a.visitor && !a.key && (a.user == nil || a.user.Admin) }

type actorKey struct{}

func actorOf(r *http.Request) *actor {
	if a, ok := r.Context().Value(actorKey{}).(*actor); ok {
		return a
	}
	return &actor{}
}

const idRe = `[0-9A-Za-z]{10}`

// Ce qu'un compte ordinaire peut lire : le reste (réglages, abonnés, connecteurs, journaux, comptes…) est réservé aux administrateurs.
var userReads = regexp.MustCompile(`^/api/(overview|site|domains|domains/(series|stats)|domains/` + idRe + `|domains/` + idRe + `/(series|stats|icon|tls)` +
	`|monitors|monitors/` + idRe + `|monitors/` + idRe + `/(checks|checks/` + idRe + `/trace|export|stats|series|errors|codes|alert|tls)` +
	`|groups|groups/(overview|series|incidents|dependencies)|maintenance/next|incidents|subscription|auth/me|auth/account|auth/subscriptions|auth/keys|spaces|spaces/` + idRe + `/members)$`)

// Ce que lit une clé d'API personnelle : les domaines, les URL, leurs mesures, les groupes et les incidents.
var keyReads = regexp.MustCompile(`^/api/(overview|site|domains|domains/(series|stats)|domains/` + idRe + `|domains/` + idRe + `/(series|stats|icon|tls)` +
	`|monitors|monitors/` + idRe + `|monitors/` + idRe + `/(checks|checks/` + idRe + `/trace|export|stats|series|errors|codes|alert|tls)` +
	`|groups|groups/(overview|series|incidents|dependencies)|incidents)$`)

// Ce qu'un compte ordinaire peut écrire, hors gestion d'une URL : fermer sa session et gérer son propre abonnement aux alertes.
var userWrites = regexp.MustCompile(`^POST /api/(auth/logout|subscriptions|subscription/(confirm|unsubscribe|language))$`)

// Ce que seul un compte fait (jamais un visiteur) : ajouter une URL dans un espace, la tester avant, gérer les membres d'un espace. Les
// droits précis (admin de l'espace, restrictions des URL d'espace) sont vérifiés par chaque appel.
var accountWrites = regexp.MustCompile(`^(POST /api/monitors|POST /api/probe|POST /api/auth/(password|preferences|profile|views|keys)|DELETE /api/auth/keys/` + idRe + `|PUT /api/auth/subscriptions|DELETE /api/auth/account|POST /api/spaces/` + idRe + `/members|(PATCH|DELETE) /api/spaces/` + idRe + `/members/` + idRe + `)$`)

// Gestion d'une URL : modifier, supprimer, interroger tout de suite, réglages complets, maintenances planifiées (lecture comprise :
// noms et commentaires sont internes). Le domaine de l'URL doit être ouvert en « manage ».
var userManages = regexp.MustCompile(`^(PATCH|DELETE) /api/monitors/(` + idRe + `)$|^POST /api/monitors/(` + idRe + `)/poll$|^(PATCH|DELETE) /api/domains/(` + idRe + `)$` +
	`|^GET /api/monitors/(` + idRe + `)/settings$` +
	`|^(GET|POST|PATCH|DELETE) /api/monitors/` + idRe + `/maintenance(/[0-9A-Za-z/]+)?$`)

var resourcePath = regexp.MustCompile(`^/api/(domains|monitors)/(` + idRe + `)(/|$)`)

// identify retrouve le compte d'un jeton de session (ou le visiteur), calcule son périmètre et applique ses droits.
func (s *Server) identify(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok := r.Header.Get(userTokenHeader)
		ctx := r.Context()
		// Une clé personnelle passe avant tout le reste : elle ne peut que restreindre.
		if key := r.Header.Get(userKeyHeader); key != "" {
			s.serveKey(w, r, next, key)
			return
		}
		script := tok == "" && r.Header.Get(visitorHeader) != "1" // script ou administration de secours
		// Hors de l'API, et pour le relais des journaux du site, appelé sans cesse, il n'y a rien à limiter.
		if script && (!strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/api/logs/ingest") {
			next.ServeHTTP(w, r)
			return
		}
		private := s.privateMode(ctx)
		a := &actor{}
		if script {
			var err error
			if a.perimeter, err = s.store.AdminPerimeter(ctx, nil, private); err != nil {
				dbErr(w, err)
				return
			}
		} else if tok == "" {
			a.visitor = true
			a.perimeter = db.Perimeter{Read: map[model.ID]bool{}}
			if !private {
				var err error
				if a.perimeter, err = s.store.VisitorPerimeter(ctx); err != nil {
					dbErr(w, err)
					return
				}
			}
		} else {
			u, err := s.store.SessionUser(ctx, auth.Digest(tok))
			if errors.Is(err, sql.ErrNoRows) {
				writeErr(w, http.StatusUnauthorized, "session expirée : reconnectez-vous")
				return
			}
			if err != nil { // base injoignable : la session est peut-être valide, le serveur web ne doit pas effacer le cookie
				dbErr(w, err)
				return
			}
			a.user = &u
			// /api/auth/me ne renvoie que le compte : le serveur web le demande à chaque requête, inutile d'y calculer le périmètre.
			if !(r.Method == http.MethodGet && r.URL.Path == "/api/auth/me") {
				if a.perimeter, err = s.store.UserPerimeter(ctx, u, private); err != nil {
					dbErr(w, err)
					return
				}
			}
		}
		if a.admin() {
			if !s.inPerimeter(w, r, a, false) {
				return
			}
		} else if !s.userMayCall(w, r, a) {
			return
		}
		ctx = db.WithPerimeter(ctx, a.perimeter) // les lectures ne rendent que son périmètre
		next.ServeHTTP(w, r.WithContext(context.WithValue(ctx, actorKey{}, a)))
	})
}

// serveKey : la requête d'un script qui présente la clé personnelle d'un compte.
func (s *Server) serveKey(w http.ResponseWriter, r *http.Request, next http.Handler, key string) {
	ctx := r.Context()
	u, err := s.store.APIKeyUser(ctx, auth.Digest(key))
	if errors.Is(err, sql.ErrNoRows) {
		writeErr(w, http.StatusUnauthorized, "clé d'API invalide")
		return
	}
	if err != nil {
		dbErr(w, err)
		return
	}
	a := &actor{user: &u, key: true}
	if a.perimeter, err = s.store.UserPerimeter(ctx, u, s.privateMode(ctx)); err != nil {
		dbErr(w, err)
		return
	}
	if !s.userMayCall(w, r, a) {
		return
	}
	ctx = db.WithPerimeter(ctx, a.perimeter)
	next.ServeHTTP(w, r.WithContext(context.WithValue(ctx, actorKey{}, a)))
}

// userMayCall : l'appel d'un compte ordinaire ou d'un visiteur est-il permis ? Écrit la réponse d'erreur sinon.
func (s *Server) userMayCall(w http.ResponseWriter, r *http.Request, a *actor) bool {
	call := r.Method + " " + r.URL.Path
	manage := userManages.MatchString(call)
	switch {
	case a.key:
		if r.Method != http.MethodGet || !keyReads.MatchString(r.URL.Path) {
			writeErr(w, http.StatusForbidden, "droits insuffisants")
			return false
		}
	case r.Method == http.MethodGet && userReads.MatchString(r.URL.Path):
	case userWrites.MatchString(call):
	case !a.visitor && (manage || accountWrites.MatchString(call)):
	default:
		writeErr(w, http.StatusForbidden, "droits insuffisants")
		return false
	}
	return s.inPerimeter(w, r, a, manage)
}

// inPerimeter : une URL ou un domaine précis doit être dans le périmètre (lecture, ou « manage » pour une écriture et pour les
// réglages). manage : la lecture demandée est réservée à qui gère. Écrit la réponse d'erreur sinon.
func (s *Server) inPerimeter(w http.ResponseWriter, r *http.Request, a *actor, manage bool) bool {
	call := r.Method + " " + r.URL.Path
	manage = manage || userManages.MatchString(call)
	m := resourcePath.FindStringSubmatch(r.URL.Path)
	if m == nil {
		return true
	}
	id, ok := model.ParseID(m[2])
	if !ok {
		writeErr(w, http.StatusNotFound, "introuvable")
		return false
	}
	domain := id
	if m[1] == "monitors" {
		var err error
		if domain, err = s.store.MonitorDomain(r.Context(), id); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				writeErr(w, http.StatusNotFound, "introuvable")
			} else {
				dbErr(w, err)
			}
			return false
		}
	}
	if !a.perimeter.Read[domain] {
		writeErr(w, http.StatusNotFound, "introuvable") // on ne dit pas qu'il existe
		return false
	}
	if (manage || r.Method != http.MethodGet) && !a.perimeter.Manage[domain] {
		writeErr(w, http.StatusForbidden, "droits insuffisants")
		return false
	}
	return true
}

// privateMode : le site est-il en mode privé ? Relu au plus toutes les 3 secondes. Sur une erreur de lecture, le dernier mode lu
// reste ; tant qu'aucun n'a pu être lu (base injoignable au démarrage), le site est traité comme privé : on ne montre rien
// plutôt que trop.
func (s *Server) privateMode(ctx context.Context) bool {
	s.modeMu.Lock()
	defer s.modeMu.Unlock()
	if time.Since(s.modeAt) < 3*time.Second {
		return s.modePrivate
	}
	if on, err := s.store.Private(ctx); err == nil {
		s.modePrivate, s.modeAt, s.modeKnown = on, time.Now(), true
	} else if !s.modeKnown {
		return true
	}
	return s.modePrivate
}

// resetMode oublie le mode en cache : le nouveau mode compte tout de suite.
func (s *Server) resetMode() {
	s.modeMu.Lock()
	s.modeAt = time.Time{}
	s.modeMu.Unlock()
}
