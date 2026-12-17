// Paramètres de l'administration : le menu (thèmes et pages) et les textes d'aide affichés à droite de chaque page.
// Ajouter une page de réglages : une entrée ici, un fichier dans pages/[espace]/parametres/<thème>/<page>.vue, et ses
// textes dans i18n/locales (clés menu.* et help.*). Les libellés sont lus à l'affichage : ils suivent la langue de la page.
export interface SettingsItem { slug: string; label: string; summary: string }
export interface SettingsGroup { id: string; title: string; icon: 'probe' | 'bell' | 'globe' | 'data' | 'shield'; items: SettingsItem[] }
export interface HelpEntry { term: string; text: string }

export const settingsMenu: SettingsGroup[] = [
  {
    id: 'surveillance', get title() { return tr('menu.surveillance.title') }, icon: 'probe', items: [
      { slug: 'identifiants', get label() { return tr('menu.surveillance.identifiants.label') }, get summary() { return tr('menu.surveillance.identifiants.summary') } },
      { slug: 'valeurs-par-defaut', get label() { return tr('menu.surveillance.valeurs-par-defaut.label') }, get summary() { return tr('menu.surveillance.valeurs-par-defaut.summary') } },
      { slug: 'dns', get label() { return tr('menu.surveillance.dns.label') }, get summary() { return tr('menu.surveillance.dns.summary') } },
      { slug: 'proxy', get label() { return tr('menu.surveillance.proxy.label') }, get summary() { return tr('menu.surveillance.proxy.summary') } },
    ],
  },
  {
    id: 'notifications', get title() { return tr('menu.notifications.title') }, icon: 'bell', items: [
      { slug: 'alertes', get label() { return tr('menu.notifications.alertes.label') }, get summary() { return tr('menu.notifications.alertes.summary') } },
      { slug: 'alertes-groupes', get label() { return tr('menu.notifications.alertes-groupes.label') }, get summary() { return tr('menu.notifications.alertes-groupes.summary') } },
      { slug: 'mail', get label() { return tr('menu.notifications.mail.label') }, get summary() { return tr('menu.notifications.mail.summary') } },
      { slug: 'connecteurs', get label() { return tr('menu.notifications.connecteurs.label') }, get summary() { return tr('menu.notifications.connecteurs.summary') } },
      { slug: 'abonnes', get label() { return tr('menu.notifications.abonnes.label') }, get summary() { return tr('menu.notifications.abonnes.summary') } },
    ],
  },
  {
    id: 'site', get title() { return tr('menu.site.title') }, icon: 'globe', items: [
      { slug: 'mode', get label() { return tr('menu.site.mode.label') }, get summary() { return tr('menu.site.mode.summary') } },
      { slug: 'langue', get label() { return tr('menu.site.langue.label') }, get summary() { return tr('menu.site.langue.summary') } },
      { slug: 'affichages', get label() { return tr('menu.site.affichages.label') }, get summary() { return tr('menu.site.affichages.summary') } },
      { slug: 'adresse', get label() { return tr('menu.site.adresse.label') }, get summary() { return tr('menu.site.adresse.summary') } },
    ],
  },
  {
    id: 'donnees', get title() { return tr('menu.donnees.title') }, icon: 'data', items: [
      { slug: 'base', get label() { return tr('menu.donnees.base.label') }, get summary() { return tr('menu.donnees.base.summary') } },
      { slug: 'pages', get label() { return tr('menu.donnees.pages.label') }, get summary() { return tr('menu.donnees.pages.summary') } },
    ],
  },
  {
    id: 'systeme', get title() { return tr('menu.systeme.title') }, icon: 'shield', items: [
      { slug: 'acces', get label() { return tr('menu.systeme.acces.label') }, get summary() { return tr('menu.systeme.acces.summary') } },
      { slug: 'cles', get label() { return tr('menu.systeme.cles.label') }, get summary() { return tr('menu.systeme.cles.summary') } },
      { slug: 'journaux', get label() { return tr('menu.systeme.journaux.label') }, get summary() { return tr('menu.systeme.journaux.summary') } },
      { slug: 'inscription', get label() { return tr('menu.systeme.inscription.label') }, get summary() { return tr('menu.systeme.inscription.summary') } },
      { slug: 'comptes', get label() { return tr('menu.systeme.comptes.label') }, get summary() { return tr('menu.systeme.comptes.summary') } },
      { slug: 'groupes-utilisateurs', get label() { return tr('menu.systeme.groupes-utilisateurs.label') }, get summary() { return tr('menu.systeme.groupes-utilisateurs.summary') } },
      { slug: 'sante', get label() { return tr('menu.systeme.sante.label') }, get summary() { return tr('menu.systeme.sante.summary') } },
      { slug: 'version', get label() { return tr('menu.systeme.version.label') }, get summary() { return tr('menu.systeme.version.summary') } },
    ],
  },
]

export const settingsPath = (root: string, g: SettingsGroup, i: SettingsItem) => `${root}/parametres/${g.id}/${i.slug}`

export const settingsLabels = {
  get title() { return tr('set.title') },
  get intro() { return tr('set.intro') },
  get menu() { return tr('set.menu') },
  get all() { return tr('set.all') },
  get help() { return tr('set.help') },
  get saved() { return tr('set.saved') },
  get saving() { return tr('set.saving') },
  get save() { return tr('set.save') },
  get reset() { return tr('set.reset') },
  get fromEnv() { return tr('set.fromEnv') },
  get fromUi() { return tr('set.fromUi') },
}

/** Textes d'aide, par page : un terme, puis ce qu'il change. */
const help = (page: string, n: number): HelpEntry[] =>
  Array.from({ length: n }, (_, i) => ({ get term() { return tr(`help.${page}.${i}.term`) }, get text() { return tr(`help.${page}.${i}.text`) } }))

export const settingsHelp: Record<string, HelpEntry[]> = {
  identifiants: help('identifiants', 6),
  'valeurs-par-defaut': help('valeurs-par-defaut', 7),
  dns: help('dns', 6),
  alertesGroupes: help('alertesGroupes', 4),
  journaux: help('journaux', 7),
  proxy: help('proxy', 8),
  alertes: help('alertes', 9),
  mail: help('mail', 5),
  connecteurs: help('connecteurs', 9),
  abonnes: help('abonnes', 4),
  langue: help('langue', 3),
  affichages: help('affichages', 3),
  mode: help('mode', 3),
  adresse: help('adresse', 4),
  base: help('base', 9),
  pages: help('pages', 4),
  acces: help('acces', 4),
  cles: help('cles', 3),
  inscription: help('inscription', 4),
  comptes: help('comptes', 3),
  groupesUtilisateurs: help('groupesUtilisateurs', 2),
  version: help('version', 3),
  sante: help('sante', 5),
}
