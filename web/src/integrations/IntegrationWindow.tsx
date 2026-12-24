import { integrations } from '.'
import type { IntegrationWindowProps } from './types'

// IntegrationWindow es la ventana de la que tenga ese ID
export function IntegrationWindow({ id, ...props }: IntegrationWindowProps & { id: string }) {
  const Window = integrations[id]?.Window
  return Window ? <Window {...props} /> : null
}
