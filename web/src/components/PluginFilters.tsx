import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import type { PluginFilters as Filters } from '../api'

const options = ['paper', 'spigot', 'compatible', 'direct'] as const
type Option = (typeof options)[number]

const isOn: Record<Option, (filters: Filters) => boolean> = {
  paper: (filters) => filters.source === 'hangar',
  spigot: (filters) => filters.source === 'spigot',
  compatible: (filters) => Boolean(filters.compatible),
  direct: (filters) => Boolean(filters.direct),
}

// los dos sitios no van juntos: elegir uno saca al otro
const change: Record<Option, (on: boolean) => Filters> = {
  paper: (on) => ({ source: on ? 'hangar' : undefined }),
  spigot: (on) => ({ source: on ? 'spigot' : undefined }),
  compatible: (on) => ({ compatible: on }),
  direct: (on) => ({ direct: on }),
}

// PluginFilters es el boton para sumar filtros, y los que estan puestos, que se
// sacan apretandolos
export function PluginFilters({ filters, version, onChange }: { filters: Filters; version?: string; onChange: (filters: Filters) => void }) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const active = options.filter((option) => isOn[option](filters))
  const rest = options.filter((option) => !isOn[option](filters))
  const label = (option: Option) => t(`filters.${option}`, { version })

  return (
    <div className="plugin-filters">
      <button type="button" className="btn btn-small" aria-expanded={open} disabled={rest.length === 0} onClick={() => setOpen(!open)}>
        + {t('filters.add')}
      </button>
      {active.map((option) => (
        <button
          key={option}
          type="button"
          className="btn btn-green btn-small"
          aria-label={t('filters.remove', { name: label(option) })}
          onClick={() => onChange({ ...filters, ...change[option](false) })}
        >
          {label(option)} ×
        </button>
      ))}
      {open && rest.length > 0 && (
        <div className="slot plugin-filter-menu">
          {rest.map((option) => (
            <button
              key={option}
              type="button"
              className="btn btn-small"
              onClick={() => {
                onChange({ ...filters, ...change[option](true) })
                setOpen(false)
              }}
            >
              {label(option)}
            </button>
          ))}
        </div>
      )}
    </div>
  )
}
