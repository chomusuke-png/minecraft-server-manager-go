import { useCallback, useEffect, useState } from 'react'
import type { Me } from './api'
import { useTranslation } from 'react-i18next'
import { Link, NavLink, Navigate, Route, Routes, useLocation, useParams } from 'react-router-dom'
import { flushAppearance, syncAppearance } from './accountAppearance'
import { api, setUnauthorizedHandler } from './api'
import { MobileMenu } from './components/MobileMenu'
import { Notices } from './components/Notices'
import { ProfileBox } from './components/ProfileBox'
import { ServerMenu } from './components/ServerMenu'
import { ThemeEditor } from './components/ThemeEditor'
import { ErrorAlert } from './components/ui'
import { useServers } from './components/useServers'
import { useUpdate } from './components/useUpdate'
import { LoginPage, SetupPage, TemporaryPasswordPage } from './pages/Auth'
import { AccountPage } from './pages/Account'
import { Dashboard } from './pages/Dashboard'
import { InstancePage } from './pages/InstancePage'
import { SettingsPage } from './pages/Settings'
import { SetupWizard } from './pages/SetupWizard'
import { UsersPage } from './pages/Users'
import { currentSection, ExtraSectionsContext, sectionGroups, sectionLabel, useExtraSections } from './serverSections'
import { SessionContext, useSession } from './session'
import { openProfileGroup } from './settingsSections'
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
  const { username, admin } = useSession()
  const update = useUpdate(admin)
  // si se cerro el aviso, desde el menu se vuelve a ver
  const [updateAsked, setUpdateAsked] = useState(false)
  // solo cuenta en pantallas angostas: en las demas el menu esta siempre a la vista
  const [menuOpen, setMenuOpen] = useState(false)
  const closeMenu = useCallback(() => setMenuOpen(false), [])
  const { pathname, search } = useLocation()
  const { servers, load: loadServers } = useServers()
  // al crear o borrar uno siempre se cambia de pagina
  useEffect(() => {
    void loadServers()
  }, [loadServers, pathname])
  useEffect(() => syncAppearance(username), [username])

  const [editor, setEditor] = useState<{ id?: string } | null>(null)
  const closeEditor = useCallback(() => setEditor(null), [])

  useEffect(() => {
    const open = (event: Event) => setEditor({ id: (event as CustomEvent<string | undefined>).detail ?? undefined })
    window.addEventListener(themeEditorAsked, open)
    return () => window.removeEventListener(themeEditorAsked, open)
  }, [])

  async function logout() {
    await flushAppearance()
    await api.logout().catch(() => undefined)
    onLogout()
  }

  const [, encodedName, rest] = /^\/instances\/([^/]+)(\/.*)?$/.exec(pathname) ?? []
  const openName = encodedName && decodeURIComponent(encodedName)
  const server = rest ? undefined : servers?.find((item) => item.name === openName)
  const extras = useExtraSections(server)
  const section = server ? currentSection(server, extras, new URLSearchParams(search).get('tab')) : null
  const menu = { servers: servers ?? [], open: openName, sections: server ? sectionGroups(server, extras) : [], current: section, home: pathname === '/' }

  const group = openProfileGroup(pathname, admin)
  const place = openName
    ? [openName, server && section && sectionLabel(server, section, t)].filter(Boolean).join(' · ')
    : group
      ? t(group.pages.find(({ to }) => to === pathname)?.label ?? group.title)
      : t(pathname === '/new' ? 'dashboard.new' : 'nav.servers')
  const profile = {
    group: group?.id,
    latest: update.info?.newer ? update.info.latest : undefined,
    onNavigate: closeMenu,
    onUpdate: () => {
      setUpdateAsked(true)
      closeMenu()
    },
    onLogout: () => void logout(),
  }

  return (
    <div className="shell" data-editing={editor !== null}>
      <nav className="sidebar" aria-label={t('nav.main')}>
        <Link to="/" className="brand">
          <img src="/icon.png" alt="" width="40" height="40" />
          <span style={{ display: 'flex', flexDirection: 'column' }}>
            <span className="shadow" style={{ fontWeight: 700, fontSize: 14, whiteSpace: 'nowrap' }}>
              {t('app.name')}
            </span>
            <span className="muted small">{t('app.subtitle')}</span>
          </span>
        </Link>
        <ServerMenu {...menu} />
        <ProfileBox {...profile}>
          {/* con una sola no hay que elegir */}
          {group && group.pages.length > 1 && (
            <div className="subnav">
              {group.pages.map(({ to, label }) => (
                <NavLink key={to} to={to} className={({ isActive }) => (isActive ? 'slot active' : '')}>
                  {t(label)}
                </NavLink>
              ))}
            </div>
          )}
        </ProfileBox>
      </nav>
      <main className="content">
        <ExtraSectionsContext value={extras}>
          <Routes>
            <Route path="/" element={<Dashboard />} />
            {admin && <Route path="/new" element={<SetupWizard />} />}
            {admin && <Route path="/users" element={<UsersPage />} />}
            <Route path="/instances/:name" element={<OpenInstance />} />
            <Route path="/instances/:name/setup" element={<SetupWizard />} />
            <Route path="/account" element={<AccountPage />} />
            <Route path="/settings/account" element={<Navigate to="/account" replace />} />
            <Route path="/settings/:section?" element={<SettingsPage />} />
            <Route path="*" element={<Navigate to="/" replace />} />
          </Routes>
        </ExtraSectionsContext>
      </main>
      <MobileMenu {...menu} shown={menuOpen} setShown={setMenuOpen} title={place} group={group} profile={<ProfileBox {...profile} />} />
      {editor && <ThemeEditor key={editor.id} editing={editor.id} onClose={closeEditor} />}
      <Notices update={update} updateAsked={updateAsked} onUpdateAnswered={() => setUpdateAsked(false)} />
    </div>
  )
}

// se pasa de un servidor a otro sin salir de la pagina: sin la key quedaria a la
// vista lo del anterior
function OpenInstance() {
  const { name } = useParams()
  return <InstancePage key={name} />
}
