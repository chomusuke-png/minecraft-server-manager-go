import type { CSSProperties } from 'react'

// los plugins pintan sus mensajes con codigos de terminal (ESC [33;1m). se
// muestran con los colores de Minecraft; el negro y el azul oscuro van mas
// claros, que sobre el fondo de la consola no se leen
const normal = ['#555555', '#aa0000', '#00aa00', '#ffaa00', '#5555ff', '#aa00aa', '#00aaaa', '#aaaaaa']
const bright = ['#777777', '#ff5555', '#55ff55', '#ffff55', '#7777ff', '#ff55ff', '#55ffff', '#ffffff']

// CSI, OSC y las secuencias de dos caracteres
// eslint-disable-next-line no-control-regex
const sequence = /\x1b(?:\[([0-?]*)[ -/]*([@-~])|\][^\x07\x1b]*(?:\x07|\x1b\\)|.)/g

export interface AnsiPiece {
  text: string
  style?: CSSProperties
}

interface State {
  // un numero es uno de los 8 colores, que cambian con el brillo
  color?: number | string
  strong?: boolean
  dim?: boolean
  italic?: boolean
  underline?: boolean
  strike?: boolean
}

const hex = (...parts: number[]) => '#' + parts.map((part) => Math.min(255, part || 0).toString(16).padStart(2, '0')).join('')

// la paleta de 256: 16 fijos, un cubo de 6x6x6 y una escala de grises
function indexed(index: number): string {
  if (index < 8) return normal[index]
  if (index < 16) return bright[index - 8]
  if (index >= 232) return hex(...Array<number>(3).fill(8 + (index - 232) * 10))
  const level = (value: number) => (value === 0 ? 0 : 55 + value * 40)
  const cube = index - 16
  return hex(level(Math.floor(cube / 36)), level(Math.floor(cube / 6) % 6), level(cube % 6))
}

function apply(state: State, codes: number[]): State {
  let next = { ...state }
  for (let i = 0; i < codes.length; i++) {
    const code = codes[i]
    if (code === 0) next = {}
    else if (code === 1) next.strong = true
    else if (code === 2) next.dim = true
    else if (code === 3) next.italic = true
    else if (code === 4) next.underline = true
    else if (code === 9) next.strike = true
    else if (code === 22) next.strong = next.dim = false
    else if (code === 23) next.italic = false
    else if (code === 24) next.underline = false
    else if (code === 29) next.strike = false
    else if (code >= 30 && code <= 37) next.color = code - 30
    else if (code >= 90 && code <= 97) next.color = bright[code - 90]
    else if (code === 39) next.color = undefined
    else if (code === 38 || code === 48) {
      // el 48 es del fondo, que no se pinta, pero trae los mismos datos
      const size = codes[i + 1] === 2 ? 4 : 2
      const color = size === 4 ? hex(...codes.slice(i + 2, i + 5)) : indexed(codes[i + 2] ?? 0)
      if (code === 38) next.color = color
      i += size
    }
  }
  return next
}

function styleOf(state: State): CSSProperties | undefined {
  const style: CSSProperties = {}
  if (typeof state.color === 'number') style.color = (state.strong ? bright : normal)[state.color]
  else if (state.color) style.color = state.color
  else if (state.strong) style.fontWeight = 700
  if (state.dim) style.opacity = 0.7
  if (state.italic) style.fontStyle = 'italic'
  const lines = [state.underline && 'underline', state.strike && 'line-through'].filter(Boolean)
  if (lines.length > 0) style.textDecoration = lines.join(' ')
  return Object.keys(style).length > 0 ? style : undefined
}

// parseAnsi separa una linea en trozos con su estilo. lo que no es de color se
// descarta
export function parseAnsi(text: string): AnsiPiece[] {
  const pieces: AnsiPiece[] = []
  let state: State = {}
  let from = 0
  const push = (to: number) => {
    if (to > from) pieces.push({ text: text.slice(from, to), style: styleOf(state) })
  }
  for (const match of text.matchAll(sequence)) {
    push(match.index)
    from = match.index + match[0].length
    if (match[2] === 'm') state = apply(state, match[1].split(/[;:]/).map(Number))
  }
  push(text.length)
  return pieces
}
