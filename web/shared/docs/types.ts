// Ce que le module modules/documentation écrit à la construction, et que les pages lisent : un jeu par langue. Les chemins sont
// complets (« /fr/documentation/comprendre-le-p95 »).

export type DocsAccess = 'visiteur' | 'compte' | 'administration' | 'api' | 'serveur'
export interface DocsLink { title: string; path: string }

/** Sommaire de gauche : rubriques, groupes, articles, et opérations d'un article de référence. */
export interface DocsMenuOp { id: string; title: string; method: string }
export interface DocsMenuPage { id: string; title: string; path: string; ops?: DocsMenuOp[] }
export interface DocsMenuGroup { id: string; group: string; pages: DocsMenuPage[] }
export interface DocsMenuSection { id: string; title: string; path: string; items: Array<DocsMenuPage | DocsMenuGroup> }

export interface DocsHeading { id: string; title: string; sub?: boolean }
export interface DocsPage {
  id: string
  kind: 'home' | 'section' | 'article'
  title: string
  /** Titre du document quand celui de la page ne dit pas assez hors d'elle : « Maintenances · API REST ». */
  tab?: string
  description: string
  path: string
  /** Adresse de la page dans chaque langue où son texte existe (hreflang, plan du site). */
  paths: Record<string, string>
  /** Texte de la page, en HTML : article, ou introduction d'une rubrique. */
  html?: string
  /** Fil d'Ariane, sans l'accueil ni la page elle-même ; le groupe n'a pas de page. */
  crumbs: DocsLink[]
  group?: string
  // Article
  access?: DocsAccess
  checked?: string
  toc?: DocsHeading[]
  see?: DocsLink[]
  prev?: DocsLink
  next?: DocsLink
  // Rubrique
  search?: boolean
  start?: DocsLink[]
  lists?: Array<{ title?: string; pages: Array<DocsLink & { description: string }> }>
  // Accueil
  tasks?: DocsLink[]
  sections?: Array<DocsLink & { description: string; pages: DocsLink[] }>
}

/** Une page : ses adresses, et la section de l'ancienne page qui traitait du sujet (langues pas encore reprises). */
export interface DocsAddress { id: string; slugs: Record<string, string>; anchor: string }

/** Une opération de l'API : ancre, titre, méthode, chemin, droit de la clé personnelle, texte. */
export interface DocsSearchOp { a: string; t: string; m: string; c: string; d: string; x: string }
export interface DocsSearchEntry {
  id: string
  title: string
  path: string
  /** Rubrique et groupe, affichés au-dessus du titre. */
  where: string
  task: string
  alias: string[]
  text: string
  sections: Array<{ a: string; t: string; x: string }>
  ops: DocsSearchOp[]
}
export interface DocsIntent { queries: string[]; question: string; choices: Array<{ label: string; page: string; path: string }> }
export interface DocsSearchIndex { entries: DocsSearchEntry[]; synonyms: string[][]; intents: DocsIntent[]; shortcuts: DocsLink[] }
