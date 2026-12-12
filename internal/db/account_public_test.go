package db

import (
	"context"
	"testing"
	"time"

	"monitoring/internal/auth"
	"monitoring/internal/model"
)

// « Alertes de tout ce qui est public » : un compte sans périmètre reçoit les incidents des domaines du site et des
// domaines d'espace rendus publics, jamais ceux d'un espace privé, jamais en mode privé, et pas ceux déjà en cours à l'activation.
func TestAccountPublicAlerts(t *testing.T) {
	st, conn := openTestStore(t)
	ctx := context.Background()
	if err := model.UseIDKey([]byte("une-clé-de-test-assez-longue")); err != nil {
		t.Fatal(err)
	}
	old, hadPrivate, _ := st.Setting(ctx, settingPrivate)
	clean := func() {
		conn.Exec(`DELETE FROM users WHERE email LIKE '%@public-alertes.example'`)
		conn.Exec(`DELETE FROM domains WHERE name LIKE 'public-alertes-%'`)
	}
	clean()
	t.Cleanup(func() {
		clean()
		if hadPrivate {
			st.SetSetting(ctx, settingPrivate, old)
		} else {
			st.DeleteSetting(ctx, settingPrivate)
		}
	})
	st.SetPrivate(ctx, false)

	h, _ := auth.NewHasher("un-poivre-assez-long-1234")
	account := func(email string) model.ID {
		plain, dig, _ := auth.Token()
		if _, err := st.CreateUser(ctx, email, nil, dig); err != nil {
			t.Fatal(err)
		}
		hash, _ := h.Hash("un mot de passe solide")
		id, err := st.AcceptInvite(ctx, auth.Digest(plain), hash)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	ana, dan := account("ana@public-alertes.example"), account("dan@public-alertes.example")
	space, err := st.EnsureSpace(ctx, ana)
	if err != nil {
		t.Fatal(err)
	}
	mk := func(name string, space model.ID) model.Monitor {
		m := model.Monitor{Name: name, URL: "https://" + name + ".example/", Enabled: true, AlertEnabled: true, FailureThreshold: 3, SpaceID: space}
		if err := st.CreateMonitor(ctx, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	site, shared, secret := mk("public-alertes-site", 0), mk("public-alertes-partage", space), mk("public-alertes-prive", space)
	if err := st.SetDomainPublic(ctx, shared.DomainID, true); err != nil {
		t.Fatal(err)
	}
	if err := st.SetDomainPublic(ctx, secret.DomainID, false); err != nil {
		t.Fatal(err)
	}
	// Déjà en panne avant l'activation : jamais annoncé à Dan.
	if err := st.StartIncident(ctx, site.ID, "down", "statut 503", time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	names := func(uid model.ID) map[string]bool {
		list, err := st.AccountNotices(ctx, uid)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]bool{}
		for _, n := range list {
			out[n.Domain] = true
		}
		return out
	}

	if err := st.SetAlertPrefs(ctx, dan, AlertPrefs{Enabled: true, URLs: true}); err != nil {
		t.Fatal(err)
	}
	if err := st.StartIncident(ctx, shared.ID, "down", "statut 503", time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := names(dan); len(got) != 0 {
		t.Fatalf("sans l'option, Dan n'a aucun périmètre : %v", got)
	}

	// Activation : seuls les incidents qui commencent après sont annoncés.
	time.Sleep(20 * time.Millisecond)
	if err := st.SetAlertPrefs(ctx, dan, AlertPrefs{Enabled: true, URLs: true, Public: true}); err != nil {
		t.Fatal(err)
	}
	if got := names(dan); len(got) != 0 {
		t.Fatalf("les incidents déjà en cours à l'activation ne sont pas annoncés : %v", got)
	}
	st.StartIncident(ctx, secret.ID, "down", "statut 503", time.Now())
	other := mk("public-alertes-autre", 0)
	st.StartIncident(ctx, other.ID, "down", "statut 503", time.Now())
	otherShared := mk("public-alertes-autre-partage", space)
	st.SetDomainPublic(ctx, otherShared.DomainID, true)
	st.StartIncident(ctx, otherShared.ID, "down", "statut 503", time.Now())
	got := names(dan)
	if !got["public-alertes-autre.example"] && !got["public-alertes-autre"] {
		t.Fatalf("un domaine du site est annoncé : %v", got)
	}
	for name := range got {
		if name == "public-alertes-prive" || name == "public-alertes-prive.example" {
			t.Fatalf("un domaine d'espace privé est annoncé : %v", got)
		}
	}
	if len(got) != 2 {
		t.Fatalf("attendu le domaine du site et celui d'espace public : %v", got)
	}

	// Mode privé : plus rien de public.
	st.SetPrivate(ctx, true)
	if got := names(dan); len(got) != 0 {
		t.Fatalf("en mode privé rien n'est public : %v", got)
	}
	st.SetPrivate(ctx, false)

	// Retirer l'option : plus rien.
	st.SetAlertPrefs(ctx, dan, AlertPrefs{Enabled: true, URLs: true})
	if got := names(dan); len(got) != 0 {
		t.Fatalf("option retirée : %v", got)
	}
}
