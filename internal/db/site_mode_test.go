package db

import (
	"context"
	"errors"
	"slices"
	"testing"

	"monitoring/internal/model"
)

// Le mode privé n'a jamais de page de présentation, quel que soit l'ordre des changements.
func TestSiteModeInvariant(t *testing.T) {
	st, _ := openTestStore(t)
	ctx := context.Background()
	oldPriv, _ := st.Private(ctx)
	oldPres, _ := st.Presentation(ctx)
	t.Cleanup(func() { st.SetSiteMode(ctx, &oldPriv, &oldPres) })

	on, off := true, false
	if err := st.SetSiteMode(ctx, &off, &on); err != nil {
		t.Fatal(err)
	}
	if err := st.SetPrivate(ctx, true); err != nil {
		t.Fatal(err)
	}
	if pres, _ := st.Presentation(ctx); pres {
		t.Fatal("le mode privé a gardé la page de présentation")
	}
	if err := st.SetPresentation(ctx, true); !errors.Is(err, ErrInvalid) {
		t.Fatalf("présentation activée en mode privé : %v", err)
	}
	if err := st.SetSiteMode(ctx, &on, &on); !errors.Is(err, ErrInvalid) {
		t.Fatalf("privé et présentation ensemble : %v", err)
	}
	if err := st.SetSiteMode(ctx, &off, &on); err != nil {
		t.Fatal(err)
	}
	if priv, _ := st.Private(ctx); priv {
		t.Fatal("le mode privé n'a pas été retiré")
	}
}

// Affichages proposés : au moins un, connus, et celui par défaut parmi eux. Rien d'enregistré : tous, la liste par défaut.
func TestViewsSetting(t *testing.T) {
	s, ctx := openRetentionStore(t)
	s.DB.Exec(`DELETE FROM app_settings WHERE key = 'views'`)
	t.Cleanup(func() { s.DB.Exec(`DELETE FROM app_settings WHERE key = 'views'`) })
	views, def, err := s.Views(ctx)
	if err != nil || len(views) != len(model.AllViews) || def != "liste" {
		t.Fatalf("par défaut : %v %q %v", views, def, err)
	}
	for _, bad := range [][]string{{}, {"liste", "tableur"}} {
		if err := s.SetViews(ctx, bad, "liste"); !errors.Is(err, ErrInvalid) {
			t.Errorf("%v : %v", bad, err)
		}
	}
	if err := s.SetViews(ctx, []string{"ruche"}, "liste"); !errors.Is(err, ErrInvalid) {
		t.Errorf("défaut hors des affichages : %v", err)
	}
	if err := s.SetViews(ctx, []string{"carte", "liste"}, "carte"); err != nil {
		t.Fatal(err)
	}
	views, def, err = s.Views(ctx)
	if err != nil || !slices.Equal(views, []string{"liste", "carte"}) || def != "carte" {
		t.Fatalf("enregistré : %v %q %v", views, def, err)
	}
}
