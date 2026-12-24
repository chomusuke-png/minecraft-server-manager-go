import type { TFunction } from 'i18next'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { integrations } from '.'
import { api, type Instance, type World } from '../api'
import { can } from '../session'
import type { WorldTool } from './types'

const refreshMs = 5000

export type FoundWorldTool = WorldTool & { id: string }
type Finder = (world: World) => FoundWorldTool | undefined

const none: Finder[] = []

export function useWorldTools(instance: Instance, worlds: World[] | null): (world: World) => FoundWorldTool[] {
  const { t } = useTranslation()
  const [finders, setFinders] = useState(none)
  const { name } = instance
  const { state } = instance.status
  const usable = can(instance, 'console.send')

  useEffect(() => {
    if (!usable) return
    let active = true
    let timer: ReturnType<typeof setTimeout>
    const load = async () => {
      // es un agregado a la lista de mundos: si falla, no se muestra
      const found = await loadFinders(name, t).catch(() => none)
      if (!active) return
      setFinders(found)
      if (state === 'running') timer = setTimeout(() => void load(), refreshMs)
    }
    void load()
    return () => {
      active = false
      clearTimeout(timer)
    }
    // al cambiarles el nombre o borrarlos cambia lo que se sabe de cada uno
  }, [name, usable, state, worlds, t])

  return (world) => (usable ? finders.map((find) => find(world)).filter((tool) => tool !== undefined) : [])
}

async function loadFinders(name: string, t: TFunction): Promise<Finder[]> {
  const available = (await api.integrations(name)).integrations
  const found = available.map(async (id): Promise<Finder | undefined> => {
    const load = integrations[id]?.worldTools
    if (!load) return undefined
    const find = await load(name, t).catch(() => undefined)
    return (
      find &&
      ((world) => {
        const tool = find(world)
        return tool && { ...tool, id }
      })
    )
  })
  return (await Promise.all(found)).filter((find) => find !== undefined)
}
