// Les messages d'erreur d'une mesure sont écrits par le checker (en français) et gardés tels quels dans la base : on les
// traduit à l'affichage quand on les reconnaît. Les erreurs réseau de Go (« connection refused »…) restent telles quelles.
const PATTERNS: Array<[RegExp, (m: RegExpMatchArray) => [string, Record<string, unknown>?, number?]]> = [
  [/^statut (\d+) \(attendu (.+)\)$/, m => ['err.statusExpected', { code: m[1], expected: m[2] }]],
  [/^statut (\d+)$/, m => ['err.status', { code: m[1] }]],
  [/^en-tête attendu absent : (.+)$/, m => ['err.headerMissing', { name: m[1] }]],
  [/^en-tête (.+) : valeur différente de celle attendue$/, m => ['err.headerValue', { name: m[1] }]],
  [/^texte attendu introuvable dans la réponse: (.+)$/, m => ['err.bodyMissing', { text: m[1] }]],
  [/^texte interdit présent dans la réponse$/, () => ['err.bodyForbidden']],
  [/^expression régulière sans correspondance dans la réponse$/, () => ['err.regex']],
  [/^réponse JSON tronquée \(max_body_bytes trop petit\) : conditions JSON impossibles à vérifier$/, () => ['err.jsonTruncated']],
  [/^la réponse n'est pas du JSON valide$/, () => ['err.jsonInvalid']],
  [/^timeout$/, () => ['err.timeout']],
  [/^trop de redirections$/, () => ['err.redirects']], // mesures des versions précédentes
  [/^le serveur a demandé une nouvelle redirection alors que la limite de (\d+) redirections? avait été atteinte$/,
    m => ['err.redirectLimit', { n: m[1] }, Number(m[1])]],
  [/^une boucle de redirections a été détectée$/, () => ['err.redirectLoop']],
  [/^adresse de redirection invalide$/, () => ['err.redirectInvalid']],
  [/^adresse de redirection invalide : protocole (\S+) non pris en charge$/, m => ['err.redirectScheme', { scheme: m[1] }]],
  [/^la redirection mène à une adresse interne ou réservée : refusée pour une URL de compte$/, () => ['err.redirectForbidden']],
  [/adresse interne ou réservée : refusée pour une URL de compte$/, () => ['err.forbidden']], // précédée de l'adresse dans les anciennes mesures
  [/^redirection (\d+) vers (\S+) non suivie : le corps de la requête .+$/, m => ['err.redirectBody', { code: m[1], dest: m[2] }]],
  [/^lecture du body: (.+)$/, m => ['err.bodyRead', { reason: errorText(m[1]) }]],
  [/^proxy : le proxy refuse les identifiants \(407\) : .+$/, () => ['err.proxy407']],
  [/^proxy : le proxy interdit cette destination \(403\) : .+$/, () => ['err.proxy403']],
  [/^proxy : le proxy n'a pas pu joindre la destination \((\d+)\)$/, m => ['err.proxyGateway', { code: m[1] }]],
  [/^proxy : le proxy a répondu (\d+)$/, m => ['err.proxyAnswered', { code: m[1] }]],
  // Les causes d'une lenteur : « Plus lent que d'habitude : 1,2 s au lieu de 300 ms en général ».
  [/^Plus lent que d'habitude : (.+) au lieu de (.+) en général$/, m => ['err.slowUsual', { now: num(m[1] ?? ''), usual: num(m[2] ?? '') }]],
  [/^Au-delà du seuil : ([^()]+?) \(le total est aussi plus lent que d'habitude : (.+) au lieu de (.+)\)$/,
    m => ['err.slowOverTotal', { phases: phaseList(m[1] ?? ''), now: num(m[2] ?? ''), usual: num(m[3] ?? '') }]],
  [/^Au-delà du seuil : (.+)$/, m => ['err.slowOver', { phases: phaseList(m[1] ?? '') }]],
]

/** « 1,2 s » est écrit avec la virgule du français dans la base : on remet le séparateur de la langue de la page. */
function num(v: string): string {
  return curLocale() === 'en' ? v.replace(',', '.') : v
}

/** Les noms de phase enregistrés en français (« TCP, TTFB »), dans la langue de la page. « Connexion » et « Download » sont ceux des
 *  versions précédentes : la première réunissait la connexion TCP et la réponse d'un éventuel proxy. */
const PHASE_NAMES: Record<string, string> = {
  DNS: 'phase.dns.label', TCP: 'phase.connect.label', 'TCP et proxy': 'phase.connectProxy', Connexion: 'phase.connection.label',
  TLS: 'phase.tls.label', TTFB: 'phase.ttfb.label', 'Téléchargement': 'phase.download.label', Download: 'phase.download.label',
}
const phaseList = (v: string) => v.split(', ').map(n => (PHASE_NAMES[n] ? tr(PHASE_NAMES[n]) : n)).join(', ')

/** Une valeur retirée parce qu'elle peut porter un secret est écrite « [masqué] » par le serveur (internal/redact). */
export function maskedText(s: string): string {
  return s.replaceAll('[masqué]', `[${tr('err.masked')}]`)
}

/** Le message d'erreur d'une mesure, dans la langue de la page (tel quel s'il n'est pas reconnu). */
export function errorText(error: string | null | undefined): string {
  if (!error) return ''
  for (const [re, make] of PATTERNS) {
    const m = error.match(re)
    if (m) return maskedText(tr(...make(m)))
  }
  return maskedText(error)
}
