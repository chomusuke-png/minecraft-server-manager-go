import type { ComponentType } from 'react'
import type { Instance } from '../api'
import { ChunkyWindow } from './chunky/ChunkyWindow'

export interface IntegrationWindowProps {
  instance: Instance
  onClose: () => void
}

// integrationWindows es la ventana de cada integracion, por el ID que le da el
// servidor. su nombre y su descripcion van en integration.<id>.title y integration.<id>.about
export const integrationWindows: Record<string, ComponentType<IntegrationWindowProps>> = {
  chunky: ChunkyWindow,
}
