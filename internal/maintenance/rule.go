// Package maintenance calcule les occurrences d'une plage de maintenance planifiée. Le même calcul sert à l'aperçu de
// l'administration et à l'exécution : ce qui est annoncé est ce qui se produit.
//
// Une règle s'exprime dans un fuseau IANA : l'heure locale de début reste la même toute l'année, la durée est une durée
// écoulée fixe. Une heure locale qui n'existe pas (passage à l'heure d'été) fait sauter l'occurrence d'une série, avec un
// avertissement ; une heure répétée (passage à l'heure d'hiver) n'est exécutée qu'une fois, à son premier passage. Les
// intervalles sont semi-ouverts : [début, fin[.
package maintenance

import (
	"errors"
	"fmt"
	"slices"
	"time"
)

// Fréquences.
const (
	Once    = "once"
	Daily   = "daily"
	Weekly  = "weekly"
	Monthly = "monthly"
)

// Rangs d'un jour de semaine dans le mois : 1 à 4, ou le dernier.
const Last = -1

// Bornes : une plage dure de 1 minute à 31 jours, une série compte 1 000 occurrences au plus.
const (
	MaxDuration = 31 * 24 * time.Hour
	MaxCount    = 1000
)

// Rule : quand une plage a lieu. Date et Time sont locaux (« 2027-01-15 », « 23:30 ») : la première occurrence d'une
// série est la première date, à partir de Date, qui convient à la règle.
type Rule struct {
	Kind     string `json:"kind"`
	Date     string `json:"date"`
	Time     string `json:"time"`
	Minutes  int    `json:"duration_minutes"`
	Weekdays []int  `json:"weekdays,omitempty"` // weekly : 1 (lundi) à 7 (dimanche)
	// monthly : soit le jour Day du mois (un mois qui ne l'a pas est sauté), soit le rang Rank du jour Weekday.
	Day     int `json:"day,omitempty"`
	Rank    int `json:"rank,omitempty"`
	Weekday int `json:"weekday,omitempty"`
	// Fin d'une série : la dernière date possible, le nombre d'occurrences, ou rien (sans fin).
	Until string `json:"until,omitempty"`
	Count int    `json:"count,omitempty"`
}

// Raisons d'une occurrence sautée.
const (
	SkipMissingHour = "missing_hour" // l'heure locale n'existe pas ce jour-là (passage à l'heure d'été)
	SkipMissingDay  = "missing_day"  // le mois n'a pas ce jour (le 31, le 30 ou le 29 février)
)

// Slot : une occurrence, ou une date sautée (Skipped dit pourquoi, Start et End sont alors vides).
type Slot struct {
	Date    string    `json:"date"` // date locale
	Start   time.Time `json:"start"`
	End     time.Time `json:"end"`
	Offset  string    `json:"offset"`            // décalage UTC au début (« +01:00 »)
	Repeats bool      `json:"repeats,omitempty"` // heure locale répétée : exécutée au premier passage
	Skipped string    `json:"skipped,omitempty"` // voir Skip*
}

const dateLayout, timeLayout = "2006-01-02", "15:04"

// Validate dit ce qui ne va pas dans une règle. Les messages sont en français : l'API les renvoie tels quels.
func (r Rule) Validate() error {
	if _, err := time.Parse(dateLayout, r.Date); err != nil {
		return errors.New("date de début invalide")
	}
	if _, err := time.Parse(timeLayout, r.Time); err != nil {
		return errors.New("heure de début invalide")
	}
	if r.Minutes < 1 || time.Duration(r.Minutes)*time.Minute > MaxDuration {
		return errors.New("la durée doit être comprise entre 1 minute et 31 jours")
	}
	if r.Until != "" {
		if _, err := time.Parse(dateLayout, r.Until); err != nil {
			return errors.New("date de fin de série invalide")
		}
		if r.Until < r.Date {
			return errors.New("la série se termine avant de commencer")
		}
	}
	if r.Count < 0 || r.Count > MaxCount {
		return fmt.Errorf("le nombre d'occurrences doit être compris entre 1 et %d", MaxCount)
	}
	if r.Until != "" && r.Count > 0 {
		return errors.New("choisissez une date de fin ou un nombre d'occurrences, pas les deux")
	}
	switch r.Kind {
	case Once, Daily:
	case Weekly:
		if len(r.Weekdays) == 0 {
			return errors.New("choisissez au moins un jour de la semaine")
		}
		for _, d := range r.Weekdays {
			if d < 1 || d > 7 {
				return errors.New("jour de semaine invalide")
			}
		}
	case Monthly:
		byDay := r.Day >= 1 && r.Day <= 31 && r.Rank == 0 && r.Weekday == 0
		byRank := r.Day == 0 && (r.Rank >= 1 && r.Rank <= 4 || r.Rank == Last) && r.Weekday >= 1 && r.Weekday <= 7
		if !byDay && !byRank {
			return errors.New("choisissez un jour du mois, ou le rang d'un jour de semaine")
		}
	default:
		return errors.New("fréquence inconnue")
	}
	return nil
}

