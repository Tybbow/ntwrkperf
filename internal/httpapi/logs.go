package httpapi

import (
	"cmp"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/logging"
	"monitoring/internal/version"
)

// Journaux (Paramètres > Système > Journaux) : réglages, état des fichiers, aperçu et archive pour le support (zip, avec
// anonymisation facultative), et réception des lignes du serveur web, qui n'a pas accès au dossier des journaux.

// logSettings : GET /api/settings/logs.
func (s *Server) logSettings(w http.ResponseWriter, r *http.Request) {
	cfg, stored, err := s.store.LogsConfig(r.Context())
	if err != nil {
		dbErr(w, err)
		return
	}
	out := map[string]any{"config": cfg, "defaults": logging.Default(), "stored": stored}
	if s.Logs != nil {
		out["status"] = s.Logs.Status()
	} else {
		out["status"] = logging.Status{Files: []logging.FileInfo{}}
	}
	writeJSON(w, http.StatusOK, out)
}

// putLogs : PUT /api/settings/logs. Les champs absents gardent leur valeur en vigueur.
func (s *Server) putLogs(w http.ResponseWriter, r *http.Request) {
	cfg, _, err := s.store.LogsConfig(r.Context())
	if err != nil {
		dbErr(w, err)
		return
	}
	if !decodeBody(w, r, &cfg) {
		return
	}
	if err := s.store.SaveLogs(r.Context(), cfg); err != nil {
		dbErr(w, err)
		return
	}
	if s.Logs != nil {
		s.Logs.Apply(cfg)
	}
	s.logSettings(w, r)
}

// deleteLogs : DELETE /api/settings/logs : valeurs d'origine.
func (s *Server) deleteLogs(w http.ResponseWriter, r *http.Request) {
	if err := s.store.ResetLogs(r.Context()); err != nil {
		dbErr(w, err)
		return
	}
	if s.Logs != nil {
		s.Logs.Apply(logging.Default())
	}
	s.logSettings(w, r)
}

// anonymizer : l'anonymisation demandée (?anonymize=1, par défaut), ou nil.
func (s *Server) anonymizer(r *http.Request) (*logging.Anonymizer, error) {
	if q := r.URL.Query().Get("anonymize"); q == "0" || q == "false" {
		return nil, nil
	}
	known, err := s.store.AnonymizerData(r.Context(), s.DNSEnv, s.mailCfg(r.Context()).PublicURL)
	if err != nil {
		return nil, err
	}
	return logging.NewAnonymizer(known), nil
}

// hiddenHosts : les hôtes que l'auteur de la demande ne voit pas, à retirer des journaux qu'on lui remet.
func (s *Server) hiddenHosts(r *http.Request) (*logging.Hidden, error) {
	p, ok := db.PerimeterFrom(r.Context())
	if !ok {
		return nil, nil
	}
	hidden, visible, err := s.store.Hosts(r.Context(), p)
	if err != nil {
		return nil, err
	}
	return logging.NewHidden(hidden, visible), nil
}

// logPreview : GET /api/logs/preview?anonymize=1 : les dernières lignes du journal, telles que l'archive les contiendrait.
func (s *Server) logPreview(w http.ResponseWriter, r *http.Request) {
	if s.Logs == nil || s.Logs.Dir() == "" {
		writeJSON(w, http.StatusOK, map[string]any{"lines": []string{}})
		return
	}
	anon, err := s.anonymizer(r)
	if err != nil {
		dbErr(w, err)
		return
	}
	hidden, err := s.hiddenHosts(r)
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"lines": logging.Preview(s.Logs.Dir(), hidden, anon, 40)})
}

// logDownload : GET /api/logs/download?anonymize=1 : le zip des fichiers de journaux. L'anonymisation est active par défaut :
// il faut la refuser explicitement (anonymize=0) pour recevoir les noms et les adresses.
func (s *Server) logDownload(w http.ResponseWriter, r *http.Request) {
	if s.Logs == nil || s.Logs.Dir() == "" {
		writeErr(w, http.StatusNotFound, "aucun dossier de journaux (LOG_DIR n'est pas défini)")
		return
	}
	anon, err := s.anonymizer(r)
	if err != nil {
		dbErr(w, err)
		return
	}
	hidden, err := s.hiddenHosts(r)
	if err != nil {
		dbErr(w, err)
		return
	}
	name := "journaux-ntwrkperf-" + time.Now().Format("2006-01-02-150405") + ".zip"
	if anon == nil {
		name = strings.Replace(name, "journaux-", "journaux-bruts-", 1)
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Cache-Control", "no-store")
	if err := logging.Archive(w, s.Logs.Dir(), version.Version, hidden, anon); err != nil {
		slog.Error("archive des journaux interrompue", "event", "log.archive_failed", "err", err)
	}
}

// rank place event puis les identifiants en tête d'une ligne.
func rank(key string) int {
	switch key {
	case "event":
		return 0
	case "request_id":
		return 1
	}
	return 2
}

// logIngest : POST /api/logs/ingest {lines: [{t, level, msg, fields}]} : les lignes du serveur web. Réservé à la clé d'API :
// aucune route publique ne l'expose.
func (s *Server) logIngest(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Lines []struct {
			T      time.Time         `json:"t"`
			Level  string            `json:"level"`
			Msg    string            `json:"msg"`
			Fields map[string]string `json:"fields"`
		} `json:"lines"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if len(in.Lines) > 500 {
		writeErr(w, http.StatusBadRequest, "500 lignes au plus par envoi")
		return
	}
	if s.Logs != nil {
		for _, l := range in.Lines {
			level := map[string]slog.Level{"trace": logging.SlogLevelTrace, "debug": slog.LevelDebug, "warn": slog.LevelWarn, "error": slog.LevelError}[l.Level]
			var attrs []slog.Attr
			// L'événement d'abord, puis les champs dans un ordre fixe : les lignes du web se lisent comme les autres.
			keys := slices.Sorted(maps.Keys(l.Fields))
			slices.SortStableFunc(keys, func(a, b string) int { return cmp.Compare(rank(a), rank(b)) })
			for _, k := range keys {
				attrs = append(attrs, slog.String(k, l.Fields[k]))
			}
			s.Logs.Write(logging.ServiceWeb, level, l.T, l.Msg, attrs...)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}
