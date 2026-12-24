package httpapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"monitoring/internal/favicon"
	"monitoring/internal/model"
)

// Icône d'un domaine (vue « Favicons »). Elle est cherchée sur le site à l'ajout d'une URL, en tâche de fond ; le
// formulaire d'une URL permet aussi de la saisir à la main (champ icon_url, adresse d'une image).

// GET /api/domains/{id}/icon : l'image. L'interface ajoute ?v=<icon_v> à l'adresse : l'image est mise en cache par le
// navigateur et le numéro change avec elle.
func (s *Server) domainIcon(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	data, ctype, updated, err := s.store.IconImage(r.Context(), id)
	if err != nil {
		dbErr(w, err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", ctype)
	h.Set("Cache-Control", "public, max-age=86400")
	h.Set("X-Content-Type-Options", "nosniff")
	// Un SVG ouvert directement dans le navigateur ne doit exécuter aucun script.
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	http.ServeContent(w, r, "", updated, bytes.NewReader(data))
}

// POST /api/favicon {"url": "https://exemple.fr/"} : cherche le favicon du site, sans rien enregistrer (champ « Icône »
// des formulaires). Réponse : icon_url (adresse trouvée) et preview (image en data:) ; deux champs vides si rien n'est trouvé.
// Avec {"icon_url": "https://…/favicon.png"} : vérifie cette image-là (celle qu'on a saisie) au lieu de chercher sur le site.
func (s *Server) findFavicon(w http.ResponseWriter, r *http.Request) {
	var in struct {
		URL     string `json:"url"`
		IconURL string `json:"icon_url"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	if raw := strings.TrimSpace(in.IconURL); raw != "" {
		out := map[string]string{"icon_url": "", "preview": "", "reason": ""}
		ic, err := favicon.Fetch(ctx, raw)
		var se favicon.StatusError
		switch {
		case err == nil:
			out["icon_url"] = ic.URL
			out["preview"] = "data:" + ic.ContentType + ";base64," + base64.StdEncoding.EncodeToString(ic.Data)
		case errors.As(err, &se):
			out["reason"] = "Cette adresse a répondu " + statusText(se.Code) + ", pas une image."
		default:
			out["reason"] = "Cette adresse ne renvoie pas une image utilisable (PNG, ICO, SVG, GIF, JPEG ou WebP, 512 Ko au plus)."
		}
		writeJSON(w, http.StatusOK, out)
		return
	}
	// reason : le message complet à afficher, pourquoi il n'y a pas d'icône quand la page du site n'a pas répondu 200 (403 anti-robot, 404, 5xx) ou n'a pas
	// répondu du tout. Vide quand une icône est trouvée, ou quand la page est lue et n'en a simplement pas.
	out := map[string]string{"icon_url": "", "preview": "", "reason": ""}
	ic, err := favicon.Find(ctx, in.URL)
	var nf *favicon.NotFoundError
	switch {
	case err == nil:
		out["icon_url"] = ic.URL
		out["preview"] = "data:" + ic.ContentType + ";base64," + base64.StdEncoding.EncodeToString(ic.Data)
	case errors.As(err, &nf) && nf.Challenge != "":
		out["reason"] = "Le site répond par une page anti-robot (" + nf.Challenge + ") au lieu de sa vraie page : son icône ne peut pas être cherchée. Saisissez l'adresse de l'image, puis « Vérifier l'icône »."
	case errors.As(err, &nf) && nf.Unreachable:
		out["reason"] = "Le site ne répond pas (délai dépassé, nom introuvable ou connexion refusée). Aucune icône trouvée."
	case errors.As(err, &nf) && nf.Status != 0:
		out["reason"] = "Le site a répondu " + statusText(nf.Status) + ". Aucune icône trouvée."
	}
	writeJSON(w, http.StatusOK, out)
}

// statusText : un code HTTP avec ce qu'il veut dire, quand c'est utile (« 403 (accès refusé, souvent un filtrage des robots) »).
func statusText(code int) string {
	switch {
	case code == 401 || code == 403 || code == 429:
		return fmt.Sprintf("%d (accès refusé, souvent un filtrage des robots)", code)
	case code == 404:
		return "404 (page introuvable)"
	case code >= 500:
		return fmt.Sprintf("%d (erreur du serveur)", code)
	}
	return fmt.Sprint(code)
}

// manualIcon télécharge l'icône saisie dans un formulaire. Champ vide : nil, true (recherche automatique).
// Adresse inutilisable : la réponse d'erreur est envoyée et false retourné.
func manualIcon(ctx context.Context, w http.ResponseWriter, raw string) (*model.Icon, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, true
	}
	ic, err := favicon.Fetch(ctx, raw)
	if err != nil {
		msg := "icône : cette adresse ne renvoie pas une image utilisable (PNG, ICO, SVG, GIF, JPEG ou WebP, 512 Ko au plus)"
		var se favicon.StatusError
		if errors.As(err, &se) { // le serveur a répondu autre chose que 200 : on le dit
			msg = "icône : cette adresse a répondu " + statusText(se.Code) + ", pas une image"
		}
		writeErr(w, http.StatusBadRequest, msg)
		return nil, false
	}
	return ic, true
}

// setIcon applique l'icône d'un formulaire : saisie (enregistrée telle quelle), ou nil (recherche automatique).
func (s *Server) setIcon(ctx context.Context, domainID model.ID, pageURL string, icon *model.Icon) error {
	if icon == nil {
		s.searchIcon(domainID, pageURL)
		return nil
	}
	return s.store.SaveIcon(ctx, domainID, *icon, true)
}

// searchSpaceIcon : la recherche d'icône d'un domaine d'espace, demandée à l'ajout de l'URL. Aucune adresse interne n'est
// jointe (favicon.FindRestricted). Rien n'est fait si le domaine a déjà une icône.
func (s *Server) searchSpaceIcon(domainID model.ID, pageURL string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		if none, err := s.store.HasNoIcon(ctx, domainID); err != nil || !none {
			return
		}
		ic, err := favicon.RefreshRestricted(ctx, s.store, domainID, pageURL)
		switch {
		case err != nil:
			slog.Error("icône du domaine d'espace", "event", "icons.failed", "domain_id", domainID, "err", err)
		case ic != nil:
			slog.Info("icône trouvée", "event", "icons.found", "domain_id", domainID, "bytes", len(ic.Data))
		default:
			slog.Info("aucune icône trouvée", "event", "icons.missing", "domain_id", domainID)
		}
	}()
}

// searchIcon cherche l'icône d'un domaine sur son site, sans faire attendre la requête en cours. Rien n'est fait si le
// domaine en a déjà une, ou si elle a été saisie à la main.
func (s *Server) searchIcon(domainID model.ID, pageURL string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		if need, err := s.store.NeedsIcon(ctx, domainID); err != nil || !need {
			return
		}
		ic, err := favicon.Refresh(ctx, s.store, domainID, pageURL)
		switch {
		case err != nil:
			slog.Error("icône du domaine", "event", "icons.failed", "domain_id", domainID, "err", err)
		case ic != nil:
			slog.Info("icône trouvée", "event", "icons.found", "domain_id", domainID, "bytes", len(ic.Data))
		default:
			slog.Info("aucune icône trouvée", "event", "icons.missing", "domain_id", domainID)
		}
	}()
}
