package db

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"monitoring/internal/model"
)

// Une seule définition des droits : sur des installations tirées au hasard, une adresse peut suivre exactement ce que son compte
// voit dans l'interface (UserPerimeter), dans les deux modes, et une adresse sans compte ce que voit un visiteur.
func TestSubscriberRightsMatchPerimeter(t *testing.T) {
	s, _ := openTestStore(t)
	ctx := t.Context()
	const at = "@test-droits-db.fr"
	clean := func() {
		s.SetPrivate(t.Context(), false)
		s.DB.Exec(`DELETE FROM subscribers WHERE email LIKE '%` + at + `'`)
		s.DB.Exec(`DELETE FROM users WHERE email LIKE '%` + at + `'`)
		s.DB.Exec(`DELETE FROM user_groups WHERE name LIKE 'test-droits-db%'`)
		s.DB.Exec(`DELETE FROM domain_groups WHERE name LIKE 'test-droits-db%'`)
		s.DB.Exec(`DELETE FROM domains WHERE name LIKE 'test-droits-db-%'`)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	clean()
	defer clean()
	for seed := range uint64(6) {
		clean()
		rnd := rand.New(rand.NewPCG(seed, 1))
		pick := func(ids []model.ID) (out []model.ID) {
			for _, id := range ids {
				if rnd.IntN(2) == 0 {
					out = append(out, id)
				}
			}
			return out
		}
		var groups, domains, teams []model.ID
		var users []model.User
		for i := range 4 { // groupes de domaines, dont des sous-groupes
			var parent *model.ID
			if i > 0 && rnd.IntN(2) == 0 {
				parent = &groups[0]
			}
			g, err := s.CreateGroup(ctx, fmt.Sprintf("test-droits-db %d", i), parent)
			must(err)
			groups = append(groups, g.ID)
		}
		for i := range 3 {
			var access []model.GroupAccess
			for _, g := range pick(groups) {
				access = append(access, model.GroupAccess{GroupID: g, Level: "read"})
			}
			id, err := s.SaveUserGroup(ctx, 0, fmt.Sprintf("test-droits-db équipe %d", i), "", access)
			must(err)
			teams = append(teams, id)
		}
		all, err := s.ListUserGroups(ctx)
		must(err)
		for i := range 4 {
			email, digest := fmt.Sprintf("u%d%s", i, at), fmt.Sprintf("empreinte-%d-%d", seed, i)
			in := pick(teams)
			if i == 0 { // un administrateur
				for _, ug := range all {
					if ug.Admin {
						in = append(in, ug.ID)
					}
				}
			}
			u, err := s.CreateUser(ctx, email, in, digest)
			must(err)
			if i < 3 { // le dernier n'a pas encore choisi son mot de passe : son adresse n'a pas de compte actif
				_, err = s.AcceptInvite(ctx, digest, "haché")
				must(err)
			}
			users = append(users, u)
		}
		for i := range 8 { // des domaines du site, et d'autres dans l'espace d'un compte, privés ou publics
			var space model.ID
			if i%2 == 1 {
				space, err = s.EnsureSpace(ctx, users[1+rnd.IntN(2)].ID)
				must(err)
			}
			m := model.Monitor{Name: "m", URL: fmt.Sprintf("https://test-droits-db-%d.example/", i), Enabled: true, FailureThreshold: 3, SpaceID: space}
			must(s.CreateMonitor(ctx, &m))
			if space != 0 {
				must(s.SetDomainPublic(ctx, m.DomainID, rnd.IntN(2) == 0))
			}
			domains = append(domains, m.DomainID)
			for _, g := range pick(groups) { // écrit en base : l'interface refuse un domaine d'espace
				_, err := s.DB.Exec(`INSERT INTO domain_group_members (group_id, domain_id) VALUES ($1, $2)`, g, m.DomainID)
				must(err)
			}
		}
		emails := []string{"inconnu" + at}
		for _, u := range users {
			emails = append(emails, u.Email)
		}
		for i, email := range emails {
			_, err := s.Subscribe(ctx, email, domains[0], false, fmt.Sprintf("jeton-droits-db-%d", i))
			must(err)
		}
		for _, private := range []bool{false, true} {
			must(s.SetPrivate(ctx, private))
			together, err := s.SubscriberRights(ctx)
			must(err)
			for i, email := range emails {
				want := Perimeter{}
				switch {
				case i == 0 || i == len(emails)-1: // sans compte actif : un visiteur
					if !private {
						want, err = s.VisitorPerimeter(ctx)
						must(err)
					}
				default:
					u, err := s.GetUser(ctx, users[i-1].ID)
					must(err)
					want, err = s.UserPerimeter(ctx, u, private)
					must(err)
				}
				alone, err := s.SubscriberRights(ctx, email)
				must(err)
				for what, got := range map[string]SubscriberRights{"seule": alone, "avec toutes les autres": together} {
					for _, d := range domains {
						if g, w := got.seesDomain(email, d), want.All || want.Read[d]; g != w {
							t.Errorf("tirage %d, privé %v, %s lue %s : domaine %d = %v, le compte voit %v", seed, private, email, what, d, g, w)
						}
					}
					for _, id := range groups {
						if g, w := got.seesGroup(email, id), want.All || want.GroupsAll || want.Groups[id]; g != w {
							t.Errorf("tirage %d, privé %v, %s lue %s : groupe %d = %v, le compte voit %v", seed, private, email, what, id, g, w)
						}
					}
				}
			}
		}
	}
}
