package model

import (
	"math"
	"testing"
)

// everyReport : toutes les combinaisons possibles des champs d'un PhaseReport, valides ou non.
func everyReport(f func(PhaseReport)) {
	for ran := range 64 {
		for stop := PhaseNone; stop <= 15; stop++ {
			for flags := range 8 {
				r := PhaseReport{Stop: stop, Interrupted: flags&1 != 0, TTFBUnavailable: flags&2 != 0, RedirectIgnored: flags&4 != 0}
				for i := range r.Executed {
					r.Executed[i] = ran>>i&1 != 0
				}
				f(r)
			}
		}
	}
}

// Chaque combinaison valide s'enregistre et se relit telle quelle, et deux combinaisons n'ont jamais la même valeur.
//
// Leur nombre se calcule à la main : avec L = 32 choix pour les cinq phases autres que le téléchargement,
//   - réponse lue : téléchargement obligatoire, L × TTFB disponible ou non × redirection ignorée ou non : 32 × 4 = 128 ;
//   - arrêt pendant le téléchargement : les mêmes, × 2 motifs : 256 ;
//   - arrêt dans une autre phase (5) : elle a eu lieu, 16 choix pour les quatre autres, × 3 (téléchargement d'une étape précédente
//     avec TTFB disponible, avec TTFB indisponible, ou pas de téléchargement) × 2 motifs : 5 × 96 = 480 ;
//   - arrêt avant toute phase ou pendant l'envoi (2) : 32 × 3 × 2 motifs : 2 × 192 = 384 ;
//   - redirection refusée : téléchargement obligatoire, 32 × 2, un seul motif : 64.
func TestPhaseSetHoldsEveryValidCombination(t *testing.T) {
	seen := map[PhaseSet]PhaseReport{}
	valid := 0
	everyReport(func(r PhaseReport) {
		set, ok := r.Encode()
		if ok != r.Valid() {
			t.Fatalf("%+v : enregistrée %v, valide %v", r, ok, r.Valid())
		}
		if !ok {
			return
		}
		valid++
		if other, dup := seen[set]; dup {
			t.Fatalf("%d code à la fois %+v et %+v", set, other, r)
		}
		seen[set] = r
		if back, ok := set.Decode(); !ok || back != r {
			t.Fatalf("%+v enregistrée %d, relue %+v (%v)", r, set, back, ok)
		}
		if set < 0 || set&(1<<14) != 0 {
			t.Fatalf("%+v : %d utilise le bit de signe ou le bit libre", r, set)
		}
	})
	if want := 128 + 256 + 480 + 384 + 64; valid != want {
		t.Errorf("%d combinaisons valides, %d attendues", valid, want)
	}
}

// Les 65 536 valeurs d'un SMALLINT : seules celles qu'Encode produit se lisent, les autres sont inconnues.
func TestPhaseSetRejectsEveryOtherValue(t *testing.T) {
	known := map[PhaseSet]bool{}
	everyReport(func(r PhaseReport) {
		if set, ok := r.Encode(); ok {
			known[set] = true
		}
	})
	for v := math.MinInt16; v <= math.MaxInt16; v++ {
		if r, ok := PhaseSet(v).Decode(); ok != known[PhaseSet(v)] {
			t.Fatalf("%d : lisible %v, attendu %v (%+v)", v, ok, known[PhaseSet(v)], r)
		} else if !ok && r != (PhaseReport{}) {
			t.Fatalf("%d : une valeur illisible ne dit rien, relue %+v", v, r)
		}
	}
}

// Des valeurs écrites à la main, bit par bit : le format des mesures déjà enregistrées ne peut plus changer.
func TestPhaseSetFormatIsFixed(t *testing.T) {
	ran := func(ps ...Phase) (r PhaseReport) {
		for _, p := range ps {
			r.Run(p)
		}
		return r
	}
	stop := func(r PhaseReport, p Phase, interrupted bool) PhaseReport {
		r.Stop, r.Interrupted = p, interrupted
		return r
	}
	direct := ran(PhaseDNS, PhaseConnect, PhaseTTFB, PhaseDownload)
	early := ran(PhaseConnect, PhaseDownload)
	early.TTFBUnavailable = true
	ignored := direct
	ignored.RedirectIgnored = true
	for _, c := range []struct {
		name string
		r    PhaseReport
		want PhaseSet
	}{
		{"http, réponse lue", direct, 0b1 + 0b10 + 0b10000 + 0b100000},
		{"https par un proxy, réponse lue", ran(TimedPhases...), 63},
		{"nom inconnu", stop(ran(PhaseDNS), PhaseDNS, false), 1 + 1<<6 + 1<<10},
		{"délai dépassé pendant la connexion", stop(ran(PhaseDNS, PhaseConnect), PhaseConnect, true), 3 + 2<<6 + 1<<11},
		{"en-tête refusé avant l'envoi", stop(PhaseReport{}, PhaseSetup, false), 7<<6 + 1<<10},
		{"envoi coupé", stop(ran(PhaseConnect), PhaseSend, false), 2 + 8<<6 + 1<<10},
		{"redirection refusée", stop(direct, PhaseRedirect, false), 51 + 9<<6 + 1<<10},
		{"réponse avant la fin de l'envoi", early, 2 + 32 + 1<<12},
		{"redirection reçue, suivi désactivé", ignored, 51 + 1<<13},
		{"nom inconnu à la seconde étape", stop(ran(PhaseDNS, PhaseConnect, PhaseTLS, PhaseTTFB, PhaseDownload), PhaseDNS, false), 1 + 2 + 8 + 16 + 32 + 1<<6 + 1<<10},
	} {
		if got, ok := c.r.Encode(); !ok || got != c.want {
			t.Errorf("%s : %d (%v), attendu %d", c.name, got, ok, c.want)
		}
	}
}

