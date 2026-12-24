import type { TFunction } from 'i18next'
import { createContext, useEffect, useState } from 'react'
import { api, type Instance, type Permission } from './api'
import { integrations } from './integrations'
import { can } from './session'

export type Section = 'console' | 'players' | 'activity' | 'worlds' | 'addons' | 'files' | 'backups' | 'tasks' | 'settings'

const groups: { id: 'live' | 'content' | 'maintenance'; sections: [Section, Permission[]][] }[] = [
  {
    id: 'live',
    sections: [
      ['console', ['instance.view']],
      ['players', ['stats.view']],
      ['activity', ['stats.view']],
    ],
  },
  {
    id: 'content',
    sections: [
      ['worlds', ['worlds.manage']],
      ['addons', ['addons.manage']],
      ['files', ['files.view']],
    ],
  },
  {
    id: 'maintenance',
    sections: [
      ['backups', ['backups.create']],
      ['tasks', ['tasks.manage']],
      ['settings', ['instance.settings', 'instance.tunnel', 'instance.install', 'properties.edit', 'instance.delete']],
    ],
  },
]

// las que agregan las integraciones, como el mapa de BlueMap. null es que
// todavia no se sabe
export type ExtraSections = string[] | null
export const ExtraSectionsContext = createContext<ExtraSections>(null)

export interface SectionGroup {
  id: string
  sections: string[]
}

export function sectionGroups(instance: Instance, extras: ExtraSections): SectionGroup[] {
  return groups
    .map(({ id, sections }) => ({
      id,
      sections: [...sections.filter(([, needed]) => needed.some((permission) => can(instance, permission))).map(([section]) => section as string), ...(id === 'live' ? (extras ?? []) : [])],
    }))
    .filter(({ sections }) => sections.length > 0)
}

export function currentSection(instance: Instance, extras: ExtraSections, requested: string | null): string {
  // instalar era una pestaña aparte, y puede haber quedado en un marcador
  const wanted = requested === 'install' ? 'settings' : requested
  return sectionGroups(instance, extras).some(({ sections }) => sections.includes(wanted ?? '')) ? wanted! : 'console'
}

export function sectionLabel(instance: Instance, section: string, t: TFunction): string {
  if (integrations[section]?.Tab) return t(`${section}.tab`)
  return t(section === 'console' && !can(instance, 'console.read') ? 'detail.tab.status' : `detail.tab.${section}`)
}

export function sectionPath(name: string, section?: string | null): string {
  return `/instances/${encodeURIComponent(name)}${section && section !== 'console' ? `?tab=${encodeURIComponent(section)}` : ''}`
}

export function useExtraSections(instance: Instance | undefined): ExtraSections {
  const name = instance && can(instance, 'stats.view') ? instance.name : undefined
  const state = instance?.status.state
  const [found, setFound] = useState<{ name: string; sections: string[] } | null>(null)

  // al iniciar o detener pudieron cambiar los plugins
  useEffect(() => {
    if (!name) return
    let active = true
    const save = (sections: string[]) => active && setFound({ name, sections })
    api.integrationTabs(name).then(
      ({ tabs }) => save(tabs.filter((id) => integrations[id]?.Tab)),
      () => save([]),
    )
    return () => {
      active = false
    }
  }, [name, state])

  if (instance && !name) return []
  return found && found.name === name ? found.sections : null
}
