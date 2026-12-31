package db

import (
	"testing"
	"time"

	"monitoring/internal/model"
)

// L'utilisation compte chaque contrôle des 24 dernières heures une seule fois, que les heures soient cumulées ou non, et tous les
// comptes, avec ou sans espace.
func TestUsage(t *testing.T) {
	s, ctx := openRetentionStore(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	clean := func() {
		s.DB.Exec(`DELETE FROM users WHERE email LIKE '%@test-usage.fr'`) // leurs espaces partent avec
		s.DB.Exec(`DELETE FROM subscribers WHERE email LIKE '%@test-usage.fr'`)
		s.DB.Exec(`DELETE FROM domains WHERE name LIKE 'test-usage-%'`)
		s.DB.Exec(`DELETE FROM checks_hourly`)
		s.DB.Exec(`DELETE FROM checks_daily`)
		s.DB.Exec(`DELETE FROM rollup_dirty`)
	}
	clean()
	t.Cleanup(clean)
	must(s.SetSetting(ctx, settingRollupVersion, rollupVersion))

	var admins model.ID
	groups, err := s.ListUserGroups(ctx)
	must(err)
	for _, g := range groups {
		if g.Admin {
			admins = g.ID
		}
	}
	user := func(name string, groups ...model.ID) model.User {
		u, err := s.CreateUser(ctx, name+"@test-usage.fr", groups, name+"-jeton-test-usage")
		must(err)
		return u
	}
	owner, member, boss := user("proprietaire"), user("membre"), user("chef", admins)
	space, err := s.EnsureSpace(ctx, owner.ID)
	must(err)
	_, err = s.DB.Exec(`INSERT INTO user_group_members (user_group_id, user_id, role) VALUES ($1, $2, 'user')`, space, member.ID)
	must(err)
	mon := func(name string, space model.ID, every int, enabled bool) model.Monitor {
		m := model.Monitor{Name: name, URL: "https://test-usage-" + name + ".example/", Enabled: enabled, IntervalSeconds: every, TimeoutSeconds: 10, SpaceID: space}
		must(s.CreateMonitor(ctx, &m))
		return m
	}
	inSpace, paused, site := mon("espace", space, 60, true), mon("pause", space, 3600, false), mon("site", 0, 600, true)

	now := time.Now().UTC().Truncate(time.Second)
	since := now.Add(-24 * time.Hour)
	add := func(m model.Monitor, at time.Time) {
		t.Helper()
		must(s.InsertCheck(ctx, &model.Check{MonitorID: m.ID, CheckedAt: at, Success: true, StatusCode: 200, TotalMs: 10}))
	}
	for _, m := range []model.Monitor{inSpace, site} {
		add(m, since.Add(-30*time.Second)) // hors de la fenêtre, dans la même heure que son début
		add(m, since)
		add(m, since.Add(30*time.Second))
		for h := 2; h < 24; h += 3 {
			add(m, since.Add(time.Duration(h)*time.Hour))
		}
		add(m, now.Add(-90*time.Minute))
		add(m, now.Add(-time.Second))
		add(m, now) // hors de la fenêtre, qui s'arrête à now exclu
	}
	add(paused, now.Add(-5*time.Hour))

	read := func(when string) model.Usage {
		t.Helper()
		u, err := s.Usage(ctx, now)
		must(err)
		if !u.Since.Equal(since) || !u.Until.Equal(now) {
			t.Fatalf("%s : fenêtre %s → %s", when, u.Since, u.Until)
		}
		var raw, rawSite int64
		must(s.DB.QueryRow(`SELECT COUNT(*) FILTER (WHERE d.space_id = $1), COUNT(*) FILTER (WHERE d.space_id IS NULL)
			FROM checks c JOIN monitors m ON m.id = c.monitor_id JOIN domains d ON d.id = m.domain_id
			WHERE c.checked_at >= $2 AND c.checked_at < $3`, space, since, now).Scan(&raw, &rawSite))
		for _, a := range u.Accounts {
			if a.ID == owner.ID {
				if a.Space == nil || a.Space.Checks != raw {
					t.Errorf("%s : espace %+v, les mesures brutes en comptent %d", when, a.Space, raw)
				}
			}
		}
		if u.Site.Checks != rawSite {
			t.Errorf("%s : site %d, les mesures brutes en comptent %d", when, u.Site.Checks, rawSite)
		}
		return u
	}
	read("sans cumul")
	must(s.RollupChecks(ctx, model.DefaultRetention()))
	u := read("avec les cumuls")
	// Les heures entières viennent bien des cumuls : un cumul faussé se voit.
	full := since.Add(5 * time.Hour).Truncate(time.Hour) // l’heure de la mesure ajoutée à h = 5
	res, err := s.DB.Exec(`UPDATE checks_hourly SET checks = checks + 1000 WHERE monitor_id = $1 AND t = $2`, inSpace.ID, full)
	must(err)
	if n, _ := res.RowsAffected(); n != 1 {
		t.Fatalf("%d cumul à %s", n, full)
	}
	faked, err := s.Usage(ctx, now)
	must(err)
	_, err = s.DB.Exec(`UPDATE checks_hourly SET checks = checks - 1000 WHERE monitor_id = $1 AND t = $2`, inSpace.ID, full)
	must(err)
	for i, a := range faked.Accounts {
		if a.ID == owner.ID && a.Space.Checks != u.Accounts[i].Space.Checks+1000 {
			t.Errorf("le cumul de %s n'est pas lu : %d puis %d", full, u.Accounts[i].Space.Checks, a.Space.Checks)
		}
	}
	add(inSpace, since.Add(4*time.Hour+time.Minute)) // en retard : son heure est marquée
	read("mesure en retard")
	must(s.RollupChecks(ctx, model.DefaultRetention()))
	read("cumuls refaits")
	_, err = s.DB.Exec(`DELETE FROM checks_hourly WHERE t >= $1`, now.Add(-7*time.Hour))
	must(err)
	read("cumuls en retard de plusieurs heures")

	// Les ressources et les comptes.
	_, err = s.Subscribe(ctx, owner.Email, site.DomainID, false, "test-usage-abo")
	must(err)
	_, err = s.Subscribe(ctx, owner.Email, inSpace.DomainID, false, "test-usage-abo")
	must(err)
	_, err = s.CreateAPIKey(ctx, member.ID, "essai", "test-usage-cle")
	must(err)
	_, err = s.DB.Exec(`UPDATE user_api_keys SET last_used_at = now() WHERE user_id = $1`, member.ID)
	must(err)
	_, err = s.DB.Exec(`UPDATE users SET password_hash = 'x' WHERE id = $1`, owner.ID)
	must(err)
	u = read("comptes")
	found := 0
	for _, a := range u.Accounts {
		switch a.ID {
		case owner.ID:
			found++
			sp := a.Space
			if a.Pending || a.Admin || a.MemberOf != 0 || sp == nil || sp.Invited != 1 || sp.Domains != 2 || sp.URLs != 2 || sp.Active != 1 || sp.Paused != 1 ||
				sp.Fastest == nil || *sp.Fastest != 60 || sp.Every != [4]int{1, 0, 0, 0} {
				t.Errorf("propriétaire : %+v %+v", a, sp)
			}
			if x := a.Subscriptions; x == nil || x.All || x.Domains != 1 || x.SpaceDomains != 1 || x.Groups != 0 {
				t.Errorf("abonnements : %+v", a.Subscriptions)
			}
		case member.ID:
			found++
			if !a.Pending || a.Space != nil || a.MemberOf != 1 || a.LastKeyUsedAt == nil || a.Subscriptions != nil {
				t.Errorf("membre : %+v", a)
			}
		case boss.ID:
			found++
			if !a.Admin || a.Space != nil || len(a.Groups) != 1 {
				t.Errorf("administrateur : %+v", a)
			}
		}
	}
	if found != 3 || u.MaxURLs <= 0 {
		t.Errorf("%d comptes sur 3, plafond %d", found, u.MaxURLs)
	}
}
