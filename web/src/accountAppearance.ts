import { api } from './api'
import { appearanceKept, localAppearance, replaceLocalAppearance } from './appearanceStore'
import { applyShade } from './backdrop'
import { applyFont } from './font'
import { editingTheme, repaint } from './rotation'
import { maxCustomThemes } from './theme'

const localOnlyKey = 'msm.appearanceLocal'
// de quien es lo guardado en este navegador, que puede usarlo mas de una persona
const ownerKey = 'msm.appearanceOwner'
const saveDelay = 1000

export function onlyHere(): boolean {
  return localStorage.getItem(localOnlyKey) === '1'
}

const themesKey = 'msm.customThemes'

function withLocalThemes(ofAccount: string | undefined): string | null {
  try {
    const known: { id?: string }[] = JSON.parse(ofAccount ?? '[]')
    const local: { id?: string }[] = JSON.parse(localStorage.getItem(themesKey) ?? '[]')
    const added = local.filter(({ id }) => !known.some((theme) => theme.id === id)).slice(0, maxCustomThemes - known.length)
    return added.length > 0 ? JSON.stringify([...known, ...added]) : null
  } catch {
    return null
  }
}

let sync: (() => Promise<void>) | null = null
let flush: (() => Promise<void>) | null = null

// antes de cerrar la sesion, que despues ya no deja guardar
export async function flushAppearance() {
  await flush?.()
}

export function setOnlyHere(only: boolean) {
  if (only) localStorage.setItem(localOnlyKey, '1')
  else localStorage.removeItem(localOnlyKey)
  void sync?.()
}

// syncAppearance mantiene la apariencia de este navegador igual a la de la
// cuenta. lo ultimo que se cambia es lo que queda
export function syncAppearance(username: string): () => void {
  let timer = 0
  // cambia con cada cambio hecho aca: una respuesta pedida antes ya no sirve
  let version = 0
  let unsaved = false
  let stopped = false

  async function push(leaving = false) {
    clearTimeout(timer)
    if (stopped || onlyHere() || !unsaved) return
    const sent = version
    try {
      await api.saveAppearance(localAppearance(), leaving)
      localStorage.setItem(ownerKey, username)
      if (sent === version) unsaved = false
    } catch {
      // se vuelve a intentar con el proximo cambio, o al volver a la pestaña
    }
  }

  async function pull() {
    if (stopped || onlyHere() || editingTheme()) return
    if (unsaved) return push()
    const asked = version
    const found = await api.appearance().catch(() => undefined)
    if (stopped || found === undefined || asked !== version || editingTheme() || onlyHere()) return

    const owner = localStorage.getItem(ownerKey)
    if (found.values === null && (owner === null || owner === username)) {
      // la primera vez, la cuenta parte con lo que ya habia aca
      unsaved = Object.keys(localAppearance()).length > 0
      return push()
    }
    const values = { ...found.values }
    // este navegador se usaba desde antes: sus temas propios se suman a los de la
    // cuenta en vez de perderse
    const merged = owner === null ? withLocalThemes(values[themesKey]) : null
    if (merged !== null) values[themesKey] = merged
    localStorage.setItem(ownerKey, username)
    if (replaceLocalAppearance(values)) {
      applyFont()
      applyShade()
      repaint()
    }
    if (merged !== null) {
      unsaved = true
      await push()
    }
  }

  const onKept = () => {
    version++
    if (onlyHere()) return
    unsaved = true
    clearTimeout(timer)
    timer = window.setTimeout(() => void push(), saveDelay)
  }
  const onVisibility = () => {
    if (document.visibilityState === 'hidden') void push(true)
    else void pull()
  }

  // otra pestaña del mismo navegador. del tema se encarga rotation.ts
  const onStorage = (event: StorageEvent) => {
    if (editingTheme() || !['msm.font', 'msm.consoleFont', 'msm.backdrop', 'msm.backdropShade', 'msm.customThemes'].includes(event.key ?? '')) return
    applyFont()
    applyShade()
    repaint()
  }

  sync = pull
  flush = push
  window.addEventListener(appearanceKept, onKept)
  window.addEventListener('storage', onStorage)
  document.addEventListener('visibilitychange', onVisibility)
  void pull()
  return () => {
    clearTimeout(timer)
    stopped = true
    sync = flush = null
    window.removeEventListener(appearanceKept, onKept)
    window.removeEventListener('storage', onStorage)
    document.removeEventListener('visibilitychange', onVisibility)
  }
}
