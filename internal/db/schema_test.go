package db

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"monitoring/internal/model"
)

// Le schéma s'applique sur une base neuve, puis une seconde fois sans rien changer ni échouer (chaque démarrage le rejoue).
// Une base de test qui a grandi version après version ne le prouve pas : une instruction placée avant la table qu'elle modifie
// y passe (la table existe déjà) et casse une installation neuve. C'est arrivé en 2.3.1 (users.hidden_views).
//
// Le test crée une base jetable sur le serveur de TEST_DATABASE_URL, puis la supprime. Sans le droit CREATEDB, il échoue en le
// disant : un test de schéma ignoré n'est pas un test réussi.
func TestSchemaOnEmptyDatabase(t *testing.T) {
	dsn := throwaway(t)
	for pass := 1; pass <= 2; pass++ {
		d, err := Open(dsn)
		if err != nil {
			t.Fatalf("passage %d sur une base neuve : %v", pass, err)
		}
		var tables, partitions int
		if err := d.QueryRowContext(context.Background(), `SELECT
				(SELECT count(*) FROM information_schema.tables WHERE table_schema = 'public' AND table_name IN
					('domains', 'monitors', 'checks', 'checks_hourly', 'checks_daily', 'incidents', 'users', 'user_groups',
					 'app_settings', 'tls_reports', 'platform_samples', 'platform_events')),
				(SELECT count(*) FROM pg_inherits WHERE inhparent = 'checks'::regclass)`).Scan(&tables, &partitions); err != nil {
			t.Fatal(err)
		}
		d.Close()
		if tables != 12 || partitions == 0 {
			t.Fatalf("passage %d : %d tables principales sur 12, %d partitions de mesures", pass, tables, partitions)
		}
	}
}

// throwaway crée une base jetable sur le serveur de TEST_DATABASE_URL et rend son adresse.
func throwaway(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL non défini (PostgreSQL requis)")
	}
	admin, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("ntwrkperf_schema_%d", time.Now().UnixNano())
	if _, err := admin.Exec(`CREATE DATABASE ` + name); err != nil {
		admin.Close()
		t.Fatalf("création d'une base jetable impossible (droit CREATEDB ?) : %v", err)
	}
	t.Cleanup(func() { admin.Exec(`DROP DATABASE IF EXISTS ` + name + ` WITH (FORCE)`); admin.Close() })
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	return u.String()
}

