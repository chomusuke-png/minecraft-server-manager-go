import { useCallback, useEffect, useMemo, useState } from 'react'
import type { Me } from './api'
import { useTranslation } from 'react-i18next'
import { Link, NavLink, Navigate, Route, Routes, useLocation } from 'react-router-dom'
import { flushAppearance, syncAppearance } from './accountAppearance'
import { api, setUnauthorizedHandler } from './api'
import { MobileMenu } from './components/MobileMenu'
import { Notices } from './components/Notices'
import { PixelIcon } from './components/PixelIcon'
import { ThemeEditor } from './components/ThemeEditor'
import { ErrorAlert } from './components/ui'
import { useUpdate } from './components/useUpdate'
import { MenuContext } from './menu'
import { LoginPage, SetupPage, TemporaryPasswordPage } from './pages/Auth'
import { Dashboard } from './pages/Dashboard'
import { InstancePage } from './pages/InstancePage'
import { SettingsPage } from './pages/Settings'
import { SetupWizard } from './pages/SetupWizard'
import { UsersPage } from './pages/Users'
import { SessionContext, useSession } from './session'
import { visibleSections } from './settingsSections'
import { themeEditorAsked } from './themeEditorEvent'

type Phase = { kind: 'loading' } | { kind: 'setup' } | { kind: 'login' } | { kind: 'temporary'; me: Me } | { kind: 'ready'; me: Me } | { kind: 'error'; error: unknown }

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
      setPhase({ kind: me.mustChange ? 'temporary' : 'ready', me })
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
    setUnauthorizedHandler(() => void check())
  }, [check])

  switch (phase.kind) {
    case 'loading':
      return <Loading />
    case 'setup':
      return <SetupPage onDone={() => void check()} />
    case 'login':
      return <LoginPage onDone={() => void check()} />
    case 'temporary':
      return <TemporaryPasswordPage username={phase.me.username} onDone={() => void check()} />
    case 'error':
      return <ErrorScreen error={phase.error} onRetry={() => void check()} />
    case 'ready':
      return (
        <SessionContext value={phase.me}>
          <Shell onLogout={() => setPhase({ kind: 'login' })} />
        </SessionContext>
      )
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

function Shell({ onLogout }: { onLogout: () => void }) {
  const { t } = useTranslation()
  const { username, admin, version } = useSession()
  const update = useUpdate(admin)
  // si se cerro el aviso, desde el menu se vuelve a ver
  const [updateAsked, setUpdateAsked] = useState(false)
  // solo cuenta en pantallas angostas: en las demas el menu esta siempre a la vista
  const [menuOpen, setMenuOpen] = useState(false)
  const [menuSections, setMenuSections] = useState<HTMLElement | null>(null)
  const [menuTitle, setMenuTitle] = useState<HTMLElement | null>(null)
  const closeMenu = useCallback(() => setMenuOpen(false), [])
  const slots = useMemo(() => ({ sections: menuSections, title: menuTitle, close: closeMenu }), [menuSections, menuTitle, closeMenu])
  const { pathname } = useLocation()
  useEffect(() => syncAppearance(username), [username])

  const [editor, setEditor] = useState<{ id?: string } | null>(null)
  const closeEditor = useCallback(() => setEditor(null), [])

  useEffect(() => {
    const open = (event: Event) => setEditor({ id: (event as CustomEvent<string | undefined>).detail ?? undefined })
    window.addEventListener(themeEditorAsked, open)
    return () => window.removeEventListener(themeEditorAsked, open)
  }, [])

  // las instancias y el asistente cuelgan de Servidores, aunque su ruta no
  const inServers = pathname === '/' || pathname === '/new' || pathname.startsWith('/instances/')
  const inSettings = pathname === '/settings' || pathname.startsWith('/settings/')

  async function logout() {
    await flushAppearance()
    await api.logout().catch(() => undefined)
    onLogout()
  }

  const instanceName = /^\/instances\/([^/]+)/.exec(pathname)?.[1]
  const section = visibleSections(admin).find(({ id }) => pathname === `/settings/${id}`)
  const place = instanceName
    ? decodeURIComponent(instanceName)
    : inSettings
      ? t(section?.label ?? 'nav.settings')
      : t(pathname === '/users' ? 'nav.users' : pathname === '/new' ? 'dashboard.new' : 'nav.servers')
  const account = (
    <div className="panel account-box">
      <span>{username}</span>
      <button type="button" className="btn btn-small" onClick={() => void logout()}>
        {t('nav.logout')}
      </button>
      <span className="muted small">{version}</span>
      {update.info?.newer && (
        <button
          type="button"
          className="link small"
          style={{ color: 'var(--yellow)' }}
          onClick={() => {
            setUpdateAsked(true)
            closeMenu()
          }}
        >
          {t('update.available', { latest: update.info.latest })}
        </button>
      )}
    </div>
  )

  return (
    <div className="shell" data-editing={editor !== null}>
      <nav className="sidebar" aria-label={t('nav.main')}>
        <div className="brand">
          <img src="/icon.png" alt="" width="40" height="40" />
          <div style={{ display: 'flex', flexDirection: 'column' }}>
            <span className="shadow" style={{ fontWeight: 700, fontSize: 14, whiteSpace: 'nowrap' }}>
              {t('app.name')}
            </span>
            <span className="muted small">{t('app.subtitle')}</span>
          </div>
        </div>
        <div className="nav">
          <Link to="/" className={inServers ? 'slot active' : ''} aria-current={pathname === '/' ? 'page' : inServers || undefined}>
            <PixelIcon name="server" />
            {t('nav.servers')}
          </Link>
          {admin && (
            <NavLink to="/users" className={({ isActive }) => (isActive ? 'slot active' : '')}>
              <PixelIcon name="user" />
              {t('nav.users')}
            </NavLink>
          )}
          <Link to="/settings/appearance" className={inSettings ? 'slot active' : ''} aria-current={inSettings || undefined}>
            <PixelIcon name="wrench" />
            {t('nav.settings')}
          </Link>
          {inSettings && (
            <div className="subnav">
              {visibleSections(admin).map(({ id, label }) => (
                <NavLink key={id} to={`/settings/${id}`} className={({ isActive }) => (isActive ? 'slot active' : '')}>
                  {t(label)}
                </NavLink>
              ))}
            </div>
          )}
        </div>
        {account}
      </nav>
      <main className="content">
        <MenuContext value={slots}>
          <Routes>
            <Route path="/" element={<Dashboard />} />
            {admin && <Route path="/new" element={<SetupWizard />} />}
            {admin && <Route path="/users" element={<UsersPage />} />}
            <Route path="/instances/:name" element={<InstancePage />} />
            <Route path="/instances/:name/setup" element={<SetupWizard />} />
            <Route path="/settings/:section?" element={<SettingsPage />} />
            <Route path="*" element={<Navigate to="/" replace />} />
          </Routes>
        </MenuContext>
      </main>
      <MobileMenu
        open={menuOpen}
        setOpen={setMenuOpen}
        admin={admin}
        title={place}
        inServers={inServers}
        inSettings={inSettings}
        onSections={setMenuSections}
        onTitle={setMenuTitle}
        account={account}
      />
      {editor && <ThemeEditor key={editor.id} editing={editor.id} onClose={closeEditor} />}
      <Notices update={update} updateAsked={updateAsked} onUpdateAnswered={() => setUpdateAsked(false)} />
    </div>
  )
}
