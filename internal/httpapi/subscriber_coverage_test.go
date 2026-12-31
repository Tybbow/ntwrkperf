package httpapi

import (
	"encoding/json"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"monitoring/internal/model"
)

// Un abonnement par adresse à un domaine d'espace n'enverrait rien : il n'est plus accepté. Ceux d'avant restent jusqu'à ce que
// leur auteur les retire.
func TestSpaceDomainSubscriptionRefused(t *testing.T) {
	x := newAccessWorld(t)
	post := func(author string, domain model.ID, email string) int {
		t.Helper()
		code, _ := x.call(author, "POST", "/api/subscriptions", map[string]any{"email": email, "domain_id": domain})
		return code
	}
	for author, email := range map[string]string{"eve": "eve" + accessMail, "visiteur": "passant" + accessMail, "chef": "passant" + accessMail, "": "passant" + accessMail} {
		if code := post(author, x.open.DomainID, email); code != 409 {
			t.Errorf("%q sur un domaine d'espace public : %d", author, code)
		}
	}
	if code := post("eve", x.secret.DomainID, "eve"+accessMail); code != 409 {
		t.Errorf("sur son domaine privé : %d", code)
	}
	// Qui ne voit pas le domaine n'apprend pas qu'il existe.
	for _, author := range []string{"tom", "visiteur", "chef"} {
		if code := post(author, x.secret.DomainID, "tom"+accessMail); code != 404 {
			t.Errorf("%s sur le domaine privé d'un autre : %d", author, code)
		}
	}
	if code := post("visiteur", x.a.DomainID, "passant"+accessMail); code != 200 {
		t.Errorf("un domaine du site reste proposé : %d", code)
	}

	put := func(domains ...model.ID) int {
		t.Helper()
		code, _ := x.call("eve", "PUT", "/api/auth/subscriptions", map[string]any{"domain_ids": domains, "group_ids": []model.ID{}})
		return code
	}
	held := func(domain model.ID) bool {
		t.Helper()
		sub, _ := x.subscriber("eve" + accessMail)
		return slices.ContainsFunc(sub.Domains, func(d model.DomainRef) bool { return d.ID == domain && d.Space })
	}
	if code := put(x.secret.DomainID); code != 409 {
		t.Errorf("nouvel abonnement depuis le compte : %d", code)
	}
	// Un abonnement d'avant.
	if code := put(x.a.DomainID); code != 200 {
		t.Fatalf("abonnement à un domaine du site : %d", code)
	}
	if _, err := x.store.DB.Exec(`INSERT INTO subscriptions (subscriber_id, domain_id)
		SELECT id, $2 FROM subscribers WHERE email = $1`, "eve"+accessMail, x.secret.DomainID); err != nil {
		t.Fatal(err)
	}
	if code := put(x.a.DomainID, x.secret.DomainID); code != 200 || !held(x.secret.DomainID) {
		t.Errorf("l'ancien abonnement reste quand il est renvoyé : %d", code)
	}
	if code := put(x.a.DomainID); code != 200 || held(x.secret.DomainID) {
		t.Errorf("son auteur peut le retirer : %d", code)
	}
}

