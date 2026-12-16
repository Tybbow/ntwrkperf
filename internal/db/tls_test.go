package db

import (
	"testing"
	"time"

	"monitoring/internal/model"
)

// Une inspection réussie remplace le rapport ; une autre empreinte est un changement, noté avec les deux autorités ; un
// échec garde le dernier rapport réussi et dit l'erreur.
func TestTLSReportsAndChanges(t *testing.T) {
	s, ctx := openRetentionStore(t)
	m := &model.Monitor{Name: "test-tls", URL: "https://test-tls.example:8443/", Enabled: true}
	if err := s.CreateMonitor(ctx, m); err != nil {
		t.Fatal(err)
	}
	k, _ := model.TLSKeyOf(*m)
	t.Cleanup(func() {
		s.DB.Exec(`DELETE FROM domains WHERE name = 'test-tls.example'`)
		s.DB.Exec(`DELETE FROM tls_reports WHERE host = 'test-tls.example'`)
		s.DB.Exec(`DELETE FROM tls_changes WHERE host = 'test-tls.example'`)
	})
	if k.Port != "8443" {
		t.Fatalf("clé %+v", k)
	}
	report := func(sha, org string, at time.Time) model.TLSReport {
		return model.TLSReport{Host: k.Host, Port: k.Port, CheckedAt: at, Version: "TLS 1.3",
			Chain:    []model.CertInfo{{Subject: k.Host, Issuer: "R1", IssuerOrg: org, SHA256: sha, NotAfter: at.Add(90 * 24 * time.Hour)}},
			Findings: []model.Finding{{Code: model.FindCBC, Level: "warn"}}, Accepted: []string{"TLS 1.2", "TLS 1.3"}}
	}
	now := time.Now().UTC().Truncate(time.Second)
	if c, err := s.SaveTLSReport(ctx, k, report("AAA", "Let's Encrypt", now)); err != nil || c != nil {
		t.Fatalf("première inspection : %v %v", c, err)
	}
	if c, err := s.SaveTLSReport(ctx, k, report("AAA", "Let's Encrypt", now.Add(time.Hour))); err != nil || c != nil {
		t.Fatalf("même certificat : %v %v", c, err)
	}
	c, err := s.SaveTLSReport(ctx, k, report("BBB", "Sectigo", now.Add(2*time.Hour)))
	if err != nil || c == nil || c.OldIssuer != "Let's Encrypt" || c.NewIssuer != "Sectigo" || c.OldSHA256 != "AAA" {
		t.Fatalf("changement d'autorité : %+v %v", c, err)
	}
	if _, err := s.SaveTLSReport(ctx, k, model.TLSReport{CheckedAt: now.Add(3 * time.Hour), Error: "timeout"}); err != nil {
		t.Fatal(err)
	}
	got, err := s.MonitorTLS(ctx, *m)
	if err != nil || got.Report == nil || got.Report.Chain[0].SHA256 != "BBB" || got.LastError != "timeout" || len(got.Changes) != 1 {
		t.Fatalf("lecture : %+v %v", got, err)
	}
	sums, err := s.TLSSummaries(ctx)
	if err != nil || sums[k].Worst != "warn" || sums[k].Findings != 1 {
		t.Fatalf("résumé : %+v %v", sums[k], err)
	}
	states, err := s.TLSStates(ctx)
	if err != nil || !states[k].Failed || states[k].LeafSHA != "BBB" {
		t.Fatalf("état : %+v %v", states[k], err)
	}
	// Une URL http n'a pas d'inspection.
	plain := model.Monitor{URL: "http://test-tls.example/"}
	if got, err := s.MonitorTLS(ctx, plain); err != nil || got.Report != nil {
		t.Fatalf("URL http : %+v %v", got, err)
	}
}
