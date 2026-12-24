import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router-dom'
import { useSession } from '../session'
import type { ProfileGroup } from '../settingsSections'
import { PixelIcon } from './PixelIcon'

export function ProfileBox({
  group,
  latest,
  children,
  onNavigate,
  onUpdate,
  onLogout,
}: {
  group?: ProfileGroup['id']
  latest?: string
  children?: ReactNode
  onNavigate?: () => void
  onUpdate: () => void
  onLogout: () => void
}) {
  const { t } = useTranslation()
  const { username, admin, version } = useSession()
  const inSettings = group === 'settings'
  const inAccount = group === 'account'
  const accountLabel = t(admin ? 'nav.accounts' : 'account.title')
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
        {/* sin permiso para ver los usuarios, no hay nada mas que elegir */}
        <Link to={inAccount ? '' : '/account'} className={look(inAccount)} aria-current={inAccount || undefined} aria-label={accountLabel} title={accountLabel} onClick={admin ? undefined : onNavigate}>
          <PixelIcon name="user" />
        </Link>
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
