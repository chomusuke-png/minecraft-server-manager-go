import { type FormEvent, useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom'
import { ApiError, api, type Instance, type Line, type Permission, type ServerEvent, type WorldInfo } from '../api'
import { ErrorAlert, Modal, StatusBadge } from '../components/ui'
import { displayState, duration, formatBytes, isActive, setupDone, tunnelAddress, uptime, useNow } from '../components/helpers'
import { PlayitClaim, usePlayitStatus } from '../components/playit'
import { can, canSetUp } from '../session'
import { useStream } from '../stream'
import { CopyButton } from '../components/CopyButton'
import { CrashNotice } from '../components/CrashNotice'
import { ConsoleLine } from '../components/ConsoleLine'
import { DomainPanel, OpenPortCheck } from '../components/DomainPanel'
import { IntegrationShortcut } from '../components/IntegrationShortcut'
import { JobBanner } from '../components/JobBanner'
import { PixelIcon } from '../components/PixelIcon'
import { PortField } from '../components/PortField'
import { ServerFields } from '../components/ServerFields'
import { ServerBanner } from '../components/ServerBanner'
import { ServerIcon } from '../components/ServerIcon'
import { useDiskSize } from '../components/useDiskSize'
import { useServerChoice } from '../components/useServerChoice'
import { integrations } from '../integrations'
import { IntegrationWindow } from '../integrations/IntegrationWindow'
import { FilesTab } from './FilesTab'
import { ActivityTab } from './ActivityTab'
import { BackupsTab } from './BackupsTab'
import { useMenu } from '../menu'
import { AddonsTab, PropertiesTab } from './InstanceTabs'
import { PlayersTab } from './PlayersTab'
import { TasksTab } from './TasksTab'
import { WorldsTab } from './WorldsTab'

type Tab = 'console' | 'players' | 'activity' | 'install' | 'addons' | 'worlds' | 'files' | 'backups' | 'tasks' | 'settings'
const tabs: [Tab, Permission[]][] = [
  ['console', ['instance.view']],
  ['players', ['stats.view']],
  ['activity', ['stats.view']],
  ['install', ['instance.install']],
  ['addons', ['addons.manage']],
  ['worlds', ['worlds.manage']],
  ['files', ['files.view']],
  ['backups', ['backups.create']],
  ['tasks', ['tasks.manage']],
  ['settings', ['instance.settings', 'instance.tunnel', 'properties.edit', 'instance.delete']],
]

const javaCodes = ['java.missing', 'java.incompatible', 'server.java_mismatch']

export function InstancePage() {
  const { t } = useTranslation()
  const { name = '' } = useParams()
  const [params, setParams] = useSearchParams()
  const [instance, setInstance] = useState<Instance | null>(null)
  const [error, setError] = useState<unknown>(null)
  const [lines, setLines] = useState<Line[]>([])
  const [events, setEvents] = useState<ServerEvent[]>([])
  const [javaProblem, setJavaProblem] = useState<string | null>(null)
  const [extraTabs, setExtraTabs] = useState<string[] | null>(null)
  const [managing, setManaging] = useState<string | null>(null)
  const menu = useMenu()
  const closeManaging = useCallback(() => setManaging(null), [])

  const load = useCallback(async () => {
    try {
      setInstance(await api.instance(name))
      setError(null)
    } catch (err) {
      setError(err)
    }
  }, [name])

  const loadConsole = useCallback(async () => {
    // por separado: puede tener permiso para los eventos y no para la consola
    const [logs, history] = await Promise.all([api.logs(name).catch((): Line[] => []), api.events(name).catch((): ServerEvent[] => [])])
    setLines(logs)
    setEvents(history)
  }, [name])

  useEffect(() => {
    void load()
    void loadConsole()
  }, [load, loadConsole])

  // al iniciar o detener pudieron cambiar los plugins
  const seesExtras = instance !== null && can(instance, 'stats.view')
  const serverState = instance?.status.state
  useEffect(() => {
    if (!seesExtras) return
    let active = true
    api.integrationTabs(name).then(
      (found) => active && setExtraTabs(found.tabs.filter((id) => integrations[id]?.Tab)),
      () => active && setExtraTabs([]),
    )
    return () => {
      active = false
    }
  }, [name, seesExtras, serverState])

  useStream(name, {
    onLine: (_, line) =>
      setLines((current) => {
        // la consola puede llegar repetida justo al conectar: se descarta por seq
        if (current.length > 0 && line.seq <= current[current.length - 1].seq) return current
        return [...current, line].slice(-2000)
      }),
    onEvent: (event, status) => {
      setEvents((current) => [...current, event].slice(-200))
      setInstance((current) => (current ? { ...current, status } : current))
      if (event.code === 'server.java_mismatch') setJavaProblem(event.code)
    },
    onJob: (job) => {
      if (job.state === 'running') setInstance((current) => (current ? { ...current, job } : current))
      else void load()
    },
    onStatus: (status) => setInstance((current) => (current ? { ...current, status } : current)),
    onReconnect: () => {
      void load()
      void loadConsole()
    },
  })

  if (error instanceof ApiError && error.status === 404) {
    return (
      <>
        <Link to="/" className="shadow">
          &lt; {t('detail.back')}
        </Link>
        <ErrorAlert error={error} />
      </>
    )
  }
  if (!instance) {
    return error ? <ErrorAlert error={error} /> : <p className="shadow">{t('common.loading')}</p>
  }

  // despues de recargar ya no esta el evento, pero si el motivo de la caida
  const { state, crash } = instance.status
  const crashedByJava = state === 'crashed' && crash?.code === 'server.java_mismatch' ? crash.code : null

  const requested = params.get('tab')
  const visible = tabs.filter(([, needed]) => needed.some((permission) => can(instance, permission))).map(([item]) => item)
  const extras = seesExtras ? (extraTabs ?? []) : []
  const tab = visible.find((item) => item === requested) ?? extras.find((id) => id === requested) ?? 'console'
  // la pidieron por la direccion, pero falta saber si la tiene
  const waiting = tab === 'console' && seesExtras && extraTabs === null && requested !== null && integrations[requested]?.Tab !== undefined
  const ExtraTab = extras.includes(tab) ? integrations[tab]?.Tab : undefined
  const allTabs: string[] = [...visible, ...extras]
  const tabLabel = (item: string) =>
    extras.includes(item) ? t(`${item}.tab`) : t(item === 'console' && !can(instance, 'console.read') ? 'detail.tab.status' : `detail.tab.${item}`)
  const selectTab = (next: string) => setParams(next === 'console' ? {} : { tab: next }, { replace: true })

  return (
    <>
      <Header instance={instance} onError={setError} onJavaProblem={setJavaProblem} />
      <CrashNotice instance={instance} />
      <ErrorAlert error={error} />
      {instance.tunnel === 'playit' && <PlayitBanner />}
      <Readiness instance={instance} javaProblem={javaProblem ?? crashedByJava} onChanged={load} onJavaFixed={() => setJavaProblem(null)} />

      <nav className="tabs instance-tabs" role="tablist" aria-label={t('detail.tabs')}>
        {allTabs.map((item) => (
          <button key={item} type="button" role="tab" className="btn btn-small" aria-selected={tab === item} onClick={() => selectTab(item)}>
            {tabLabel(item)}
          </button>
        ))}
      </nav>
      {menu.title && createPortal(` · ${tabLabel(tab)}`, menu.title)}
      {menu.sections &&
        createPortal(
          <>
            <p className="shadow sheet-title">{instance.name}</p>
            <div className="tiles">
              {allTabs.map((item) => (
                <button
                  key={item}
                  type="button"
                  className={tab === item ? 'tile slot active' : 'tile'}
                  aria-current={tab === item || undefined}
                  onClick={() => {
                    selectTab(item)
                    menu.close()
                    window.scrollTo(0, 0)
                  }}
                >
                  {tabLabel(item)}
                </button>
              ))}
            </div>
          </>,
          menu.sections,
        )}

      {waiting && <p className="shadow">{t('common.loading')}</p>}
      {ExtraTab && <ExtraTab instance={instance} onManage={can(instance, 'console.send') ? () => setManaging(tab) : undefined} />}
      {managing && <IntegrationWindow id={managing} instance={instance} onClose={closeManaging} />}
      {tab === 'console' && !waiting && <ConsoleTab instance={instance} lines={lines} />}
      {tab === 'players' && <PlayersTab instance={instance} />}
      {tab === 'activity' && <ActivityTab events={events} />}
      {tab === 'install' && <InstallTab instance={instance} />}
      {tab === 'addons' && <AddonsTab instance={instance} />}
      {tab === 'worlds' && <WorldsTab instance={instance} />}
      {tab === 'files' && <FilesTab instance={instance} />}
      {tab === 'backups' && <BackupsTab instance={instance} />}
      {tab === 'tasks' && <TasksTab instance={instance} />}
      {tab === 'settings' && <InstanceSettings instance={instance} onSaved={setInstance} />}
    </>
  )
}

// el aviso de Playit va aparte para consultar su estado solo en las
// instancias que lo usan
function PlayitBanner() {
  return <PlayitClaim status={usePlayitStatus()} />
}

function Header({
  instance,
  onError,
  onJavaProblem,
}: {
  instance: Instance
  onError: (error: unknown) => void
  onJavaProblem: (code: string) => void
}) {
  const { t } = useTranslation()
  const now = useNow()
  const active = isActive(instance.status.state)
  const ready = setupDone(instance) && !instance.lockedBy
  const busy = instance.job?.state === 'running'

  async function run(action: () => Promise<unknown>) {
    onError(null)
    try {
      await action()
    } catch (err) {
      if (err instanceof ApiError && javaCodes.includes(err.code)) onJavaProblem(err.code)
      onError(err)
    }
  }

  return (
    <header style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
      <Link to="/" className="shadow" style={{ width: 'fit-content' }}>
        &lt; {t('detail.back')}
      </Link>
      <div className="page-header">
        <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 16 }}>
          {instance.icon && <ServerIcon instance={instance} size={40} />}
          <h1 className="page-title" style={{ overflowWrap: 'anywhere' }}>
            {instance.name}
          </h1>
          <StatusBadge state={displayState(instance)} />
          {instance.status.state === 'running' && <span className="muted shadow">{uptime(instance.status.started_at, now)}</span>}
          {instance.loaderType && (
            <span className="shadow" style={{ color: 'var(--gold)' }}>
              {instance.loaderType} {instance.mcVersion} {instance.loaderVersion ? `· ${instance.loaderVersion}` : ''}
            </span>
          )}
        </div>
        <div style={{ display: 'flex', flexWrap: 'wrap', gap: 10 }}>
          {can(instance, 'server.restart') && (
            <button type="button" className="btn" disabled={!ready || busy || !active || instance.status.state === 'stopping'} onClick={() => void run(() => api.restart(instance.name))}>
              <PixelIcon name="reload" />
              {t('action.restart')}
            </button>
          )}
          {active && can(instance, 'server.stop') && (
            <button
              type="button"
              className="btn btn-red"
              disabled={instance.status.state === 'stopping'}
              onClick={() => void run(() => api.stop(instance.name))}
            >
              <PixelIcon name="stop" />
              {t('action.stop')}
            </button>
          )}
          {!active && can(instance, 'server.start') && (
            <button type="button" className="btn btn-green" disabled={!ready || busy} onClick={() => void run(() => api.start(instance.name))}>
              <PixelIcon name="start" />
              {t('action.start')}
            </button>
          )}
        </div>
      </div>
    </header>
  )
}

