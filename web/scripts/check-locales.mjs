// revisa que todos los idiomas tengan las mismas claves que el español y que
// cada texto use los mismos {{datos}}: si no, a alguien le aparece la clave
// pelada o un texto a medio traducir
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

const dir = join(import.meta.dirname, '..', 'src', 'locales')
const base = 'es'

const load = (language) => JSON.parse(readFileSync(join(dir, `${language}.json`), 'utf8'))
const placeholders = (text) => [...text.matchAll(/\{\{\s*(\w+)\s*\}\}/g)].map((match) => match[1]).sort().join(',')

const reference = load(base)
const problems = []

for (const file of readdirSync(dir).filter((name) => name.endsWith('.json'))) {
  const language = file.replace(/\.json$/, '')
  const catalog = load(language)

  for (const key of Object.keys(reference)) {
    if (!(key in catalog)) problems.push(`${language}: falta "${key}"`)
    else if (placeholders(catalog[key]) !== placeholders(reference[key])) {
      problems.push(`${language}: "${key}" usa {{${placeholders(catalog[key])}}} y ${base} usa {{${placeholders(reference[key])}}}`)
    }
  }
  for (const key of Object.keys(catalog)) {
    if (!(key in reference)) problems.push(`${language}: sobra "${key}", no esta en ${base}`)
  }
}

if (problems.length > 0) {
  console.error(problems.join('\n'))
  process.exit(1)
}
console.log(`idiomas al dia: ${Object.keys(reference).length} claves`)
