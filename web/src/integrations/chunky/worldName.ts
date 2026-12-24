import type { TFunction } from 'i18next'

const dimension = /(_nether|_the_end|\/DIM-?1)$/

// main es el mundo en uso; el nether de otro lleva el nombre de su mundo
export function worldName(world: string, main: string | undefined, t: TFunction): string {
  const base = world.replace(dimension, '')
  const prefix = main === undefined || base === main || world.includes(':') ? '' : `${base} · `
  if (/((_|:the_)nether|\/DIM-1)$/.test(world)) return prefix + t('chunky.nether')
  if (/((_|:)the_end|\/DIM1)$/.test(world)) return prefix + t('chunky.end')
  return world === main ? t('chunky.overworld') : world
}

// como mod, Chunky nombra las dimensiones sin decir de que mundo son: siempre son
// del que esta en uso
export function isOf(name: string, world: string, active: boolean): boolean {
  if (name.includes(':')) return active
  return name === world || name.startsWith(`${world}/`) || (name.startsWith(world) && dimension.test(name) && name.replace(dimension, '') === world)
}
