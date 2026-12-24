import type { Integration } from '../types'
import { ChunkyWindow } from './ChunkyWindow'
import { worldName } from './worldName'

export const chunky: Integration = {
  Window: ChunkyWindow,
  notice: ({ instance, params }, t) => ({
    key: String(params.world),
    title: t('chunky.notice.title', { name: instance }),
    text: t('chunky.notice.text', { world: worldName(String(params.world), params.main === true, t) }),
    tab: 'addons',
  }),
}
