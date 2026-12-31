//go:build vitesse

package db

// Banc de vitesse des lectures de séries et de statistiques (voir docs/vitesse.md). Il VIDE la base : seulement sur une base
// jetable. Compilé à part (étiquette vitesse), il ne tourne jamais avec les autres tests :
//
//	NTWRK_VITESSE=jetable TEST_DATABASE_URL='postgres://…' go test -tags vitesse -run '^TestVitesse$' -count=1 -v ./internal/db
//
// Jeu de données : 10 URL interrogées chaque minute pendant 30 jours UTC complets (432 000 mesures), 2 % de 503 dont la
// moitié sans durée, des pages de maintenance en 200, des requêtes par un proxy, des seuils de lenteur. Chaque variante est
// comparée au résultat du code de référence avant d'être chronométrée ; les passages tournent (l'ordre change à chaque
// tour), le premier sert de chauffe et n'est pas compté.

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"monitoring/internal/model"
)

const vitessePasses = 7 // passages comptés, après un passage de chauffe

// vitesseJeu : les URL du banc, rangées en 4 domaines (4, 3, 2 et 1 URL). Les mesures commencent 31 jours avant minuit UTC
// (end) et vont jusqu'à maintenant (now) : les 30 jours UTC complets qui précèdent end en comptent 432 000, et une fenêtre
// « maintenant moins 7 ou 30 jours » a des mesures avant son début, comme sur un vrai serveur.
type vitesseJeu struct {
	ids      []model.ID // les 10 URL
	domains  []model.ID // les 4 domaines
	byDom    map[model.ID][]model.ID
	end, now time.Time
}

func vitesseOpen(t *testing.T) (*Store, context.Context) {
	if os.Getenv("NTWRK_VITESSE") != "jetable" {
		t.Fatal("NTWRK_VITESSE=jetable requis : le banc vide la base")
	}
	s, ctx := openRetentionStore(t)
	var name string
	if err := s.DB.QueryRowContext(ctx, `SELECT current_database()`).Scan(&name); err != nil {
		t.Fatal(err)
	}
	if name == "monitoring" {
		t.Fatal("base « monitoring » refusée : le banc vide la base")
	}
	return s, ctx
}

