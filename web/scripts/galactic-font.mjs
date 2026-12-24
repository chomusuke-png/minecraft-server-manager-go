// dibuja el alfabeto de la mesa de encantamientos y lo guarda como fuente:
// node scripts/galactic-font.mjs
import { writeFileSync } from 'node:fs'

const letters = {
  a: ['..XX.', '.X..X', '.X...', '.X...', '.X...', '.X...', 'XX...'],
  b: ['..X..', '..X..', '..X..', '..X..', '..XX.', '...XX', 'XXXXX'],
  c: ['.X...', '.....', '.XX..', '..X..', '..X..', '..X..', '..X..'],
  d: ['XXXXX', '.....', '.....', 'XX...', '.XX..', '..XX.', '...XX'],
  e: ['X...X', 'X....', 'X....', 'X....', 'X....', 'X....', 'XXXXX'],
  f: ['.....', 'XXXXX', '.....', '.....', '.....', 'X.X.X', '.....'],
  g: ['...X.', '...X.', '...X.', '.XXX.', '...X.', '...X.', '...X.'],
  h: ['XXXXX', '.....', '.....', 'XXXXX', '..X..', '..X..', '..X..'],
  i: ['..X..', '..X..', '..X..', '.....', '..X..', '..X..', '..X..'],
  j: ['..X..', '..X..', '.....', '..X..', '.....', '..X..', '..X..'],
  k: ['..X..', '..X..', '..X..', 'X.X.X', '..X..', '..X..', '..X..'],
  l: ['.X...', '.X.X.', '.X...', '.X...', '.X...', '.X.X.', '.X...'],
  m: ['X...X', '....X', '....X', '....X', '....X', '....X', 'XXXXX'],
  n: ['X...X', 'X...X', 'X...X', '....X', '...X.', '..X..', '.X...'],
  o: ['XXXX.', '....X', '....X', '....X', '...X.', '..X..', '.X...'],
  p: ['.X.X.', '...X.', '.X.X.', '.X.X.', '.X.X.', '.X...', '.X.X.'],
  q: ['..X..', '.....', 'XXXXX', '....X', '....X', '....X', 'XXXXX'],
  r: ['.....', '.X.X.', '.....', '.....', '.....', '.X.X.', '.....'],
  s: ['.X...', '.X...', '.X...', '.XX..', '..X..', '..X..', '..X..'],
  t: ['XXXXX', '....X', '....X', '....X', '....X', '.....', '....X'],
  u: ['.....', '.X.X.', '.....', '.....', '.....', 'XXXXX', '.....'],
  v: ['..X..', '..X..', '..X..', 'XXXXX', '.....', '.....', 'XXXXX'],
  w: ['.....', '..X..', '.....', '.....', '.....', 'X...X', '.....'],
  x: ['X...X', '....X', '...X.', '...X.', '..X..', '..X..', '.X...'],
  y: ['.X.X.', '.X.X.', '.X.X.', '.X.X.', '.X.X.', '.X.X.', '.X.X.'],
  z: ['.XXX.', 'X...X', 'X...X', 'X...X', 'X...X', 'X...X', 'X...X'],
}
const accented = { a: 'áàâä', e: 'éèêë', i: 'íìîï', o: 'óòôö', u: 'úùûü', n: 'ñ', c: 'ç' }

// las medidas de Monocraft, para que cambiar de una a otra no mueva nada
const unitsPerEm = 1080
const pixel = 120
const advance = 720
const ascent = 1200
const descent = -240
const lineGap = 97

const u16 = (...values) => values.flatMap((value) => [(value >> 8) & 255, value & 255])
const u32 = (...values) => values.flatMap((value) => [(value >>> 24) & 255, (value >>> 16) & 255, (value >>> 8) & 255, value & 255])

// cada tramo seguido de una fila es un rectangulo
function glyph(rows) {
  const boxes = rows.flatMap((row, y) => [...row.matchAll(/X+/g)].map((run) => ({ x: run.index * pixel, width: run[0].length * pixel, y: (rows.length - 1 - y) * pixel })))
  const points = boxes.flatMap(({ x, width, y }) => [
    [x, y],
    [x, y + pixel],
    [x + width, y + pixel],
    [x + width, y],
  ])
  const xs = points.map(([x]) => x)
  const ys = points.map(([, y]) => y)
  const deltas = (values) => values.flatMap((value, at) => u16(value - (values[at - 1] ?? 0)))
  const box = [Math.min(...xs), Math.min(...ys), Math.max(...xs), Math.max(...ys)]
  const data = [...u16(boxes.length, ...box), ...boxes.flatMap((_, at) => u16(at * 4 + 3)), ...u16(0), ...points.map(() => 1), ...deltas(xs), ...deltas(ys)]
  while (data.length % 4) data.push(0)
  return { data, left: box[0], points: points.length, contours: boxes.length }
}

