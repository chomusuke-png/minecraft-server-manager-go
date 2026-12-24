// revisa que todos los idiomas tengan las mismas claves que el español y que
// cada texto use los mismos {{datos}}: si no, a alguien le aparece la clave
// pelada o un texto a medio traducir. cada integracion trae los suyos en su
// carpeta, y tienen que empezar con su nombre para no pisar los de otra
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

const src = join(import.meta.dirname, '..', 'src')
const integrations = join(src, 'integrations')
const base = 'es'

const placeholders = (text) => [...text.matchAll(/\{\{\s*(\w+)\s*\}\}/g)].map((match) => match[1]).sort().join(',')
const languagesIn = (dir) => (existsSync(dir) ? readdirSync(dir).filter((name) => name.endsWith('.json')).map((name) => name.replace(/\.json$/, '')) : [])

const ids = readdirSync(integrations, { withFileTypes: true }).filter((entry) => entry.isDirectory()).map((entry) => entry.name)
const languages = languagesIn(join(src, 'locales'))
const problems = []
let count = 0

function check(name, dir, prefix) {
  const load = (language) => JSON.parse(readFileSync(join(dir, `${language}.json`), 'utf8'))
  const found = languagesIn(dir)
  for (const language of languages) if (!found.includes(language)) problems.push(`${name}: falta ${language}.json`)
  for (const language of found) if (!languages.includes(language)) problems.push(`${name}: sobra ${language}.json`)
  if (!found.includes(base)) return

  const reference = load(base)
  count += Object.keys(reference).length
  for (const key of Object.keys(reference)) {
    const own = ids.some((id) => key.startsWith(`${id}.`))
    if (prefix ? !key.startsWith(prefix) : own) problems.push(`${name}: "${key}" va en otra carpeta`)
  }
  // lo que comparten varias, como voice, no es una integracion
  for (const id of prefix && existsSync(join(dir, '..', 'index.ts')) ? ['title', 'about'] : []) {
    if (!(prefix + id in reference)) problems.push(`${name}: falta "${prefix + id}"`)
  }

  for (const language of found) {
    const catalog = load(language)
    for (const key of Object.keys(reference)) {
      if (!(key in catalog)) problems.push(`${name}/${language}: falta "${key}"`)
      else if (placeholders(catalog[key]) !== placeholders(reference[key])) {
        problems.push(`${name}/${language}: "${key}" usa {{${placeholders(catalog[key])}}} y ${base} usa {{${placeholders(reference[key])}}}`)
      }
    }
    for (const key of Object.keys(catalog)) {
      if (!(key in reference)) problems.push(`${name}/${language}: sobra "${key}", no esta en ${base}`)
    }
  }
}

check('panel', join(src, 'locales'))
for (const id of ids) check(id, join(integrations, id, 'locales'), `${id}.`)

if (problems.length > 0) {
  console.error(problems.join('\n'))
  process.exit(1)
}
console.log(`idiomas al dia: ${count} claves`)