function Readiness({
  instance,
  javaProblem,
  onChanged,
  onJavaFixed,
}: {
  instance: Instance
  javaProblem: string | null
  onChanged: () => Promise<void>
  onJavaFixed: () => void
}) {
  const { t } = useTranslation()
  const [error, setError] = useState<unknown>(null)
  const job = instance.job

  async function fixJava() {
    setError(null)
    try {
      await api.repairJava(instance.name)
      onJavaFixed()
      await onChanged()
    } catch (err) {
      setError(err)
    }
  }

  async function startAnyway() {
    setError(null)
    try {
      await api.start(instance.name, true)
      onJavaFixed()
    } catch (err) {
      setError(err)
    }
  }

  if (job?.state === 'running') return <JobBanner job={job} />
  if (instance.lockedBy && !isActive(instance.status.state)) {
    return (
      <div className="alert alert-warn" role="status">
        {t(instance.lockedBy === 'cli' ? 'lock.cli' : 'lock.panel')}
      </div>
    )
  }

  return (
    <>
      <ErrorAlert error={error} />
      {job?.state === 'failed' && job.error && (
        <div className="alert alert-error" role="alert">
          {job.kind === 'install' ? t('install.failed') : ''} {job.error.message}
        </div>
      )}
      {!setupDone(instance) && (
        <div className="alert alert-warn" style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', justifyContent: 'space-between', gap: 12 }}>
          <span>{t(instance.installed ? 'detail.setupPending' : 'detail.notInstalled')}</span>
          {canSetUp(instance) && (
            <Link className="btn btn-green btn-small" to={`/instances/${encodeURIComponent(instance.name)}/setup`}>
              {t('detail.continueSetup')}
            </Link>
          )}
        </div>
      )}
      {javaProblem && (
        <div className="alert alert-warn" style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', justifyContent: 'space-between', gap: 12 }}>
          <span>{t('detail.javaProblem')}</span>
          <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
            {can(instance, 'instance.install') && (
              <button type="button" className="btn btn-green btn-small" onClick={() => void fixJava()}>
                {t('detail.fixJava')}
              </button>
            )}
            {javaProblem === 'java.incompatible' && can(instance, 'server.start') && (
              <button type="button" className="btn btn-small" onClick={() => void startAnyway()}>
                {t('detail.startAnyway')}
              </button>
            )}
          </div>
        </div>
      )}
    </>
  )
}

