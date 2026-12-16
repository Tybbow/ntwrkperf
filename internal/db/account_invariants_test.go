package db

import (
	"context"
	"errors"
	"sync"
	"testing"

	"monitoring/internal/model"
)

// Invariants des comptes : l'édition des groupes d'un compte ne touche pas à ses espaces, un administrateur connecté par
// Google ou Microsoft compte, deux retraits simultanés laissent un administrateur, et le propriétaire d'un espace en reste
// administrateur.
func TestAccountInvariants(t *testing.T) {
	st, conn := openTestStore(t)
	ctx := context.Background()
	clean := func() {
		conn.Exec(`DELETE FROM users`)
		conn.Exec(`DELETE FROM user_groups WHERE NOT is_admin`)
	}
	clean()
	t.Cleanup(clean)
	groups, _ := st.ListUserGroups(ctx)
	adminGroup := groups[0].ID
	team, err := st.SaveUserGroup(ctx, 0, "Équipe", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	active := func(email string, gs []model.ID, sso bool) model.ID {
		t.Helper()
		u, err := st.CreateUser(ctx, email, gs, "jeton-"+email)
		if err != nil {
			t.Fatal(err)
		}
		if sso { // connecté par un fournisseur : pas de mot de passe
			_, err = conn.Exec(`INSERT INTO user_identities(provider, subject, user_id, email) VALUES ('google', $1, $2, $1)`, email, u.ID)
		} else {
			_, err = conn.Exec(`UPDATE users SET password_hash = 'x' WHERE id = $1`, u.ID)
		}
		if err != nil {
			t.Fatal(err)
		}
		return u.ID
	}

	// Un compte membre de son espace : changer ses groupes du site ne l'en retire pas.
	ana := active("ana@invariants.example", []model.ID{team}, false)
	space, err := st.EnsureSpace(ctx, ana)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetUserGroups(ctx, ana, nil); err != nil {
		t.Fatal(err)
	}
	if role, _ := st.SpaceRole(ctx, space, ana); role != "admin" {
		t.Fatalf("le compte a perdu son espace en changeant de groupes (rôle %q)", role)
	}
	// Le propriétaire reste administrateur, même ajouté comme simple membre.
	if _, _, err := st.AddSpaceMember(ctx, space, "ana@invariants.example", "user", "jeton-x"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("le rôle du propriétaire a pu changer : %v", err)
	}
	if role, _ := st.SpaceRole(ctx, space, ana); role != "admin" {
		t.Fatalf("propriétaire rétrogradé : %q", role)
	}

	// Deux administrateurs, dont un par Google : retirer celui au mot de passe est permis (l'autre compte).
	pw := active("pw@invariants.example", []model.ID{adminGroup}, false)
	sso := active("sso@invariants.example", []model.ID{adminGroup}, true)
	if err := st.SetUserGroups(ctx, pw, nil); err != nil {
		t.Fatalf("l'administrateur connecté par Google n'est pas compté : %v", err)
	}
	if err := st.SetUserGroups(ctx, sso, nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("le dernier administrateur a pu être retiré : %v", err)
	}

	// Deux administrateurs qui se retirent au même moment : l'un des deux reste.
	if err := st.SetUserGroups(ctx, pw, []model.ID{adminGroup}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, id := range []model.ID{pw, sso} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if i == 0 {
				errs[i] = st.SetUserGroups(ctx, id, nil)
			} else {
				errs[i] = st.DeleteUser(ctx, id)
			}
		}()
	}
	wg.Wait()
	if n, err := admins(ctx, st.DB, 0); err != nil || n != 1 {
		t.Fatalf("après deux retraits simultanés : %d administrateur(s), %v (%v)", n, err, errs)
	}
}

// La page d'accueil d'un domaine est propre à chaque espace : deux espaces surveillent le même site chacun de leur côté.
func TestHomePerSpace(t *testing.T) {
	st, conn := openTestStore(t)
	ctx := context.Background()
	t.Cleanup(func() {
		conn.Exec(`DELETE FROM domains WHERE name = 'accueil-espaces.example'`)
		conn.Exec(`DELETE FROM users WHERE email LIKE '%@accueil-espaces.example'`)
	})
	site := &model.Monitor{Name: "Accueil", URL: "https://accueil-espaces.example/", Enabled: true, IsHome: true}
	if err := st.CreateMonitor(ctx, site); err != nil {
		t.Fatal(err)
	}
	u, err := st.CreateUser(ctx, "eve@accueil-espaces.example", nil, "jeton-eve")
	if err != nil {
		t.Fatal(err)
	}
	space, err := st.EnsureSpace(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	mine := &model.Monitor{Name: "Chez moi", URL: "https://accueil-espaces.example/", Enabled: true, IsHome: true, SpaceID: space}
	if _, _, found, err := st.FindOtherHome(ctx, mine); err != nil || found {
		t.Fatalf("la page d'accueil du site gêne celle de l'espace : %v %v", found, err)
	}
	if err := st.CreateMonitor(ctx, mine); err != nil {
		t.Fatal(err)
	}
}
