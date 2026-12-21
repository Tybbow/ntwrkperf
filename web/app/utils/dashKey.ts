// Ce que la page du tableau de bord partage avec ses blocs (provide / inject) : les données, les sections en échec, l'horloge
// et la relecture d'une section. Évite de faire passer les mêmes six propriétés à chaque bloc.
import type { InjectionKey, Ref } from 'vue'
import type { DashSection, Dashboard } from './types'

export interface DashContext {
  data: Ref<Dashboard | null>
  failed: Ref<DashSection[]>
  retrying: Ref<DashSection[]>
  now: Ref<number>
  root: Ref<string>
  fresh: Ref<boolean> // les chiffres décrivent le présent (la collecte est en état)
  refresh: (only?: DashSection[]) => Promise<void>
}

export const dashKey: InjectionKey<DashContext> = Symbol('dashboard')
