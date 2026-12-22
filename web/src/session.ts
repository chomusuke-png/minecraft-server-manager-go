import { createContext, useContext } from 'react'
import type { Instance, Me, Permission } from './api'

// quien esta usando el panel. los permisos sobre cada instancia vienen en la
// instancia; el servidor los revisa siempre, aca solo se decide que mostrar
export const SessionContext = createContext<Me>({ username: '', admin: false, mustChange: false, version: '' })

export function useSession(): Me {
  return useContext(SessionContext)
}

export function can(instance: Instance, permission: Permission): boolean {
  return instance.permissions.includes(permission)
}

// canSetUp dice si puede terminar de preparar una instancia: el asistente
// instala el servidor y escribe server.properties
export function canSetUp(instance: Instance): boolean {
  return can(instance, 'instance.install') && can(instance, 'properties.edit')
}
