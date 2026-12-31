package db

import (
	"fmt"

	"monitoring/internal/model"
)

// Populations de latence : quelles mesures entrent dans un temps (moyenne, médiane, p95, minimum, maximum). Source unique des
// prédicats SQL, pour que les statistiques, les listes, les graphiques et les cumuls ne divergent pas (en 2.4.0, l'exclusion de
// la maintenance a dû être ajoutée à six endroits). alias : le préfixe de la table dans la requête (« c. », « ch. » ou vide).
//
// La maintenance reste une réussite technique (success = true : elle compte dans la disponibilité, à part), mais n'a pas de
// durée pour les indicateurs : la page de maintenance répond vite, souvent en 200, et ne dit rien de la vitesse du site. Ses
// temps sont gardés à part (model.MaintCurve) pour que la courbe ne soit pas vide pendant une maintenance.

// okSQL : les contrôles réussis hors maintenance. Statistiques d'une URL, p95 sur 24 h des listes, colonnes ok_* des cumuls,
// temps habituel des alertes de lenteur.
func okSQL(alias string) string { return alias + "success AND NOT " + alias + "maintenance" }

// timedSQL : les contrôles chronométrés, maintenance comprise : réussis, ou en échec avec une durée relevée (503, délai
// dépassé pendant le DNS…). Seul un échec sans aucune durée (erreur avant la première mesure) n'en est pas.
func timedSQL(alias string) string { return "(" + alias + "success OR " + alias + "total_ms > 0)" }

// measuredSQL : les contrôles chronométrés hors maintenance. Graphiques et colonnes avg_* / p95_total_ms des cumuls : ils
// montrent ce qui s'est passé, échecs compris.
func measuredSQL(alias string) string { return timedSQL(alias) + " AND NOT " + alias + "maintenance" }

// availableSQL : ce qui n'est pas une indisponibilité. Une réussite, ou une mesure faite pendant une maintenance planifiée :
// elle compte en maintenance même en échec (son code et son erreur restent enregistrés).
func availableSQL(alias string) string {
	return "(" + alias + "success OR " + alias + "planned_id IS NOT NULL)"
}

// maintenanceSQL : les mesures comptées en maintenance, détectée dans la réponse ou planifiée.
const maintenanceSQL = "(maintenance OR planned_id IS NOT NULL)"

// Périmètre des mesures : les règles sont dans model/scope.go et model/phases.go, qui donnent aussi les masques. m = monitors, c = checks.

// unscopedSQL : une mesure dont le périmètre n'a pas été enregistré.
func unscopedSQL(alias string) string {
	return "(" + alias + "scope IS NULL OR " + alias + "redirects IS NULL)"
}

// classSQL : la classe d'une mesure (model.Check.Class).
func classSQL(alias string) string {
	return fmt.Sprintf(`CASE WHEN %[5]s THEN %[2]d
		WHEN %[1]sredirects = 0 AND COALESCE(%[1]sphases, 0) & %[3]d = 0 THEN %[4]d ELSE 1 << %[1]sscope END`,
		alias, model.ClassUnknown, model.RedirectIgnoredBit, model.ClassDirect, unscopedSQL(alias))
}

// scopeSQL : le périmètre réglé d'une URL (model.Monitor.Scope).
var scopeSQL = fmt.Sprintf(`CASE WHEN NOT m.follow_redirects THEN %d WHEN m.measure_scope = '%s' THEN %d ELSE %d END`,
	model.ScopeFirst, model.MeasureFinal, model.ScopeFinal, model.ScopePath)

// comparableSQL : la mesure se compare à ce que l'URL mesure aujourd'hui (model.Monitor.Comparable). PostgreSQL donne la même priorité
// à | et à << : les parenthèses autour du décalage sont nécessaires.
var comparableSQL = fmt.Sprintf(`(m.scope_origin IS NULL OR (%s) & (%d | (1 << (%s)) | CASE WHEN m.scope_origin = (%s) THEN %d ELSE 0 END) <> 0)`,
	classSQL("c."), model.ClassDirect, scopeSQL, scopeSQL, model.ClassUnknown)

// allPhases : le masque des six phases chronométrées. ranSQL : les phases qui ont eu lieu dans une mesure ; toutes pour une mesure
// antérieure à leur enregistrement, dont les durées se lisent telles quelles.
var allPhases = func() (all model.PhaseSet) {
	for _, p := range model.TimedPhases {
		all |= model.PhaseBit(p)
	}
	return all
}()

func ranSQL(alias string) string {
	return fmt.Sprintf(`COALESCE(%sphases, %d) & %d`, alias, allPhases, allPhases)
}

// ttfbKnownSQL : le TTFB de cette mesure a pu être relevé en entier.
func ttfbKnownSQL(alias string) string {
	return fmt.Sprintf(`COALESCE(%sphases, 0) & %d = 0`, alias, model.TTFBUnavailableBit)
}
