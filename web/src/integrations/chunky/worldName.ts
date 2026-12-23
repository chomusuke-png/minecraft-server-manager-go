import type { TFunction } from 'i18next'

// worldName es como se muestra un mundo de Chunky, que los llama por su carpeta
// o su dimension
export function worldName(world: string, main: boolean, t: TFunction): string {
  if (/(_|:the_)nether$/.test(world)) return t('chunky.nether')
  if (/(_|:)the_end$/.test(world)) return t('chunky.end')
  return main ? t('chunky.overworld') : world
}