function ConsoleTab({ instance, lines }: { instance: Instance; lines: Line[] }) {
  const { t } = useTranslation()
  const output = useRef<HTMLDivElement>(null)
  const stickToBottom = useRef(true)
  // el scroll que hace el propio panel no cuenta como que la persona subio a leer
  const scrollingByCode = useRef(false)
  const [command, setCommand] = useState('')
  const [error, setError] = useState<unknown>(null)
  const active = isActive(instance.status.state)
  const [integration, setIntegration] = useState<string | null>(null)
  const closeIntegration = useCallback(() => setIntegration(null), [])

  // baja sola mientras se este mirando el final; si se subio a leer, se queda.
  // va antes de pintar para que no se vea un salto
  useLayoutEffect(() => {
    const node = output.current
    if (!node || !stickToBottom.current) return
    scrollingByCode.current = true
    node.scrollTop = node.scrollHeight
    requestAnimationFrame(() => {
      scrollingByCode.current = false
    })
  }, [lines])

  async function send(event: FormEvent) {
    event.preventDefault()
    if (!command.trim()) return
    setError(null)
    try {
      await api.command(instance.name, command)
      setCommand('')
    } catch (err) {
      setError(err)
    }
  }

  return (
    <div className="detail">
      {can(instance, 'console.read') && (
        <div className="detail-main">
          <section className="console" aria-label={t('detail.tab.console')}>
            <div className="console-head muted small">
              <span className="console-title">
                <PixelIcon name="console" />
                {t('console.live')}
              </span>
              <span>logs/latest.log</span>
            </div>
            <div
              ref={output}
              className="console-output"
              role="log"
              aria-live="polite"
              tabIndex={0}
              onScroll={(event) => {
                if (scrollingByCode.current) return
                const node = event.currentTarget
                stickToBottom.current = node.scrollHeight - node.scrollTop - node.clientHeight < 40
              }}
            >
              {lines.length === 0 && <span className="muted">{t('console.empty')}</span>}
              {lines.map((line) => (
                <ConsoleLine key={line.seq} text={line.text} />
              ))}
            </div>
            {can(instance, 'console.send') && (
              <form className="console-form" onSubmit={send}>
                <label htmlFor="command" className="visually-hidden">
                  {t('console.commandLabel')}
                </label>
                <span aria-hidden="true" style={{ color: 'var(--green)', paddingLeft: 6 }}>
                  /
                </span>
                <input
                  id="command"
                  value={command}
                  onChange={(event) => setCommand(event.target.value)}
                  placeholder={t('console.placeholder')}
                  disabled={!active}
                  autoComplete="off"
                />
                <button type="submit" className="btn btn-green btn-icon" aria-label={t('console.send')} title={t('console.send')} disabled={!active || !command.trim()}>
                  <PixelIcon name="send" />
                </button>
                <IntegrationShortcut instance={instance} onOpen={setIntegration} />
              </form>
            )}
          </section>
          <ErrorAlert error={error} />
          {integration && <IntegrationWindow id={integration} instance={instance} onClose={closeIntegration} />}
        </div>
      )}

      <aside className="detail-side">
        {can(instance, 'stats.view') && (
          <>
            <div className="panel side-box">
              <h2 className="shadow" style={{ fontSize: 17 }}>
                {t('side.resources')}
              </h2>
              <MemoryBar instance={instance} />
              <div className="kv">
                <span className="muted">{t('side.cpu')}</span>
                <span>{isActive(instance.status.state) ? `${Math.round(instance.status.cpu_percent)} %` : '—'}</span>
              </div>
              <DiskSize instance={instance} />
              <div className="kv">
                <span className="muted">{t('card.restarts')}</span>
                <span>{instance.status.restarts}</span>
              </div>
            </div>

            <div className="panel side-box">
              <h2 className="shadow" style={{ fontSize: 17 }}>
                {t('side.world')}
              </h2>
              <WorldDetails instance={instance} />
              <div className="kv">
                <span className="muted">{t('side.players')}</span>
                <span>
                  {instance.status.players.length}
                  {instance.status.max_players ? ` / ${instance.status.max_players}` : ''}
                </span>
              </div>
              {can(instance, 'worlds.manage') && (
                <Link className="btn btn-small" to="?tab=worlds" replace>
                  {t('worlds.manage')}
                </Link>
              )}
            </div>
          </>
        )}

        <div className="panel side-box">
          <h2 className="shadow" style={{ fontSize: 17 }}>
            {t('side.connection')}
          </h2>
          <div className="kv">
            <span className="muted">{t('side.tunnel')}</span>
            <span>{t(`tunnel.${instance.tunnel}`)}</span>
          </div>
          <div className="kv">
            <span className="muted">{t('side.address')}</span>
            <span className="mono-aqua">{tunnelAddress(instance, t)}</span>
          </div>
          <div className="kv">
            <span className="muted">{t('side.port')}</span>
            <span>{instance.port ?? '—'}</span>
          </div>
          {instance.javaPath && (
            <div className="kv">
              <span className="muted">{t('side.java')}</span>
              <span className="small">{instance.javaPath}</span>
            </div>
          )}
        </div>
      </aside>
    </div>
  )
}

