// lo que manda core/internal/integration/bluemap

export type Phase = 'new' | 'setup' | 'stopped' | 'loading' | 'ready' | 'failed'

export interface WorldMap {
  id: string
  // vacia si no es uno de los tres mundos de siempre, y entonces vale name
  dimension?: 'overworld' | 'nether' | 'end'
  name: string
  state: 'drawing' | 'waiting' | 'frozen' | 'done'
  percent: number
}

export interface BlueMapState {
  phase: Phase
  paused: boolean
  maps: WorldMap[]
  // lo que falta, como lo dice BlueMap
  left?: string
  // si la pagina se puede abrir desde la red sin pasar por el panel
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
