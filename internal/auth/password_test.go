package auth

import "testing"

func TestHashAndVerify(t *testing.T) {
	h, err := NewHasher("un-poivre-assez-long-1234")
	if err != nil {
		t.Fatal(err)
	}
	enc, err := h.Hash("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if !h.Verify("correct horse battery", enc) {
		t.Error("le bon mot de passe est refusé")
	}
	if h.Verify("correct horse batterz", enc) || h.Verify("", enc) {
		t.Error("un mauvais mot de passe est accepté")
	}
	again, _ := h.Hash("correct horse battery")
	if again == enc {
		t.Error("deux empreintes du même mot de passe doivent différer (sel)")
	}
	other, _ := NewHasher("un-autre-poivre-9876543")
	if other.Verify("correct horse battery", enc) {
		t.Error("avec un autre poivre, l'empreinte ne doit pas correspondre")
	}
	for _, bad := range []string{"", "x", "$argon2id$v=19$m=1,t=1,p=1$a$b", "$bcrypt$a$b$c$d"} {
		if h.Verify("correct horse battery", bad) {
			t.Errorf("empreinte illisible acceptée : %q", bad)
		}
	}
}

func TestPepperAndStrength(t *testing.T) {
	if _, err := NewHasher("court"); err == nil {
		t.Error("poivre trop court accepté")
	}
	if CheckStrength("trop court") == "" || CheckStrength("assez long pour passer") != "" {
		t.Error("règle de longueur")
	}
}

func TestToken(t *testing.T) {
	a, da, _ := Token()
	b, db, _ := Token()
	if a == b || da == db || Digest(a) != da || da == a {
		t.Error("jetons")
	}
}
