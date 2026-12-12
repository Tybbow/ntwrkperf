package db

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"monitoring/internal/auth"
	"monitoring/internal/model"
)

func TestUsersAndGroups(t *testing.T) {
	st, conn := openTestStore(t)
	ctx := context.Background()
	for _, q := range []string{`DELETE FROM users`, `DELETE FROM user_groups WHERE NOT is_admin`} {
		if _, err := conn.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		conn.Exec(`DELETE FROM users`)
		conn.Exec(`DELETE FROM user_groups WHERE NOT is_admin`)
	})
	groups, _ := st.ListUserGroups(ctx)
	if len(groups) != 1 || !groups[0].Admin {
		t.Fatalf("le groupe administrateur doit exister seul au départ : %+v", groups)
	}
	adminGroup := groups[0].ID
	ugA, err := st.SaveUserGroup(ctx, 0, "Équipe A", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SaveUserGroup(ctx, 0, "équipe a", "", nil); !errors.Is(err, ErrInvalid) {
		t.Error("deux groupes de même nom (casse ignorée) doivent être refusés")
	}

	// Invitation puis mot de passe.
	h, _ := auth.NewHasher("un-poivre-assez-long-1234")
	plain, dig, _ := auth.Token()
	boss, err := st.CreateUser(ctx, " Boss@Exemple.com ", []model.ID{adminGroup}, dig)
	if err != nil || boss.Email != "boss@exemple.com" || !boss.Pending || !boss.Admin {
		t.Fatalf("création : %+v %v", boss, err)
	}
	if _, err := st.CreateUser(ctx, "boss@exemple.com", nil, "autre"); !errors.Is(err, ErrInvalid) {
		t.Error("doublon d'adresse accepté")
	}
	if _, err := st.CreateUser(ctx, "pas une adresse", nil, "x"); !errors.Is(err, ErrInvalid) {
		t.Error("adresse invalide acceptée")
	}
	if _, _, err := st.PasswordHash(ctx, "boss@exemple.com"); !errors.Is(err, ErrBadLogin) {
		t.Error("un compte en attente ne doit pas pouvoir se connecter")
	}
	if e, err := st.InviteEmail(ctx, auth.Digest(plain)); err != nil || e != "boss@exemple.com" {
		t.Fatalf("invitation : %q %v", e, err)
	}
	hash, _ := h.Hash("mot de passe solide")
	if _, err := st.AcceptInvite(ctx, auth.Digest("jeton inconnu"), hash); !errors.Is(err, sql.ErrNoRows) {
		t.Error("jeton inconnu accepté")
	}
	if _, err := st.AcceptInvite(ctx, auth.Digest(plain), hash); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AcceptInvite(ctx, auth.Digest(plain), hash); !errors.Is(err, sql.ErrNoRows) {
		t.Error("une invitation ne sert qu'une fois")
	}

	// Connexion et session.
	id, stored, err := st.PasswordHash(ctx, "BOSS@exemple.com")
	if err != nil || !h.Verify("mot de passe solide", stored) || h.Verify("faux", stored) {
		t.Fatalf("connexion : %v", err)
	}
	tok, tdig, _ := auth.Token()
	if err := st.OpenSession(ctx, id, tdig); err != nil {
		t.Fatal(err)
	}
	if u, err := st.SessionUser(ctx, auth.Digest(tok)); err != nil || u.Email != "boss@exemple.com" || u.Pending || u.LastLoginAt == nil {
		t.Fatalf("session : %+v %v", u, err)
	}
	st.CloseSession(ctx, tdig)
	if _, err := st.SessionUser(ctx, tdig); !errors.Is(err, sql.ErrNoRows) {
		t.Error("session fermée encore valide")
	}

	_, d2, _ := auth.Token()
	alice, err := st.CreateUser(ctx, "alice@exemple.com", []model.ID{ugA}, d2)
	if err != nil || len(alice.Groups) != 1 || alice.Admin {
		t.Fatalf("Alice : %+v %v", alice, err)
	}

	// Dernier administrateur protégé ; le groupe administrateur ne se supprime pas ni ne se renomme.
	if err := st.DeleteUser(ctx, boss.ID); !errors.Is(err, ErrInvalid) {
		t.Error("le dernier administrateur ne doit pas se supprimer")
	}
	if err := st.SetUserGroups(ctx, boss.ID, []model.ID{ugA}); !errors.Is(err, ErrInvalid) {
		t.Error("on ne retire pas le dernier administrateur de son groupe")
	}
	if err := st.DeleteUserGroup(ctx, adminGroup); !errors.Is(err, ErrInvalid) {
		t.Error("le groupe administrateur ne se supprime pas")
	}
	if _, err := st.SaveUserGroup(ctx, adminGroup, "Autre nom", "texte", nil); err != nil {
		t.Fatal(err)
	}
	if gs, _ := st.ListUserGroups(ctx); gs[0].Name != "Administrateurs" || gs[0].Description != "texte" {
		t.Errorf("le groupe administrateur garde son nom : %+v", gs[0])
	}
	if err := st.DeleteUser(ctx, alice.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteUser(ctx, alice.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Error("suppression d'un compte inconnu")
	}
}
