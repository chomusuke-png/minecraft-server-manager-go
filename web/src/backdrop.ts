import { currentThemeId } from './theme'

// el fondo del panel: un bloque de Minecraft repetido y oscurecido, como en los
// menus del juego. la eleccion se guarda en el navegador, igual que el tema

export type Backdrop = 'auto' | 'none' | (string & {})

const backdropKey = 'msm.backdrop'

// el bloque que combina con cada tema incluido. los importados no llevan
// ninguno: su color de fondo lo eligio quien lo hizo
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
  return backdrop === 'auto' ? themeBlocks[currentThemeId()] : backdrop
}

let latest = 0

let settling = 0

// show cambia el fondo. con fadeMs lo nuevo aparece de a poco en la capa de
// arriba, y recien al final pasa a la de abajo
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
  const block = blockFor(currentBackdrop())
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
  localStorage.setItem(backdropKey, backdrop)
  applyBackdrop()
}

applyBackdrop()