function InstallTab({ instance }: { instance: Instance }) {
  const { t } = useTranslation()
  const server = useServerChoice(instance.loaderType ?? 'paper', instance.mcVersion ?? '')
  const [backup, setBackup] = useState(true)
  const [error, setError] = useState<unknown>(null)
  const busy = instance.job?.state === 'running'
  const active = isActive(instance.status.state)

  async function submit(event: FormEvent) {
    event.preventDefault()
    setError(null)
    try {
      await api.install(instance.name, { ...server.choice, skipBackup: !backup })
    } catch (err) {
      setError(err)
    }
  }

  return (
    <form className="panel" onSubmit={submit}>
      <div className="grass-edge" />
      <div className="section form">
        <h2>{t('install.title')}</h2>
        {instance.installed && instance.loaderType && (
          <p className="muted" style={{ margin: 0 }}>
            {t('install.current', { loader: instance.loaderType, version: instance.mcVersion })}
          </p>
        )}
        {active && <div className="alert alert-warn">{t('settings.stopFirst')}</div>}
        <ErrorAlert error={error ?? server.error} />
        <ServerFields state={server} />
        {instance.loaderType && (
          <label className="check">
            <input type="checkbox" checked={backup} onChange={(event) => setBackup(event.target.checked)} />
            <span>
              {t('install.backup')}
              <span className="muted small" style={{ display: 'block' }}>
                {t('install.backupHint')}
              </span>
            </span>
          </label>
        )}
        <div>
          <button type="submit" className="btn btn-green" disabled={busy || active || !server.loader}>
            {busy ? t('install.running') : t('install.submit')}
          </button>
        </div>
      </div>
    </form>
  )
}