const names = Object.keys(letters)
const missing = glyph(['XXXXX', 'X...X', 'X...X', 'X...X', 'X...X', 'X...X', 'XXXXX'])
const glyphs = [missing, ...names.map((name) => glyph(letters[name]))]

const codes = names
  .flatMap((name, at) => [...name, ...(accented[name] ?? '')].flatMap((char) => [char, char.toUpperCase()]).map((char) => [char.codePointAt(0), at + 1]))
  .sort(([a], [b]) => a - b)

const offsets = glyphs.reduce((list, { data }) => [...list, list.at(-1) + data.length], [0])

function cmap() {
  const segments = [...codes.map(([code, id]) => [code, (id - code) & 0xffff]), [0xffff, 1]]
  const count = segments.length
  const log = Math.floor(Math.log2(count))
  const ends = segments.map(([code]) => code)
  const body = [...u16(count * 2, 2 ** (log + 1), log, count * 2 - 2 ** (log + 1)), ...u16(...ends), ...u16(0), ...u16(...ends), ...u16(...segments.map(([, delta]) => delta)), ...u16(...segments.map(() => 0))]
  return [...u16(0, 1, 3, 1), ...u32(12), ...u16(4, body.length + 6, 0), ...body]
}

function nameTable() {
  const entries = [
    [1, 'Galactic'],
    [2, 'Regular'],
    [4, 'Galactic'],
    [6, 'Galactic'],
  ]
  const texts = entries.map(([, text]) => [...text].flatMap((char) => u16(char.charCodeAt(0))))
  let at = 0
  const records = entries.flatMap(([id], index) => {
    const record = u16(3, 1, 0x409, id, texts[index].length, at)
    at += texts[index].length
    return record
  })
  return [...u16(0, entries.length, 6 + entries.length * 12), ...records, ...texts.flat()]
}

const last = codes.at(-1)[0]
const tables = {
  'OS/2': [...u16(4, advance, 400, 5, 0, 540, 540, 0, 135, 540, 540, 0, 480, 54, 324, 0), ...Array(10).fill(0), ...u32(1, 0, 0, 0), ...[32, 32, 32, 32], ...u16(0xc0, codes[0][0], last, 960, -120, lineGap, ascent, -descent), ...u32(1, 0), ...u16(840, 840, 0, 32, 1)],
  cmap: cmap(),
  glyf: glyphs.flatMap(({ data }) => data),
  head: [...u32(0x10000, 0x10000, 0, 0x5f0f3cf5), ...u16(0b1011, unitsPerEm), ...Array(16).fill(0), ...u16(0, 0, 600, 840, 0, 9, 2, 1, 0)],
  hhea: [...u32(0x10000), ...u16(ascent, descent, lineGap, advance, 0, 0, 600, 1, 0, 0, 0, 0, 0, 0, 0, glyphs.length)],
  hmtx: glyphs.flatMap(({ left }) => u16(advance, left)),
  loca: offsets.flatMap((offset) => u32(offset)),
  maxp: [...u32(0x10000), ...u16(glyphs.length, Math.max(...glyphs.map(({ points }) => points)), Math.max(...glyphs.map(({ contours }) => contours)), 0, 0, 2, 0, 0, 0, 0, 0, 0, 0, 0)],
  name: nameTable(),
  post: [...u32(0x30000, 0), ...u16(-108, 54), ...u32(1, 0, 0, 0, 0)],
}

function checksum(bytes) {
  let sum = 0
  for (let at = 0; at < bytes.length; at += 4) sum = (sum + (((bytes[at] << 24) | ((bytes[at + 1] ?? 0) << 16) | ((bytes[at + 2] ?? 0) << 8) | (bytes[at + 3] ?? 0)) >>> 0)) >>> 0
  return sum
}

const tags = Object.keys(tables).sort()
const log = Math.floor(Math.log2(tags.length))
const header = [...u32(0x10000), ...u16(tags.length, 2 ** log * 16, log, tags.length * 16 - 2 ** log * 16)]
const body = []
const start = header.length + tags.length * 16
let headAt = 0
for (const tag of tags) {
  const data = tables[tag]
  const at = start + body.length
  if (tag === 'head') headAt = at
  header.push(...[...tag].map((char) => char.charCodeAt(0)), ...u32(checksum(data), at, data.length))
  body.push(...data)
  while (body.length % 4) body.push(0)
}
const font = [...header, ...body]
font.splice(headAt + 8, 4, ...u32((0xb1b0afba - checksum(font)) >>> 0))

const target = new URL('../public/fonts/Galactic.ttf', import.meta.url)
writeFileSync(target, Uint8Array.from(font))
console.log(`Galactic.ttf: ${glyphs.length - 1} letras, ${font.length} bytes`)
