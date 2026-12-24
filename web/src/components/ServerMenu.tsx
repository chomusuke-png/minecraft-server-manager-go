import { useEffect, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router-dom'
import type { Instance } from '../api'
import type { SectionGroup } from '../serverSections'
import { sectionLabel, sectionPath } from '../serverSections'
import { useSession } from '../session'
import { displayState } from './helpers'
import { StateLamp } from './ui'

export interface ServerMenuProps {
  servers: Instance[]
  // el abierto, aunque sea en su asistente, que no tiene secciones
  open?: string
  sections: SectionGroup[]
  current: string | null
  home: boolean
}

const toTop = () => window.scrollTo(0, 0)

export function ServerMenu({ servers, open, sections, current, home }: ServerMenuProps) {
  const { t } = useTranslation()
  const { admin } = useSession()
  const opened = useRef<HTMLAnchorElement>(null)
  const found = servers.some((server) => server.name === open)

  // con muchos servidores puede quedar fuera de la vista
  useEffect(() => {
    if (found) opened.current?.scrollIntoView({ block: 'nearest' })
  }, [open, found])

  return (
    <div className="server-menu">
      <Link to="/" className={home ? 'menu-title active' : 'menu-title'} aria-current={home ? 'page' : undefined}>
        {t('nav.servers')}
      </Link>
      {servers.map((server) => {
        const active = server.name === open
        return (
          <div key={server.name}>
            {/* al pasar a otro se queda en la misma seccion */}
            <Link
              ref={active ? opened : undefined}
              to={sectionPath(server.name, current)}
              className={active ? 'server-link slot active' : 'server-link'}
              aria-current={active || undefined}
            >
              <StateLamp state={displayState(server)} />
              <span className="server-name">{server.name}</span>
            </Link>
            {active && sections.length > 0 && (
              <div className="subnav">
                {sections.map((group) => (
                  <div key={group.id} role="group" aria-label={t(`detail.group.${group.id}`)}>
                    {group.sections.map((section) => (
                      <Link
                        key={section}
                        to={sectionPath(server.name, section)}
                        className={section === current ? 'slot active' : ''}
                        aria-current={section === current ? 'page' : undefined}
                        onClick={toTop}
                      >
                        {sectionLabel(server, section, t)}
                      </Link>
                    ))}
                  </div>
                ))}
              </div>
            )}
          </div>
        )
      })}
      {admin && (
        <Link to="/new" className="server-link muted">
          + {t('dashboard.new')}
        </Link>
      )}
    </div>
  )
}
