export type Phase = 'new' | 'setup' | 'stopped' | 'loading' | 'ready' | 'failed'

export interface WorldMap {
  id: string
  dimension?: 'overworld' | 'nether' | 'end'
  name: string
  state: 'drawing' | 'waiting' | 'frozen' | 'done'
  percent: number
}

export interface BlueMapState {
  phase: Phase
  paused: boolean
  maps: WorldMap[]
  left?: string
  openPort?: number
}

export interface BlueMapPage {
  phase: Phase
  drawing: WorldMap | null
}

export const integrationID = 'bluemap'

type Translate = (key: string) => string

export function mapName(map: WorldMap, t: Translate): string {
  return map.dimension ? t(`bluemap.world.${map.dimension}`) : map.name
}