func TestPhaseStates(t *testing.T) {
	var r PhaseReport
	for _, p := range []Phase{PhaseDNS, PhaseConnect, PhaseTLS, PhaseTTFB, PhaseDownload} {
		r.Run(p)
	}
	if got := r.States(false); got != nil {
		t.Errorf("tout est mesuré, rien à dire : %v", got)
	}
	if got := r.States(true); len(got) != 1 || got["proxy"] != StateSkipped {
		t.Errorf("par un proxy sans demande CONNECT : %v", got)
	}
	// Une phase réussie à la première étape et en erreur à la seconde : en erreur.
	r.Stop = PhaseDNS
	if got := r.States(false); len(got) != 1 || got["dns"] != StateFailed {
		t.Errorf("panne de DNS à la seconde étape : %v", got)
	}
	r.Interrupted = true
	if r.State(PhaseDNS) != StateInterrupted || r.State(PhaseTLS) != StateMeasured {
		t.Errorf("délai dépassé pendant le DNS : %v", r.States(false))
	}
	r = PhaseReport{Stop: PhaseSend}
	r.Run(PhaseConnect)
	want := map[string]PhaseState{"dns": StateSkipped, "tls": StateSkipped, "ttfb": StateSkipped, "download": StateSkipped, "send": StateFailed}
	got := r.States(false)
	if len(got) != len(want) {
		t.Errorf("envoi coupé : %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("envoi coupé, %s : %q, attendu %q", k, got[k], v)
		}
	}
}

// L'affichage du proxy réunit sa connexion et sa réponse : l'état suit la durée.
func TestMergeProxy(t *testing.T) {
	var r PhaseReport
	r.Run(PhaseConnect)
	r.Run(PhaseProxy)
	r.Stop = PhaseProxy
	one := r.MergeProxy(PhaseProxy)
	if one.Ran(PhaseConnect) || one.State(PhaseProxy) != StateFailed {
		t.Errorf("tout dans Proxy : %+v", one)
	}
	none := r.MergeProxy(PhaseConnect)
	if none.Ran(PhaseProxy) || none.State(PhaseConnect) != StateFailed {
		t.Errorf("tout dans Connexion : %+v", none)
	}
	r = PhaseReport{Stop: PhaseConnect}
	r.Run(PhaseConnect)
	if got := r.MergeProxy(PhaseProxy); !got.Valid() || got.Stop != PhaseProxy {
		t.Errorf("proxy injoignable : %+v", got)
	}
}

func TestDescribe(t *testing.T) {
	one, redirect := 1, 400.0
	r := PhaseReport{Stop: PhaseTTFB}
	for _, p := range []Phase{PhaseConnect, PhaseTTFB, PhaseDownload} {
		r.Run(p)
	}
	set, _ := r.Encode()
	c := Check{TotalMs: 500, Redirects: &one, RedirectMs: &redirect, Scope: ScopePath, PhaseSet: &set}
	c.Describe()
	if c.MeasureScope != "path" || c.PathMs == nil || *c.PathMs != 500 || c.FinalMs == nil || *c.FinalMs != 100 {
		t.Errorf("parcours complet : %+v", c.CheckDetail)
	}
	if c.FailedPhase != "ttfb" || c.FailedStep != 2 || c.PhaseStates["ttfb"] != StateFailed || c.PhaseStates["dns"] != StateSkipped {
		t.Errorf("panne à la seconde étape : %+v", c.CheckDetail)
	}
	c.Scope, c.TotalMs = ScopeFinal, 100
	c.Describe()
	if c.MeasureScope != "final" || *c.PathMs != 500 || *c.FinalMs != 100 {
		t.Errorf("requête finale : %+v", c.CheckDetail)
	}
	old := Check{TotalMs: 500, StatusCode: 301}
	old.Describe()
	if old.MeasureScope != "" || old.PathMs != nil || old.FinalMs != nil || old.PhaseStates != nil || old.FailedPhase != "" || old.FailedStep != 0 {
		t.Errorf("une mesure antérieure n'a aucun de ces champs, même avec un code 301 : %+v", old.CheckDetail)
	}
}
