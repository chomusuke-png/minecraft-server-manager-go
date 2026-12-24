import { integrations } from '.'
import type { IntegrationWindowProps } from './types'

export function IntegrationWindow({ id, ...props }: IntegrationWindowProps & { id: string }) {
  const Window = integrations[id]?.Window
  return Window ? <Window {...props} /> : null
}
