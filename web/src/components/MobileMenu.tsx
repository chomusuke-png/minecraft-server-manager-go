import { type ReactNode, useEffect, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, NavLink } from 'react-router-dom'
import { visibleSections } from '../settingsSections'
import { PixelIcon } from './PixelIcon'

interface MobileMenuProps {
  open: boolean
  setOpen: (open: boolean) => void
  admin: boolean
  title: string
  inServers: boolean
  inSettings: boolean
  onSections: (element: HTMLElement | null) => void
  onTitle: (element: HTMLElement | null) => void
  account: ReactNode
}

// en pantallas angostas reemplaza al menu lateral: un boton abajo, al alcance
// del pulgar, que sube una hoja con todo
export function MobileMenu({ open, setOpen, admin, title, inServers, inSettings, onSections, onTitle, account }: MobileMenuProps) {
  const { t } = useTranslation()
  const toggle = useRef<HTMLButtonElement>(null)
  const tile = (active: boolean) => (active ? 'tile slot active' : 'tile')

  useEffect(() => {
    if (!open) return
    const onKey = (event: KeyboardEvent) => {
      if (event.key !== 'Escape') return
      setOpen(false)
      toggle.current?.focus()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [open, setOpen])

  return (
    <div className="mobile-menu">
      <div className="sheet" id="mobile-sheet" data-open={open}>
        <div className="sheet-shade" onClick={() => setOpen(false)} />
        <nav className="panel sheet-panel" aria-label={t('nav.main')}>
          <div className="grass-edge" />
          <div className="sheet-body">
            <div className="tiles tiles-main" data-count={admin ? 3 : 2}>
              <Link to="/" className={tile(inServers)} aria-current={inServers || undefined} onClick={() => setOpen(false)}>
                <PixelIcon name="server" />
                {t('nav.servers')}
              </Link>
              {admin && (
                <NavLink to="/users" className={({ isActive }) => tile(isActive)} onClick={() => setOpen(false)}>
                  <PixelIcon name="user" />
                  {t('nav.users')}
                </NavLink>
              )}
              {/* no cierra: falta elegir la seccion */}
              <Link to={inSettings ? '' : '/settings/appearance'} className={tile(inSettings)} aria-current={inSettings || undefined}>
                <PixelIcon name="wrench" />
                {t('nav.settings')}
              </Link>
            </div>
            <div ref={onSections} className="sheet-sections" />
            {inSettings && (
              <div>
                <p className="shadow sheet-title">{t('nav.settings')}</p>
                <div className="tiles">
                  {visibleSections(admin).map(({ id, label }) => (
                    <NavLink key={id} to={`/settings/${id}`} className={({ isActive }) => tile(isActive)} onClick={() => setOpen(false)}>
                      {t(label)}
                    </NavLink>
                  ))}
                </div>
              </div>
            )}
            {account}
          </div>
        </nav>
      </div>
      <div className="mobile-bar">
        <button ref={toggle} type="button" className="btn" aria-expanded={open} aria-controls="mobile-sheet" onClick={() => setOpen(!open)}>
          <img src="/icon.png" alt="" width="32" height="32" />
          <span className="visually-hidden">{t('nav.menu')}: </span>
          <span className="mobile-title">
            {title}
            <span ref={onTitle} />
          </span>
          <PixelIcon name={open ? 'close' : 'up'} />
        </button>
      </div>
    </div>
  )
}