// Mise à jour d'une base d'avant les périmètres de mesure : ses partitions et ses agrégats gardent tout, l'inconnu reste inconnu, et la
// version précédente peut encore y écrire.
func TestUpgradeAddsScopesWithoutTouchingMeasures(t *testing.T) {
	dsn, ctx := throwaway(t), context.Background()
	open := func() *Store {
		t.Helper()
		d, err := Open(dsn)
		if err != nil {
			t.Fatal(err)
		}
		return NewStore(d)
	}
	s := open()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := s.DB.ExecContext(ctx, q, args...); err != nil {
			t.Fatalf("%v\n%s", err, q)
		}
	}
	text := func(q string, args ...any) (out string) {
		t.Helper()
		if err := s.DB.QueryRowContext(ctx, q, args...).Scan(&out); err != nil {
			t.Fatalf("%v\n%s", err, q)
		}
		return out
	}
	m := &model.Monitor{Name: "mise à jour", URL: "https://mise-a-jour.example/", Enabled: true, FollowRedirects: true}
	if err := s.CreateMonitor(ctx, m); err != nil {
		t.Fatal(err)
	}
	old := func(at time.Time) { // une mesure telle que l'écrit la version précédente
		t.Helper()
		if err := s.EnsurePartition(ctx, at); err != nil {
			t.Fatal(err)
		}
		exec(`INSERT INTO checks (monitor_id, checked_at, success, status_code, dns_ms, connect_ms, tls_ms, ttfb_ms, download_ms, total_ms)
			VALUES ($1, $2, true, 200, 1, 2, 3, 40, 5, 60)`, m.ID, at)
	}
	// Dix jours de mesures, une par heure, et un jour plus ancien dont il ne reste que l'agrégat.
	hour := time.Now().UTC().Truncate(time.Hour)
	const days, before = 10, 11 * 24
	for i := 1; i <= days*24; i++ {
		old(hour.Add(-time.Duration(i) * time.Hour))
	}
	for i := range 24 {
		old(hour.AddDate(0, 0, -30).Add(-time.Duration(i) * time.Hour))
	}
	if err := s.RollupChecks(ctx, model.DefaultRetention()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PurgeChecks(ctx, 20*24*time.Hour); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO cert_alerts (monitor_id, not_after, level, notified_at) VALUES ($1, now() + interval '20 days', 'warn', now())`, m.ID)
	// La base telle que la laisse la version précédente : sans rien de ce que cette version ajoute.
	exec(`ALTER TABLE checks DROP COLUMN redirects, DROP COLUMN scope, DROP COLUMN phases, DROP COLUMN redirect_ms`)
	exec(`ALTER TABLE monitors DROP COLUMN measure_scope, DROP COLUMN scope_origin`)
	exec(`DROP TABLE monitor_scopes`)
	exec(`ALTER TABLE monitor_baselines DROP COLUMN scope`)
	exec(`ALTER TABLE incidents DROP COLUMN closed_reason`)
	exec(`ALTER TABLE group_incidents DROP COLUMN closed_reason, DROP COLUMN slow_urls`)
	exec(`DROP TABLE monitor_certs`)
	exec(`ALTER TABLE cert_alerts DROP COLUMN host`)
	for _, table := range []string{"checks_hourly", "checks_daily"} {
		exec(`ALTER TABLE ` + table + ` DROP COLUMN classes, DROP COLUMN ran, DROP COLUMN ok_runs, DROP COLUMN ok_redirected, DROP COLUMN ok_redirect_ms,
			DROP COLUMN ok_path_ms, DROP COLUMN parts`)
	}
	content := `SELECT count(*) || ' ' || md5(string_agg(checked_at || ' ' || total_ms || ' ' || ttfb_ms || ' ' || tableoid::regclass, ',' ORDER BY checked_at))
		FROM checks WHERE monitor_id = $1`
	was, files := text(content, m.ID), text(`SELECT string_agg(c.relname || ' ' || c.relfilenode, ',' ORDER BY c.relname) FROM pg_inherits i JOIN pg_class c
		ON c.oid = i.inhrelid WHERE i.inhparent = 'checks'::regclass`)
	s.DB.Close()

	for pass := 1; pass <= 2; pass++ { // la mise à jour, puis un redémarrage
		s = open()
		if got := text(content, m.ID); got != was {
			t.Errorf("passage %d : les mesures ont changé : %s, avant %s", pass, got, was)
		}
		if got := text(`SELECT string_agg(c.relname || ' ' || c.relfilenode, ',' ORDER BY c.relname) FROM pg_inherits i JOIN pg_class c
			ON c.oid = i.inhrelid WHERE i.inhparent = 'checks'::regclass AND $1 LIKE '%' || c.relname || ' %'`, files); got != files {
			t.Errorf("passage %d : une partition a été réécrite :\n%s\navant :\n%s", pass, got, files)
		}
		if pass == 1 {
			s.DB.Close()
		}
	}
	defer s.DB.Close()
	if got := text(`SELECT (count(*) = 4 * (SELECT count(*) FROM pg_inherits WHERE inhparent = 'checks'::regclass))::text FROM information_schema.columns
		WHERE table_name ~ '^checks_[0-9]{8}$' AND column_name IN ('redirects', 'scope', 'phases', 'redirect_ms')`); got != "true" {
		t.Error("les quatre colonnes manquent à une partition existante")
	}
	if got := text(`SELECT count(*)::text FROM checks WHERE num_nonnulls(redirects, scope, phases, redirect_ms) > 0`); got != "0" {
		t.Errorf("%s anciennes mesures ont reçu une information qu'elles n'avaient pas", got)
	}
	if got := text(`SELECT measure_scope || ' ' || (scope_origin IS NULL) FROM monitors WHERE id = $1`, m.ID); got != "path true" {
		t.Errorf("une URL existante garde le parcours complet : %s", got)
	}
	if got := text(`SELECT string_agg(level || ' ' || (notified_at IS NOT NULL) || ' ' || (host = ''), ',') FROM cert_alerts WHERE monitor_id = $1`, m.ID); got != "warn true true" {
		t.Errorf("une alerte de certificat déjà envoyée le reste, sans hôte : %s", got)
	}

	// Une mesure de la nouvelle version, une de l'ancienne (retour arrière), une dans une partition créée après la mise à jour.
	next := hour.AddDate(0, 0, 9)
	if partitionExists(t, s, partitionOf(next)) {
		t.Fatal("la partition existe déjà : elle ne montre rien")
	}
	one, redirect := 1, 15.0
	for _, at := range []time.Time{hour, next} {
		c := &model.Check{MonitorID: m.ID, CheckedAt: at, Success: true, StatusCode: 200, TotalMs: 60, Redirects: &one, RedirectMs: &redirect, Scope: model.ScopePath}
		if err := s.InsertCheck(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	old(hour.Add(time.Minute))
	if got := text(`SELECT string_agg(COALESCE(redirects || '/' || scope || '/' || redirect_ms, 'inconnu'), ' ' ORDER BY checked_at) FROM checks
		WHERE monitor_id = $1 AND checked_at >= $2`, m.ID, hour); got != "1/1/15 inconnu 1/1/15" {
		t.Errorf("mesures écrites après la mise à jour : %s", got)
	}
	count := func(what string) {
		t.Helper()
		st, err := s.MonitorStats(ctx, m.ID, hour.AddDate(0, 0, -45), hour.Add(time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		// Une URL qui n'a jamais changé de périmètre garde toutes ses mesures, anciennes et nouvelles, dans les mêmes statistiques.
		if want := before + 2; st.Checks != want || st.LatencyChecks != want || st.ExcludedChecks != 0 || st.AvgTotalMs == nil || *st.AvgTotalMs != 60 {
			t.Errorf("%s : %d mesures, %d dans les durées, %d exclues, moyenne %v, attendu %d", what, st.Checks, st.LatencyChecks, st.ExcludedChecks, st.AvgTotalMs, want)
		}
	}
	count("après la mise à jour")
	if err := s.RollupChecks(ctx, model.DefaultRetention()); err != nil {
		t.Fatal(err)
	}
	count("après le calcul des agrégats")
	if _, err := s.PurgeChecks(ctx, 5*24*time.Hour); err != nil {
		t.Fatal(err)
	}
	if partitionExists(t, s, partitionOf(hour.AddDate(0, 0, -8))) {
		t.Error("la purge devait supprimer les partitions d'avant la limite")
	}
	count("après la purge des mesures brutes")
}
