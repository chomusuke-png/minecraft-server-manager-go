import { api } from '../../api'
import type { Integration } from '../types'
import { LuckPermsWindow } from './LuckPermsWindow'
import { integrationID, type LuckPermsState } from './types'

export const luckperms: Integration = {
  Window: LuckPermsWindow,
  // los grupos de cada uno
  playerTags: async (instance) => {
    const { players } = await api.integration<LuckPermsState>(instance, integrationID)
    return new Map(players.map((player) => [player.name.toLowerCase(), [...new Set(player.groups.map((group) => group.name))]]))
  },
}
