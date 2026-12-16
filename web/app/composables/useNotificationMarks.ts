// L'état « lu » et « supprimé » des notifications, gardé dans ce navigateur (localStorage) et partagé par la cloche et la page
// Notifications : une marque posée dans l'une, ou dans un autre onglet, est relue par l'autre.
import { CHANGE_EVENT, GONE_KEY, loadKeys, READ_KEY, saveKeys } from '~/utils/notifications'

export function useNotificationMarks() {
  const read = ref<Set<string>>(new Set())
  const gone = ref<Set<string>>(new Set())
  function reload() {
    read.value = new Set(loadKeys(READ_KEY) ?? [])
    gone.value = new Set(loadKeys(GONE_KEY) ?? [])
  }
  const add = (set: Set<string>, keys: string[]) => { const next = new Set(set); keys.forEach(k => next.add(k)); return next }
  function markRead(...keys: string[]) {
    read.value = add(read.value, keys)
    saveKeys(READ_KEY, read.value)
  }
  function remove(...keys: string[]) {
    gone.value = add(gone.value, keys)
    saveKeys(GONE_KEY, gone.value)
  }
  /** Remplace l'état « lu » (première visite de la cloche). */
  function setRead(keys: Iterable<string>) {
    read.value = new Set(keys)
    saveKeys(READ_KEY, read.value)
  }
  function onStorage(e: StorageEvent) {
    if (e.key === READ_KEY || e.key === GONE_KEY) reload()
  }
  onMounted(() => {
    reload()
    window.addEventListener('storage', onStorage)
    window.addEventListener(CHANGE_EVENT, reload)
  })
  onBeforeUnmount(() => {
    window.removeEventListener('storage', onStorage)
    window.removeEventListener(CHANGE_EVENT, reload)
  })
  return { read, gone, markRead, remove, setRead }
}
