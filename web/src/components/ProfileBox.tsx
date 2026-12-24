import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useLocation } from 'react-router-dom'
import { useSession } from '../session'
import { PixelIcon } from './PixelIcon'

export function ProfileBox({
  latest,
  children,
  onNavigate,
  onUpdate,
  onLogout,
}: {
  latest?: string
  children?: ReactNode
  onNavigate?: () => void
  onUpdate: () => void
  onLogout: () => void
}) {
  const { t } = useTranslation()
  const { username, admin, version } = useSession()
  const { pathname } = useLocation()
  const inSettings = pathname === '/settings' || pathname.startsWith('/settings/')
  const look = (active: boolean) => (active ? 'btn slot active' : 'btn')

  return (
    <div className="panel profile-box">
      <div className="profile-who">
        <strong className="shadow">{username}</strong>
        {admin && <span className="muted small">{t('users.admin')}</span>}
      </div>
      {children}
      <div className="profile-actions">
        <Link to={inSettings ? '' : '/settings/appearance'} className={look(inSettings)} aria-current={inSettings || undefined} aria-label={t('nav.panelSettings')} title={t('nav.panelSettings')}>
          <PixelIcon name="wrench" />
        </Link>
        {admin && (
          <Link to="/users" className={look(pathname === '/users')} aria-current={pathname === '/users' ? 'page' : undefined} aria-label={t('nav.users')} title={t('nav.users')} onClick={onNavigate}>
            <PixelIcon name="user" />
          </Link>
        )}
        <button type="button" className="btn" aria-label={t('nav.logout')} title={t('nav.logout')} onClick={onLogout}>
          <PixelIcon name="exit" />
        </button>
      </div>
      <div className="profile-version">
        <span className="muted small">{version}</span>
        {latest && (
          <button type="button" className="link small" style={{ color: 'var(--yellow)' }} onClick={onUpdate}>
            {t('update.available', { latest })}
          </button>
        )}
      </div>
    </div>
  )
}