// vitesseData remplit la base (vidée d'abord). Les valeurs sont calculées à partir du numéro de la minute : le jeu est
// le même à chaque lancement.
func vitesseData(t *testing.T, s *Store, ctx context.Context) vitesseJeu {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := s.DB.ExecContext(ctx, `TRUNCATE checks, checks_hourly, checks_daily, monitors, domains, domain_groups CASCADE`)
	must(err)
	_, err = s.DB.ExecContext(ctx, `DELETE FROM app_settings WHERE key = 'rollup_version'`)
	must(err)
	day := 24 * time.Hour
	j := vitesseJeu{now: time.Now().UTC().Truncate(time.Minute), byDom: map[model.ID][]model.ID{}}
	j.end = j.now.Truncate(day)
	start := j.end.Add(-31 * day)
	for i, n := range []int{4, 3, 2, 1} {
		for k := 0; k < n; k++ {
			m := model.Monitor{URL: fmt.Sprintf("https://d%d.test/p%d", i, k), Enabled: true, IntervalSeconds: 60, TimeoutSeconds: 10}
			must(s.CreateMonitor(ctx, &m))
			j.ids = append(j.ids, m.ID)
			if k == 0 {
				j.domains = append(j.domains, m.DomainID)
			}
			j.byDom[m.DomainID] = append(j.byDom[m.DomainID], m.ID)
		}
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE monitors SET max_total_ms = 380, max_ttfb_ms = 200`)
	must(err)
	for d := 0; d <= 31; d++ {
		must(s.EnsurePartition(ctx, start.Add(time.Duration(d)*day)))
	}
	// i : la minute ; une mesure sur 50 est une 503 (une sur deux sans durée) ; une sur 23 (hors 503) est une page de
	// maintenance en 200 ; une sur 11 passe par un proxy.
	_, err = s.DB.ExecContext(ctx, `INSERT INTO checks (monitor_id, checked_at, success, status_code, error, maintenance,
			dns_ms, connect_ms, proxy_ms, tls_ms, ttfb_ms, download_ms, total_ms, size_bytes, via_proxy)
		SELECT id, $1::timestamptz + i * interval '1 minute' + (1 + id % 7) * interval '1 second',
			NOT fail, CASE WHEN fail THEN 503 ELSE 200 END, CASE WHEN fail THEN '503 Service Unavailable' ELSE '' END, maint,
			tot * 0.1, tot * 0.15, CASE WHEN px THEN 2 + i % 5 ELSE 0 END, tot * 0.2, tot * 0.4, tot * 0.15, tot,
			CASE WHEN tot > 0 THEN 1000 + i % 3000 ELSE 0 END, px
		FROM (SELECT i, m.id, i % 50 = 0 AS fail, i % 23 = 0 AND i % 50 <> 0 AS maint, i % 11 = 0 AS px,
				CASE WHEN i % 100 = 0 THEN 0 WHEN i % 23 = 0 AND i % 50 <> 0 THEN 4.5
					ELSE 20 + (i * 37 + m.id * 11) % 400 + (i % 8) / 8.0 END AS tot
			FROM generate_series(0, $2::int - 1) i CROSS JOIN monitors m) x
		ORDER BY i, id`, start, int(j.now.Sub(start)/time.Minute))
	must(err)
	_, err = s.DB.ExecContext(ctx, `VACUUM ANALYZE checks`)
	must(err)
	return j
}

// vitesseCas : une lecture chronométrée. run rend un résultat comparable à celui de la référence du même groupe.
type vitesseCas struct {
	groupe, nom string
	run         func() (any, error)
}

// vitesseMesure fait tourner les cas, compare chaque variante à la référence (le premier cas de son groupe) et rend les durées
// en millisecondes par cas.
func vitesseMesure(t *testing.T, cas []vitesseCas, same func(groupe string, ref, got any) error) map[string][]float64 {
	t.Helper()
	out := map[string][]float64{}
	ref := map[string]any{} // le résultat du premier cas de chaque groupe
	for _, c := range cas {
		if _, ok := ref[c.groupe]; !ok {
			got, err := c.run()
			if err != nil {
				t.Fatalf("%s/%s : %v", c.groupe, c.nom, err)
			}
			ref[c.groupe] = got
		}
	}
	for pass := 0; pass <= vitessePasses; pass++ {
		for k := range cas {
			c := cas[(k+pass)%len(cas)]
			a := time.Now()
			got, err := c.run()
			ms := float64(time.Since(a).Microseconds()) / 1000
			if err != nil {
				t.Fatalf("%s/%s : %v", c.groupe, c.nom, err)
			}
			if same != nil {
				if err := same(c.groupe, ref[c.groupe], got); err != nil {
					t.Fatalf("%s/%s diffère de la référence : %v", c.groupe, c.nom, err)
				}
			}
			if pass > 0 {
				key := c.groupe + "/" + c.nom
				out[key] = append(out[key], ms)
			}
		}
	}
	return out
}

func vitesseBilan(t *testing.T, titre string, d map[string][]float64) {
	keys := make([]string, 0, len(d))
	for k := range d {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var b strings.Builder
	fmt.Fprintf(&b, "\n%s (ms, %d passages)\n%-44s %10s %10s %10s\n", titre, vitessePasses, "cas", "médiane", "min", "max")
	for _, k := range keys {
		v := slices.Clone(d[k])
		slices.Sort(v)
		med := v[len(v)/2]
		if len(v)%2 == 0 {
			med = (v[len(v)/2-1] + v[len(v)/2]) / 2
		}
		fmt.Fprintf(&b, "%-44s %10.3f %10.3f %10.3f\n", k, med, v[0], v[len(v)-1])
	}
	t.Log(b.String())
}

// seriesBrut : series sans la lecture des cumuls d'une heure à la place des mesures brutes, pour séparer le gain de la
// nouvelle requête de celui des cumuls.
func (s *Store) seriesBrut(ctx context.Context, by GroupBy, ids []model.ID, from, to time.Time, step time.Duration, light bool) ([]model.Series, error) {
	from = from.Truncate(step)
	out := make([]model.Series, 0, len(ids))
	index := map[model.ID]int{}
	for _, id := range ids {
		index[id] = len(out)
		out = append(out, model.Series{ID: id, StepSeconds: int(step.Seconds()), Buckets: emptyBuckets(from, to, step)})
	}
	defer func() {
		for i := range out {
			b := out[i].Buckets
			if n := len(b); n > 0 && b[n-1].Checks == 0 && b[n-1].T.Add(step).After(to) {
				out[i].Buckets = b[:n-1]
			}
		}
	}()
	put := func(id model.ID, b model.Bucket) {
		if i, ok := index[id]; ok {
			if pos := int(b.T.Sub(from) / step); pos >= 0 && pos < len(out[i].Buckets) {
				out[i].Buckets[pos] = mergeBuckets(out[i].Buckets[pos], b)
			}
		}
	}
	plan, err := s.planTiers(ctx, by, ids, from, to, step%time.Hour == 0, step%(24*time.Hour) == 0)
	if err != nil {
		return nil, err
	}
	if err := s.rawBuckets(ctx, by, ids, from, step, plan.raw, to, StatusFilter{Classes: []int{}, Codes: []int{}}, light, scopeSpans{}, put); err != nil {
		return nil, err
	}
	return out, s.addRollups(ctx, by, ids, from, step, plan, scopeSpans{}, out, index)
}

// vitesseSame : la comparaison de chaque groupe de cas (voir equality_test.go).
func vitesseSame(groupe string, ref, got any) error {
	switch r := ref.(type) {
	case model.Stats:
		return sameStats(r, got.(model.Stats))
	case []model.Series:
		return sameSeries(r, got.([]model.Series), strings.Contains(groupe, "counts"))
	}
	return fmt.Errorf("type inattendu %T", ref)
}

// vitesseSQL : pour un appel, en moyenne sur 5 : le nombre de requêtes SQL, leur temps d'exécution et de planification dans la
// base (pg_stat_statements, avec pg_stat_statements.track_planning pour la planification) et la durée totale vue de Go. Le reste
// (total moins base) est le travail de Go et du pilote : lecture des lignes, tri des durées, réseau local. ok = false sans
// pg_stat_statements.
func vitesseSQL(s *Store, ctx context.Context, fn func() (any, error)) (calls, execMs, planMs, totalMs float64, ok bool) {
	const n = 5
	if _, err := s.DB.ExecContext(ctx, `SELECT pg_stat_statements_reset()`); err != nil {
		return
	}
	a := time.Now()
	for i := 0; i < n; i++ {
		if _, err := fn(); err != nil {
			return
		}
	}
	totalMs = float64(time.Since(a).Microseconds()) / 1000 / n
	if err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(sum(calls), 0), COALESCE(sum(total_exec_time), 0), COALESCE(sum(total_plan_time), 0)
		FROM pg_stat_statements WHERE dbid = (SELECT oid FROM pg_database WHERE datname = current_database())
		  AND query NOT LIKE '%pg_stat_statements%'`).Scan(&calls, &execMs, &planMs); err != nil {
		return
	}
	return calls / n, execMs / n, planMs / n, totalMs, true
}

