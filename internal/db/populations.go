package db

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
