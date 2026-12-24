package maintenance

import (
	"strings"
	"testing"
	"time"
	_ "time/tzdata"
)

func paris(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func utc(s string) time.Time {
	at, err := time.Parse("2006-01-02 15:04", s)
	if err != nil {
		panic(err)
	}
	return at.UTC()
}

// starts : « début UTC > fin UTC » ou « date (raison) » de chaque case, pour comparer d'un coup d'œil.
func starts(slots []Slot) string {
	var out []string
	for _, s := range slots {
		if s.Skipped != "" {
			out = append(out, s.Date+" "+s.Skipped)
			continue
		}
		out = append(out, s.Start.Format("2006-01-02 15:04")+">"+s.End.Format("15:04"))
	}
	return strings.Join(out, " | ")
}

// « Mise à jour du site » : le 15 janvier 2027 de 23 h 30 à 00 h 30 le lendemain, heure de Paris.
func TestOnceAcrossMidnight(t *testing.T) {
	r := Rule{Kind: Once, Date: "2027-01-15", Time: "23:30", Minutes: 60}
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	if got := starts(r.Slots(paris(t), utc("2027-01-01 00:00"), time.Time{}, 5)); got != "2027-01-15 22:30>23:30" {
		t.Fatal(got)
	}
}

// « Sauvegarde » : chaque dimanche de 2 h à 3 h, heure de Paris. Le 28 mars 2027, 2 h n'existe pas : l'occurrence est
// sautée. Le 31 octobre 2027, 2 h existe deux fois : une seule exécution, au premier passage.
func TestWeeklyOverDaylightSaving(t *testing.T) {
	r := Rule{Kind: Weekly, Date: "2027-03-21", Time: "02:00", Minutes: 60, Weekdays: []int{7}}
	got := starts(r.Slots(paris(t), utc("2027-03-01 00:00"), utc("2027-04-05 00:00"), 0))
	if want := "2027-03-21 01:00>02:00 | 2027-03-28 missing_hour | 2027-04-04 00:00>01:00"; got != want {
		t.Fatalf("printemps : %s, attendu %s", got, want)
	}
	slots := r.Slots(paris(t), utc("2027-10-20 00:00"), utc("2027-11-08 00:00"), 0)
	got = starts(slots)
	if want := "2027-10-24 00:00>01:00 | 2027-10-31 00:00>01:00 | 2027-11-07 01:00>02:00"; got != want {
		t.Fatalf("automne : %s, attendu %s", got, want)
	}
	autumn := slots[1]
	if !autumn.Repeats || autumn.Offset != "+02:00" {
		t.Fatalf("heure répétée : %+v, attendu le premier passage (UTC+2)", autumn)
	}
}

// « Correctifs mensuels » : le deuxième mardi de chaque mois à 22 h, pendant 45 minutes.
func TestSecondTuesday(t *testing.T) {
	r := Rule{Kind: Monthly, Date: "2027-01-01", Time: "22:00", Minutes: 45, Rank: 2, Weekday: 2}
	got := starts(r.Slots(paris(t), utc("2027-01-01 00:00"), time.Time{}, 4))
	want := "2027-01-12 21:00>21:45 | 2027-02-09 21:00>21:45 | 2027-03-09 21:00>21:45 | 2027-04-13 20:00>20:45"
	if got != want {
		t.Fatalf("%s, attendu %s", got, want)
	}
}

func TestMonthWithoutThe31st(t *testing.T) {
	r := Rule{Kind: Monthly, Date: "2027-01-31", Time: "10:00", Minutes: 30, Day: 31, Count: 3}
	got := starts(r.Slots(paris(t), time.Time{}, time.Time{}, 10))
	want := "2027-01-31 09:00>09:30 | 2027-02-28 missing_day | 2027-03-31 08:00>08:30 | 2027-04-30 missing_day | 2027-05-31 08:00>08:30"
	if got != want {
		t.Fatalf("les mois sans 31 ne comptent pas dans les 3 occurrences : %s, attendu %s", got, want)
	}
}

func TestEndsAndBounds(t *testing.T) {
	r := Rule{Kind: Daily, Date: "2027-05-01", Time: "12:00", Minutes: 15, Until: "2027-05-03"}
	if n := len(r.Slots(paris(t), time.Time{}, time.Time{}, 10)); n != 3 {
		t.Fatalf("jusqu'au 3 mai compris : %d occurrences", n)
	}
	// Une occurrence en cours (commencée avant from) reste rendue ; à sa fin exacte, elle ne l'est plus : [début, fin[.
	if n := len(r.Slots(paris(t), utc("2027-05-01 10:14"), utc("2027-05-02 00:00"), 0)); n != 1 {
		t.Fatalf("en cours : %d", n)
	}
	if n := len(r.Slots(paris(t), utc("2027-05-01 10:15"), utc("2027-05-02 00:00"), 0)); n != 0 {
		t.Fatalf("à la fin exacte : %d", n)
	}
	if n := r.Before(paris(t), utc("2027-05-03 10:00")); n != 2 {
		t.Fatalf("avant le 3 mai : %d", n)
	}
	last := Rule{Kind: Monthly, Date: "2027-01-01", Time: "01:00", Minutes: 10, Rank: Last, Weekday: 5}
	if got := starts(last.Slots(paris(t), time.Time{}, time.Time{}, 2)); got != "2027-01-29 00:00>00:10 | 2027-02-26 00:00>00:10" {
		t.Fatal(got)
	}
}

func TestInvalidRules(t *testing.T) {
	ok := Rule{Kind: Once, Date: "2027-01-01", Time: "10:00", Minutes: 1}
	for name, change := range map[string]func(*Rule){
		"durée nulle":        func(r *Rule) { r.Minutes = 0 },
		"durée négative":     func(r *Rule) { r.Minutes = -5 },
		"trop longue":        func(r *Rule) { r.Minutes = 32 * 24 * 60 },
		"date":               func(r *Rule) { r.Date = "2027-02-30" },
		"heure":              func(r *Rule) { r.Time = "24:00" },
		"sans jour":          func(r *Rule) { r.Kind = Weekly },
		"mensuelle sans":     func(r *Rule) { r.Kind = Monthly },
		"jour et rang":       func(r *Rule) { r.Kind, r.Day, r.Rank, r.Weekday = Monthly, 3, 1, 1 },
		"deux fins":          func(r *Rule) { r.Until, r.Count = "2027-02-01", 3 },
		"fin avant le début": func(r *Rule) { r.Until = "2026-12-01" },
		"fréquence":          func(r *Rule) { r.Kind = "cron" },
	} {
		r := ok
		change(&r)
		if r.Validate() == nil {
			t.Errorf("%s : accepté", name)
		}
	}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
}