function InstanceSettings({ instance, onSaved }: { instance: Instance; onSaved: (instance: Instance) => void }) {
  return (
    <>
      {can(instance, 'properties.edit') && <ServerBanner instance={instance} onSaved={onSaved} />}
      {(can(instance, 'instance.settings') || can(instance, 'instance.tunnel')) && <GeneralSettings instance={instance} onSaved={onSaved} />}
      {can(instance, 'instance.tunnel') && instance.tunnel !== 'none' && instance.domain && (instance.tunnel !== 'playit' || instance.tunnelAddress) && <DomainPanel instance={instance} />}
      {can(instance, 'properties.edit') && <PropertiesTab instance={instance} />}
      {can(instance, 'instance.delete') && <DeleteInstance instance={instance} />}
    </>
  )
}

function GeneralSettings({ instance, onSaved }: { instance: Instance; onSaved: (instance: Instance) => void }) {
  const { t } = useTranslation()
  const general = can(instance, 'instance.settings')
  const canTunnel = can(instance, 'instance.tunnel')
  const [ram, setRam] = useState(instance.ramGB)
  const [tunnel, setTunnel] = useState<string>(instance.tunnel)
  const [domain, setDomain] = useState(instance.domain ?? '')
  const [tunnelAddress, setTunnelAddress] = useState(instance.tunnelAddress ?? '')
  const [openPort, setOpenPort] = useState(instance.openPort)
  const [port, setPort] = useState(instance.port ?? 25565)
  const loadPort = useCallback((wanted?: number) => api.port(instance.name, wanted), [instance.name])
  const [error, setError] = useState<unknown>(null)
  const [saved, setSaved] = useState(false)
  const locked = isActive(instance.status.state) || instance.job?.state === 'running'

  async function submit(event: FormEvent) {
    event.preventDefault()
    setError(null)
    setSaved(false)
    try {
      const updated = await api.updateSettings(instance.name, {
        ...(general ? { ramGB: ram } : {}),
        ...(canTunnel
          ? {
              tunnel,
              ...(tunnel !== 'none' ? { domain: domain.trim() } : {}),
              ...(tunnel === 'playit' ? { tunnelAddress: domain.trim() ? tunnelAddress : '' } : {}),
              ...(tunnel === 'domain' ? { openPort } : {}),
            }
          : {}),
        ...(general && instance.propertiesReady ? { port } : {}),
      })
      onSaved(updated)
      setDomain(updated.domain ?? '')
      setTunnelAddress(updated.tunnelAddress ?? '')
      setSaved(true)
    } catch (err) {
      setError(err)
    }
  }

  return (
    <form className="panel" onSubmit={submit}>
      <div className="grass-edge" />
      <div className="section form">
        <h2>{t('settings.general')}</h2>
        {locked && <div className="alert alert-warn">{t('settings.stopFirst')}</div>}
        <ErrorAlert error={error} />
        {saved && (
          <div className="alert alert-ok" role="status">
            {t('settings.saved')}
          </div>
        )}
        <fieldset disabled={locked} style={{ border: 0, padding: 0, margin: 0 }} className="grid-2">
          {general && (
            <div className="form-row">
              <label htmlFor="settings-ram">{t('settings.ram')}</label>
              <input
                id="settings-ram"
                type="number"
                min={0}
                className="field"
                value={ram}
                onChange={(e) => setRam(Number(e.target.value))}
                aria-describedby="settings-ram-hint"
              />
              <span id="settings-ram-hint" className="muted small">
                {t('create.ramHint')}
              </span>
            </div>
          )}
          {canTunnel && (
            <div className="form-row">
              <label htmlFor="settings-tunnel">{t('settings.tunnel')}</label>
              <select id="settings-tunnel" className="field" value={tunnel} onChange={(e) => setTunnel(e.target.value)}>
                <option value="playit">{t('tunnel.playit')}</option>
                <option value="ngrok">{t('tunnel.ngrok')}</option>
                <option value="domain">{t('tunnel.domain')}</option>
                <option value="none">{t('tunnel.none')}</option>
              </select>
            </div>
          )}
          {canTunnel && tunnel !== 'none' && (
            <div className="form-row">
              <label htmlFor="settings-domain">{t(tunnel === 'domain' ? 'settings.domain' : 'settings.domainOptional')}</label>
              <input
                id="settings-domain"
                className="field"
                value={domain}
                required={tunnel === 'domain'}
                onChange={(e) => setDomain(e.target.value)}
                placeholder="survival.midominio.com"
                autoComplete="off"
                spellCheck={false}
                aria-describedby="settings-domain-hint"
              />
              <span id="settings-domain-hint" className="muted small">
                {t(tunnel === 'domain' ? 'settings.domainHint' : tunnel === 'ngrok' ? 'settings.domainNgrokHint' : 'settings.domainPlayitHint')}
              </span>
            </div>
          )}
          {canTunnel && tunnel === 'playit' && domain.trim() && (
            <div className="form-row">
              <label htmlFor="settings-tunnel-address">{t('settings.tunnelAddress')}</label>
              <input
                id="settings-tunnel-address"
                className="field"
                value={tunnelAddress}
                required
                onChange={(e) => setTunnelAddress(e.target.value)}
                placeholder="algo.gl.joinmc.link"
                autoComplete="off"
                spellCheck={false}
                aria-describedby="settings-tunnel-address-hint"
              />
              <span id="settings-tunnel-address-hint" className="muted small">
                {t('settings.tunnelAddressHint')}
              </span>
            </div>
          )}
          {general && instance.propertiesReady && (
            <PortField id="settings-port" label={t('settings.port')} value={String(port)} hint={t('settings.portHint')} load={loadPort} onChange={(value) => setPort(Number(value))} />
          )}
        </fieldset>
        {canTunnel && tunnel === 'domain' && <OpenPortCheck checked={openPort} disabled={locked} onChange={setOpenPort} />}
        <div>
          <button type="submit" className="btn btn-green" disabled={locked}>
            {t('common.save')}
          </button>
        </div>
      </div>
    </form>
  )
}

