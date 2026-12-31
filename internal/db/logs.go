package db

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"monitoring/internal/logging"
	"monitoring/internal/model"
)

// Journaux : réglages choisis dans l'administration (Paramètres > Système > Journaux), rangés dans app_settings (clé « logs »).
// Chaque service les relit toutes les 10 s : un changement s'applique sans redémarrage.

const settingLogs = "logs"

// LogsConfig lit les réglages des journaux ; ceux qui n'ont jamais été enregistrés ont leur valeur d'origine.
func (s *Store) LogsConfig(ctx context.Context) (cfg logging.Config, stored bool, err error) {
	cfg = logging.Default()
	raw, found, err := s.Setting(ctx, settingLogs)
	if err != nil || !found {
		return cfg, false, err
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return logging.Default(), true, err
	}
	if cfg.Validate() != nil { // une valeur abîmée ne coupe pas les journaux : les valeurs d'origine reprennent
		return logging.Default(), true, nil
	}
	return cfg, true, nil
}

// SaveLogs enregistre les réglages des journaux.
func (s *Store) SaveLogs(ctx context.Context, cfg logging.Config) error {
	if err := cfg.Validate(); err != nil {
		return invalid(err.Error())
	}
	raw, _ := json.Marshal(cfg)
	return s.SetSetting(ctx, settingLogs, string(raw))
}

// ResetLogs revient aux valeurs d'origine.
func (s *Store) ResetLogs(ctx context.Context) error { return s.DeleteSetting(ctx, settingLogs) }

// SyncLogs applique les réglages enregistrés au contrôleur d'un service.
func (s *Store) SyncLogs(ctx context.Context, ctl *logging.Controller) error {
	cfg, _, err := s.LogsConfig(ctx)
	if err != nil {
		return err
	}
	ctl.Apply(cfg)
	return nil
}

// LogLoop applique les réglages des journaux au contrôleur d'un service, au démarrage puis toutes les 10 s.
func (s *Store) LogLoop(ctx context.Context, ctl *logging.Controller) {
	t := time.NewTicker(10 * time.Second)
	defer t.Stop()
	for {
		if err := s.SyncLogs(ctx, ctl); err != nil && ctx.Err() == nil {
			slog.Error("réglages des journaux illisibles : les derniers réglages restent appliqués", "event", "config.logs_failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// AnonymizerData : ce que la base sait et qu'il faut masquer dans les journaux : les noms de domaine, les adresses des URL,
// les serveurs DNS et les autres hôtes qu'elle connaît (proxy, adresse publique de l'interface).
func (s *Store) AnonymizerData(ctx context.Context, dnsEnv, publicURL string) (logging.Known, error) {
	var k logging.Known
	rows, err := s.DB.QueryContext(ctx, `SELECT name FROM domains`)
	if err != nil {
		return k, err
	}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err == nil {
			k.Domains = append(k.Domains, n)
		}
	}
	rows.Close()
	rows, err = s.DB.QueryContext(ctx, `SELECT url FROM monitors`)
	if err != nil {
		return k, err
	}
	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err == nil {
			k.URLs = append(k.URLs, u)
		}
	}
	rows.Close()
	// Serveurs DNS : les adresses ou noms choisis, pas les mots-clés (systeme, cloudflare, google).
	stored, _ := s.DNSSetting(ctx)
	for _, v := range strings.FieldsFunc(stored+","+dnsEnv, func(r rune) bool { return r == ',' || r == ';' || r == ' ' }) {
		switch strings.ToLower(v) {
		case "", "systeme", "system", "cloudflare", "google":
		default:
			k.DNS = append(k.DNS, strings.Split(v, ":")[0])
			k.DNS = append(k.DNS, v)
		}
	}
	if in, _, err := s.LoadProxy(ctx); err == nil && in.URL != "" {
		if u, err := url.Parse(in.URL); err == nil {
			k.Hosts = append(k.Hosts, u.Hostname())
		}
	}
	if u, err := url.Parse(publicURL); err == nil && u.Hostname() != "" {
		k.Hosts = append(k.Hosts, u.Hostname())
	}
	return k, nil
}

// Hosts : les noms de domaine et les hôtes des URL, séparés entre ce que le périmètre p ne voit pas et ce qu'il voit.
func (s *Store) Hosts(ctx context.Context, p Perimeter) (hidden, visible []string, err error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT d.id, d.name, COALESCE(m.url, '') FROM domains d LEFT JOIN monitors m ON m.domain_id = d.id`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id model.ID
		var name, address string
		if err := rows.Scan(&id, &name, &address); err != nil {
			return nil, nil, err
		}
		list := &hidden
		if p.All || p.Read[id] {
			list = &visible
		}
		*list = append(*list, name)
		if u, err := url.Parse(address); err == nil && u.Hostname() != "" {
			*list = append(*list, u.Hostname())
		}
	}
	return hidden, visible, rows.Err()
}
