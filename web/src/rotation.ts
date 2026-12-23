import { applyBackdrop } from './backdrop'
import {
  allThemes,
  applyTheme,
  chosenThemeId,
  currentThemeId,
  favoriteThemes,
  paintTheme,
  randomTheme,
  rememberShown,
  shownTheme,
  storageKeys,
  themeKeys,
} from './theme'

// el tema aleatorio: cada tanto pasa a otro con un fundido. cual se ve y desde
// cuando se guarda, asi recargar no lo cambia y todas las pestañas van juntas

const fadeMs = 1500
export const minSeconds = 10
export const maxSeconds = 24 * 60 * 60
const defaultSeconds = 5 * 60

// avisa a la pagina de Ajustes que cambio el tema
export const themeChanged = 'msm:theme'

export function rotationSeconds(): number {
  const saved = Number(localStorage.getItem(storageKeys.every))
  return saved >= minSeconds && saved <= maxSeconds ? saved : defaultSeconds
}

// setRotationSeconds empieza a contar de nuevo con el tiempo elegido
export function setRotationSeconds(seconds: number) {
  localStorage.setItem(storageKeys.every, String(seconds))
  rememberShown(currentThemeId())
  schedule()
}

// rotationPool son los temas entre los que se rota: los favoritos o, si no hay,
// todos
export function rotationPool(): string[] {
  const favorites = favoriteThemes()
  return favorites.length > 0 ? favorites : allThemes().map((theme) => theme.id)
}

// chooseTheme aplica el que se eligio en Ajustes. el aleatorio cambia enseguida,
// para que se note
export function chooseTheme(id: string) {
  if (id === randomTheme) {
    // el que se esta viendo, antes de que currentThemeId pase a mirar el guardado
    const seen = currentThemeId()
    localStorage.setItem(storageKeys.current, randomTheme)
    rotate(seen)
  } else {
    applyTheme(id)
    applyBackdrop()
  }
  schedule()
  window.dispatchEvent(new Event(themeChanged))
}

function rotate(seen: string) {
  const others = rotationPool().filter((id) => id !== seen)
  const next = others.length > 0 ? others[Math.floor(Math.random() * others.length)] : seen
  rememberShown(next)
  fadeTo(next)
}

let painted = currentThemeId()
let settling = 0

function fadeTo(id: string) {
  const root = document.documentElement.style
  clearTimeout(settling)
  if (id !== painted && !window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
    root.transition = themeKeys.map((key) => `--${key} ${fadeMs}ms linear`).join(', ')
    // sin la transicion puesta, elegir otro tema a mano vuelve a ser inmediato
    settling = window.setTimeout(() => root.removeProperty('transition'), fadeMs + 100)
    paintTheme(id)
    applyBackdrop(fadeMs)
  } else {
    root.removeProperty('transition')
    paintTheme(id)
    applyBackdrop()
  }
  painted = id
}

let timer = 0

function schedule() {
  clearTimeout(timer)
  painted = currentThemeId()
  if (chosenThemeId() !== randomTheme) return
  const due = (shownTheme()?.at ?? 0) + rotationSeconds() * 1000
  // una hora del equipo cambiada para atras no puede dejarlo esperando de mas
  const wait = Math.min(due - Date.now(), rotationSeconds() * 1000)
  timer = window.setTimeout(tick, Math.max(0, wait))
}

function tick() {
  // otra pestaña pudo haberlo cambiado recien
  const due = (shownTheme()?.at ?? 0) + rotationSeconds() * 1000
  if (chosenThemeId() === randomTheme && Date.now() >= due) {
    rotate(currentThemeId())
    window.dispatchEvent(new Event(themeChanged))
  }
  schedule()
}

// solo avisa de los cambios hechos en otras pestañas. se lee lo guardado y no lo
// que trae el evento: si dos cambian a la vez, quedan las dos con lo ultimo
window.addEventListener('storage', (event) => {
  const key = event.key as (typeof storageKeys)[keyof typeof storageKeys] | null
  if (key !== null && !Object.values(storageKeys).includes(key)) return
  const id = currentThemeId()
  if (id !== painted) fadeTo(id)
  schedule()
  window.dispatchEvent(new Event(themeChanged))
})

// la primera vez, o si borraron el que se mostraba, empieza en cualquiera
if (chosenThemeId() === randomTheme && shownTheme()?.id !== currentThemeId()) {
  const pool = rotationPool()
  rememberShown(pool[Math.floor(Math.random() * pool.length)])
  paintTheme(currentThemeId())
  applyBackdrop()
}
schedule()
