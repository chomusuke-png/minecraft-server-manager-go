import { useCallback, useEffect, useState } from 'react'
import { api, type Instance } from '../../api'
import { can } from '../../session'
import { integrationID, type LuckPermsState } from './types'

// usePlayerGroups son los grupos de cada jugador, para la pestaña Jugadores. es
// null si el servidor no corre o no tiene LuckPerms, o si no se puede usar. leerlos
// deja unas lineas en la consola, asi que no se vuelven a pedir solos
export function usePlayerGroups(instance: Instance) {
  const [players, setPlayers] = useState<Map<string, string[]> | null>(null)
  const { name } = instance
  const usable = instance.status.state === 'running' && can(instance, 'console.send')

  const load = useCallback(async () => {
    const { integrations } = await api.integrations(name)
    if (!integrations.includes(integrationID)) return null
    // si no contesta igual se puede abrir la ventana, que dice por que
    const state = await api.integration<LuckPermsState>(name, integrationID).catch(() => null)
    return new Map((state?.players ?? []).map((player) => [player.name.toLowerCase(), [...new Set(player.groups.map((group) => group.name))]]))
  }, [name])

  const [version, setVersion] = useState(0)
  useEffect(() => {
    if (!usable) return
    let active = true
    load().then(
      (found) => active && setPlayers(found),
      () => active && setPlayers(null),
    )
    return () => {
      active = false
    }
  }, [load, usable, version])

  return { groups: usable ? players : null, reload: useCallback(() => setVersion((last) => last + 1), []) }
}
