import { useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api, type Security } from '../api'
import { ChangePasswordForm } from '../components/ChangePassword'
import { Sessions } from '../components/Sessions'
import { TwoFactor } from '../components/TwoFactor'
import { ErrorAlert } from '../components/ui'
import { useSession } from '../session'

export function AccountPage() {
  const { t } = useTranslation()
  const { username } = useSession()
  const [security, setSecurity] = useState<Security | null>(null)
  const [error, setError] = useState<unknown>(null)
  const load = useCallback(() => api.security().then(setSecurity, setError), [])

  useEffect(() => {
    void load()
  }, [load])

  return (
    <>
      <header>
        <h1 className="page-title">{t('account.title')}</h1>
        <p className="muted shadow" style={{ margin: '4px 0 0' }}>
          {t('account.intro', { name: username })}
        </p>
      </header>
      <ErrorAlert error={error} />
      <section className="panel">
        <div className="grass-edge" />
        <div className="section">
          <h2>{t('account.password')}</h2>
          <p className="muted" style={{ margin: 0 }}>
            {t('account.passwordHint')}
          </p>
          {/* las demas sesiones se cierran */}
          <ChangePasswordForm username={username} onDone={() => void load()} />
        </div>
      </section>
      {security && (
        <>
          <TwoFactor enabled={security.twoFactor} recoveryLeft={security.recoveryLeft} onChanged={load} />
          <Sessions sessions={security.sessions} onChanged={load} />
        </>
      )}
    </>
  )
}