func vitesseTime(t *testing.T, label string, fn func() error) time.Duration {
	t.Helper()
	a := time.Now()
	if err := fn(); err != nil {
		t.Fatalf("%s : %v", label, err)
	}
	d := time.Since(a)
	t.Logf("%-58s %10.1f ms", label, float64(d.Microseconds())/1000)
	return d
}

func TestVitesse(t *testing.T) {
	s, ctx := vitesseOpen(t)
	a := time.Now()
	j := vitesseData(t, s, ctx)
	t.Logf("jeu de données : %v", time.Since(a))
	day := 24 * time.Hour
	ret := model.DefaultRetention()

	// Coût des cumuls : création (30 jours, 10 URL), une heure de plus, recalcul de version, seuil changé.
	vitesseTime(t, "cumuls : création (30 jours)", func() error { return s.RollupChecks(ctx, ret) })
	last := j.end.Add(-time.Hour)
	vitesseTime(t, "cumuls : calcul de l'heure suivante (passage habituel)", func() error {
		if _, err := s.DB.ExecContext(ctx, `DELETE FROM checks_hourly WHERE t >= $1`, last); err != nil {
			return err
		}
		return s.RollupChecks(ctx, ret)
	})
	vitesseTime(t, "cumuls : recalcul complet (passage en version 5)", func() error {
		if _, err := s.DB.ExecContext(ctx, `UPDATE app_settings SET value = '4' WHERE key = 'rollup_version'`); err != nil {
			return err
		}
		return s.RollupChecks(ctx, ret)
	})
	if _, err := s.DB.ExecContext(ctx, `UPDATE monitors SET max_total_ms = 390 WHERE id = $1`, j.ids[0]); err != nil {
		t.Fatal(err)
	}
	vitesseTime(t, "cumuls : une URL dont un seuil a changé (30 jours)", func() error { return s.RollupChecks(ctx, ret) })
	if _, err := s.DB.ExecContext(ctx, `UPDATE monitors SET max_total_ms = 380 WHERE id = $1`, j.ids[0]); err != nil {
		t.Fatal(err)
	}
	if err := s.RollupChecks(ctx, ret); err != nil {
		t.Fatal(err)
	}
	ins := func(at time.Time) func() error {
		return func() error {
			return s.InsertCheck(ctx, &model.Check{MonitorID: j.ids[9], CheckedAt: at, Success: true, StatusCode: 200, TotalMs: 50, Error: "banc"})
		}
	}
	for i := 0; i < 3; i++ {
		vitesseTime(t, "écriture d'une mesure à l'heure", ins(time.Now().Add(-time.Second)))
	}
	for i := 0; i < 3; i++ {
		vitesseTime(t, "écriture d'une mesure en retard (heure déjà cumulée)", ins(j.end.Add(-26*time.Hour+time.Duration(i)*time.Second)))
	}
	// Retour au jeu de départ : les mesures ajoutées retirées avec leurs marques, les cumuls de leur heure et de leur jour refaits.
	lateHour := j.end.Add(-26 * time.Hour).Truncate(time.Hour)
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM checks WHERE monitor_id = $1 AND error = 'banc'`, j.ids[9]); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM rollup_dirty`); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`DELETE FROM checks_hourly WHERE monitor_id = $1 AND t = $2`, `DELETE FROM checks_daily WHERE monitor_id = $1 AND t = date_bin('1 day', $2, timestamptz '1970-01-01 00:00:00+00')`} {
		if _, err := s.DB.ExecContext(ctx, q, j.ids[9], lateHour); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.rollupRange(ctx, hourlyTable, time.Hour, lateHour, lateHour.Add(time.Hour), false, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.rollupRange(ctx, dailyTable, day, lateHour.Truncate(day), lateHour.Truncate(day).Add(day), false, nil); err != nil {
		t.Fatal(err)
	}

	for _, ingest := range []bool{false, true} {
		stop := make(chan struct{})
		done := make(chan int)
		started := time.Now()
		if ingest {
			// Ingestion simultanée, dans l'heure en cours : dix écritures à la suite (une par URL), une pause de 100 ms, et ainsi
			// de suite. Le débit dépend donc de la durée des écritures : il est mesuré et affiché à la fin.
			go func() {
				n := 0
				for {
					select {
					case <-stop:
						done <- n
						return
					default:
					}
					for _, id := range j.ids {
						if err := s.InsertCheck(ctx, &model.Check{MonitorID: id, CheckedAt: time.Now(), Success: true, StatusCode: 200, TotalMs: 80}); err == nil {
							n++
						}
					}
					time.Sleep(100 * time.Millisecond)
				}
			}()
		}
		for _, days := range []int{7, 30} {
			// Repère de l'archive : 30 (ou 7) jours UTC complets, 10 URL, une tranche par heure.
			utc := j.end.Add(-time.Duration(days) * day)
			// Les écrans : du moment présent moins 7 ou 30 jours jusqu'à maintenant, aux pas que l'interface demande.
			from, to := j.now.Add(-time.Duration(days)*day), j.now
			fiche := map[int]time.Duration{7: 2 * time.Hour, 30: 6 * time.Hour}[days]  // fiche d'une URL : 120 points
			liste := map[int]time.Duration{7: 6 * time.Hour, 30: 24 * time.Hour}[days] // listes et page d'un domaine : 48 points
			// Export « par heure » de la fiche : les heures terminées de la période (voir exportSummaries).
			xlo, xhi := from.Truncate(time.Hour).Add(time.Hour), to.Truncate(time.Hour)
			dom := j.byDom[j.domains[0]]
			one := j.ids[:1]
			cas := []vitesseCas{
				{"ref-series-10url-1h", "avant", func() (any, error) {
					return s.seriesAvant(ctx, ByMonitor, j.ids, utc, j.end, time.Hour, StatusFilter{}, false)
				}},
				{"ref-series-10url-1h", "brut", func() (any, error) { return s.seriesBrut(ctx, ByMonitor, j.ids, utc, j.end, time.Hour, false) }},
				{"ref-series-10url-1h", "actuel", func() (any, error) { return s.Series(ctx, ByMonitor, j.ids, utc, j.end, time.Hour) }},
				{"ref-counts-10url-1h", "avant", func() (any, error) {
					return s.seriesAvant(ctx, ByMonitor, j.ids, utc, j.end, time.Hour, StatusFilter{}, true)
				}},
				{"ref-counts-10url-1h", "actuel", func() (any, error) { return s.SeriesCounts(ctx, ByMonitor, j.ids, utc, j.end, time.Hour) }},
				{"export-heures", "avant", func() (any, error) {
					return s.seriesAvant(ctx, ByMonitor, one, xlo, xhi, time.Hour, StatusFilter{}, false)
				}},
				{"export-heures", "actuel", func() (any, error) { return s.Series(ctx, ByMonitor, one, xlo, xhi, time.Hour) }},
				{"fiche-series", "avant", func() (any, error) { return s.seriesAvant(ctx, ByMonitor, one, from, to, fiche, StatusFilter{}, false) }},
				{"fiche-series", "actuel", func() (any, error) { return s.Series(ctx, ByMonitor, one, from, to, fiche) }},
				{"fiche-stats", "avant", func() (any, error) { return s.statsAvant(ctx, j.ids[0], from, to) }},
				{"fiche-stats", "actuel", func() (any, error) { return s.MonitorStats(ctx, j.ids[0], from, to) }},
				{"domaine-series", "avant", func() (any, error) { return s.seriesAvant(ctx, ByMonitor, dom, from, to, liste, StatusFilter{}, false) }},
				{"domaine-series", "actuel", func() (any, error) { return s.Series(ctx, ByMonitor, dom, from, to, liste) }},
				{"counts-liste-domaines", "avant", func() (any, error) {
					return s.seriesAvant(ctx, ByDomain, j.domains, from, to, liste, StatusFilter{}, true)
				}},
				{"counts-liste-domaines", "actuel", func() (any, error) { return s.SeriesCounts(ctx, ByDomain, j.domains, from, to, liste) }},
			}
			title := fmt.Sprintf("%d jours", days)
			if ingest {
				title += ", avec ingestion simultanée"
			} else {
				var b strings.Builder
				fmt.Fprintf(&b, "\nRépartition (%d jours, moyenne de 5 appels, ms)\n%-44s %8s %10s %10s %10s %10s\n", days, "cas", "requêtes",
					"exécution", "planif.", "Go+pilote", "total")
				for _, c := range cas {
					if calls, ex, pl, tot, ok := vitesseSQL(s, ctx, c.run); ok {
						fmt.Fprintf(&b, "%-44s %8.0f %10.3f %10.3f %10.3f %10.3f\n", c.groupe+"/"+c.nom, calls, ex, pl, tot-ex-pl, tot)
					}
				}
				t.Log(b.String())
			}
			vitesseBilan(t, title, vitesseMesure(t, cas, vitesseSame))
		}
		if ingest {
			close(stop)
			n, d := <-done, time.Since(started)
			t.Logf("mesures écrites pendant les lectures : %d en %.1f s (%.0f par seconde)", n, d.Seconds(), float64(n)/d.Seconds())
		}
	}
}
