import type { ThemeColors, ThemeKey } from './theme'

// los siete que se eligen en el editor. los demas tonos salen de estos
export const picks = ['bg', 'panel', 'grass', 'btn', 'accent', 'danger', 'text'] as const
export type Pick = (typeof picks)[number]
export type Picked = Partial<Record<Pick, string>>

type RGB = [number, number, number]

const black = '#000000'
const white = '#ffffff'

function rgb(hex: string): RGB {
  return [1, 3, 5].map((at) => parseInt(hex.slice(at, at + 2), 16)) as RGB
}

function hexOf(channels: number[]): string {
  return '#' + channels.map((channel) => Math.min(255, Math.max(0, Math.round(channel))).toString(16).padStart(2, '0')).join('')
}

// un tema importado puede traer #rgb o rgb(), y el selector del navegador solo
// entiende #rrggbb
export function toHex(color: string): string {
  const value = color.trim().toLowerCase()
  if (/^#[0-9a-f]{3,4}$/.test(value)) return '#' + [...value.slice(1, 4)].map((digit) => digit + digit).join('')
  if (value.startsWith('#')) return value.slice(0, 7)
  const parts = value.match(/[0-9.]+%?/g) ?? []
  return hexOf([0, 1, 2].map((at) => (parts[at]?.endsWith('%') ? parseFloat(parts[at]) * 2.55 : Number(parts[at] ?? 0))))
}

function mix(from: string, to: string, amount: number): string {
  const target = rgb(to)
  return hexOf(rgb(from).map((channel, at) => channel + (target[at] - channel) * amount))
}

function luminance(hex: string): number {
  const [r, g, b] = rgb(hex).map((channel) => {
    const part = channel / 255
    return part <= 0.03928 ? part / 12.92 : ((part + 0.055) / 1.055) ** 2.4
  })
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}

export function contrast(one: string, other: string): number {
  const [low, high] = [luminance(toHex(one)), luminance(toHex(other))].sort((a, b) => a - b)
  return (high + 0.05) / (low + 0.05)
}

// solo recalcula lo que depende de lo elegido: sin tocar nada queda igual al
// tema de partida
export function derive(start: ThemeColors, picked: Picked): ThemeColors {
  const colors: ThemeColors = { ...start }
  const { bg, panel, grass, btn, accent, danger, text } = picked
  if (bg) {
    const edge = mix(bg, white, 0.18)
    Object.assign(colors, { bg, sidebar: mix(bg, black, 0.38), 'bevel-light': edge, 'slot-edge': edge })
  }
  if (panel) {
    const slot = mix(panel, black, 0.25)
    Object.assign(colors, { panel, 'bevel-dark': mix(panel, black, 0.5), slot, console: slot })
  }
  if (grass) colors.grass = grass
  if (btn) {
    Object.assign(colors, { btn, 'btn-light': mix(btn, white, 0.35), 'btn-dark': mix(btn, black, 0.5), 'btn-hover': mix(btn, white, 0.12), 'field-border': mix(btn, white, 0.25) })
  }
  if (accent) Object.assign(colors, { accent, 'accent-light': mix(accent, white, 0.3), 'accent-dark': mix(accent, black, 0.45) })
  if (danger) Object.assign(colors, { danger, 'danger-light': mix(danger, white, 0.3), 'danger-dark': mix(danger, black, 0.45) })
  if (text) Object.assign(colors, { text, field: contrast(text, black) < 4.5 ? white : black })
  if (text || panel) colors.muted = mix(toHex(colors.text), toHex(colors.panel), 0.3)
  return colors
}

// donde cuesta leer. las letras van con sombra negra, asi que alcanza con menos
// contraste que el de un texto cualquiera
export function hardToRead(colors: ThemeColors): ThemeKey[] {
  const hard: ThemeKey[] = (['panel', 'btn', 'accent', 'danger'] as const).filter((key) => contrast(colors.text, colors[key]) < 3)
  if (hard.length === 0 && contrast(colors.muted, colors.panel) < 4) hard.push('muted')
  return hard
}
