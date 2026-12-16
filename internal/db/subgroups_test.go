package db

import (
	"errors"
	"slices"
	"testing"

	"monitoring/internal/model"
)

// Sous-groupes : trois niveaux au plus, jamais de boucle ; un groupe supprimé remonte ses sous-groupes au premier niveau ; un
// groupe ouvert à un compte lui ouvre ses sous-groupes et leurs domaines.
func TestSubgroups(t *testing.T) {
	s, ctx := openRetentionStore(t)
	clean := func() {
		s.DB.Exec(`DELETE FROM domain_groups WHERE name LIKE 'test-sg %'`)
		s.DB.Exec(`DELETE FROM domains WHERE name LIKE 'test-sg-%.example'`)
		s.DB.Exec(`DELETE FROM user_groups WHERE name LIKE 'test-sg %'`)
		s.DB.Exec(`DELETE FROM users WHERE email LIKE 'test-sg-%'`)
	}
	clean()
	t.Cleanup(clean)
	mk := func(name string, parent *model.ID) model.Group {
		t.Helper()
		g, err := s.CreateGroup(ctx, name, parent)
		if err != nil {
			t.Fatal(name, err)
		}
		return g
	}
	top := mk("test-sg Monde", nil)
	mid := mk("test-sg Europe", &top.ID)
	low := mk("test-sg France", &mid.ID)
	if low.ParentID == nil || *low.ParentID != mid.ID {
		t.Fatalf("parent : %+v", low)
	}
	// Un quatrième niveau, une boucle, un groupe dans lui-même : refusés, et la création refusée ne laisse rien.
	if _, err := s.CreateGroup(ctx, "test-sg Paris", &low.ID); !errors.Is(err, ErrInvalid) {
		t.Fatalf("quatrième niveau : %v", err)
	}
	if gs, _ := s.ListGroups(ctx); slices.ContainsFunc(gs, func(g model.Group) bool { return g.Name == "test-sg Paris" }) {
		t.Fatal("un groupe refusé ne reste pas")
	}
	if _, err := s.SetGroupParent(ctx, top.ID, &low.ID); !errors.Is(err, ErrInvalid) {
		t.Fatalf("boucle : %v", err)
	}
	if _, err := s.SetGroupParent(ctx, mid.ID, &mid.ID); !errors.Is(err, ErrInvalid) {
		t.Fatalf("dans lui-même : %v", err)
	}
	// Un groupe de deux niveaux ne va pas sous un groupe qui a déjà un parent.
	side := mk("test-sg Asie", nil)
	if _, err := s.SetGroupParent(ctx, mid.ID, &side.ID); err != nil {
		t.Fatalf("Europe sous Asie (3 niveaux) : %v", err)
	}
	if _, err := s.SetGroupParent(ctx, side.ID, &top.ID); !errors.Is(err, ErrInvalid) {
		t.Fatalf("Asie (3 niveaux) sous Monde : %v", err)
	}
	if _, err := s.SetGroupParent(ctx, mid.ID, &top.ID); err != nil {
		t.Fatal(err)
	}

	// Les domaines d'un groupe comprennent ceux de ses sous-groupes.
	m := &model.Monitor{Name: "fr", URL: "https://test-sg-fr.example/", Enabled: true}
	if err := s.CreateMonitor(ctx, m); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetGroupDomains(ctx, low.ID, []model.ID{m.DomainID}); err != nil {
		t.Fatal(err)
	}
	gs, err := s.ListGroups(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range gs {
		if (g.ID == top.ID || g.ID == mid.ID) && (len(g.DomainIDs) != 0 || !slices.Equal(g.AllDomainIDs, []model.ID{m.DomainID})) {
			t.Errorf("%s : domaines %v, avec les sous-groupes %v", g.Name, g.DomainIDs, g.AllDomainIDs)
		}
	}

	// Un compte à qui « Monde » est ouvert voit Europe, France et le domaine de France.
	team, err := s.SaveUserGroup(ctx, 0, "test-sg équipe", "", []model.GroupAccess{{GroupID: top.ID, Level: "read"}})
	if err != nil {
		t.Fatal(err)
	}
	u, err := s.CreateUser(ctx, "test-sg-compte@example.com", []model.ID{team}, "")
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.UserPerimeter(ctx, u, true)
	if err != nil || !p.Groups[mid.ID] || !p.Groups[low.ID] || !p.Read[m.DomainID] || p.Groups[side.ID] {
		t.Fatalf("périmètre : %+v %v", p, err)
	}

	// Supprimer Europe remonte France au premier niveau.
	if err := s.DeleteGroup(ctx, mid.ID); err != nil {
		t.Fatal(err)
	}
	g, err := s.GetGroup(ctx, low.ID)
	if err != nil || g.ParentID != nil {
		t.Fatalf("après la suppression du parent : %+v %v", g, err)
	}
}
