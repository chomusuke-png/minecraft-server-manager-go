import type { TFunction } from 'i18next'
import type { ComponentType } from 'react'
import type { Alert, Instance, World } from '../api'

export interface IntegrationWindowProps {
  instance: Instance
  player?: string
  world?: World
  onClose: () => void
}

export interface IntegrationTabProps {
  instance: Instance
  onManage?: () => void
}

export interface Integration {
  Window: ComponentType<IntegrationWindowProps>
  Tab?: ComponentType<IntegrationTabProps>
  notice?: (alert: Alert, t: TFunction) => IntegrationNotice
  // lo que sabe de cada mundo, para la lista de Mundos
  worldTools?: (instance: string, t: TFunction) => Promise<(world: World) => WorldTool | undefined>
  playerTags?: (instance: string) => Promise<Map<string, string[]>>
}

export interface WorldTool {
  // si su ventana puede hacer algo con ese mundo ahora
  usable: boolean
  notes: { text: string; percent?: number }[]
}

export interface IntegrationNotice {
  key?: string
  title: string
  text: string
  tab?: string
}
