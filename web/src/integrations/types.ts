import type { TFunction } from 'i18next'
import type { ComponentType } from 'react'
import type { Alert, Instance } from '../api'

export interface IntegrationWindowProps {
  instance: Instance
  // el jugador del que se quiere ver algo, si la ventana los maneja
  player?: string
  onClose: () => void
}

export interface IntegrationTabProps {
  instance: Instance
  // abre su ventana. falta si quien mira no la puede usar
  onManage?: () => void
}

// Integration es lo que una integracion le suma al panel. los textos van en su
// carpeta y empiezan con su ID: <id>.title y <id>.about los tienen todas
export interface Integration {
  Window: ComponentType<IntegrationWindowProps>
  // una pestaña en la instancia, con el nombre de <id>.tab. es para lo que se mira
  // seguido o necesita espacio. el servidor tiene que implementar integration.Page
  Tab?: ComponentType<IntegrationTabProps>
  // el aviso de la esquina para lo que manda el Watch del servidor. se puede
  // apagar en Ajustes, con el texto de <id>.notice.setting
  notice?: (alert: Alert, t: TFunction) => IntegrationNotice
  // lo que muestra de cada jugador en la pestaña Jugadores, por su nombre en
  // minusculas. le agrega un boton que abre la ventana en esa persona, con los
  // textos de <id>.players.button y <id>.players.open
  playerTags?: (instance: string) => Promise<Map<string, string[]>>
}

export interface IntegrationNotice {
  // para que dos avisos distintos no se reemplacen
  key?: string
  title: string
  text: string
  // la pestaña de la instancia donde se ve, o la primera
  tab?: string
}
