// lo que manda core/internal/integration/luckperms

export interface Limits {
  // hasta cuando vale, en segundos
  expires?: number
  // solo en algun mundo o servidor: eso se cambia desde su editor web
  scoped?: boolean
}

export interface Permission extends Limits {
  key: string
  value: boolean
}

export interface Membership extends Limits {
  name: string
}

export interface Group {
  name: string
  weight: number
  parents: string[]
  permissions: Permission[]
  members: number
}

export interface GroupPlayer {
  id: string
  name: string
  online: boolean
  groups: Membership[]
}

export interface LuckPermsState {
  running: boolean
  groups: Group[]
  players: GroupPlayer[]
}

export const integrationID = 'luckperms'
// el que tienen todos: no se puede borrar ni quitar
export const defaultGroup = 'default'
