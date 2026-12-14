package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/model"
)

// Conservation des mesures : combien de temps chaque niveau de précision est gardé (voir db/retention.go).

type tierView struct {
	Rows   int64      `json:"rows"`
	Bytes  int64      `json:"bytes"`
	Oldest *time.Time `json:"oldest"` // la plus ancienne ligne gardée
}

type retentionView struct {
	model.Retention
	Defaults model.Retention `json:"defaults"`
	Stored   bool            `json:"stored"` // faux : les valeurs d'origine
	// Unreadable : le réglage enregistré est illisible ; le checker ne cumule ni ne purge rien tant qu'il n'est pas remplacé.
	Unreadable bool                `json:"unreadable,omitempty"`
	Usage      map[string]tierView `json:"usage"` // raw, hourly, daily
}

func (s *Server) retentionView(r *http.Request) (retentionView, error) {
	ret, err := s.store.Retention(r.Context())
	unreadable := errors.Is(err, db.ErrRetentionUnreadable) // affiché pour être corrigé
	if err != nil && !unreadable {
		return retentionView{}, err
	}
	_, found, err := s.store.Setting(r.Context(), "retention")
	if err != nil {
		return retentionView{}, err
	}
	u, err := s.store.RetentionUsage(r.Context())
	if err != nil {
		return retentionView{}, err
	}
	return retentionView{Retention: ret, Defaults: model.DefaultRetention(), Stored: found, Unreadable: unreadable, Usage: map[string]tierView{
		"raw":    {u.Raw.Rows, u.Raw.Bytes, u.OldestRaw},
		"hourly": {u.Hourly.Rows, u.Hourly.Bytes, u.OldestHourly},
		"daily":  {u.Daily.Rows, u.Daily.Bytes, u.OldestDaily},
	}}, nil
}

// getRetention : GET /api/settings/retention.
func (s *Server) getRetention(w http.ResponseWriter, r *http.Request) {
	v, err := s.retentionView(r)
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// putRetention : PUT /api/settings/retention {raw_days, hourly_days, daily_days} : un champ absent garde sa valeur d'origine.
func (s *Server) putRetention(w http.ResponseWriter, r *http.Request) {
	ret := model.DefaultRetention()
	if !decodeBody(w, r, &ret) {
		return
	}
	if err := s.store.SetRetention(r.Context(), ret); err != nil {
		dbErr(w, err)
		return
	}
	s.getRetention(w, r)
}

// deleteRetention : DELETE /api/settings/retention : retour à la conservation d'origine.
func (s *Server) deleteRetention(w http.ResponseWriter, r *http.Request) {
	if err := s.store.ResetRetention(r.Context()); err != nil {
		dbErr(w, err)
		return
	}
	s.getRetention(w, r)
}

// minStep : la tranche la plus fine qu'une série peut avoir sur une période qui commence à `from`. Au-delà de la durée des
// mesures brutes, seuls des cumuls d'une heure existent ; au-delà de celle des cumuls d'une heure, des cumuls d'un jour.
func (s *Server) minStep(ctx context.Context, from time.Time) time.Duration {
	ret, err := s.store.Retention(ctx)
	if err != nil {
		ret = model.DefaultRetention()
	}
	age := time.Since(from)
	day := 24 * time.Hour
	switch {
	case age > time.Duration(max(ret.RawDays, ret.HourlyDays))*day:
		return day
	case age > time.Duration(ret.RawDays)*day:
		return time.Hour
	}
	return 0
}
