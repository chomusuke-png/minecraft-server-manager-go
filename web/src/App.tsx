import { useCallback, useEffect, useState } from 'react'
import type { UpdateInfo } from './api'
import { useTranslation } from 'react-i18next'
import { NavLink, Navigate, Route, Routes } from 'react-router-dom'
import { api, setUnauthorizedHandler } from './api'
import { ErrorAlert, LanguageSwitch } from './components/ui'
import { LoginPage, SetupPage } from './pages/Auth'
import { Dashboard } from './pages/Dashboard'
import { InstancePage } from './pages/InstancePage'
import { SettingsPage } from './pages/Settings'
import { SetupWizard } from './pages/SetupWizard'

type Phase = { kind: 'loading' } | { kind: 'setup' } | { kind: 'login' } | { kind: 'ready'; username: string; version: string } | { kind: 'error'; error: unknown }

export default function App() {
  const [phase, setPhase] = useState<Phase>({ kind: 'loading' })

  const check = useCallback(async () => {
    try {
      const { needsSetup } = await api.setupStatus()
      if (needsSetup) {
        setPhase({ kind: 'setup' })
        return
      }
      const me = await api.me()
      setPhase({ kind: 'ready', username: me.username, version: me.version })
    } catch (err) {
      if (err && typeof err === 'object' && 'code' in err && err.code === 'auth.required') {
        setPhase({ kind: 'login' })
      } else {
        setPhase({ kind: 'error', error: err })
      }
    }
  }, [])

  useEffect(() => {
    void check()
    setUnauthorizedHandler(() => setPhase({ kind: 'login' }))
  }, [check])

  switch (phase.kind) {
    case 'loading':
      return <Loading />
    case 'setup':
      return <SetupPage onDone={() => void check()} />
    case 'login':
      return <LoginPage onDone={() => void check()} />
    case 'error':
      return <ErrorScreen error={phase.error} onRetry={() => void check()} />
    case 'ready':
      return <Shell username={phase.username} version={phase.version} onLogout={() => setPhase({ kind: 'login' })} />
  }
}

function Loading() {
  const { t } = useTranslation()
  return (
    <main className="center-page">
      <p className="shadow">{t('common.loading')}</p>
    </main>
  )
}

function ErrorScreen({ error, onRetry }: { error: unknown; onRetry: () => void }) {
  const { t } = useTranslation()
  return (
    <main className="center-page">
      <div className="center-box">
        <ErrorAlert error={error} />
        <button type="button" className="btn" onClick={onRetry}>
          {t('common.retry')}
        </button>
      </div>
    </main>
  )
}

function Shell({ username, version, onLogout }: { username: string; version: string; onLogout: () => void }) {
  const { t } = useTranslation()
  const [update, setUpdate] = useState<UpdateInfo | null>(null)

  useEffect(() => {
    api.updateInfo().then(setUpdate, () => undefined)
  }, [])

  async function logout() {
    await api.logout().catch(() => undefined)
    onLogout()
  }

  return (
    <div className="shell">
      <nav className="sidebar" aria-label={t('nav.main')}>
        <div className="brand">
          <img src="/icon.png" alt="" width="40" height="40" />
          <div style={{ display: 'flex', flexDirection: 'column' }}>
            <span className="shadow" style={{ fontWeight: 700, fontSize: 20 }}>
              {t('app.short')}
            </span>
            <span className="muted small">{t('app.subtitle')}</span>
          </div>
        </div>
        <div className="nav">
          <NavLink to="/" end className={({ isActive }) => (isActive ? 'slot active' : '')}>
            {t('nav.servers')}
          </NavLink>
          <NavLink to="/settings" className={({ isActive }) => (isActive ? 'slot active' : '')}>
            {t('nav.settings')}
          </NavLink>
        </div>
        <div className="panel" style={{ marginTop: 'auto', padding: 12, display: 'flex', flexDirection: 'column', gap: 10 }}>
          <span>{username}</span>
          <LanguageSwitch />
          <button type="button" className="btn btn-small" onClick={() => void logout()}>
            {t('nav.logout')}
          </button>
          <span className="muted small">{version}</span>
          {update?.newer && (
            <a className="small" style={{ color: 'var(--yellow)' }} href={update.url} target="_blank" rel="noreferrer">
              {t('update.available', { latest: update.latest })} · {t('update.download')}
            </a>
          )}
        </div>
      </nav>
      <main className="content">
        <Routes>
          <Route path="/" element={<Dashboard />} />
          <Route path="/new" element={<SetupWizard />} />
          <Route path="/instances/:name" element={<InstancePage />} />
          <Route path="/instances/:name/setup" element={<SetupWizard />} />
          <Route path="/settings" element={<SettingsPage />} />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </main>
    </div>
  )
}
