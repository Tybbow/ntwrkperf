package db

import (
	"encoding/json"
	"math"
	"testing"
	"time"

	"monitoring/internal/model"
)

// Ce que la courbe de latence dessine d'une tranche, lu dans le JSON de l'API comme le fait l'interface (curveBucket) : les
// temps de la tranche, sinon ceux de ses requêtes en maintenance. nil : un trou.
func drawnCurve(t *testing.T, b model.Bucket) map[string]float64 {
	t.Helper()
	raw, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	var x map[string]any
	if err := json.Unmarshal(raw, &x); err != nil {
		t.Fatal(err)
	}
	if m, ok := x["maint"].(map[string]any); ok && x["avg_total_ms"] == nil {
		x = m
	}
	if x["avg_total_ms"] == nil {
		return nil
	}
	out := map[string]float64{}
	for _, k := range []string{"avg_dns_ms", "avg_connect_ms", "avg_tls_ms", "avg_ttfb_ms", "avg_download_ms", "avg_total_ms",
		"p95_total_ms", "trim_mean_total_ms", "min_total_ms", "max_total_ms", "avg_size_bytes"} {
		v, ok := x[k].(float64)
		if !ok {
			t.Fatalf("%s absent de la tranche %v", k, b.T)
		}
		out[k] = v
	}
	return out
}

