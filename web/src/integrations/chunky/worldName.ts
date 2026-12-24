import type { TFunction } from 'i18next'

export function worldName(world: string, main: boolean, t: TFunction): string {
  if (/((_|:the_)nether|\/DIM-1)$/.test(world)) return t('chunky.nether')
  if (/((_|:)the_end|\/DIM1)$/.test(world)) return t('chunky.end')
  return main ? t('chunky.overworld') : world
}
