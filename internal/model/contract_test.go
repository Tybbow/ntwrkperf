package model

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"testing"
	"time"
)

// Contrat entre l'API et l'interface : les réponses JSON de cas représentatifs (mesure nominale, maintenance, erreur HTTP,
// proxy, donnée absente, statistiques estimées sur une tranche agrégée, domaine sans inspection…) sont gardées dans
// web/tests/fixtures/contracts.json. Ce test échoue si la forme change (un champ renommé, une valeur nulle qui devient zéro) ;
// web/tests/contracts.test.ts vérifie que les types TypeScript déclarent chaque champ et acceptent ses valeurs nulles.
//
// Après un changement voulu : go test ./internal/model -run TestJSONContracts -update, puis npm test dans web.
var updateContracts = flag.Bool("update", false, "réécrit web/tests/fixtures/contracts.json")

const contractsFile = "../../web/tests/fixtures/contracts.json"

func f(v float64) *float64 { return &v }
func n(v int) *int         { return &v }

func described(c Check) Check {
	c.Describe()
	return c
}

func set(r PhaseReport) *PhaseSet {
	v, ok := r.Encode()
	if !ok {
		panic("combinaison de phases impossible")
	}
	return &v
}

func TestJSONContracts(t *testing.T) {
	if err := UseIDKey([]byte("une-clé-de-test-assez-longue")); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	expiry := at.AddDate(0, 2, 0)
	all := [6]bool{true, true, false, true, true, true}
	changed := at.Add(-48 * time.Hour)
	changes := []ScopeChange{{At: changed, From: "path", To: "final"}}
	type fixture struct {
		Type  string `json:"type"` // le nom du type TypeScript
		Value any    `json:"value"`
	}
	fixtures := map[string]fixture{
		"check_ok": {"Check", Check{ID: 101, MonitorID: 7, CheckedAt: at, Success: true, StatusCode: 200, DNSMs: 4.2, ConnectMs: 12, TLSMs: 20,
			TTFBMs: 80, DownloadMs: 3, TotalMs: 119.2, SizeBytes: 5120, TLSExpiry: &expiry, IP: "192.0.2.10", DNSServer: "1.1.1.1"}},
		// Maintenance : réussite technique (success), sans durée dans les statistiques, signalée à part.
		"check_maintenance": {"Check", Check{ID: 102, MonitorID: 7, CheckedAt: at, Success: true, StatusCode: 200, TotalMs: 8, Maintenance: true}},
		"check_http_error":  {"Check", Check{ID: 103, MonitorID: 7, CheckedAt: at, StatusCode: 503, Error: "statut 503", TotalMs: 61, TTFBMs: 58}},
		// Aucune réponse : status_code 0, des phases à zéro qui ne sont pas des mesures.
		"check_no_response": {"Check", Check{ID: 104, MonitorID: 7, CheckedAt: at, Error: "timeout", TotalMs: 10000}},
		"check_proxy": {"Check", Check{ID: 105, MonitorID: 7, CheckedAt: at, Success: true, StatusCode: 200, ConnectMs: 9, ProxyMs: 31,
			TLSMs: 22, TTFBMs: 70, TotalMs: 140, ViaProxy: true, Trace: true}},
		// Deux redirections suivies, durées du parcours complet, puis de la dernière requête seule ; une phase n'a pas eu lieu.
		"check_path": {"Check", described(Check{ID: 106, MonitorID: 7, CheckedAt: at, Success: true, StatusCode: 200, DNSMs: 15, ConnectMs: 30, TLSMs: 40,
			TTFBMs: 400, DownloadMs: 15, TotalMs: 500, Redirects: n(2), RedirectMs: f(400), Scope: ScopePath, PhaseSet: set(PhaseReport{Executed: all})})},
		"check_final": {"Check", described(Check{ID: 107, MonitorID: 7, CheckedAt: at, Success: true, StatusCode: 200, ConnectMs: 10,
			TTFBMs: 85, DownloadMs: 5, TotalMs: 100, Redirects: n(2), RedirectMs: f(400), Scope: ScopeFinal,
			PhaseSet: set(PhaseReport{Executed: [6]bool{false, true, false, false, true, true}})})},
		// Arrêtée au DNS de la deuxième étape : la phase et l'étape viennent du moteur, pas des durées.
		"check_failed_step": {"Check", described(Check{ID: 108, MonitorID: 7, CheckedAt: at, Error: "no such host", DNSMs: 11, ConnectMs: 8, TTFBMs: 60,
			DownloadMs: 1, TotalMs: 81, Redirects: n(1), RedirectMs: f(74), Scope: ScopePath,
			PhaseSet: set(PhaseReport{Executed: [6]bool{true, true, false, false, true, true}, Stop: PhaseDNS})})},
		"check_not_followed": {"Check", described(Check{ID: 109, MonitorID: 7, CheckedAt: at, Success: true, StatusCode: 301, DNSMs: 5, ConnectMs: 10,
			TTFBMs: 130, DownloadMs: 5, TotalMs: 150, Redirects: n(0), Scope: ScopeFirst,
			PhaseSet: set(PhaseReport{Executed: [6]bool{true, true, false, false, true, true}, RedirectIgnored: true})})},
		// Le périmètre a changé pendant la période : les durées ne portent que sur les mesures qui se comparent.
		"stats_scope": {"Stats", Stats{Since: at.AddDate(0, 0, -7), Until: at, Checks: 2016, Successes: 2015, UptimePct: f(99.95), UpPct: f(99.95), DownPct: f(0.05),
			MaintenancePct: f(0), AvgDNSMs: f(5), AvgConnectMs: f(10), AvgTLSMs: f(20), AvgTTFBMs: f(60), AvgDownload: f(5), AvgTotalMs: f(100),
			MinTotalMs: f(92), P50TotalMs: f(99), P95TotalMs: f(109), P99TotalMs: f(124), TrimMeanMs: f(99), MaxTotalMs: f(140), AvgSizeBytes: f(5120),
			MeasureScope: "final", LatencyChecks: 576, ExcludedChecks: 1439, UnscopedChecks: 3, LatencyFrom: &changed, LatencyTo: &at, ScopeChanges: changes,
			RedirectedChecks: 576, AvgRedirectMs: f(400), AvgPathMs: f(500), AvgFinalMs: f(100), PhaseChecks: map[string]int{"tls": 570},
			Coverage: Coverage{EffectiveFrom: at.AddDate(0, 0, -7), EffectiveTo: at, Resolutions: []string{ResolutionRaw}, Segments: []CoverageSegment{
				{Resolution: ResolutionRaw, From: at.AddDate(0, 0, -7), To: at}}}}},
		"series_scope": {"Series", Series{ID: 7, StepSeconds: 5040, Buckets: []Bucket{}, MeasureScope: "final", ScopeChanges: changes}},
		"bucket_scope": {"Bucket", Bucket{T: at, Checks: 17, Successes: 17, Excluded: 5, AvgTotalMs: f(100), P95TotalMs: f(108), TrimMeanMs: f(99),
			MinTotalMs: f(94), MaxTotalMs: f(110), AvgSize: f(5120)}},
		// Une lenteur suivie jusqu'au changement de périmètre : close, sans retour à la normale constaté.
		"incident_scope": {"Incident", Incident{ID: 11, MonitorID: 7, MonitorName: "Accueil", URL: "https://exemple.fr/", Domain: "exemple.fr", DomainID: 3,
			StartedAt: at.Add(-time.Hour), ResolvedAt: &at, LastError: "Au-delà du seuil : TTFB", Kind: "slow", ClosedReason: ClosedScopeChanged}},
		"group_incident_scope": {"GroupIncident", GroupIncident{ID: 12, GroupID: 5, GroupName: "Production", Kind: "slow", StartedAt: at.Add(-time.Hour),
			ResolvedAt: &at, Detail: "exemple.fr", ClosedReason: ClosedScopeChanged}},
		"stats_raw": {"Stats", Stats{Since: at.Add(-24 * time.Hour), Until: at, Checks: 1440, Successes: 1438, UptimePct: f(99.86), Maintenance: 0,
			UpPct: f(99.86), DownPct: f(0.14), MaintenancePct: f(0), AvgDNSMs: f(4), AvgConnectMs: f(12), AvgProxyMs: f(0), AvgTLSMs: f(20),
			AvgTTFBMs: f(80), AvgDownload: f(3), AvgTotalMs: f(119), MinTotalMs: f(90), P50TotalMs: f(115), P95TotalMs: f(160), P99TotalMs: f(240),
			TrimMeanMs: f(117), MaxTotalMs: f(900), AvgSizeBytes: f(5120),
			Coverage: Coverage{EffectiveFrom: at.Add(-24 * time.Hour), EffectiveTo: at, Resolutions: []string{ResolutionRaw}, Segments: []CoverageSegment{
				{Resolution: ResolutionRaw, From: at.Add(-24 * time.Hour), To: at}}}}},
		// Période lue dans les cumuls : p95 estimé, médiane et p99 absents, maintenance inconnue, bornes déplacées.
		"stats_estimated": {"Stats", Stats{Since: at.Add(-90*24*time.Hour - 30*time.Minute), Until: at, Checks: 129600, Successes: 129000,
			UptimePct: f(99.54), UpPct: f(99.54), DownPct: f(0.46), MaintenanceUnknown: true, AvgTotalMs: f(120), P95TotalMs: f(170),
			TrimMeanMs: f(118), MinTotalMs: f(80), MaxTotalMs: f(9000), Estimated: true,
			Coverage: Coverage{EffectiveFrom: at.Add(-89 * 24 * time.Hour), EffectiveTo: at, Resolutions: []string{ResolutionDaily, ResolutionHourly, ResolutionRaw},
				BoundsAdjusted: true, Segments: []CoverageSegment{
					{Resolution: ResolutionDaily, From: at.Add(-89 * 24 * time.Hour), To: at.Add(-40 * 24 * time.Hour)},
					{Resolution: ResolutionHourly, From: at.Add(-40 * 24 * time.Hour), To: at.Add(-39 * 24 * time.Hour)},
					{Resolution: ResolutionRaw, From: at.Add(-39 * 24 * time.Hour), To: at}}}}},
		// Aucune mesure : les pourcentages et les temps sont nuls (inconnus), pas zéro.
		"stats_empty": {"Stats", Stats{Since: at.Add(-time.Hour), Until: at,
			Coverage: Coverage{EffectiveFrom: at.Add(-time.Hour), EffectiveTo: at, Resolutions: []string{ResolutionRaw},
				Segments: []CoverageSegment{{Resolution: ResolutionRaw, From: at.Add(-time.Hour), To: at}}}}},
		"domain_public": {"DomainSummary", DomainSummary{ID: 3, Name: "exemple.fr", CreatedAt: at, Monitors: 2, Status: StatusDown,
			Counts: Counts{Up: 1, Down: 1}, OpenIncidents: 1, Uptime24h: f(50), UptimeSource: "home", UptimeURLs24h: f(75), P95Total24h: f(210),
			TLSExpiry: &expiry, TLS: &TLSSummary{Worst: "warn", Findings: 1, NotAfter: &expiry, Host: "sso.exemple.fr", Hosts: 2}, DomainExpiry: &expiry,
			IconV: 1734515000, Public: true}},
		// Domaine d'un espace, sans mesure ni inspection : valeurs absentes ou nulles.
		"domain_private_empty": {"DomainSummary", DomainSummary{ID: 4, SpaceID: 9, Name: "interne.exemple", CreatedAt: at, Status: StatusNoData,
			UptimeSource: "urls"}},
		"bucket_hourly": {"Bucket", Bucket{T: at, Checks: 60, Successes: 59, Violations: 2, AvgDNSMs: f(4), AvgConnect: f(12), AvgProxyMs: f(0),
			AvgTLSMs: f(20), AvgTTFBMs: f(80), AvgDownload: f(3), AvgTotalMs: f(119), P95TotalMs: f(160), TrimMeanMs: f(117), MinTotalMs: f(90),
			MaxTotalMs: f(400), AvgSize: f(5120)}},
		"bucket_empty": {"Bucket", Bucket{T: at}},
		// Tranche entièrement en maintenance détectée : aucune durée, et les temps à part que dessine la courbe.
		"bucket_maintenance": {"Bucket", Bucket{T: at, Checks: 12, Successes: 12, Maintenance: 12, Maint: &MaintCurve{N: 12, AvgDNSMs: f(4),
			AvgConnect: f(12), AvgProxyMs: f(0), AvgTLSMs: f(20), AvgTTFBMs: f(8), AvgDownload: f(1), AvgTotalMs: f(45), P95TotalMs: f(60),
			TrimMeanMs: f(44), MinTotalMs: f(30), MaxTotalMs: f(70), AvgSize: f(900)}}},
		// Période choisie : un domaine avec page d'accueil, un autre sans aucune mesure.
		"period_stats": {"PeriodStats", PeriodStats{Since: at.AddDate(0, 0, -7), Until: at, UptimePct: f(78.57), Coverage: Coverage{
			EffectiveFrom: at.AddDate(0, 0, -7), EffectiveTo: at, Resolutions: []string{ResolutionRaw}, Segments: []CoverageSegment{}}, Domains: []PeriodDomain{}}},
		"period_domain": {"PeriodDomain", PeriodDomain{ID: 3, Checks: 218, Successes: 157, UptimePct: f(78.57), UptimeSource: "home",
			UptimeURLsPct: f(64.3), P95TotalMs: f(260)}},
		"period_domain_empty": {"PeriodDomain", PeriodDomain{ID: 4, UptimeSource: "urls"}},
		"period_url":          {"PeriodURL", PeriodURL{ID: 7, Checks: 10, UptimePct: f(0)}},
		// Le certificat d'une destination https rencontrée par les mesures, ici après une redirection.
		"dest_cert": {"DestCert", DestCert{Step: 2, Host: "sso.exemple.fr", Port: "443", Issuer: "Autorité A", NotAfter: expiry, SHA256: "AB12",
			Refused: true, SeenAt: at}},
	}
	got, err := json.MarshalIndent(fixtures, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	if *updateContracts {
		if err := os.WriteFile(contractsFile, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(contractsFile)
	if err != nil {
		t.Fatalf("%v (créez-le avec -update)", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("la forme JSON des réponses a changé : si c'est voulu, relancez avec -update, puis npm test dans web (types TypeScript)")
	}
}
