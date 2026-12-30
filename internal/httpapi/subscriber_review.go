package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"regexp"
	"sync"

	"monitoring/internal/logging"
	"monitoring/internal/model"
)

// Un changement de droits prend effet au prochain envoi, sans rien écrire : les droits des abonnés se relisent à ce moment-là
// (voir db.SubscriberRights). La revue ne décide donc de rien, elle inscrit au journal quel abonné a des abonnements suspendus
// depuis ce changement, et lequel les retrouve. Ni adresse, ni nom de domaine.

// rightsWrites : les écritures qui peuvent changer ce que voit une adresse : le mode du site, la composition des groupes, les
// comptes et leurs groupes, les membres d'un espace, la visibilité d'un domaine. L'ajout d'une URL dans des groupes appelle la
// revue lui-même (createMonitor) : la plupart des ajouts ne changent aucun droit.
var rightsWrites = regexp.MustCompile(`^(PUT /api/settings/site|PUT /api/groups/` + idRe + `/(domains|parent)|DELETE /api/groups/` + idRe +
	`|PATCH /api/domains/` + idRe + `|(POST|PATCH|DELETE) /api/user-groups(/` + idRe + `)?|(POST|PATCH|DELETE) /api/users(/` + idRe + `)?` +
	`|(POST|DELETE) /api/spaces/` + idRe + `/members(/` + idRe + `)?|POST /api/auth/(invite/accept|oidc/callback)|DELETE /api/auth/account)$`)

// subscriptionKey : un abonnement : l'abonné, et le domaine, le groupe ou rien (tous les domaines).
type subscriptionKey struct{ subscriber, domain, group model.ID }

// reviewState : les abonnements suspendus à la dernière revue (nil : aucune revue encore).
type reviewState struct {
	mu   sync.Mutex
	held map[subscriptionKey]bool
}

// reviewRights relit les droits des abonnés après une écriture qui peut les changer.
func (s *Server) reviewRights(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !rightsWrites.MatchString(r.Method + " " + r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		if sw.status < 300 {
			s.ReviewSubscribers(context.WithoutCancel(r.Context()))
		}
	})
}

// ReviewSubscribers compare les abonnements suspendus avec ceux de la revue précédente et inscrit les changements au journal. La
// première revue, au démarrage de l'API, ne donne que leur nombre.
func (s *Server) ReviewSubscribers(ctx context.Context) {
	s.review.mu.Lock()
	defer s.review.mu.Unlock()
	subs, err := s.store.MarkedSubscribers(ctx)
	if err != nil {
		slog.Error("revue des abonnements impossible", "event", "subscription.review_failed", "err", err)
		return
	}
	now, held := subscriptionStates(subs), map[subscriptionKey]bool{}
	before := s.review.held
	suspended, resumed := map[model.ID]int{}, map[model.ID]int{} // par abonné : ce qui a changé
	for k, off := range now {
		if off {
			held[k] = true
		}
		switch {
		case off && !before[k]:
			suspended[k.subscriber]++
		case !off && before[k]:
			resumed[k.subscriber]++
		}
	}
	s.review.held = held
	if before == nil {
		if len(held) > 0 {
			slog.Warn("des abonnements par mail sont suspendus : l'adresse n'a pas le droit de suivre ces domaines. À régulariser dans "+
				"Paramètres > Notifications > Abonnés", "event", "subscription.suspended", "reason", "not_authorized", "count", len(held))
		}
		return
	}
	for id, n := range suspended {
		logging.Info(ctx, "", "subscription.suspended", "abonnements suspendus : les droits ont changé", "subscriber_id", id, "reason", "not_authorized", "count", n)
	}
	for id, n := range resumed {
		logging.Info(ctx, "", "subscription.resumed", "abonnements repris : les droits ont changé", "subscriber_id", id, "count", n)
	}
}

// subscriptionStates : chaque abonnement, et s'il est suspendu.
func subscriptionStates(subs []model.Subscriber) map[subscriptionKey]bool {
	out := map[subscriptionKey]bool{}
	for _, sub := range subs {
		for _, d := range sub.Domains {
			out[subscriptionKey{subscriber: sub.ID, domain: d.ID}] = d.Suspended
		}
		for _, g := range sub.Groups {
			out[subscriptionKey{subscriber: sub.ID, group: g.ID}] = g.Suspended
		}
		if sub.AllDomains {
			out[subscriptionKey{subscriber: sub.ID}] = sub.AllLimited || sub.AllSuspended
		}
	}
	return out
}