// Le défaut (2.6.9) : une barre violette sans courbe au-dessus. Une tranche qui n'a que des requêtes en maintenance détectée
// n'avait plus aucune phase, à aucune résolution. Elle les dessine maintenant, sans qu'aucun indicateur ne change.
func TestCurveDrawsMaintenance(t *testing.T) {
	s, ctx := openRetentionStore(t)
	const name = "maintenance-courbe.example"
	clean := func() { s.DB.Exec(`DELETE FROM domains WHERE name = $1`, name) }
	clean()
	t.Cleanup(clean)
	m := model.Monitor{URL: "https://" + name + "/", Enabled: true, IntervalSeconds: 300}
	if err := s.CreateMonitor(ctx, &m); err != nil {
		t.Fatal(err)
	}
	// Un jour entier déjà terminé (UTC), pour que ses heures et son jour soient cumulables.
	day := time.Now().UTC().Truncate(24 * time.Hour).Add(-3 * 24 * time.Hour)
	for d := day.Add(-24 * time.Hour); !d.After(time.Now()); d = d.Add(24 * time.Hour) {
		if err := s.EnsurePartition(ctx, d); err != nil {
			t.Fatal(err)
		}
	}
	hour := func(h int) time.Time { return day.Add(time.Duration(h) * time.Hour) }
	// put écrit 10 requêtes dans l'heure h, à partir de la minute « from », de durée totale base, base+10… (phases
	// proportionnelles).
	put := func(h, from int, base float64, success bool, status int, maintenance bool, planned int) {
		t.Helper()
		for i := range 10 {
			total := base + float64(10*i)
			if _, err := s.DB.ExecContext(ctx, `INSERT INTO checks (monitor_id, checked_at, success, status_code, maintenance,
				planned_id, dns_ms, connect_ms, tls_ms, ttfb_ms, download_ms, total_ms, size_bytes)
				VALUES ($1, $2, $3, $4, $5, NULLIF($6::bigint, 0), $7::float8 * 0.1, $7::float8 * 0.2, $7::float8 * 0.3,
					$7::float8 * 0.3, $7::float8 * 0.1, $7, 2000)`,
				m.ID, hour(h).Add(time.Duration(from+2*i)*time.Minute), success, status, maintenance, planned, total); err != nil {
				t.Fatal(err)
			}
		}
	}
	// Une première requête la veille : le jour étudié n'est pas le premier, son cumul d'un jour est donc recalculable.
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO checks (monitor_id, checked_at, success, status_code, total_ms)
		VALUES ($1, $2, true, 200, 50)`, m.ID, day.Add(-24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	put(1, 0, 100, true, 200, false, 0) // ordinaire
	put(2, 0, 20, true, 503, true, 0)   // maintenance détectée seule
	put(3, 0, 200, true, 200, false, 0) // tranche mêlée : ordinaire…
	put(3, 30, 20, true, 200, true, 0)  // … et maintenance
	put(4, 0, 40, false, 503, false, 1) // planifiée, 503 sans le mot : déjà dessiné
	put(5, 0, 60, true, 503, true, 1)   // planifiée, avec le mot
	put(6, 0, 80, true, 200, true, 0)   // maintenance seule, deux heures de suite (tranches de 4 h)
	put(9, 0, 30, true, 200, true, 0)

	read := func(label string, step time.Duration) []model.Bucket {
		t.Helper()
		series, err := s.Series(ctx, ByMonitor, []model.ID{m.ID}, day, day.Add(24*time.Hour), step)
		if err != nil {
			t.Fatalf("%s : %v", label, err)
		}
		return series[0].Buckets
	}
	want := func(label string, b model.Bucket, avg, min, max float64) {
		t.Helper()
		c := drawnCurve(t, b)
		if c == nil {
			t.Fatalf("%s, tranche %v : la courbe est vide", label, b.T)
		}
		sum := c["avg_dns_ms"] + c["avg_connect_ms"] + c["avg_tls_ms"] + c["avg_ttfb_ms"] + c["avg_download_ms"]
		if math.Abs(c["avg_total_ms"]-avg) > 0.001 || math.Abs(sum-avg) > 0.001 || c["min_total_ms"] != min || c["max_total_ms"] != max {
			t.Fatalf("%s, tranche %v : moyenne %v (phases %v), minimum %v, maximum %v ; attendu %v, %v, %v", label, b.T,
				c["avg_total_ms"], sum, c["min_total_ms"], c["max_total_ms"], avg, min, max)
		}
	}
	hours := func(label string) {
		t.Helper()
		b := read(label, time.Hour)
		want(label+" ordinaire", b[1], 145, 100, 190)
		want(label+" maintenance", b[2], 65, 20, 110)
		want(label+" mêlée", b[3], 245, 200, 290) // l'ordinaire seule, comme avant
		want(label+" planifiée sans le mot", b[4], 85, 40, 130)
		want(label+" planifiée avec le mot", b[5], 105, 60, 150)
		if drawnCurve(t, b[7]) != nil {
			t.Fatalf("%s : une heure sans requête doit rester vide", label)
		}
		// Aucun temps de maintenance dans ceux de la tranche, qui sont ceux des indicateurs et de l'export.
		for _, i := range []int{2, 5, 6} {
			if x := b[i]; x.AvgTotalMs != nil || x.P95TotalMs != nil || x.MinTotalMs != nil || x.MaxTotalMs != nil || x.AvgSize != nil {
				t.Fatalf("%s, tranche %v : les temps de maintenance sont passés dans ceux de la tranche", label, x.T)
			}
		}
		if p := drawnCurve(t, b[2]); math.Abs(p["p95_total_ms"]-105.5) > 0.001 || math.Abs(p["trim_mean_total_ms"]-65) > 0.001 {
			t.Fatalf("%s : p95 %v et moyenne tronquée %v de la maintenance", label, p["p95_total_ms"], p["trim_mean_total_ms"])
		}
	}
	// Des tranches de 4 h : 4 h à 8 h mêle la planifiée ordinaire et deux heures de maintenance (l'ordinaire l'emporte) ;
	// 8 h à 12 h n'a que de la maintenance. Celles de 24 h ont de l'ordinaire.
	wider := func(label string) {
		t.Helper()
		b := read(label, 4*time.Hour)
		want(label+" 4 h mêlées", b[1], 85, 40, 130)
		want(label+" 4 h en maintenance", b[2], 75, 30, 120)
		want(label+" 24 h", read(label, 24*time.Hour)[0], (145+245+85)/3.0, 40, 290)
	}
	stats := func() model.Stats {
		t.Helper()
		st, err := s.MonitorStats(ctx, m.ID, day, day.Add(24*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	before := stats()

	hours("mesures brutes")
	wider("mesures brutes")
	if err := s.SetSetting(ctx, settingRollupVersion, "6"); err != nil { // le recalcul de la mise à jour
		t.Fatal(err)
	}
	if err := s.RollupChecks(ctx, model.DefaultRetention()); err != nil {
		t.Fatal(err)
	}
	hours("cumuls faits") // tranches d'une heure : lues dans les cumuls
	wider("cumuls faits")
	after := stats()
	if *before.AvgTotalMs != *after.AvgTotalMs || before.Checks != after.Checks || *before.P95TotalMs != *after.P95TotalMs {
		t.Fatalf("les indicateurs ont changé : %v puis %v", *before.AvgTotalMs, *after.AvgTotalMs)
	}

	// Les mesures brutes purgées : la courbe se lit dans les cumuls d'une heure, puis d'un jour.
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM checks WHERE monitor_id = $1 AND checked_at < $2`, m.ID, day.Add(24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	hours("cumuls d'une heure seuls")
	wider("cumuls d'une heure seuls")
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM checks_hourly WHERE monitor_id = $1`, m.ID); err != nil {
		t.Fatal(err)
	}
	want("cumul d'un jour", read("jour", 24*time.Hour)[0], (145+245+85)/3.0, 40, 290)
	// Un jour entièrement en maintenance, dans son seul cumul d'un jour.
	if _, err := s.DB.ExecContext(ctx, `UPDATE checks_daily SET measured = 0, avg_dns_ms = NULL, avg_connect_ms = NULL,
		avg_tls_ms = NULL, avg_ttfb_ms = NULL, avg_download_ms = NULL, avg_total_ms = NULL, p95_total_ms = NULL, trim_mean_ms = NULL,
		min_total_ms = NULL, max_total_ms = NULL, avg_size_bytes = NULL WHERE monitor_id = $1`, m.ID); err != nil {
		t.Fatal(err)
	}
	// Les requêtes en maintenance du jour : heures 2 et 3 (20 à 110), 5 (60 à 150), 6 (80 à 170), 9 (30 à 120).
	want("jour en maintenance", read("jour", 24*time.Hour)[0], (65+65+105+125+75)/5.0, 20, 170)
}
