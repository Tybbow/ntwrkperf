package logging

import "testing"

func TestHiddenHosts(t *testing.T) {
	h := NewHidden([]string{"prive.example", "partage.example"}, []string{"partage.example", "public.prive.example"})
	for in, want := range map[string]string{
		`lookup www.Prive.example on 127.0.0.1:53: no such host`:           `lookup [espace privé] on 127.0.0.1:53: no such host`,
		`"err":"Get \"https://prive.example/compte/42?cle=x\": EOF"`:       `"err":"Get \"[espace privé]": EOF"`,
		`GET https://public.prive.example/a puis https://partage.example/`: `GET https://public.prive.example/a puis https://partage.example/`,
		`pas-le-meme-autreprive.example reste`:                             `pas-le-meme-autreprive.example reste`,
	} {
		if got := h.Line(in); got != want {
			t.Errorf("%s\n  obtenu  %s\n  attendu %s", in, got, want)
		}
	}
	if NewHidden(nil, nil) != nil || NewHidden(nil, nil).Line("a.example") != "a.example" {
		t.Error("sans hôte à retirer, la ligne ne change pas")
	}
}
