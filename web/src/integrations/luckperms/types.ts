export interface Limits {
  expires?: number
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
export const defaultGroup = 'default'
