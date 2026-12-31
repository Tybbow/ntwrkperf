package channel

import (
	"strings"
	"testing"
)

// Une modification laisse vides les champs qu'elle ne change pas. Les identifiants enregistrés ne sont repris que si rien ne change de
// ce qui décide à qui ils sont présentés.
func TestMerge(t *testing.T) {
	saved := map[string]Config{
		"webhook":    {URL: "https://hooks.example/equipe", Secret: "cle"},
		"slack":      {URL: "https://hooks.slack.example/services/T0/B0/X"},
		"discord":    {URL: "https://discord.example/api/webhooks/1/x"},
		"teams":      {URL: "https://flux.example/x?sig=1"},
		"telegram":   {Token: "1:A", ChatID: "-100"},
		"ntfy":       {URL: "https://ntfy.example/sujet", Token: "tk"},
		"jira":       {URL: "https://jira.example/suivi", User: "ana@exemple.fr", Token: "J3t0n-ops", Project: "OPS", IssueType: "Bug"},
		"servicenow": {URL: "https://sn.example", User: "robot", Secret: "mdp", Table: "incident", Impact: "2"},
	}
	for _, c := range []struct {
		kind, name string
		in         Config
		kept       bool // le secret enregistré est repris ; sinon la configuration est refusée
	}{
		{"webhook", "rien de changé", Config{}, true},
		{"webhook", "même adresse, écrite autrement", Config{URL: " HTTPS://Hooks.Example:443/equipe/ "}, true},
		{"webhook", "autre hôte", Config{URL: "https://autre.example/equipe"}, false},
		{"webhook", "sous-domaine", Config{URL: "https://a.hooks.example/equipe"}, false},
		{"webhook", "autre port", Config{URL: "https://hooks.example:8443/equipe"}, false},
		{"webhook", "autre protocole", Config{URL: "http://hooks.example/equipe"}, false},
		{"webhook", "autre protocole, même port", Config{URL: "http://hooks.example:443/equipe"}, false},
		{"webhook", "autre chemin : un autre destinataire du même service", Config{URL: "https://hooks.example/autre"}, false},
		{"webhook", "chemin, casse différente", Config{URL: "https://hooks.example/Equipe"}, false},
		{"webhook", "autre paramètre", Config{URL: "https://hooks.example/equipe?salon=2"}, false},
		{"webhook", "identifiants dans l'adresse", Config{URL: "https://bob:x@hooks.example/equipe"}, false},
		{"webhook", "une barre oblique codée n'est pas un séparateur", Config{URL: "https://hooks.example%2Fequipe"}, false},

		{"telegram", "rien de changé", Config{}, true},
		{"telegram", "même conversation", Config{ChatID: " -100 "}, true},
		{"telegram", "autre conversation", Config{ChatID: "-200"}, false},

		{"ntfy", "rien de changé", Config{}, true},
		{"ntfy", "même sujet", Config{URL: "https://ntfy.example/sujet/"}, true},
		{"ntfy", "autre sujet", Config{URL: "https://ntfy.example/autre"}, false},
		{"ntfy", "autre serveur", Config{URL: "https://ntfy.autre.example/sujet"}, false},

		{"jira", "rien de changé", Config{}, true},
		{"jira", "autre type de ticket, autre priorité", Config{IssueType: "Incident", Priority: "High", Transition: "31"}, true},
		{"jira", "même configuration, saisie de nouveau", Config{URL: "https://jira.example/suivi/", User: "ana@exemple.fr", Project: "OPS"}, true},
		{"jira", "autre adresse", Config{URL: "https://jira.autre.example/suivi"}, false},
		{"jira", "autre application du même serveur", Config{URL: "https://jira.example/autre"}, false},
		{"jira", "autre compte", Config{User: "bob@exemple.fr"}, false},
		{"jira", "compte, casse différente", Config{User: "Ana@exemple.fr"}, false},
		{"jira", "autre projet", Config{Project: "WEB"}, false},

		{"servicenow", "rien de changé", Config{}, true},
		{"servicenow", "autre urgence, autre groupe", Config{Priority: "1", Impact: "1", AssignGroup: "g", ResolveCode: "7"}, true},
		{"servicenow", "table par défaut", Config{Table: "incident"}, true},
		{"servicenow", "autre instance", Config{URL: "https://sn2.example"}, false},
		{"servicenow", "autre utilisateur", Config{User: "root"}, false},
		{"servicenow", "autre table", Config{Table: "sys_user"}, false},

		// Leur adresse est leur seul secret : elle est gardée ou remplacée, jamais envoyée ailleurs.
		{"slack", "rien de changé", Config{}, true},
		{"discord", "rien de changé", Config{}, true},
		{"teams", "rien de changé", Config{}, true},
	} {
		t.Run(c.kind+"/"+c.name, func(t *testing.T) {
			old := saved[c.kind]
			got, err := c.in.Merge(c.kind, old)
			if !c.kept {
				if err == nil || got != (Config{}) {
					t.Fatalf("accepté : %+v, attendu un refus qui demande une nouvelle saisie", got)
				}
				for _, v := range []string{old.Token, old.Secret, old.URL, old.User, c.in.URL} {
					if len(v) > 3 && strings.Contains(err.Error(), v) {
						t.Errorf("le refus recopie une valeur confidentielle : %v", err)
					}
				}
				return
			}
			if err != nil {
				t.Fatalf("refusé : %v", err)
			}
			if got.Token != old.Token || got.Secret != old.Secret || got.User != old.User {
				t.Errorf("identifiants perdus : %+v", got)
			}
			if err := got.Clean(c.kind); err != nil {
				t.Errorf("la configuration complétée est refusée : %v", err)
			}
		})
	}
}