// Ce que couvre un abonné : les domaines du site, chacun une fois, qu'ils viennent d'un choix direct, d'un groupe ou d'un
// sous-groupe, sans les abonnements suspendus ni les domaines d'espace.
func TestSubscriberCoverage(t *testing.T) {
	x := newAccessWorld(t)
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	mk := func(url string) model.Monitor {
		t.Helper()
		m := model.Monitor{Name: url, URL: url, Enabled: false}
		must(x.store.CreateMonitor(ctx, &m))
		return m
	}
	mk("https://test-acces-a.example/seconde")
	c, d := mk("https://test-acces-c.example/"), mk("https://test-acces-d.example/")
	// Production (a) > Boutique (b) > Paiement (c) ; « Autre » (a, d).
	child, err := x.store.CreateGroup(ctx, "test-acces Boutique", &x.group)
	must(err)
	_, err = x.store.SetGroupDomains(ctx, child.ID, []model.ID{x.b.DomainID})
	must(err)
	leaf, err := x.store.CreateGroup(ctx, "test-acces Paiement", &child.ID)
	must(err)
	_, err = x.store.SetGroupDomains(ctx, leaf.ID, []model.ID{c.DomainID})
	must(err)
	other, err := x.store.CreateGroup(ctx, "test-acces Autre", nil)
	must(err)
	_, err = x.store.SetGroupDomains(ctx, other.ID, []model.ID{x.a.DomainID, d.DomainID})
	must(err)

	insert := func(email string, all bool, groups []model.ID, domains []model.ID) {
		t.Helper()
		var id model.ID
		must(x.store.DB.QueryRow(`INSERT INTO subscribers (email, token, confirmed_at, all_domains) VALUES ($1, $1, now(), $2) RETURNING id`, email, all).Scan(&id))
		for _, g := range groups {
			_, err := x.store.DB.Exec(`INSERT INTO subscriber_groups (subscriber_id, group_id) VALUES ($1, $2)`, id, g)
			must(err)
		}
		for _, dom := range domains {
			_, err := x.store.DB.Exec(`INSERT INTO subscriptions (subscriber_id, domain_id) VALUES ($1, $2)`, id, dom)
			must(err)
		}
	}
	insert("eve"+accessMail, false, []model.ID{x.group, other.ID}, []model.ID{x.a.DomainID, x.secret.DomainID})
	insert("tout"+accessMail, true, nil, nil)

	list := func(query ...string) map[string]model.Subscriber {
		t.Helper()
		req := httptest.NewRequest("GET", "/api/subscribers"+strings.Join(query, ""), nil)
		req.Header.Set("X-API-Key", "k")
		w := httptest.NewRecorder()
		x.srv.Handler().ServeHTTP(w, req)
		var out []model.Subscriber
		must(json.Unmarshal(w.Body.Bytes(), &out))
		by := map[string]model.Subscriber{}
		for _, s := range out {
			by[s.Email] = s
		}
		return by
	}
	var siteDomains, siteGroups int
	must(x.store.DB.QueryRow(`SELECT count(*) FROM domains WHERE space_id IS NULL`).Scan(&siteDomains))
	must(x.store.DB.QueryRow(`SELECT count(*) FROM domain_groups`).Scan(&siteGroups))

	by := list()
	eve := by["eve"+accessMail]
	if eve.Coverage == nil || !eve.Account || eve.HiddenDomains != 1 {
		t.Fatalf("eve : %+v", eve)
	}
	// a direct, puis b, c et d par les groupes ; a n'est compté qu'une fois, avec ses deux URL.
	if cov := eve.Coverage; cov.Domains != 4 || cov.URLs != 5 || cov.Groups != 2 || cov.Inherited != 3 || cov.InheritedNames != nil {
		t.Errorf("couverture d'eve, dans la liste : %+v", cov)
	}
	// Les noms viennent quand on la demande seule.
	alone := list("?id=" + eve.ID.String())
	want := []string{"test-acces-b.example", "test-acces-c.example", "test-acces-d.example"}
	if len(alone) != 1 || !slices.Equal(alone["eve"+accessMail].Coverage.InheritedNames, want) {
		t.Errorf("eve seule : %+v", alone)
	}
	all := by["tout"+accessMail]
	if all.Coverage == nil || all.Account || all.Coverage.Domains != siteDomains || all.Coverage.Groups != siteGroups || all.Coverage.Inherited != 0 {
		t.Errorf("tous les domaines (%d domaines, %d groupes du site) : %+v", siteDomains, siteGroups, all.Coverage)
	}

	// En mode Privé, une adresse sans compte ni autorisation ne reçoit rien : elle ne couvre rien.
	x.mode("Privé")
	if cov := list()["tout"+accessMail].Coverage; cov.Domains != 0 || cov.URLs != 0 || cov.Groups != 0 {
		t.Errorf("abonnement suspendu : %+v", cov)
	}
}
