package logging

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAnonymize(t *testing.T) {
	a := NewAnonymizer(Known{
		Domains: []string{"wiki.entreprise.fr", "interne-xyz"}, URLs: []string{"https://wiki.entreprise.fr/accueil"},
		DNS: []string{"10.0.0.53"}, Hosts: []string{"proxy.corp.example"},
	})
	cases := []struct{ in, want string }{
		// URL connue, puis la même URL : même repère. Une autre URL du même domaine a le sien.
		{"time=2026-12-11T21:36:54Z level=INFO msg=check url=https://wiki.entreprise.fr/accueil ok=true", "time=2026-12-11T21:36:54Z level=INFO msg=check url=url-001 ok=true"},
		{"check https://wiki.entreprise.fr/accueil", "check url-001"},
		{"check https://wiki.entreprise.fr/autre?x=1.", "check url-002."},
		// Domaine connu, domaine inconnu avec une extension courante, mêmes repères ensuite.
		{"domaine wiki.entreprise.fr et WIKI.entreprise.FR", "domaine domaine-001 et domaine-001"},
		{"lookup autre-site.com failed", "lookup domaine-002 failed"},
		{"proxy proxy.corp.example:3128", "proxy domaine-003:3128"},
		// Adresses IP v4 et v6, serveur DNS connu, port conservé, version et heure laissées.
		{"dial 203.0.113.7:443", "dial ip-001:443"},
		{"serveur_dns=10.0.0.53 ip=203.0.113.7", "serveur_dns=dns-001 ip=ip-001"},
		{"ip=2001:db8::1 et ::1", "ip=ip-002 et ip-003"},
		{"version 1.9.2.1000 à 21:36:54", "version 1.9.2.1000 à 21:36:54"},
		// Adresse mail.
		{"to=ana@entreprise.fr err=refusé", "to=email-001 err=refusé"},
		// Une chaîne de connexion ne laisse rien passer.
		{"db postgres://monitoring:secret@db.interne:5432/monitoring", "db url-003"},
		// Du texte sans rien de sensible reste intact.
		{"purge des anciens checks supprimés=12", "purge des anciens checks supprimés=12"},
	}
	for _, c := range cases {
		if got := a.Line(c.in); got != c.want {
			t.Errorf("%q\n  obtenu  %q\n  attendu %q", c.in, got, c.want)
		}
	}
}

func TestArchive(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "ntwrkperf.log"), []byte("level=INFO msg=check url=https://wiki.example/x ip=203.0.113.7\n"), 0o640)
	os.WriteFile(filepath.Join(dir, "ntwrkperf.log.1"), []byte("level=WARN msg=lent domaine=wiki.example\n"), 0o640)
	os.WriteFile(filepath.Join(dir, ".lock"), nil, 0o640) // jamais dans l'archive
	read := func(anon *Anonymizer) map[string]string {
		var buf bytes.Buffer
		if err := Archive(&buf, dir, "1.9.2", nil, anon); err != nil {
			t.Fatal(err)
		}
		zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, f := range zr.File {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			rc.Close()
			out[f.Name] = string(b)
		}
		return out
	}
	plain := read(nil)
	if len(plain) != 3 || !strings.Contains(plain["ntwrkperf.log"], "wiki.example") || !strings.Contains(plain["LISEZMOI.txt"], "ne sont pas anonymisés") {
		t.Fatalf("archive brute : %v", plain)
	}
	anon := read(NewAnonymizer(Known{Domains: []string{"wiki.example"}}))
	all := anon["ntwrkperf.log"] + anon["ntwrkperf.log.1"]
	if strings.Contains(all, "wiki.example") || strings.Contains(all, "203.0.113.7") || !strings.Contains(anon["LISEZMOI.txt"], "1.9.2") {
		t.Fatalf("archive anonymisée :\n%s", all)
	}
	// Le même domaine porte le même repère dans les deux fichiers.
	if !strings.Contains(anon["ntwrkperf.log.1"], "domaine=domaine-001") {
		t.Errorf("repère stable d'un fichier à l'autre : %q", anon["ntwrkperf.log.1"])
	}
	// L'aperçu : les dernières lignes du fichier courant, anonymisées.
	pv := Preview(dir, nil, NewAnonymizer(Known{}), 5)
	if len(pv) != 1 || strings.Contains(pv[0], "203.0.113.7") {
		t.Errorf("aperçu : %v", pv)
	}
}
