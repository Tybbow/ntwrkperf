package db

// Les lectures de séries et de statistiques de la 2.5.0 rendent ce que rendaient celles d'avant (reference_test.go), sur des
// cas difficiles : 503 avec et sans durée, maintenance en 200, proxy, trous, URL muette, mesure écrite en retard, seuil
// changé, mesures brutes purgées, fenêtre qui ne tombe pas sur une heure.
//
// Égalité exacte : instants, nombre de tranches, requêtes, réussies, au-delà d'un seuil, minimum, maximum et p95 (le p95
// est calculé avec la formule de percentile_cont, au bit près). Les moyennes (et la moyenne tronquée lue dans un cumul)
// peuvent différer au dernier chiffre : une somme de nombres à virgule dépend de l'ordre des additions, et cet ordre dépend
// du plan de la base (tri, agrégation parallèle). Tolérance relative : 1e-9, soit une nanoseconde sur une seconde ; l'écart
// relevé sur le banc est de l'ordre de 1e-15. Même tolérance pour le p95 d'une tranche faite de plusieurs cumuls (mesures
// brutes purgées) : c'est une moyenne pondérée des p95 de ces cumuls, calculée par une somme en SQL, avant comme après.

import (
	"context"
	"fmt"
	"math"
	"testing"
	"time"

	"monitoring/internal/model"
)

const floatTolerance = 1e-9

// closeEnough : deux valeurs absentes, ou deux valeurs à floatTolerance près (relative).
func closeEnough(a, b *float64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return math.Abs(*a-*b) <= floatTolerance*math.Max(1, math.Abs(*a))
}

