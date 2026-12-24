import { useCallback, useEffect, useState } from 'react'
import { integrations } from '.'
import { api, type Instance } from '../api'
import { can } from '../session'

// PlayerTool es lo que una integracion sabe de los jugadores
export interface PlayerTool {
  id: string
  tags: Map<string, string[]>
}

const none: PlayerTool[] = []

// usePlayerTools junta lo que las integraciones muestran de cada jugador. esta
// vacio si el servidor no corre o si no se pueden usar. pedirlo deja unas lineas en
// la consola, asi que no se repite solo
export function usePlayerTools(instance: Instance) {
  const [tools, setTools] = useState(none)
  const [version, setVersion] = useState(0)
  const { name } = instance
  const usable = instance.status.state === 'running' && can(instance, 'console.send')

  useEffect(() => {
    if (!usable) return
    let active = true
    loadTools(name).then(
      (found) => active && setTools(found),
      () => active && setTools(none),
    )
    return () => {
      active = false
    }
  }, [name, usable, version])

  return { tools: usable ? tools : none, reload: useCallback(() => setVersion((last) => last + 1), []) }
}

async function loadTools(name: string): Promise<PlayerTool[]> {
  const available = (await api.integrations(name)).integrations
  const found = available.map(async (id) => {
    const load = integrations[id]?.playerTags
    // si no contesta igual se puede abrir su ventana, que dice por que
    return load && { id, tags: await load(name).catch(() => new Map<string, string[]>()) }
  })
  return (await Promise.all(found)).filter((tool) => tool !== undefined)
}
