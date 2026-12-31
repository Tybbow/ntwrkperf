package db

import (
	"context"
	"errors"
	"testing"
	"time"

	"monitoring/internal/model"
)

func TestAlertGlobals(t *testing.T) {
	s, _ := openTestStore(t)
	ctx := context.Background()
	old, had, _ := s.Setting(ctx, settingAlerts)
	t.Cleanup(func() {
		if had {
			s.SetSetting(ctx, settingAlerts, old)
		} else {
			s.ResetAlertGlobals(ctx)
		}
	})
	s.ResetAlertGlobals(ctx)

	g, err := s.AlertGlobals(ctx)
	if err != nil || g != model.DefaultAlertGlobals() || g.CertWarnDays != 30 || g.CertCritDays != 7 {
		t.Fatalf("valeurs d'origine : %+v %v", g, err)
	}
	g.CertWarnDays, g.CertCritDays, g.CertAlerts = 45, 10, false
	if err := s.SetAlertGlobals(ctx, g); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.AlertGlobals(ctx); got != g {
		t.Fatalf("relecture : %+v", got)
	}
	for name, bad := range map[string]model.AlertGlobals{
		"rouge au-delà de l'orange": {CertWarnDays: 10, CertCritDays: 10, BaselineFactor: 3},
		"orange nul":                {CertWarnDays: 0, CertCritDays: 0, BaselineFactor: 3},
		"sensibilité nulle":         {CertWarnDays: 30, CertCritDays: 7, BaselineFactor: 0},
		"écart négatif":             {CertWarnDays: 30, CertCritDays: 7, BaselineFactor: 3, BaselineFloorMs: -1},
	} {
		if err := s.SetAlertGlobals(ctx, bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s : %v", name, err)
		}
	}
	if err := s.ResetAlertGlobals(ctx); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.AlertGlobals(ctx); got != model.DefaultAlertGlobals() {
		t.Errorf("retour aux valeurs d'origine : %+v", got)
	}
}

func TestSlowAfter(t *testing.T) {
	g := model.DefaultAlertGlobals() // facteur 3, plancher 300 ms
	// Site régulier : le plancher fixe le seuil.
	if got := g.SlowAfter(model.Baseline{P50Ms: 100, P95Ms: 120}); got != 400 {
		t.Errorf("site régulier : %.0f", got)
	}
	// Site irrégulier : l'écart habituel élargit le seuil.
	if got := g.SlowAfter(model.Baseline{P50Ms: 200, P95Ms: 1000}); got != 2600 {
		t.Errorf("site irrégulier : %.0f", got)
	}
}

