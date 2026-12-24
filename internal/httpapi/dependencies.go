package httpapi

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"monitoring/internal/db"
	"monitoring/internal/model"
)

// Dépendances fonctionnelles entre groupes : la couche facultative de la carte (voir model.GroupDependency). Lecture libre,
// limitée au périmètre du lecteur ; écriture réservée à l'administration (les routes d'écriture ne sont pas ouvertes aux
// comptes ordinaires, voir actor.go). Rien ici ne touche aux états, aux incidents, aux alertes ni aux notifications.

// dependencyView : GET /api/groups/dependencies. Enabled faux : la couche est coupée (Paramètres > Site public >
// Affichages), et rien d'autre n'est rendu. Impacts : pour chaque groupe, les groupes touchés qu'il atteint par ses
// dépendances, d'après les états de GET /api/groups/overview (même calcul, même périmètre).
type dependencyView struct {
	Enabled bool                     `json:"enabled"`
	Edges   []model.GroupDependency  `json:"edges"`
	Impacts []model.DependencyImpact `json:"impacts"`
}

func (s *Server) listDependencies(w http.ResponseWriter, r *http.Request) {
	out := dependencyView{Edges: []model.GroupDependency{}, Impacts: []model.DependencyImpact{}}
	on, err := s.store.Dependencies(r.Context())
	if err != nil {
		dbErr(w, err)
		return
	}
	out.Enabled = on
	if !on {
		writeJSON(w, http.StatusOK, out)
		return
	}
	if out.Edges, err = s.store.ListDependencies(r.Context()); err != nil {
		dbErr(w, err)
		return
	}
	if len(out.Edges) > 0 {
		groups, err := s.groupOverviews(r.Context())
		if err != nil {
			dbErr(w, err)
			return
		}
		status := map[model.ID]string{}
		for _, g := range groups {
			if !g.Ungrouped {
				status[g.ID] = g.Status
			}
		}
		// Une dépendance dont un groupe a disparu entre deux lectures n'est pas suivie (absent de status).
		if imp := model.DependencyImpacts(out.Edges, status); imp != nil {
			out.Impacts = imp
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// createDependency : POST /api/groups/dependencies {group_id, depends_on, label, required} : group_id dépend désormais de
// depends_on. 400 pour un groupe qui dépendrait de lui-même, un groupe inconnu, un doublon ou une boucle (le message
// donne le chemin de la boucle).
func (s *Server) createDependency(w http.ResponseWriter, r *http.Request) {
	var in struct {
		GroupID   model.ID `json:"group_id"`
		DependsOn model.ID `json:"depends_on"`
		Label     string   `json:"label"`
		Required  *bool    `json:"required"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	required := in.Required == nil || *in.Required // indispensable par défaut
	d, err := s.store.CreateDependency(r.Context(), in.GroupID, in.DependsOn, in.Label, required)
	var cyc *db.CycleError
	if errors.As(err, &cyc) {
		writeErr(w, http.StatusBadRequest, s.cycleMessage(r, in.GroupID, cyc.Path))
		return
	}
	if err != nil {
		dbErr(w, err)
		return
	}
	slog.Info("dépendance ajoutée", "event", "config.dependency_added", "dependency_id", d.ID, "group_id", d.GroupID, "depends_on_id", d.DependsOn, "required", d.Required)
	writeJSON(w, http.StatusCreated, d)
}

// cycleMessage : « cette dépendance formerait une boucle : A → B → C → A » (A dépend de B, qui dépend de C…).
func (s *Server) cycleMessage(r *http.Request, from model.ID, path []model.ID) string {
	names := map[model.ID]string{}
	if gs, err := s.store.ListGroups(r.Context()); err == nil {
		for _, g := range gs {
			names[g.ID] = g.Name
		}
	}
	parts := []string{names[from]}
	for _, id := range path {
		parts = append(parts, names[id])
	}
	return "cette dépendance formerait une boucle : " + strings.Join(parts, " → ")
}

// updateDependency : PATCH /api/groups/dependencies/{id} {label?, required?}.
func (s *Server) updateDependency(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Label    *string `json:"label"`
		Required *bool   `json:"required"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if in.Label == nil && in.Required == nil {
		writeErr(w, http.StatusBadRequest, "label ou required requis")
		return
	}
	d, err := s.store.UpdateDependency(r.Context(), id, in.Label, in.Required)
	if err != nil {
		dbErr(w, err)
		return
	}
	slog.Info("dépendance modifiée", "event", "config.dependency_changed", "dependency_id", d.ID, "required", d.Required)
	writeJSON(w, http.StatusOK, d)
}

// deleteDependency : DELETE /api/groups/dependencies/{id}.
func (s *Server) deleteDependency(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.store.DeleteDependency(r.Context(), id); err != nil {
		dbErr(w, err)
		return
	}
	slog.Info("dépendance supprimée", "event", "config.dependency_removed", "dependency_id", id)
	w.WriteHeader(http.StatusNoContent)
}
