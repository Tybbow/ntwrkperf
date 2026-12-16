package model

import "testing"

func TestHidePrivate(t *testing.T) {
	id := ID(3)
	m := Monitor{Name: "API", URL: "https://x.example/", Headers: map[string]string{"Authorization": "Bearer s"}, Body: "{}",
		BodyType: "json", TargetIP: "10.0.0.1", IPVersion: "4", InsecureTLS: true, CredentialID: &id, BodyNotContains: "erreur",
		BodyRegex: "ok", JSONChecks: "$.a == 1", ExpectedHeaders: "X: y", TraceAll: true, MaintenanceWord: "travaux", ExpectedBody: "OK"}
	m.HidePrivate()
	if m.Headers != nil || m.Body != "" || m.TargetIP != "" || m.CredentialID != nil || m.InsecureTLS || m.TraceAll ||
		m.BodyRegex != "" || m.JSONChecks != "" || m.ExpectedHeaders != "" || m.MaintenanceWord != "" || m.BodyNotContains != "" {
		t.Fatalf("réglage privé restant : %+v", m)
	}
	if m.Name != "API" || m.URL == "" || m.ExpectedBody != "OK" {
		t.Fatalf("champ public effacé : %+v", m)
	}
}