// Instant : l'heure locale date + clock dans loc. ok est faux si cette heure n'existe pas ; repeats dit qu'elle existe deux
// fois (le premier passage est rendu).
func Instant(loc *time.Location, date, clock string) (at time.Time, ok, repeats bool) {
	d, err := time.Parse(dateLayout+" "+timeLayout, date+" "+clock)
	if err != nil {
		return time.Time{}, false, false
	}
	// d porte l'heure voulue en UTC : on essaie les décalages en vigueur avant et après, et on garde ceux qui la redonnent.
	var found []time.Time
	for _, around := range []time.Duration{-36 * time.Hour, 36 * time.Hour} {
		_, offset := d.Add(around).In(loc).Zone()
		c := d.Add(-time.Duration(offset) * time.Second).In(loc)
		if c.Format(dateLayout+" "+timeLayout) == date+" "+clock && !slices.ContainsFunc(found, c.Equal) {
			found = append(found, c)
		}
	}
	if len(found) == 0 {
		return time.Time{}, false, false
	}
	slices.SortFunc(found, time.Time.Compare)
	return found[0].UTC(), true, len(found) == 2
}

// candidates : la date d'indice i (à partir de 0) que la règle désigne, sans tenir compte de la fin de série. missing : le
// mois n'a pas le jour demandé. done : plus rien à désigner.
func (r Rule) walk(yield func(date string, missing bool) bool) {
	first, err := time.Parse(dateLayout, r.Date)
	if err != nil {
		return
	}
	switch r.Kind {
	case Once:
		yield(r.Date, false)
	case Daily, Weekly:
		for d := first; ; d = d.AddDate(0, 0, 1) {
			if r.Kind == Weekly && !slices.Contains(r.Weekdays, isoWeekday(d)) {
				continue
			}
			if !yield(d.Format(dateLayout), false) {
				return
			}
		}
	case Monthly:
		for m := time.Date(first.Year(), first.Month(), 1, 0, 0, 0, 0, time.UTC); ; m = m.AddDate(0, 1, 0) {
			var d time.Time
			missing := false
			if r.Day > 0 {
				d = m.AddDate(0, 0, r.Day-1)
				missing = d.Month() != m.Month()
				if missing {
					d = m.AddDate(0, 1, -1) // le dernier jour du mois, pour dater l'avertissement
				}
			} else if r.Rank == Last {
				end := m.AddDate(0, 1, -1)
				d = end.AddDate(0, 0, -((isoWeekday(end) - r.Weekday + 7) % 7))
			} else {
				d = m.AddDate(0, 0, (r.Weekday-isoWeekday(m)+7)%7+7*(r.Rank-1))
			}
			if d.Before(first) {
				continue
			}
			if !yield(d.Format(dateLayout), missing) {
				return
			}
		}
	}
}

func isoWeekday(d time.Time) int { return (int(d.Weekday())+6)%7 + 1 }

// Slots rend, dans l'ordre, les occurrences et les dates sautées dont la fin est après from et le début avant to, au plus
// max (0 : sans limite, to est alors obligatoire). Le décompte « après N occurrences » ne compte que les occurrences qui ont
// lieu, pas les dates sautées. Le parcours est borné à 200 ans de dates.
func (r Rule) Slots(loc *time.Location, from, to time.Time, max int) []Slot {
	var out []Slot
	done, steps := 0, 0
	duration := time.Duration(r.Minutes) * time.Minute
	r.walk(func(date string, missing bool) bool {
		if steps++; steps > 75000 || r.Until != "" && date > r.Until || r.Count > 0 && done >= r.Count {
			return false
		}
		s := Slot{Date: date}
		at, ok, repeats := Instant(loc, date, r.Time)
		switch {
		case missing:
			s.Skipped = SkipMissingDay
		case !ok:
			s.Skipped = SkipMissingHour
		default:
			done++
			s.Start, s.End, s.Repeats = at, at.Add(duration), repeats
			s.Offset = at.In(loc).Format("-07:00")
		}
		// Une date sautée se place à midi, pour la borner comme les autres.
		mark, end := s.Start, s.End
		if s.Skipped != "" {
			mark, _, _ = Instant(loc, date, "12:00")
			end = mark
		}
		if !to.IsZero() && !mark.Before(to) {
			return false
		}
		if end.After(from) {
			out = append(out, s)
		}
		return max == 0 || countRunning(out) < max
	})
	return out
}

func countRunning(s []Slot) int {
	n := 0
	for _, x := range s {
		if x.Skipped == "" {
			n++
		}
	}
	return n
}

// Before : le nombre d'occurrences qui ont lieu avant at (début strictement avant). Sert à reporter le reste d'un « après N
// occurrences » quand une série est coupée.
func (r Rule) Before(loc *time.Location, at time.Time) int {
	n := 0
	for _, s := range r.Slots(loc, time.Time{}, at, 0) {
		if s.Skipped == "" && s.Start.Before(at) {
			n++
		}
	}
	return n
}
