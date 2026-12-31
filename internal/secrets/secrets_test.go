package secrets

import "testing"

func TestRoundTripAndWrongKey(t *testing.T) {
	a, err := New("une-cle-assez-longue-1")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := New("une-autre-cle-longue-2")
	sealed, err := a.Seal([]byte("mot de passe"))
	if err != nil {
		t.Fatal(err)
	}
	if string(sealed) == "mot de passe" || len(sealed) <= len("mot de passe") {
		t.Fatal("la valeur n'est pas chiffrée")
	}
	if got, err := a.Open(sealed); err != nil || string(got) != "mot de passe" {
		t.Fatalf("relecture = %q, %v", got, err)
	}
	if _, err := b.Open(sealed); err == nil {
		t.Fatal("une autre clé ne doit pas déchiffrer")
	}
	sealed[len(sealed)-1] ^= 1
	if _, err := a.Open(sealed); err == nil {
		t.Fatal("une valeur modifiée doit être refusée")
	}
}

func TestMissingOrShortKey(t *testing.T) {
	if b, err := New(""); b != nil || err != nil {
		t.Fatalf("clé vide : %v, %v", b, err)
	}
	if _, err := New("courte"); err == nil {
		t.Fatal("clé trop courte acceptée")
	}
	var none *Box
	if _, err := none.Seal([]byte("x")); err != ErrNoKey {
		t.Fatalf("sans clé : %v", err)
	}
}

// La règle commune aux secrets enregistrés : ce qui est saisi l'emporte toujours, ce qui est enregistré ne sert que pour sa configuration.
func TestKeep(t *testing.T) {
	for _, c := range []struct {
		typed, saved string
		same         bool
		value        string
		ok           bool
	}{
		{"", "enregistré", true, "enregistré", true},
		{"", "enregistré", false, "", false}, // à saisir de nouveau
		{"saisi", "enregistré", true, "saisi", true},
		{"saisi", "enregistré", false, "saisi", true},
		{"", "", true, "", true}, // rien d'enregistré : rien à demander
		{"", "", false, "", true},
		{"saisi", "", false, "saisi", true},
	} {
		if value, ok := Keep(c.typed, c.saved, c.same); value != c.value || ok != c.ok {
			t.Errorf("Keep(%q, %q, %v) = %q, %v ; attendu %q, %v", c.typed, c.saved, c.same, value, ok, c.value, c.ok)
		}
	}
}
