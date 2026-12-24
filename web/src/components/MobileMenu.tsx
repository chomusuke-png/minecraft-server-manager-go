import { type ReactNode, useEffect, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, NavLink } from 'react-router-dom'
import { sectionLabel, sectionPath } from '../serverSections'
import { useSession } from '../session'
import { visibleSections } from '../settingsSections'
import { displayState } from './helpers'
import { PixelIcon } from './PixelIcon'
import type { ServerMenuProps } from './ServerMenu'
import { StateLamp } from './ui'

interface MobileMenuProps extends ServerMenuProps {
  shown: boolean
  setShown: (shown: boolean) => void
  title: string
  inSettings: boolean
  profile: ReactNode
}

// en pantallas angostas reemplaza al menu lateral: un boton abajo, al alcance
// del pulgar, que sube una hoja con todo
export function MobileMenu({ shown, setShown, title, servers, open, sections, current, home, inSettings, profile }: MobileMenuProps) {
  const { t } = useTranslation()
  const { admin } = useSession()
  const toggle = useRef<HTMLButtonElement>(null)
  const tile = (active: boolean) => (active ? 'tile slot active' : 'tile')
  const server = servers.find((item) => item.name === open)

  useEffect(() => {
    if (!shown) return
    const onKey = (event: KeyboardEvent) => {
      if (event.key !== 'Escape') return
      setShown(false)
      toggle.current?.focus()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [shown, setShown])

  function choose() {
    setShown(false)
    window.scrollTo(0, 0)
  }

  return (
    <div className="mobile-menu">
      <div className="sheet" id="mobile-sheet" data-open={shown}>
        <div className="sheet-shade" onClick={() => setShown(false)} />
        <nav className="panel sheet-panel" aria-label={t('nav.main')}>
          <div className="grass-edge" />
          <div className="sheet-body">
            <div>
              <p className="menu-title">{t('nav.servers')}</p>
              <div className="tiles">
                <Link to="/" className={tile(home)} aria-current={home ? 'page' : undefined} onClick={choose}>
                  <PixelIcon name="server" />
                  {t('nav.allServers')}
                </Link>
                {/* no cierra: ahi mismo salen sus secciones */}
                {servers.map((item) => (
                  <Link key={item.name} to={sectionPath(item.name, current)} className={tile(item.name === open)} aria-current={item.name === open || undefined}>
                    <StateLamp state={displayState(item)} />
                    <span className="server-name">{item.name}</span>
                  </Link>
                ))}
              </div>
            </div>
            {server &&
              sections.map((group) => (
                <div key={group.id}>
                  <p className="menu-title">{t(`detail.group.${group.id}`)}</p>
                  <div className="tiles" data-count={group.sections.length}>
                    {group.sections.map((section) => (
                      <Link key={section} to={sectionPath(server.name, section)} className={tile(section === current)} aria-current={section === current ? 'page' : undefined} onClick={choose}>
                        {sectionLabel(server, section, t)}
                      </Link>
                    ))}
                  </div>
                </div>
              ))}
            {inSettings && (
              <div>
                <p className="menu-title">{t('nav.panelSettings')}</p>
                <div className="tiles">
                  {visibleSections(admin).map(({ id, label }) => (
                    <NavLink key={id} to={`/settings/${id}`} className={({ isActive }) => tile(isActive)} onClick={choose}>
                      {t(label)}
                    </NavLink>
                  ))}
                </div>
              </div>
            )}
            {profile}
          </div>
        </nav>
      </div>
      <div className="mobile-bar">
        <button ref={toggle} type="button" className="btn" aria-expanded={shown} aria-controls="mobile-sheet" onClick={() => setShown(!shown)}>
          <img src="/icon.png" alt="" width="32" height="32" />
          <span className="visually-hidden">{t('nav.menu')}: </span>
          <span className="mobile-title">{title}</span>
          <PixelIcon name={shown ? 'close' : 'up'} />
        </button>
      </div>
    </div>
  )
}
