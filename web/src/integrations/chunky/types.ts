export interface Task {
  world: string
  state: 'running' | 'paused' | 'done'
  shape?: string
  radius?: number
  chunks: number
  percent: number
  left?: number
  rate?: number
  // de un mundo guardado, que el servidor no tiene abierto
  unloaded?: boolean
}

export interface ChunkyState {
  running: boolean
  worlds: string[]
  tasks: Task[]
  restart: boolean
  silent: boolean
}
