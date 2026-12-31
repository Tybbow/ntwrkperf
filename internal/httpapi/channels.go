package httpapi

import (
	"context"
	"net/http"
	"slices"
	"time"

	"monitoring/internal/channel"
	"monitoring/internal/db"
	"monitoring/internal/model"
)

// Canaux d'alerte (webhook, Slack, Discord, Teams, Telegram, ntfy). L'adresse et les jetons ne sont jamais renvoyés :
// la liste ne montre que le nom du serveur. À la modification, un champ laissé vide garde sa valeur, un secret seulement si la
// destination ne change pas (voir channel.Config.Merge).

func (s *Server) listChannels(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListChannels(r.Context())
	if err != nil {
		dbErr(w, err)
		return
	}
	for i := range list {
		list[i] = channelView(r.Context(), list[i])
	}
	writeJSON(w, http.StatusOK, list)
}

// channelView retire d'un canal les domaines que l'auteur de la requête ne voit pas, et les compte. Un canal ne prévient jamais
// pour un domaine d'espace : il n'en reste que d'anciennes sélections.
func channelView(ctx context.Context, c model.Channel) model.Channel {
	if p, ok := db.PerimeterFrom(ctx); ok {
		c.Domains = slices.DeleteFunc(c.Domains, func(d model.DomainRef) bool {
			if !p.Read[d.ID] {
				c.HiddenDomains++
				return true
			}
			return false
		})
	}
	return c
}

// keepHidden : la liste demandée pour un canal, avec les domaines déjà suivis que l'auteur ne voit pas. kept sont les domaines
// actuels du canal. Faux : la demande ajoute un domaine qu'il ne voit pas.
func keepHidden(ctx context.Context, asked []model.ID, kept []model.DomainRef) ([]model.ID, bool) {
	p, ok := db.PerimeterFrom(ctx)
	if !ok {
		return asked, true
	}
	old := map[model.ID]bool{}
	for _, d := range kept {
		old[d.ID] = true
	}
	for _, id := range asked {
		if !p.Read[id] && !old[id] {
			return nil, false
		}
	}
	for _, d := range kept {
		if !p.Read[d.ID] && !slices.Contains(asked, d.ID) {
			asked = append(asked, d.ID)
		}
	}
	return asked, true
}

func (s *Server) createChannel(w http.ResponseWriter, r *http.Request) {
	in := db.ChannelInput{Enabled: true, AllDomains: true}
	if !decodeBody(w, r, &in) {
		return
	}
	if _, ok := keepHidden(r.Context(), in.DomainIDs, nil); !ok {
		writeErr(w, http.StatusBadRequest, "domaine inconnu")
		return
	}
	c, err := s.store.CreateChannel(r.Context(), in)
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, channelView(r.Context(), c))
}

// patchChannel : les champs absents gardent leur valeur.
func (s *Server) patchChannel(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	cur, err := s.store.GetChannel(r.Context(), id)
	if err != nil {
		dbErr(w, err)
		return
	}
	in := db.ChannelInput{Name: cur.Name, Kind: cur.Kind, Enabled: cur.Enabled, AllDomains: cur.AllDomains}
	for _, d := range cur.Domains {
		in.DomainIDs = append(in.DomainIDs, d.ID)
	}
	for _, g := range cur.Groups {
		in.GroupIDs = append(in.GroupIDs, g.ID)
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if in.DomainIDs, ok = keepHidden(r.Context(), in.DomainIDs, cur.Domains); !ok {
		writeErr(w, http.StatusBadRequest, "domaine inconnu")
		return
	}
	c, err := s.store.UpdateChannel(r.Context(), id, in)
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, channelView(r.Context(), c))
}

func (s *Server) deleteChannel(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.store.DeleteChannel(r.Context(), id); err != nil {
		dbErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// testChannel : POST /api/channels/test {id?, kind, config} : envoie un message de test, sans rien enregistrer. Avec id,
// les champs laissés vides de config viennent du canal enregistré (on teste sans ressaisir les secrets, sauf vers une autre
// destination : refusé avant toute connexion) et le résultat est noté sur le canal. Répond {ok} ou {ok: false, error}.
func (s *Server) testChannel(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID     *model.ID      `json:"id"`
		Kind   string         `json:"kind"`
		Config channel.Config `json:"config"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	cfg := in.Config
	if in.ID != nil {
		var err error
		if cfg, err = s.store.MergedConfig(r.Context(), *in.ID, in.Kind, cfg); err != nil {
			dbErr(w, err)
			return
		}
	}
	if err := cfg.Clean(in.Kind); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	sendErr := channel.Send(ctx, in.Kind, cfg, channel.TestMessage(s.mailCfg(ctx).Lang))
	if in.ID != nil {
		_ = s.store.SetChannelResult(r.Context(), *in.ID, sendErr)
	}
	if sendErr != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": sendErr.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
