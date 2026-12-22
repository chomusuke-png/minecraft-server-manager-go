// el MOTD en server.properties va escapado como en Java ("\u00A7" es §, "\n" un
// salto de linea) y lleva los colores como § mas una letra

export const motdColors: Record<string, string> = {
  '0': '#000000',
  '1': '#0000aa',
  '2': '#00aa00',
  '3': '#00aaaa',
  '4': '#aa0000',
  '5': '#aa00aa',
  '6': '#ffaa00',
  '7': '#aaaaaa',
  '8': '#555555',
  '9': '#5555ff',
  a: '#55ff55',
  b: '#55ffff',
  c: '#ff5555',
  d: '#ff55ff',
  e: '#ffff55',
  f: '#ffffff',
}

export function decodeMotd(raw: string): string {
  return raw.replace(/\\(?:u([0-9a-fA-F]{4})|(.))/g, (_, hex: string | undefined, char: string) => {
    if (hex) return String.fromCharCode(parseInt(hex, 16))
    return char === 'n' ? '\n' : char === 't' ? '\t' : char === 'r' ? '' : char
  })
}

// lo que no es ASCII va como \uXXXX: las versiones viejas de Minecraft leen el
// archivo en otra codificacion y romperian los acentos y el §
export function encodeMotd(text: string): string {
  return text
    .replaceAll('\\', '\\\\')
    .replaceAll('\n', '\\n')
    .replace(/^ /, '\\ ')
    .replace(/[^\x20-\x7e]/g, (char) => `\\u${char.charCodeAt(0).toString(16).toUpperCase().padStart(4, '0')}`)
}

// en el editor los codigos se escriben con &, que esta en el teclado, y los
// colores libres como &#ff8800. en el archivo van con §, y los libres como los
// espera Paper: §x§f§f§8§8§0§0. un & suelto que se leeria como codigo va doble
const hexCode = /§x((?:§[0-9a-f]){6})/gi

export function toEditable(text: string): string {
  return text
    .replace(/&(?=[0-9a-fk-or#])/gi, '&&')
    .replace(hexCode, (_, digits: string) => `&#${digits.replaceAll('§', '').toLowerCase()}`)
    .replace(/§([0-9a-fk-or])/gi, (_, code: string) => `&${code.toLowerCase()}`)
}

export function fromEditable(text: string): string {
  return text.replace(/&&(?=[0-9a-fk-or#])|&#([0-9a-f]{6})|&([0-9a-fk-or])/gi, (match, hex?: string, code?: string) => {
    if (hex) return `§x${[...hex.toLowerCase()].map((digit) => `§${digit}`).join('')}`
    if (code) return `§${code.toLowerCase()}`
    return match.charAt(0)
  })
}

export const hasFreeColor = (text: string) => new RegExp(hexCode.source, 'i').test(text)

export interface MotdPart {
  text: string
  color?: string
  bold: boolean
  italic: boolean
  underline: boolean
  strike: boolean
  // el que cambia de letras todo el tiempo
  magic: boolean
}

// parseMotd separa el texto en partes con su formato, como lo muestra el juego:
// un color nuevo apaga la negrita y lo demas
export function parseMotd(text: string): MotdPart[] {
  const plain = { color: undefined as string | undefined, bold: false, italic: false, underline: false, strike: false, magic: false }
  const parts: MotdPart[] = []
  let format = { ...plain }
  // los colores libres se juntan en un solo codigo para leerlos igual que el resto
  const pieces = text.replace(hexCode, (_, digits: string) => `§#${digits.replaceAll('§', '')}`).split('§')
  for (const [index, piece] of pieces.entries()) {
    let content = piece
    if (index > 0) {
      const code = piece.charAt(0).toLowerCase()
      content = piece.slice(code === '#' ? 7 : 1)
      if (code === '#') format = { ...plain, color: piece.slice(0, 7) }
      else if (code in motdColors) format = { ...plain, color: motdColors[code] }
      else if (code === 'r') format = { ...plain }
      else if (code === 'l') format = { ...format, bold: true }
      else if (code === 'o') format = { ...format, italic: true }
      else if (code === 'n') format = { ...format, underline: true }
      else if (code === 'm') format = { ...format, strike: true }
      else if (code === 'k') format = { ...format, magic: true }
    }
    if (content) parts.push({ text: content, ...format })
  }
  return parts
}

// lo que ocupa cada letra en la fuente del juego, en pixeles y con su espacio.
// las que no estan miden 6
const widths: Record<string, number> = {}
for (const [width, chars] of [
  [2, "!',.:;i|¡"],
  [3, 'l`'],
  [4, ' "()*It[]{}íìîï'],
  [5, '<>fk'],
  [7, '@~'],
] as const) {
  for (const char of chars) widths[char] = width
}

// el ancho que le queda al mensaje en la lista de servidores
export const motdWidth = 271

// lineWidths mide cada linea como la dibuja el juego. la negrita suma uno por letra
export function lineWidths(text: string): number[] {
  const lines = [0]
  for (const part of parseMotd(text)) {
    for (const char of part.text) {
      if (char === '\n') lines.push(0)
      else lines[lines.length - 1] += (widths[char] ?? 6) + (part.bold ? 1 : 0)
    }
  }
  return lines
}

const trimLines = (text: string) => text.split('\n').map((line) => line.replace(/^ +/, ''))

// centerMotd centra con espacios adelante: el juego no tiene otra forma
export function centerMotd(text: string): string {
  const lines = trimLines(text)
  const measured = lineWidths(lines.join('\n'))
  return lines.map((line, index) => (line ? ' '.repeat(Math.max(0, Math.round((motdWidth - measured[index]) / 2 / widths[' ']))) + line : line)).join('\n')
}

// uncenterMotd reconoce un mensaje centrado asi, para editarlo sin los espacios
export function uncenterMotd(text: string): { text: string; centered: boolean } {
  const trimmed = trimLines(text).join('\n')
  return trimmed !== text && centerMotd(trimmed) === text ? { text: trimmed, centered: true } : { text, centered: false }
}
