// Le fichier CSV des requêtes d'une URL, assemblé dans le navigateur. Mêmes colonnes, dans le même ordre et écrites de la même façon que
// l'export de l'API (exportHeader et exportRow, internal/httpapi/export.go) : un script lit les deux.
import type { Check } from './types'
import { csvCell } from './csv'

const PHASE_ORDER = ['dns', 'connect', 'proxy', 'tls', 'ttfb', 'download'] as const
const COLUMNS: [string, (c: Check) => unknown][] = [
  ['heure_utc', c => c.checked_at], ['succes', c => c.success], ['code', c => c.status_code], ['erreur', c => c.error],
  ['dns_ms', c => c.dns_ms], ['connexion_ms', c => c.connect_ms], ['tls_ms', c => c.tls_ms], ['ttfb_ms', c => c.ttfb_ms],
  ['download_ms', c => c.download_ms], ['total_ms', c => c.total_ms], ['taille_octets', c => c.size_bytes], ['ip', c => c.ip],
  ['serveur_dns', c => c.dns_server], ['proxy_ms', c => c.proxy_ms ?? 0], ['via_proxy', c => c.via_proxy ?? false],
  // Vides quand la mesure est antérieure à cet enregistrement. Sans redirection, le parcours et la requête finale sont la même requête.
  ['redirections', c => c.redirects], ['redirections_ms', c => c.redirect_ms],
  ['parcours_ms', c => c.path_ms ?? (c.measure_scope && c.total_ms)], ['requete_finale_ms', c => c.final_ms ?? (c.measure_scope && c.total_ms)],
  ['perimetre', c => c.measure_scope],
  ['etats_phases', c => PHASE_ORDER.filter(p => c.phase_states?.[p]).map(p => `${p}=${c.phase_states![p]}`).join(' ')],
  ['phase_echec', c => c.failed_phase], ['etape_echec', c => c.failed_step],
]

export const checksCsv = (checks: readonly Check[]) =>
  [COLUMNS.map(([name]) => name), ...checks.map(c => COLUMNS.map(([, value]) => csvCell(value(c) as never)))].map(r => r.join(',')).join('\n') + '\n'
