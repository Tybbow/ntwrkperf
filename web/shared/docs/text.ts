// Textes de la documentation : fonctions communes au module qui la construit (modules/documentation) et aux pages.

export const escapeHtml = (s: string) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')

/** Minuscules, sans accent ni ponctuation : « Clé d’API » devient « cle d api ». */
export const normalize = (s: string) => s.toLowerCase().normalize('NFD').replace(/[\u0300-\u036f]/g, '').replace(/œ/g, 'oe').replace(/[^a-z0-9]+/g, ' ').trim()

/** Ancre d'un titre ou d'une opération : « GET /api/domains/{id} » devient « get-api-domains-id ». */
export const slugify = (s: string) => normalize(s).replace(/ /g, '-')

/** Une durée en millisecondes, dans les unités de l'interface. */
export const duration = (v: number, lang: string) => v >= 1000
  ? `${(v / 1000).toLocaleString(lang, { minimumFractionDigits: v % 1000 ? 2 : 0, maximumFractionDigits: 2 })}\u00a0s`
  : `${Math.round(v).toLocaleString(lang)}\u00a0ms`
