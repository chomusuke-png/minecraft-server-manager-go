// temas de color del panel: cada tema es un juego de variables CSS que se
// aplican sobre :root. se guardan en el navegador, no en config.json

export const themeKeys = [
  'bg',
  'sidebar',
  'panel',
  'bevel-light',
  'bevel-dark',
  'slot',
  'slot-edge',
  'console',
  'text',
  'muted',
  'grass',
  'btn',
  'btn-light',
  'btn-dark',
  'btn-hover',
  'accent',
  'accent-light',
  'accent-dark',
  'danger',
  'danger-light',
  'danger-dark',
  'field',
  'field-border',
  'alert-error',
  'alert-info',
  'alert-ok',
  'alert-warn',
  'green',
  'yellow',
  'aqua',
  'gold',
  'red',
  'magenta',
] as const

export type ThemeKey = (typeof themeKeys)[number]
export type ThemeColors = Record<ThemeKey, string>

export interface Theme {
  id: string
  // los temas incluidos se traducen por id; los importados traen su nombre
  name?: string
  colors: ThemeColors
}

// colores de estado y del chat de minecraft, iguales en todos los temas incluidos
const chat = {
  green: '#55ff55',
  yellow: '#ffff55',
  aqua: '#55ffff',
  gold: '#ffaa00',
  red: '#ff5555',
  magenta: '#ff55ff',
}

const actions = {
  accent: '#3c8527',
  'accent-light': '#6cc24a',
  'accent-dark': '#1f4d12',
  danger: '#a12722',
  'danger-light': '#d65a4f',
  'danger-dark': '#5a1310',
}

export const builtinThemes: Theme[] = [
  {
    id: 'dirt',
    colors: {
      bg: '#3b2b20',
      sidebar: '#231912',
      panel: '#17120e',
      'bevel-light': '#5c4636',
      'bevel-dark': '#0b0806',
      slot: '#120d0a',
      'slot-edge': '#5c4636',
      console: '#120d0a',
      text: '#ffffff',
      muted: '#bfb3a6',
      grass: '#5d9c33',
      btn: '#7a6a5c',
      'btn-light': '#a8978a',
      'btn-dark': '#3f342b',
      'btn-hover': '#8f7e6f',
      field: '#000000',
      'field-border': '#a0958a',
      'alert-error': '#3a1410',
      'alert-info': '#162433',
      'alert-ok': '#16301a',
      'alert-warn': '#3d2e10',
      ...actions,
      ...chat,
    },
  },
  {
    id: 'slate',
    colors: {
      bg: '#2c2c31',
      sidebar: '#1b1b1f',
      panel: '#131316',
      'bevel-light': '#4b4b52',
      'bevel-dark': '#0a0a0b',
      slot: '#0f0f12',
      'slot-edge': '#5a5a5e',
      console: '#0f0f12',
      text: '#ffffff',
      muted: '#b4b4b4',
      grass: '#5d9c33',
      btn: '#6f6f6f',
      'btn-light': '#a9a9a9',
      'btn-dark': '#3d3d3d',
      'btn-hover': '#808088',
      field: '#000000',
      'field-border': '#a0a0a0',
      'alert-error': '#3a1212',
      'alert-info': '#13233a',
      'alert-ok': '#13301a',
      'alert-warn': '#3a3110',
      ...actions,
      ...chat,
    },
  },
  {
    id: 'cherry',
    colors: {
      bg: '#4a2a30',
      sidebar: '#2b181c',
      panel: '#1b1013',
      'bevel-light': '#6a3f49',
      'bevel-dark': '#0c0607',
      slot: '#130a0c',
      'slot-edge': '#6a3f49',
      console: '#130a0c',
      text: '#ffffff',
      muted: '#c4b0b5',
      grass: '#e58fae',
      btn: '#7a5f65',
      'btn-light': '#a88a90',
      'btn-dark': '#42303a',
      'btn-hover': '#8e6f76',
      field: '#000000',
      'field-border': '#a89096',
      'alert-error': '#3d1418',
      'alert-info': '#1e2238',
      'alert-ok': '#18301f',
      'alert-warn': '#3d2a14',
      ...actions,
      ...chat,
    },
  },
  {
    id: 'ocean',
    colors: {
      bg: '#17323f',
      sidebar: '#0e2029',
      panel: '#0b171e',
      'bevel-light': '#315a6b',
      'bevel-dark': '#04090c',
      slot: '#081217',
      'slot-edge': '#315a6b',
      console: '#081217',
      text: '#ffffff',
      muted: '#a9c1cb',
      grass: '#3fa89b',
      btn: '#4a6d7b',
      'btn-light': '#7fa3b1',
      'btn-dark': '#233b46',
      'btn-hover': '#557989',
      field: '#000000',
      'field-border': '#86a3af',
      'alert-error': '#3a1418',
      'alert-info': '#0f2b45',
      'alert-ok': '#0f3324',
      'alert-warn': '#383012',
      ...actions,
      ...chat,
    },
  },
  {
    id: 'crimson',
    colors: {
      bg: '#42141d',
      sidebar: '#260a10',
      panel: '#19080c',
      'bevel-light': '#6e2635',
      'bevel-dark': '#0b0305',
      slot: '#120508',
      'slot-edge': '#6e2635',
      console: '#120508',
      text: '#ffffff',
      muted: '#cbacb2',
      grass: '#b8283d',
      btn: '#76465a',
      'btn-light': '#a87588',
      'btn-dark': '#3d2230',
      'btn-hover': '#8b566c',
      field: '#000000',
      'field-border': '#ab8b94',
      'alert-error': '#4a1010',
      'alert-info': '#1c2140',
      'alert-ok': '#16301c',
      'alert-warn': '#42290f',
      ...actions,
      ...chat,
    },
  },
  {
    id: 'amethyst',
    colors: {
      bg: '#35234f',
      sidebar: '#1f1430',
      panel: '#150e21',
      'bevel-light': '#5a4080',
      'bevel-dark': '#09050f',
      slot: '#100a19',
      'slot-edge': '#5a4080',
      console: '#100a19',
      text: '#ffffff',
      muted: '#bdb1cc',
      grass: '#a678e0',
      btn: '#695a80',
      'btn-light': '#9a89b4',
      'btn-dark': '#352a47',
      'btn-hover': '#7b6a95',
      field: '#000000',
      'field-border': '#9d8fb3',
      'alert-error': '#3f121c',
      'alert-info': '#182347',
      'alert-ok': '#143020',
      'alert-warn': '#3d2c12',
      ...actions,
      ...chat,
    },
  },
]

