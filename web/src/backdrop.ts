import { keep } from './appearanceStore'
import { currentThemeId, findTheme, type Theme } from './theme'

export type Backdrop = 'auto' | 'none' | (string & {})

const backdropKey = 'msm.backdrop'

// los propios traen el suyo, y si no lo traen queda su color de fondo
const themeBlocks: Record<string, string> = {
  dirt: 'dirt',
  slate: 'deepslate_tiles',
  cherry: 'cherry_planks',
  ocean: 'dark_prismarine',
  crimson: 'netherrack',
  amethyst: 'amethyst_block',
}

export function currentBackdrop(): Backdrop {
  return localStorage.getItem(backdropKey) ?? 'auto'
}

export function textureURL(block: string): string {
  return `/api/textures/${encodeURIComponent(block)}`
}

function blockFor(backdrop: Backdrop): string | undefined {
  if (backdrop === 'none') return undefined
  return backdrop === 'auto' ? blockOf(findTheme(currentThemeId())) : backdrop
}

export function blockOf(theme: Theme): string | undefined {
  return theme.block ?? themeBlocks[theme.id]
}

// el del tema que se esta editando, que todavia no existe. manda sobre el que
// se haya elegido para todos
let previewed: Backdrop | null = null

export function previewBlock(block: Backdrop | null) {
  previewed = block
  applyBackdrop()
}

const shadeKey = 'msm.backdropShade'
export const minShade = 20
export const maxShade = 90
const defaultShade = 62

export function shade(): number {
  const saved = Number(localStorage.getItem(shadeKey) ?? defaultShade)
  return saved >= minShade && saved <= maxShade ? saved : defaultShade
}

export function setShade(percent: number) {
  keep(shadeKey, String(percent))
  applyShade(percent)
}

export function applyShade(percent = shade()) {
  const black = `rgba(0, 0, 0, ${percent / 100})`
  document.documentElement.style.setProperty('--backdrop-shade', `linear-gradient(${black}, ${black})`)
}

let latest = 0

let settling = 0

function show(value: string, fadeMs: number) {
  const root = document.documentElement
  clearTimeout(settling)
  const settle = () => {
    if (value) root.style.setProperty('--backdrop', value)
    else root.style.removeProperty('--backdrop')
    root.classList.remove('backdrop-fade')
  }
  if (fadeMs === 0 || root.style.getPropertyValue('--backdrop') === value) {
    settle()
    return
  }
  root.style.setProperty('--backdrop-next', value ? `var(--backdrop-shade), ${value}` : 'none')
  root.classList.add('backdrop-fade')
  settling = window.setTimeout(settle, fadeMs)
}

// la imagen se carga antes de ponerla: si las texturas no estan descargadas
// queda el color liso del tema
export function applyBackdrop(fadeMs = 0) {
  const turn = ++latest
  const block = blockFor(previewed ?? currentBackdrop())
  if (!block) {
    show('', fadeMs)
    return
  }
  const url = textureURL(block)
  const image = new Image()
  // si mientras cargaba se eligio otro, manda el ultimo
  image.onload = () => {
    if (turn === latest) show(`url("${url}")`, fadeMs)
  }
  image.onerror = () => {
    if (turn === latest) show('', fadeMs)
  }
  image.src = url
}

export function chooseBackdrop(backdrop: Backdrop) {
  keep(backdropKey, backdrop)
  applyBackdrop()
}

applyShade()
applyBackdrop()