func exactly(a, b *float64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func show(v *float64) string {
	if v == nil {
		return "nil"
	}
	return fmt.Sprint(*v)
}

// sameBucket compare deux tranches ; counts : seulement les comptes (SeriesCounts) ; exactP95 : le p95 au bit près (aucune
// tranche faite de plusieurs cumuls).
func sameBucket(ref, got model.Bucket, counts, exactP95 bool) error {
	if !ref.T.Equal(got.T) || ref.Checks != got.Checks || ref.Successes != got.Successes || ref.Violations != got.Violations ||
		ref.Maintenance != got.Maintenance || ref.Planned != got.Planned || ref.PlannedFail != got.PlannedFail || ref.MaintenanceUnknown != got.MaintenanceUnknown {
		return fmt.Errorf("tranche %v : %d/%d/%d, attendu %v %d/%d/%d", got.T, got.Checks, got.Successes, got.Violations,
			ref.T, ref.Checks, ref.Successes, ref.Violations)
	}
	if counts {
		return nil
	}
	for _, f := range []struct {
		name  string
		a, b  *float64
		exact bool
	}{
		{"min", ref.MinTotalMs, got.MinTotalMs, true}, {"max", ref.MaxTotalMs, got.MaxTotalMs, true},
		{"p95", ref.P95TotalMs, got.P95TotalMs, exactP95}, {"moyenne tronquée", ref.TrimMeanMs, got.TrimMeanMs, false},
		{"dns", ref.AvgDNSMs, got.AvgDNSMs, false}, {"connexion", ref.AvgConnect, got.AvgConnect, false},
		{"proxy", ref.AvgProxyMs, got.AvgProxyMs, false}, {"tls", ref.AvgTLSMs, got.AvgTLSMs, false},
		{"premier octet", ref.AvgTTFBMs, got.AvgTTFBMs, false}, {"téléchargement", ref.AvgDownload, got.AvgDownload, false},
		{"total", ref.AvgTotalMs, got.AvgTotalMs, false}, {"taille", ref.AvgSize, got.AvgSize, false},
		{"connexion par proxy", ref.PxConnect, got.PxConnect, false},
	} {
		if f.exact && !exactly(f.a, f.b) || !f.exact && !closeEnough(f.a, f.b) {
			return fmt.Errorf("tranche %v, %s : %s, attendu %s", ref.T, f.name, show(f.b), show(f.a))
		}
	}
	return nil
}

func sameSeries(ref, got []model.Series, counts bool) error {
	return sameSeriesP95(ref, got, counts, true)
}

func sameSeriesP95(ref, got []model.Series, counts, exactP95 bool) error {
	if len(ref) != len(got) {
		return fmt.Errorf("%d séries, attendu %d", len(got), len(ref))
	}
	for i := range ref {
		if ref[i].ID != got[i].ID || ref[i].StepSeconds != got[i].StepSeconds || len(ref[i].Buckets) != len(got[i].Buckets) {
			return fmt.Errorf("série %d : %v pas %d, %d tranches ; attendu %v pas %d, %d tranches", i, got[i].ID, got[i].StepSeconds,
				len(got[i].Buckets), ref[i].ID, ref[i].StepSeconds, len(ref[i].Buckets))
		}
		for j := range ref[i].Buckets {
			if err := sameBucket(ref[i].Buckets[j], got[i].Buckets[j], counts, exactP95); err != nil {
				return fmt.Errorf("série %v : %w", ref[i].ID, err)
			}
		}
	}
	return nil
}

func sameStats(ref, got model.Stats) error {
	if ref.Checks != got.Checks || ref.Successes != got.Successes || ref.Maintenance != got.Maintenance ||
		ref.Estimated != got.Estimated || !ref.Since.Equal(got.Since) || !ref.Until.Equal(got.Until) {
		return fmt.Errorf("comptes %d/%d/%d ≈%v, attendu %d/%d/%d ≈%v", got.Checks, got.Successes, got.Maintenance, got.Estimated,
			ref.Checks, ref.Successes, ref.Maintenance, ref.Estimated)
	}
	for _, f := range []struct {
		name  string
		a, b  *float64
		exact bool
	}{
		{"min", ref.MinTotalMs, got.MinTotalMs, true}, {"max", ref.MaxTotalMs, got.MaxTotalMs, true},
		{"médiane", ref.P50TotalMs, got.P50TotalMs, true}, {"p95", ref.P95TotalMs, got.P95TotalMs, !ref.Estimated},
		{"p99", ref.P99TotalMs, got.P99TotalMs, true}, {"disponibilité", ref.UptimePct, got.UptimePct, true},
		{"moyenne tronquée", ref.TrimMeanMs, got.TrimMeanMs, false}, {"total", ref.AvgTotalMs, got.AvgTotalMs, false},
		{"dns", ref.AvgDNSMs, got.AvgDNSMs, false}, {"connexion", ref.AvgConnectMs, got.AvgConnectMs, false},
		{"proxy", ref.AvgProxyMs, got.AvgProxyMs, false}, {"tls", ref.AvgTLSMs, got.AvgTLSMs, false},
		{"premier octet", ref.AvgTTFBMs, got.AvgTTFBMs, false}, {"téléchargement", ref.AvgDownload, got.AvgDownload, false},
		{"taille", ref.AvgSizeBytes, got.AvgSizeBytes, false}, {"connexion par proxy", ref.PxConnect, got.PxConnect, false},
		{"part disponible", ref.UpPct, got.UpPct, false}, {"part indisponible", ref.DownPct, got.DownPct, false},
		{"part en maintenance", ref.MaintenancePct, got.MaintenancePct, false},
	} {
		if f.exact && !exactly(f.a, f.b) || !f.exact && !closeEnough(f.a, f.b) {
			return fmt.Errorf("%s : %s, attendu %s", f.name, show(f.b), show(f.a))
		}
	}
	if fmt.Sprint(ref.Coverage) != fmt.Sprint(got.Coverage) {
		return fmt.Errorf("période lue %v, attendu %v", got.Coverage, ref.Coverage)
	}
	return nil
}

// equalityData : trois URL sur 30 heures, terminées il y a trois heures (cumulables), plus une URL muette ; deux domaines.
type equalityData struct {
	ids     []model.ID // a1, a2 (domaine a), b1 (domaine b), muette (domaine b)
	domains []model.ID
	start   time.Time // début des mesures, sur une heure UTC
	end     time.Time // fin des mesures
}

func equalitySetup(t *testing.T) (*Store, context.Context, equalityData) {
	t.Helper()
	s, ctx := openRetentionStore(t)
	clean := func() {
		s.DB.Exec(`DELETE FROM domains WHERE name IN ('egalite-a.example', 'egalite-b.example')`)
		s.DB.Exec(`DELETE FROM checks_hourly`)
		s.DB.Exec(`DELETE FROM checks_daily`)
	}
	clean()
	t.Cleanup(clean)
	var d equalityData
	for _, u := range []string{"https://egalite-a.example/1", "https://egalite-a.example/2", "https://egalite-b.example/1", "https://egalite-b.example/muette"} {
		m := model.Monitor{URL: u, Enabled: true, IntervalSeconds: 60}
		if err := s.CreateMonitor(ctx, &m); err != nil {
			t.Fatal(err)
		}
		d.ids = append(d.ids, m.ID)
		if len(d.domains) == 0 || d.domains[len(d.domains)-1] != m.DomainID {
			d.domains = append(d.domains, m.DomainID)
		}
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE monitors SET max_total_ms = 300, max_ttfb_ms = 150 WHERE id = ANY($1)`, d.ids); err != nil {
		t.Fatal(err)
	}
	d.end = time.Now().UTC().Truncate(time.Hour).Add(-3 * time.Hour)
	d.start = d.end.Add(-30 * time.Hour)
	for day := d.start; !day.After(d.end.Add(24 * time.Hour)); day = day.Add(24 * time.Hour) {
		if err := s.EnsurePartition(ctx, day); err != nil {
			t.Fatal(err)
		}
	}
	// Une mesure toutes les 2 minutes (décalée selon l'URL) ; les heures 5 et 6 manquent pour a2 (un trou), b1 ne commence
	// qu'à la 10e heure. 1 sur 25 : une 503, sans durée une fois sur deux ; 1 sur 17 : une page de maintenance ; 1 sur 7 :
	// par un proxy.
	_, err := s.DB.ExecContext(ctx, `INSERT INTO checks (monitor_id, checked_at, success, status_code, maintenance,
			dns_ms, connect_ms, proxy_ms, tls_ms, ttfb_ms, download_ms, total_ms, size_bytes, via_proxy, planned_id)
		SELECT id, at, NOT fail, CASE WHEN fail THEN 503 ELSE 200 END, maint,
			tot * 0.1, tot * 0.15, CASE WHEN px THEN 3 ELSE 0 END, tot * 0.2, tot * 0.4, tot * 0.15, tot, 500 + i % 700, px,
			CASE WHEN i % 23 < 3 THEN 7 END
		FROM (SELECT i, m.id, $1::timestamptz + i * interval '2 minutes' + (m.id % 5) * interval '7 seconds' AS at,
				i % 25 = 0 AS fail, i % 17 = 0 AND i % 25 <> 0 AS maint, i % 7 = 0 AS px,
				CASE WHEN i % 50 = 0 THEN 0 WHEN i % 17 = 0 AND i % 25 <> 0 THEN 3.25
					ELSE 40 + (i * 53 + m.id * 17) % 420 + (i % 4) / 4.0 END AS tot
			FROM generate_series(0, 899) i CROSS JOIN monitors m WHERE m.id = ANY($2)) x
		WHERE NOT (id = $3 AND at >= $1::timestamptz + interval '5 hours' AND at < $1::timestamptz + interval '7 hours')
		  AND NOT (id = $4 AND at < $1::timestamptz + interval '10 hours')`, d.start, d.ids[:3], d.ids[1], d.ids[2])
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RollupChecks(ctx, model.DefaultRetention()); err != nil {
		t.Fatal(err)
	}
	return s, ctx, d
}

// compareAll : chaque lecture, à plusieurs pas et pour plusieurs fenêtres, contre la référence. purged : des mesures brutes
// ont été purgées (des tranches se font de plusieurs cumuls).
func compareAll(t *testing.T, s *Store, ctx context.Context, d equalityData, label string, purged bool) {
	t.Helper()
	windows := [][2]time.Time{
		{d.start, d.end.Add(3 * time.Hour)},                                        // jusqu'à maintenant (heure en cours comprise)
		{d.start.Add(30 * time.Minute), d.start.Add(3*time.Hour + 30*time.Minute)}, // de 00 h 30 à 03 h 30
		{d.start.Add(-48 * time.Hour), d.end},                                      // commence avant les mesures
	}
	for _, w := range windows {
		for _, step := range []time.Duration{15 * time.Minute, time.Hour, 2 * time.Hour, 6 * time.Hour, 24 * time.Hour} {
			for _, x := range []struct {
				by  GroupBy
				ids []model.ID
			}{{ByMonitor, d.ids}, {ByDomain, d.domains}} {
				ref, err := s.seriesAvant(ctx, x.by, x.ids, w[0], w[1], step, StatusFilter{}, false)
				if err != nil {
					t.Fatal(err)
				}
				got, err := s.Series(ctx, x.by, x.ids, w[0], w[1], step)
				if err != nil {
					t.Fatal(err)
				}
				if err := sameSeriesP95(ref, got, false, !purged); err != nil {
					t.Errorf("%s : Series %s de %v à %v par %v : %v", label, x.by, w[0], w[1], step, err)
				}
				ref, _ = s.seriesAvant(ctx, x.by, x.ids, w[0], w[1], step, StatusFilter{}, true)
				got, err = s.SeriesCounts(ctx, x.by, x.ids, w[0], w[1], step)
				if err != nil {
					t.Fatal(err)
				}
				if err := sameSeries(ref, got, true); err != nil {
					t.Errorf("%s : SeriesCounts %s de %v à %v par %v : %v", label, x.by, w[0], w[1], step, err)
				}
			}
		}
		for _, id := range d.ids {
			ref, err := s.statsAvant(ctx, id, w[0], w[1])
			if err != nil {
				t.Fatal(err)
			}
			got, err := s.MonitorStats(ctx, id, w[0], w[1])
			if err != nil {
				t.Fatal(err)
			}
			if err := sameStats(ref, got); err != nil {
				t.Errorf("%s : MonitorStats %v de %v à %v : %v", label, id, w[0], w[1], err)
			}
		}
	}
	filter := StatusFilter{Classes: []int{5}}
	ref, _ := s.seriesAvant(ctx, ByMonitor, d.ids, d.start, d.end, time.Hour, filter, false)
	got, err := s.SeriesWhere(ctx, ByMonitor, d.ids, d.start, d.end, time.Hour, filter)
	if err != nil {
		t.Fatal(err)
	}
	if err := sameSeries(ref, got, false); err != nil {
		t.Errorf("%s : Series filtrée sur 5xx : %v", label, err)
	}
}

func TestSeriesAndStatsMatchReference(t *testing.T) {
	s, ctx, d := equalitySetup(t)
	compareAll(t, s, ctx, d, "cumuls à jour", false)

	// Les heures entières se lisent bien dans les cumuls (sinon ce test ne vérifierait que les mesures brutes).
	lo := d.start
	cut, err := s.hourlyCut(ctx, ByMonitor, d.ids, lo, d.end, time.Hour, lo, true, scopeSpans{}, func(model.ID, model.Bucket) {})
	if err != nil || !cut.Equal(d.end) {
		t.Fatalf("cumuls lus jusqu'à %v (%v), attendu %v", cut, err, d.end)
	}

	// Une mesure écrite en retard, dans une heure déjà cumulée : le cumul est refait à l'écriture.
	late := &model.Check{MonitorID: d.ids[0], CheckedAt: d.start.Add(4*time.Hour + 61*time.Second), Success: true, StatusCode: 200,
		TotalMs: 999.5, TTFBMs: 400}
	if err := s.InsertCheck(ctx, late); err != nil {
		t.Fatal(err)
	}
	compareAll(t, s, ctx, d, "mesure en retard", false)

	// Un seuil changé : les cumuls calculés avec l'ancien ne servent plus (les mesures brutes, recomptées avec le nouveau),
	// jusqu'au recalcul de l'heure suivante.
	if _, err := s.DB.ExecContext(ctx, `UPDATE monitors SET max_total_ms = 200 WHERE id = $1`, d.ids[1]); err != nil {
		t.Fatal(err)
	}
	if cut, _ := s.hourlyCut(ctx, ByMonitor, d.ids, lo, d.end, time.Hour, lo, true, scopeSpans{}, func(model.ID, model.Bucket) {}); !cut.Equal(lo) {
		t.Fatalf("seuil changé : cumuls lus jusqu'à %v, attendu aucun", cut)
	}
	compareAll(t, s, ctx, d, "seuil changé", false)
	if err := s.RollupChecks(ctx, model.DefaultRetention()); err != nil {
		t.Fatal(err)
	}
	if cut, _ := s.hourlyCut(ctx, ByMonitor, d.ids, lo, d.end, time.Hour, lo, true, scopeSpans{}, func(model.ID, model.Bucket) {}); !cut.Equal(d.end) {
		t.Fatalf("après le recalcul : cumuls lus jusqu'à %v, attendu %v", cut, d.end)
	}
	compareAll(t, s, ctx, d, "seuil changé, cumuls recalculés", false)

	// Les mesures brutes des 12 premières heures purgées (et la 13e à moitié) : le début se lit dans les cumuls, comme avant.
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM checks WHERE monitor_id = ANY($1) AND checked_at < $2`, d.ids,
		d.start.Add(12*time.Hour+30*time.Minute)); err != nil {
		t.Fatal(err)
	}
	compareAll(t, s, ctx, d, "mesures purgées", true)

	// Conservation des heures égale à celle des mesures brutes : la purge retire au même moment les mesures d'avant 20 h 30 et les
	// cumuls d'une heure commencés avant 20 h 30. L'heure de 20 h n'a plus de cumul mais garde ses mesures de 20 h 30 à 21 h.
	cut2 := d.start.Add(20*time.Hour + 30*time.Minute)
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM checks WHERE monitor_id = ANY($1) AND checked_at < $2`, d.ids, cut2); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM checks_hourly WHERE t < $1`, cut2); err != nil {
		t.Fatal(err)
	}
	compareAll(t, s, ctx, d, "cumuls d'une heure purgés avec les mesures", true)
}

