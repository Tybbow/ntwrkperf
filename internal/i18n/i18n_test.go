package i18n

import "testing"

func TestNormalizeAndPick(t *testing.T) {
	for in, want := range map[string]string{"fr": "fr", "EN": "en", "pt_BR": "pt", " de-DE ": "de", "es": "es", "ja": "", "": "", "xx-fr": ""} {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, attendu %q", in, got, want)
		}
	}
	if Pick("pt", "en") != "pt" || Pick("", "en") != "en" || Pick("ja", "de") != "de" || Pick("", "") != "fr" || Pick("", "ja") != "fr" {
		t.Fatal("Pick : la langue de la personne, puis celle du site, puis le français")
	}
	if len(Langs()) != 5 || !Valid("pt") || Valid("it") {
		t.Fatal("cinq langues gérées")
	}
}