// la base de un tema importado que no dice cual, y lo que se ve si no hay otro
export const defaultThemeId = 'dirt'

// lo que se guarda en el navegador
export const storageKeys = {
  // el elegido, o randomTheme
  current: 'msm.theme',
  favorites: 'msm.themeFavorites',
  // cada cuantos segundos rota el aleatorio
  every: 'msm.themeEvery',
  // el que muestra ahora el aleatorio, y desde cuando
  shown: 'msm.themeShown',
} as const

// randomTheme no es un tema: va mostrando los demas. la rotacion esta en
// rotation.ts
export const randomTheme = 'random'

const currentKey = storageKeys.current
const customKey = 'msm.customThemes'
const maxCustomThemes = 20
const maxNameLength = 40
export const maxThemeFileBytes = 64 * 1024

// solo colores: asi un tema importado no puede meter otro CSS por una variable
const colorPattern = /^(#(?:[0-9a-f]{3,4}|[0-9a-f]{6}|[0-9a-f]{8})|rgba?\(\s*[0-9.%\s,/]+\))$/i

export function isColor(value: unknown): value is string {
  return typeof value === 'string' && colorPattern.test(value.trim())
}

export function customThemes(): Theme[] {
  try {
    const parsed: unknown = JSON.parse(localStorage.getItem(customKey) ?? '[]')
    if (!Array.isArray(parsed)) return []
    // lo guardado tambien se valida, por si alguien lo edito a mano
    return parsed.flatMap((entry) => {
      try {
        const theme = parseTheme(entry)
        return typeof entry?.id === 'string' && entry.id.startsWith('custom:') ? [{ ...theme, id: entry.id }] : []
      } catch {
        return []
      }
    })
  } catch {
    return []
  }
}

export function allThemes(): Theme[] {
  return [...builtinThemes, ...customThemes()]
}

const exists = (id: unknown) => allThemes().some((theme) => theme.id === id)

// chosenThemeId es lo que se eligio en Ajustes: un tema, o randomTheme. sin
// elegir nada tambien es el aleatorio
export function chosenThemeId(): string {
  const saved = localStorage.getItem(currentKey)
  return exists(saved) ? saved! : randomTheme
}

// currentThemeId es el tema que se ve
export function currentThemeId(): string {
  const chosen = chosenThemeId()
  if (chosen !== randomTheme) return chosen
  const shown = shownTheme()
  return shown && exists(shown.id) ? shown.id : defaultThemeId
}

export function shownTheme(): { id: string; at: number } | null {
  try {
    const parsed = JSON.parse(localStorage.getItem(storageKeys.shown) ?? 'null')
    return typeof parsed?.id === 'string' && typeof parsed?.at === 'number' ? parsed : null
  } catch {
    return null
  }
}

export function rememberShown(id: string) {
  localStorage.setItem(storageKeys.shown, JSON.stringify({ id, at: Date.now() }))
}

export function favoriteThemes(): string[] {
  try {
    const parsed: unknown = JSON.parse(localStorage.getItem(storageKeys.favorites) ?? '[]')
    return Array.isArray(parsed) ? parsed.filter(exists) : []
  } catch {
    return []
  }
}

export function toggleFavorite(id: string) {
  const favorites = favoriteThemes()
  const next = favorites.includes(id) ? favorites.filter((item) => item !== id) : [...favorites, id]
  localStorage.setItem(storageKeys.favorites, JSON.stringify(next))
}

export function findTheme(id: string): Theme {
  return allThemes().find((theme) => theme.id === id) ?? builtinThemes[0]
}

export function applyTheme(id: string) {
  paintTheme(id)
  localStorage.setItem(currentKey, findTheme(id).id)
}

// paintTheme pone los colores sin cambiar lo que se eligio
export function paintTheme(id: string) {
  const theme = findTheme(id)
  const root = document.documentElement.style
  for (const key of themeKeys) root.setProperty(`--${key}`, theme.colors[key])
}

export type ThemeErrorCode = 'invalidJson' | 'unknownKey' | 'invalidColor' | 'unknownBase' | 'tooMany' | 'tooBig'

export class ThemeError extends Error {
  code: ThemeErrorCode
  key: string

  constructor(code: ThemeErrorCode, key = '') {
    super(code)
    this.code = code
    this.key = key
  }
}

// un tema importado es {"name": "...", "base": "dirt", "colors": {...}}: los
// colores que falten salen del tema base (dirt si no se indica)
export function parseTheme(input: unknown): Theme {
  if (typeof input !== 'object' || input === null || Array.isArray(input)) throw new ThemeError('invalidJson')
  const data = input as { name?: unknown; base?: unknown; colors?: unknown }
  const baseId = data.base === undefined ? defaultThemeId : data.base
  const base = builtinThemes.find((theme) => theme.id === baseId)
  if (!base) throw new ThemeError('unknownBase', String(baseId))
  const colors = data.colors ?? {}
  if (typeof colors !== 'object' || colors === null || Array.isArray(colors)) throw new ThemeError('invalidJson')
  const result = { ...base.colors }
  for (const [key, value] of Object.entries(colors)) {
    if (!(themeKeys as readonly string[]).includes(key)) throw new ThemeError('unknownKey', key)
    if (!isColor(value)) throw new ThemeError('invalidColor', key)
    result[key as ThemeKey] = value.trim()
  }
  const name = typeof data.name === 'string' && data.name.trim() ? data.name.trim().slice(0, maxNameLength) : undefined
  return { id: '', name, colors: result }
}

export function importTheme(text: string, fallbackName: string): Theme {
  if (text.length > maxThemeFileBytes) throw new ThemeError('tooBig')
  let parsed: unknown
  try {
    parsed = JSON.parse(text)
  } catch {
    throw new ThemeError('invalidJson')
  }
  const existing = customThemes()
  if (existing.length >= maxCustomThemes) throw new ThemeError('tooMany')
  const theme = parseTheme(parsed)
  const saved: Theme = {
    ...theme,
    id: `custom:${Date.now().toString(36)}${Math.random().toString(36).slice(2, 6)}`,
    name: theme.name ?? fallbackName.slice(0, maxNameLength),
  }
  localStorage.setItem(customKey, JSON.stringify([...existing, saved]))
  return saved
}

export function deleteTheme(id: string) {
  localStorage.setItem(customKey, JSON.stringify(customThemes().filter((theme) => theme.id !== id)))
}

// el JSON que se descarga sirve de plantilla para hacer un tema propio
export function exportTheme(theme: Theme, name: string): string {
  return JSON.stringify({ name, colors: theme.colors }, null, 2) + '\n'
}

// declararlas como colores deja pasar de una a otra con una transicion. un
// navegador que no lo soporte cambia de golpe
for (const key of themeKeys) {
  try {
    CSS.registerProperty({ name: `--${key}`, syntax: '<color>', inherits: true, initialValue: 'transparent' })
  } catch {
    break
  }
}

paintTheme(currentThemeId())