// el nombre se pide en una ventana, para que no haya un formulario de borrar
// siempre a la vista
function DeleteInstance({ instance }: { instance: Instance }) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const close = useCallback(() => setOpen(false), [])
  const locked = isActive(instance.status.state) || instance.job?.state === 'running'

  return (
    <section className="panel">
      <div className="grass-edge" style={{ background: 'var(--danger)' }} />
      <div className="section" style={{ flexDirection: 'row', flexWrap: 'wrap', alignItems: 'center', justifyContent: 'space-between' }}>
        <div style={{ flex: '1 1 240px', minWidth: 0, display: 'flex', flexDirection: 'column', gap: 6 }}>
          <h2>{t('danger.title')}</h2>
          <span className="muted small">{t(locked ? 'danger.stopFirst' : 'danger.warning')}</span>
        </div>
        <button type="button" className="btn btn-red" disabled={locked} onClick={() => setOpen(true)}>
          {t('danger.open')}
        </button>
      </div>
      {open && <DeleteModal instance={instance} onClose={close} />}
    </section>
  )
}

function DeleteModal({ instance, onClose }: { instance: Instance; onClose: () => void }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const [confirm, setConfirm] = useState('')
  const [error, setError] = useState<unknown>(null)

  async function submit(event: FormEvent) {
    event.preventDefault()
    setError(null)
    try {
      await api.deleteInstance(instance.name, confirm)
      navigate('/', { replace: true })
    } catch (err) {
      setError(err)
    }
  }

  return (
    <Modal title={t('danger.title')} onClose={onClose}>
      <form className="form" onSubmit={submit}>
        <p style={{ margin: 0, color: '#ffc4bc' }}>{t('danger.warning')}</p>
        <ErrorAlert error={error} />
        <div className="form-row">
          <label htmlFor="confirm">{t('danger.confirm', { name: instance.name })}</label>
          <input id="confirm" className="field" value={confirm} onChange={(e) => setConfirm(e.target.value)} autoComplete="off" />
        </div>
        <div style={{ display: 'flex', gap: 10, justifyContent: 'flex-end' }}>
          <button type="button" className="btn" onClick={onClose}>
            {t('common.cancel')}
          </button>
          <button type="submit" className="btn btn-red" disabled={confirm !== instance.name}>
            {t('danger.submit')}
          </button>
        </div>
      </form>
    </Modal>
  )
}

