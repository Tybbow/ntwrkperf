package model

import (
	"testing"
	"time"
)

// L'IP imposée d'une URL ne vaut que pour son hôte : la destination d'une redirection se cherche dans le DNS.
func TestDestinationKey(t *testing.T) {
	m := Monitor{URL: "https://Exemple.fr:8443/a", TargetIP: "192.0.2.10"}
	for _, tc := range []struct {
		cert DestCert
		want TLSKey
		name string
	}{
		{DestCert{Host: "exemple.fr", Port: "8443"}, TLSKey{"exemple.fr", "8443", "192.0.2.10"}, "exemple.fr:8443"},
		{DestCert{Host: "exemple.fr", Port: "443"}, TLSKey{"exemple.fr", "443", "192.0.2.10"}, "exemple.fr"},
		{DestCert{Host: "sso.exemple.fr", Port: "443"}, TLSKey{"sso.exemple.fr", "443", ""}, "sso.exemple.fr"},
		{DestCert{Host: "2001:db8::1", Port: "8443"}, TLSKey{"2001:db8::1", "8443", ""}, "[2001:db8::1]:8443"},
	} {
		if got := tc.cert.KeyFor(m); got != tc.want {
			t.Errorf("%s : clé %+v, attendu %+v", tc.name, got, tc.want)
		}
		if got := tc.cert.Name(); got != tc.name {
			t.Errorf("nom %q, attendu %q", got, tc.name)
		}
	}
	// La destination de l'étape 1 et l'hôte de l'URL ont la même clé : les mesures relancent l'inspection du bon hôte.
	own, _ := TLSKeyOf(m)
	if got := (DestCert{Host: "exemple.fr", Port: "8443"}).KeyFor(m); got != own {
		t.Errorf("clé de l'URL %+v, de sa destination %+v", own, got)
	}
}

// La synthèse d'un domaine : le pire constat, les constats additionnés, et la fin la plus proche avec son hôte.
func TestCertificateSummaryMerge(t *testing.T) {
	at := time.Date(2027, 1, 10, 0, 0, 0, 0, time.UTC)
	near, far := at, at.AddDate(0, 2, 0)
	a := TLSSummary{Worst: "warn", Findings: 2, NotAfter: &far, Host: "exemple.fr", Hosts: 1}
	b := TLSSummary{NotAfter: &near, Host: "sso.exemple.fr"} // une adresse en http qui redirige : une fin, aucune inspection
	for _, got := range []TLSSummary{a.Merge(b), b.Merge(a)} {
		if got.Worst != "warn" || got.Findings != 2 || got.Hosts != 1 || got.Host != "sso.exemple.fr" || !got.NotAfter.Equal(near) {
			t.Errorf("deux URL : %+v", got)
		}
	}
	c := TLSSummary{Worst: "crit", Findings: 1, Hosts: 1} // inspectée, sans date de fin
	if got := a.Merge(c); got.Worst != "crit" || got.Findings != 3 || got.Hosts != 2 || got.Host != "exemple.fr" || !got.NotAfter.Equal(far) {
		t.Errorf("une fin inconnue ne remplace pas une fin connue : %+v", got)
	}
}