func TestBaselinesCertificatesAndBulkAlerts(t *testing.T) {
	s, conn := openTestStore(t)
	ctx := context.Background()
	conn.Exec(`DELETE FROM domains WHERE name = 'alertes-db.example'`)
	defer conn.Exec(`DELETE FROM domains WHERE name = 'alertes-db.example'`)
	mk := func(path string, slow bool) *model.Monitor {
		m := &model.Monitor{Name: path, URL: "https://alertes-db.example/" + path, Enabled: true, AlertEnabled: true, AlertSlow: slow, FailureThreshold: 3}
		if err := s.CreateMonitor(ctx, m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	a, b := mk("a", true), mk("b", false)

	// Alertes en une fois : seule l'URL qui change est touchée, et le nombre est exact.
	yes, no := true, false
	if n, _, err := s.SetAlerts(ctx, []model.ID{a.ID, b.ID}, nil, &yes); err != nil || n != 1 {
		t.Fatalf("lenteurs sur toutes : %d %v", n, err)
	}
	if n, _, _ := s.SetAlerts(ctx, []model.ID{a.ID, b.ID}, nil, &yes); n != 0 {
		t.Errorf("rien à changer : %d", n)
	}
	if n, _, _ := s.SetAlerts(ctx, []model.ID{a.ID, b.ID}, &no, &no); n != 2 {
		t.Errorf("tout décocher : %d", n)
	}
	got, _ := s.GetMonitor(ctx, b.ID)
	if got.AlertEnabled || got.AlertSlow {
		t.Errorf("alertes encore actives : %+v", got)
	}
	s.SetAlerts(ctx, []model.ID{a.ID}, &yes, &yes)

	// Temps habituel : 40 mesures sur 2 jours, une maintenance et un échec qui ne comptent pas.
	insert := func(total float64, ok, maintenance bool, ago time.Duration) {
		c := model.Check{MonitorID: a.ID, Success: ok, TotalMs: total, Maintenance: maintenance, CheckedAt: time.Now().Add(-ago)}
		if err := s.InsertCheck(ctx, &c); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 40; i++ {
		insert(100+float64(i%5), true, false, time.Duration(i+1)*70*time.Minute)
	}
	insert(60000, true, true, time.Hour)
	insert(60000, false, false, 2*time.Hour)
	if err := s.RefreshBaselines(ctx); err != nil {
		t.Fatal(err)
	}
	bl, err := s.GetBaseline(ctx, a.ID)
	if err != nil || bl == nil || bl.Samples != 40 || !bl.Ready || bl.P50Ms < 100 || bl.P95Ms > 105 {
		t.Fatalf("temps habituel : %+v %v", bl, err)
	}
	if other, _ := s.GetBaseline(ctx, b.ID); other != nil {
		t.Errorf("une URL sans alerte de lenteur n'a pas de temps habituel : %+v", other)
	}
	if all, _ := s.Baselines(ctx); !all[a.ID].Ready {
		t.Errorf("Baselines : %+v", all[a.ID])
	}
	// Trop peu de mesures, ou trop récentes : pas prêt.
	if r := readyBaseline(model.Baseline{Samples: 10, FirstAt: time.Now().Add(-48 * time.Hour)}, time.Now()); r.Ready {
		t.Error("10 mesures ne suffisent pas")
	}
	if r := readyBaseline(model.Baseline{Samples: 100, FirstAt: time.Now().Add(-2 * time.Hour)}, time.Now()); r.Ready {
		t.Error("24 h d'apprentissage")
	}

	// Alertes de certificat : une par certificat et par niveau.
	end := time.Now().Add(5 * 24 * time.Hour).Truncate(time.Second)
	cert := model.DestCert{Step: 1, Host: "alertes-db.example", Port: "443", Issuer: "Autorité A", NotAfter: end, SHA256: "ALERTES-DB"}
	fresh, err := s.GetMonitor(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SaveCerts(ctx, fresh, []model.DestCert{cert}, time.Now()); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if _, _, err := s.AddCertAlerts(ctx, cert, "crit"); err != nil {
			t.Fatal(err)
		}
	}
	s.AddCertAlerts(ctx, cert, "warn")
	// Les tests des autres paquets partagent la base : seules les alertes de cette URL comptent.
	mine := func() (out []CertNotice) {
		all, err := s.PendingCertAlerts(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range all {
			if n.MonitorID == a.ID {
				out = append(out, n)
			}
		}
		return out
	}
	pending := mine()
	if len(pending) != 2 {
		t.Fatalf("alertes en attente : %d", len(pending))
	}
	if pending[0].Domain != "alertes-db.example" || pending[0].URL != a.URL {
		t.Errorf("alerte : %+v", pending[0])
	}
	if err := s.MarkCertNotified(ctx, []model.ID{pending[0].ID, pending[1].ID}); err != nil {
		t.Fatal(err)
	}
	if p := mine(); len(p) != 0 {
		t.Errorf("encore en attente : %d", len(p))
	}
}

// Les réglages du garde-fou réseau, des alertes du système et des noms de domaine sont vérifiés avant d'être enregistrés.
func TestValidAlertGlobalsNetworkAndDomain(t *testing.T) {
	ok := func(mod func(*model.AlertGlobals)) error {
		g := model.DefaultAlertGlobals()
		mod(&g)
		return ValidAlertGlobals(g)
	}
	if err := ok(func(g *model.AlertGlobals) {}); err != nil {
		t.Fatalf("valeurs d'origine : %v", err)
	}
	good := []func(*model.AlertGlobals){
		func(g *model.AlertGlobals) { g.NetworkTargets = "192.168.1.1:443, passerelle.local:80" },
		func(g *model.AlertGlobals) { g.NetworkTargets = "[2606:4700:4700::1111]:443" },
		func(g *model.AlertGlobals) { g.SystemEmail = "ops@example.com, Admin@example.com" },
		func(g *model.AlertGlobals) { g.DomainWarnDays, g.DomainCritDays = 60, 14 },
	}
	for i, mod := range good {
		if err := ok(mod); err != nil {
			t.Errorf("cas valide %d refusé : %v", i, err)
		}
	}
	bad := map[string]func(*model.AlertGlobals){
		"adresse sans port":           func(g *model.AlertGlobals) { g.NetworkTargets = "1.1.1.1" },
		"port hors limites":           func(g *model.AlertGlobals) { g.NetworkTargets = "1.1.1.1:99999" },
		"adresse avec un chemin":      func(g *model.AlertGlobals) { g.NetworkTargets = "exemple.com/x:443" },
		"six adresses":                func(g *model.AlertGlobals) { g.NetworkTargets = "a:1,b:2,c:3,d:4,e:5,f:6" },
		"mail invalide":               func(g *model.AlertGlobals) { g.SystemEmail = "pas-une-adresse" },
		"six mails":                   func(g *model.AlertGlobals) { g.SystemEmail = "a@x.fr,b@x.fr,c@x.fr,d@x.fr,e@x.fr,f@x.fr" },
		"seuil de domaine incohérent": func(g *model.AlertGlobals) { g.DomainWarnDays, g.DomainCritDays = 7, 7 },
		"seuil de domaine nul":        func(g *model.AlertGlobals) { g.DomainCritDays = 0 },
	}
	for name, mod := range bad {
		err := ok(mod)
		if err == nil || !errors.Is(err, ErrInvalid) {
			t.Errorf("%s : doit être refusé comme donnée invalide (%v)", name, err)
		}
	}
	if got := NetworkTargets(" a:1;b:2 ,c:3\nd:4"); len(got) != 4 {
		t.Errorf("liste d'adresses : %v", got)
	}
}