// Avec de nouveaux identifiants, toute destination est acceptée, et rien des anciens ne reste.
func TestMergeWithNewCredentials(t *testing.T) {
	for _, c := range []struct {
		kind      string
		saved, in Config
	}{
		{"webhook", Config{URL: "https://a.example/x", Secret: "ancien"}, Config{URL: "https://b.example/x", Secret: "nouveau"}},
		{"ntfy", Config{URL: "https://a.example/x", Token: "ancien"}, Config{URL: "https://b.example/x", Token: "nouveau"}},
		{"telegram", Config{Token: "ancien", ChatID: "-1"}, Config{Token: "nouveau", ChatID: "-2"}},
		{"telegram", Config{Token: "ancien", ChatID: "-1"}, Config{Token: "nouveau"}}, // même conversation, autre bot
		{"jira", Config{URL: "https://a.example", User: "ana", Token: "ancien", Project: "OPS"}, Config{URL: "https://b.example", User: "bob", Token: "nouveau"}},
		{"servicenow", Config{URL: "https://a.example", User: "ana", Secret: "ancien"}, Config{URL: "https://b.example", User: "bob", Secret: "nouveau"}},
	} {
		got, err := c.in.Merge(c.kind, c.saved)
		if err != nil || got.Token+got.Secret != "nouveau" || got.Clean(c.kind) != nil {
			t.Errorf("%s : %+v, %v", c.kind, got, err)
		}
	}
	// Un nouveau jeton ne suffit pas quand le compte enregistré part vers une autre adresse : c'est aussi un identifiant.
	jira := Config{URL: "https://a.example", User: "ana@exemple.fr", Token: "ancien", Project: "OPS"}
	if got, err := (Config{URL: "https://b.example", Token: "nouveau"}).Merge("jira", jira); err == nil {
		t.Errorf("le compte enregistré est repris pour une autre adresse : %+v", got)
	}
	// Sans jeton ni clé enregistrés, il n'y a rien à demander.
	for kind, c := range map[string]Config{"webhook": {URL: "https://a.example/x"}, "ntfy": {URL: "https://a.example/x"}, "slack": {URL: "https://a.example/x"}} {
		if got, err := (Config{URL: "https://b.example/y"}).Merge(kind, c); err != nil || got.URL != "https://b.example/y" {
			t.Errorf("%s : %+v, %v", kind, got, err)
		}
	}
}