function DiskSize({ instance }: { instance: Instance }) {
  const { t } = useTranslation()
  const size = useDiskSize(instance)
  return (
    <div className="kv">
      <span className="muted">{t('side.disk')}</span>
      <span>{size}</span>
    </div>
  )
}

// se vuelve a pedir al arrancar y al detenerse, que es cuando guarda
function WorldDetails({ instance }: { instance: Instance }) {
  const { t, i18n } = useTranslation()
  const [world, setWorld] = useState<WorldInfo | null>(null)
  const { name } = instance
  const { state } = instance.status

  useEffect(() => {
    let current = true
    const load = () =>
      void api.world(name).then(
        (found) => current && setWorld(found),
        () => undefined,
      )
    load()
    const timer = setInterval(load, 60000)
    return () => {
      current = false
      clearInterval(timer)
    }
  }, [name, state])

  const difficulty = world?.hardcore ? 'hardcore' : world?.difficulty
  return (
    <>
      <div className="kv">
        <span className="muted">{t('side.days')}</span>
        <span>{world?.days?.toLocaleString(i18n.language) ?? '—'}</span>
      </div>
      <div className="kv">
        <span className="muted">{t('side.played')}</span>
        <span>{typeof world?.played === 'number' ? duration(world.played) : '—'}</span>
      </div>
      <div className="kv">
        <span className="muted">{t('side.difficulty')}</span>
        <span>{difficulty ? t(`properties.difficulty.${difficulty}`) : '—'}</span>
      </div>
      {world?.seed && (
        <div className="kv">
          <span className="muted">{t('side.seed')}</span>
          <span className="seed">
            <span className="small">{world.seed}</span>
            <CopyButton text={world.seed} />
          </span>
        </div>
      )}
    </>
  )
}

export function MemoryBar({ instance }: { instance: Instance }) {
  const { t, i18n } = useTranslation()
  const assigned = instance.effectiveRamGB * 1024 * 1024 * 1024
  const used = isActive(instance.status.state) ? (instance.status.memory_bytes ?? 0) : 0
  const percent = assigned > 0 ? Math.min(100, (used / assigned) * 100) : 0
  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
      <div className="kv">
        <span className="muted">{t('side.memory')}</span>
        <span>
          {used > 0
            ? t('card.memoryOf', { used: formatBytes(used, i18n.language), total: t('common.gb', { value: instance.effectiveRamGB }) })
            : t('common.gb', { value: instance.effectiveRamGB })}
        </span>
      </div>
      <div className="slot bar" role="progressbar" aria-label={t('side.memory')} aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(percent)}>
        <div style={{ width: `${percent}%` }} />
      </div>
    </div>
  )
}
