package db

import (
	"context"
	"os"
	"testing"

	"monitoring/internal/model"
)

// Les réglages vivent dans la base réelle des tests : on lit avant d'écrire et on restaure à la fin.
func TestSettingsRoundTrip(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL non défini (PostgreSQL requis)")
	}
	conn, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	s := NewStore(conn)
	ctx := context.Background()

	oldDNS, hadDNS, err := s.Setting(ctx, settingDNS)
	if err != nil {
		t.Fatal(err)
	}
	oldDef, hadDef, err := s.Setting(ctx, settingDefaults)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		restore := func(key, v string, had bool) {
			if had {
				s.SetSetting(ctx, key, v)
			} else {
				s.DeleteSetting(ctx, key)
			}
		}
		restore(settingDNS, oldDNS, hadDNS)
		restore(settingDefaults, oldDef, hadDef)
	}()

	// Les réglages communs à tous les contrôles, tels que les services les relisent.
	common := func(what, dns string, limit int) {
		t.Helper()
		if v, n, err := s.ProbeSettings(ctx); err != nil || v != dns || n != limit {
			t.Errorf("%s : DNS %q, %d redirections, %v ; attendu %q et %d", what, v, n, err, dns, limit)
		}
	}
	s.DeleteSetting(ctx, settingDNS)
	s.DeleteSetting(ctx, settingDefaults)
	common("rien d'enregistré", "", 9)

	if err := s.SetDNSSetting(ctx, "google"); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.DNSSetting(ctx); v != "google" {
		t.Errorf("DNS enregistré = %q ; attendu google", v)
	}
	common("DNS seul", "google", 9)
	s.SetSetting(ctx, settingDefaults, `{"interval_seconds":60,"follow_redirects":true}`)
	common("valeurs d'une version précédente", "google", 9)
	s.SetSetting(ctx, settingDefaults, `{"interval_seconds":60,"max_redirects":4}`)
	common("DNS et limite", "google", 4)
	if err := s.SetDNSSetting(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.DNSSetting(ctx); v != "" {
		t.Errorf("une valeur vide doit retirer le réglage, obtenu %q", v)
	}

	slow := 1500.0
	want := model.MonitorDefaults{IntervalSeconds: 60, TimeoutSeconds: 15, FollowRedirects: true, AlertEnabled: true, FailureThreshold: 2, MaxTotalMs: &slow}
	if err := s.SetMonitorDefaults(ctx, want); err != nil {
		t.Fatal(err)
	}
	got, found, err := s.MonitorDefaults(ctx)
	if err != nil || !found || got.IntervalSeconds != 60 || got.FailureThreshold != 2 || got.MaxTotalMs == nil || *got.MaxTotalMs != 1500 {
		t.Errorf("valeurs par défaut relues : %+v (found=%v, err=%v)", got, found, err)
	}
	if err := s.ResetMonitorDefaults(ctx); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := s.MonitorDefaults(ctx); found {
		t.Error("après réinitialisation, plus de valeurs enregistrées")
	}
}

// La clé des identifiants est créée une fois puis relue : après un redémarrage (ou dans l'autre service), un même
// numéro donne le même identifiant. Elle ne change jamais, donc on n'a rien à restaurer.
func TestIDKeyIsStable(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL non défini (PostgreSQL requis)")
	}
	conn, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	s := NewStore(conn)
	ctx := context.Background()

	if err := s.UseIDKey(ctx); err != nil {
		t.Fatal(err)
	}
	first, err := model.ID(1234).Encode()
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UseIDKey(ctx); err != nil {
		t.Fatal(err)
	}
	if second, _ := model.ID(1234).Encode(); second != first {
		t.Errorf("la clé a changé entre deux démarrages : %q puis %q", first, second)
	}
}
