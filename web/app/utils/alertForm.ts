// Champs des alertes d'une URL (seuils par phase + nombre de dépassements avant alerte).
// Les seuils sont saisis en texte : vide = pas de seuil.
import type { MonitorDefaults } from './types'

/**
 * Les valeurs d'origine d'une nouvelle URL, en attendant la réponse de l'API : celles que l'administrateur enregistre les remplacent.
 * Copie de builtinDefaults (internal/httpapi/settings.go), qu'un test compare.
 */
export const ORIGINAL_DEFAULTS: Omit<MonitorDefaults, 'stored'> = {
  interval_seconds: 300, timeout_seconds: 10, follow_redirects: true, measure_scope: 'path', max_redirects: 9, browser_headers: true,
  alert_enabled: true, alert_slow: false, failure_threshold: 3,
  max_dns_ms: null, max_connect_ms: null, max_tls_ms: null, max_ttfb_ms: null, max_download_ms: null, max_total_ms: null,
}

const phaseLabel = (key: string) => PHASES.find(p => p.key === key)!.label
export const LIMIT_FIELDS = [
  { key: 'max_dns_ms', get label() { return phaseLabel('dns') } },
  { key: 'max_connect_ms', get label() { return phaseLabel('connect') } },
  { key: 'max_tls_ms', get label() { return phaseLabel('tls') } },
  { key: 'max_ttfb_ms', get label() { return phaseLabel('ttfb') } },
  { key: 'max_download_ms', get label() { return phaseLabel('download') } },
  { key: 'max_total_ms', get label() { return tr('dp.colTotal') } },
] as const

type LimitKey = (typeof LIMIT_FIELDS)[number]['key']
export type AlertForm = { alert_enabled: boolean; alert_slow: boolean; failure_threshold: number } & Record<LimitKey, string | number>

export function alertFormFrom(m: Pick<MonitorDefaults, 'alert_enabled' | 'alert_slow' | 'failure_threshold' | LimitKey> = ORIGINAL_DEFAULTS): AlertForm {
  const f = { alert_enabled: m.alert_enabled, alert_slow: m.alert_slow, failure_threshold: m.failure_threshold } as AlertForm
  for (const l of LIMIT_FIELDS) f[l.key] = m[l.key] != null ? String(m[l.key]) : ''
  return f
}

/** Corps JSON envoyé à l'API (seuil vide → null). */
export function alertPayload(f: AlertForm) {
  const out: Record<string, unknown> = { alert_enabled: f.alert_enabled, alert_slow: f.alert_slow, failure_threshold: Number(f.failure_threshold) }
  for (const l of LIMIT_FIELDS) {
    const v = String(f[l.key] ?? '').trim().replace(',', '.')
    out[l.key] = v === '' ? null : Number(v)
  }
  return out
}

/** Message d'erreur lisible d'un appel à l'API. */
export function apiError(e: unknown): string {
  const err = e as { data?: { statusMessage?: string; message?: string }; statusMessage?: string; message?: string }
  return err?.data?.statusMessage ?? err?.data?.message ?? err?.statusMessage ?? err?.message ?? 'Erreur inconnue'
}
