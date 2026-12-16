package db

import (
	"context"
	"errors"
	"testing"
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
