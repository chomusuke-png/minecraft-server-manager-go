import { useTranslation } from 'react-i18next'
import { ChangePasswordForm } from '../components/ChangePassword'
import { useSession } from '../session'

export function AccountPage() {
  const { t } = useTranslation()
  const { username } = useSession()
  return (
    <>
      <header>
        <h1 className="page-title">{t('account.title')}</h1>
        <p className="muted shadow" style={{ margin: '4px 0 0' }}>
          {t('account.intro', { name: username })}
        </p>
      </header>
      <section className="panel">
        <div className="grass-edge" />
        <div className="section">
          <h2>{t('account.password')}</h2>
          <p className="muted" style={{ margin: 0 }}>
            {t('account.passwordHint')}
          </p>
          <ChangePasswordForm username={username} />
        </div>
      </section>
    </>
  )
}