// Après un changement de seuil, le recalcul des cumuls de l'URL ne touche que des heures déjà cumulées : cumuler l'heure en
// cours pour elle seule ferait croire aux lectures que cette heure est cumulée pour toutes les URL (les autres sembleraient
// n'avoir rien mesuré). Mesures jusqu'à maintenant, comme sur un vrai serveur.
func TestRefreshLimitsKeepsUnfinishedHours(t *testing.T) {
	s, ctx := openRetentionStore(t)
	clean := func() {
		s.DB.Exec(`DELETE FROM domains WHERE name IN ('seuil-a.example', 'seuil-b.example')`)
		s.DB.Exec(`DELETE FROM checks_hourly`)
		s.DB.Exec(`DELETE FROM checks_daily`)
	}
	clean()
	t.Cleanup(clean)
	var ids []model.ID
	for _, u := range []string{"https://seuil-a.example/", "https://seuil-b.example/"} {
		m := model.Monitor{URL: u, Enabled: true, IntervalSeconds: 60}
		if err := s.CreateMonitor(ctx, &m); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, m.ID)
	}
	now := time.Now().UTC().Truncate(time.Minute)
	start := now.Add(-3 * time.Hour)
	for at := start; !at.After(now); at = at.Add(time.Minute) {
		for i, id := range ids {
			c := &model.Check{MonitorID: id, CheckedAt: at.Add(time.Duration(i) * time.Second), Success: true, StatusCode: 200, TotalMs: float64(100 + at.Minute())}
			if err := s.InsertCheck(ctx, c); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := s.RollupChecks(ctx, model.DefaultRetention()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE monitors SET max_total_ms = 120 WHERE id = $1`, ids[0]); err != nil {
		t.Fatal(err)
	}
	if err := s.RollupChecks(ctx, model.DefaultRetention()); err != nil {
		t.Fatal(err)
	}
	ready := time.Now().Add(-rollupDelay).Truncate(time.Hour)
	var early int
	if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM checks_hourly WHERE monitor_id = ANY($1) AND t >= $2`, ids, ready).Scan(&early); err != nil {
		t.Fatal(err)
	}
	if early > 0 {
		t.Fatalf("%d cumul(s) d'heures pas encore cumulables (depuis %v)", early, ready)
	}
	for _, step := range []time.Duration{time.Hour, 2 * time.Hour} {
		ref, err := s.seriesAvant(ctx, ByMonitor, ids, start, now.Add(time.Minute), step, StatusFilter{}, true)
		if err != nil {
			t.Fatal(err)
		}
		got, err := s.SeriesCounts(ctx, ByMonitor, ids, start, now.Add(time.Minute), step)
		if err != nil {
			t.Fatal(err)
		}
		if err := sameSeries(ref, got, true); err != nil {
			t.Errorf("par %v : %v", step, err)
		}
	}
}
