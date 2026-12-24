import { api } from '../../api'
import { duration } from '../../components/helpers'
import { currentLanguage } from '../../i18n'
import type { Integration } from '../types'
import { ChunkyWindow } from './ChunkyWindow'
import type { ChunkyState } from './types'
import { isOf, worldName } from './worldName'

export const chunky: Integration = {
  Window: ChunkyWindow,
  worldTools: async (instance, t) => {
    const state = await api.integration<ChunkyState>(instance, 'chunky')
    return (world) => ({
      usable: world.active || state.worlds.some((name) => isOf(name, world.name, world.active)),
      notes: state.tasks
        .filter((task) => isOf(task.world, world.name, world.active))
        .map((task) => {
          const text = [
            `Chunky · ${worldName(task.world, task.world.includes(':') ? 'minecraft:overworld' : world.name, t)}: ${t(`chunky.state.${task.state}`)}`,
            task.state !== 'done' && `${task.percent.toLocaleString(currentLanguage(), { maximumFractionDigits: 1 })} %`,
            task.state === 'running' && task.left !== undefined && t('chunky.left', { time: duration(task.left) }),
          ]
          return { text: text.filter(Boolean).join(' · '), percent: task.state === 'done' ? undefined : task.percent }
        }),
    })
  },
  notice: ({ instance, params }, t) => ({
    key: String(params.world),
    title: t('chunky.notice.title', { name: instance }),
    text: t('chunky.notice.text', { world: worldName(String(params.world), params.main === true ? String(params.world) : undefined, t) }),
    tab: 'addons',
  }),
}
