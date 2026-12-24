import type { TFunction } from 'i18next'
import type { ComponentType } from 'react'
import type { Alert, Instance } from '../api'

export interface IntegrationWindowProps {
  instance: Instance
  player?: string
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
  playerTags?: (instance: string) => Promise<Map<string, string[]>>
}

export interface IntegrationNotice {
  key?: string
  title: string
  text: string
  tab?: string
}
