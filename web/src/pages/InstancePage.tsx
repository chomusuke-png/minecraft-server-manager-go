import { type FormEvent, useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom'
import { ApiError, api, type Instance, type Line, type Loader, type LoaderVersions, type PropertiesForm, type ServerEvent } from '../api'
import { ErrorAlert, StatusBadge } from '../components/ui'
import { displayState, formatBytes, isActive, tunnelAddress, uptime, useNow } from '../components/helpers'
import { PlayitClaim, usePlayitStatus } from '../components/playit'
import { useStream } from '../stream'
import { JobBanner } from '../components/JobBanner'
import { AddonsTab, BackupsTab, PropertiesTab } from './InstanceTabs'

type Tab = 'console' | 'install' | 'addons' | 'backups' | 'properties' | 'settings' | 'danger'
const tabs: Tab[] = ['console', 'install', 'addons', 'backups', 'properties', 'settings', 'danger']

// los errores de Java que se arreglan consiguiendo otro runtime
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

  const load = useCallback(async () => {
    try {
      setInstance(await api.instance(name))
      setError(null)
    } catch (err) {
      setError(err)
    }
  }, [name])

  const loadConsole = useCallback(async () => {
    const [logs, history] = await Promise.all([api.logs(name), api.events(name)]).catch(() => [[], []] as [Line[], ServerEvent[]])
    setLines(logs)
    setEvents(history)
  }, [name])

  useEffect(() => {
    void load()
    void loadConsole()
  }, [load, loadConsole])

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

  const requested = params.get('tab') as Tab | null
  const tab: Tab = requested && tabs.includes(requested) ? requested : instance.installed ? 'console' : 'install'
  const selectTab = (next: Tab) => setParams(next === 'console' ? {} : { tab: next }, { replace: true })

  return (
    <>
      <Header instance={instance} onError={setError} onJavaProblem={setJavaProblem} />
      <ErrorAlert error={error} />
      {instance.tunnel === 'playit' && <PlayitBanner />}
      <Readiness instance={instance} javaProblem={javaProblem} onChanged={load} onGoInstall={() => selectTab('install')} onJavaFixed={() => setJavaProblem(null)} />

      <nav className="tabs" role="tablist" aria-label={t('detail.tabs')}>
        {tabs.map((item) => (
          <button
            key={item}
            type="button"
            role="tab"
            className="btn btn-small"
            aria-selected={tab === item}
            onClick={() => selectTab(item)}
          >
            {t(`detail.tab.${item}`)}
          </button>
        ))}
      </nav>

      {tab === 'console' && <ConsoleTab instance={instance} lines={lines} events={events} />}
      {tab === 'install' && <InstallTab instance={instance} />}
      {tab === 'addons' && <AddonsTab instance={instance} />}
      {tab === 'backups' && <BackupsTab instance={instance} keepMin={instance.effectiveBackupKeepMin} />}
      {tab === 'properties' && <PropertiesTab instance={instance} />}
      {tab === 'settings' && <SettingsTab instance={instance} onSaved={setInstance} />}
      {tab === 'danger' && <DangerTab instance={instance} />}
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
  const ready = instance.installed && instance.propertiesReady && instance.eulaAccepted && !instance.lockedBy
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
          <button type="button" className="btn" disabled={!ready || busy || !active || instance.status.state === 'stopping'} onClick={() => void run(() => api.restart(instance.name))}>
            {t('action.restart')}
          </button>
          {active ? (
            <button
              type="button"
              className="btn btn-red"
              disabled={instance.status.state === 'stopping'}
              onClick={() => void run(() => api.stop(instance.name))}
            >
              {t('action.stop')}
            </button>
          ) : (
            <button type="button" className="btn btn-green" disabled={!ready || busy} onClick={() => void run(() => api.start(instance.name))}>
              {t('action.start')}
            </button>
          )}
        </div>
      </div>
    </header>
  )
}

// Readiness muestra lo que falta para poder arrancar, en orden, con el boton
// que lo resuelve
function Readiness({
  instance,
  javaProblem,
  onChanged,
  onGoInstall,
  onJavaFixed,
}: {
  instance: Instance
  javaProblem: string | null
  onChanged: () => Promise<void>
  onGoInstall: () => void
  onJavaFixed: () => void
}) {
  const { t } = useTranslation()
  const [error, setError] = useState<unknown>(null)
  const job = instance.job

  async function acceptEula() {
    setError(null)
    try {
      await api.acceptEula(instance.name)
      await onChanged()
    } catch (err) {
      setError(err)
    }
  }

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
      {!instance.installed && (
        <div className="alert alert-warn" style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', justifyContent: 'space-between', gap: 12 }}>
          <span>{t('detail.notInstalled')}</span>
          <button type="button" className="btn btn-green btn-small" onClick={onGoInstall}>
            {t('detail.goInstall')}
          </button>
        </div>
      )}
      {instance.installed && !instance.propertiesReady && <PropertiesSetup instance={instance} onSaved={onChanged} />}
      {instance.installed && instance.propertiesReady && !instance.eulaAccepted && (
        <div className="alert alert-warn" style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', justifyContent: 'space-between', gap: 12 }}>
          <span>
            {t('detail.needsEula')}{' '}
            <a href="https://aka.ms/MinecraftEULA" target="_blank" rel="noreferrer" style={{ color: 'var(--aqua)' }}>
              {t('detail.eulaLink')}
            </a>
          </span>
          <button type="button" className="btn btn-green btn-small" onClick={() => void acceptEula()}>
            {t('detail.acceptEula')}
          </button>
        </div>
      )}
      {javaProblem && (
        <div className="alert alert-warn" style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', justifyContent: 'space-between', gap: 12 }}>
          <span>{t('detail.javaProblem')}</span>
          <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
            <button type="button" className="btn btn-green btn-small" onClick={() => void fixJava()}>
              {t('detail.fixJava')}
            </button>
            {javaProblem === 'java.incompatible' && (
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

function lineClass(text: string): string | undefined {
  if (text.startsWith('> ')) return 'line-command'
  if (/\bERROR\b|Exception|FATAL/.test(text)) return 'line-error'
  if (/\bWARN\b/.test(text)) return 'line-warn'
  if (/Done \([0-9.,]+s\)!/.test(text)) return 'line-ready'
  return undefined
}

function ConsoleTab({ instance, lines, events }: { instance: Instance; lines: Line[]; events: ServerEvent[] }) {
  const { t } = useTranslation()
  const output = useRef<HTMLDivElement>(null)
  const stickToBottom = useRef(true)
  // el scroll que hace el propio panel no cuenta como que la persona subio a leer
  const scrollingByCode = useRef(false)
  const [command, setCommand] = useState('')
  const [error, setError] = useState<unknown>(null)
  const active = isActive(instance.status.state)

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
      <div className="detail-main">
        <section className="console" aria-label={t('detail.tab.console')}>
          <div className="console-head muted small">
            <span>{t('console.live')}</span>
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
              <div key={line.seq} className={lineClass(line.text)}>
                {line.text}
              </div>
            ))}
          </div>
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
            <button type="submit" className="btn btn-green" disabled={!active || !command.trim()}>
              {t('console.send')}
            </button>
          </form>
        </section>
        <ErrorAlert error={error} />
      </div>

      <aside className="detail-side">
        <div className="panel side-box">
          <h2 className="shadow" style={{ fontSize: 17 }}>
            {t('side.resources')}
          </h2>
          <MemoryBar instance={instance} />
          <div className="kv">
            <span className="muted">{t('side.cpu')}</span>
            <span>{isActive(instance.status.state) ? `${Math.round(instance.status.cpu_percent)} %` : '—'}</span>
          </div>
          <div className="kv">
            <span className="muted">{t('card.restarts')}</span>
            <span>{instance.status.restarts}</span>
          </div>
        </div>

        <div className="panel side-box">
          <div className="kv">
            <h2 className="shadow" style={{ fontSize: 17 }}>
              {t('side.players')}
            </h2>
            <span className="muted">
              {instance.status.players.length}
              {instance.status.max_players ? ` / ${instance.status.max_players}` : ''}
            </span>
          </div>
          {instance.status.players.length === 0 && <span className="muted small">{t('side.noPlayers')}</span>}
          {instance.status.players.map((player) => (
            <div key={player} className="slot" style={{ display: 'flex', alignItems: 'center', gap: 10, padding: '4px 8px 4px 4px' }}>
              <span aria-hidden="true" style={{ width: 24, height: 24, border: '2px solid #000', background: avatarColor(player), display: 'inline-flex', alignItems: 'center', justifyContent: 'center', color: '#000', fontWeight: 700, fontSize: 12 }}>
                {player.charAt(0).toUpperCase()}
              </span>
              <span style={{ overflowWrap: 'anywhere' }}>{player}</span>
            </div>
          ))}
        </div>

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
          <div className="kv">
            <span className="muted">{t('side.java')}</span>
            <span className="small">{instance.javaPath}</span>
          </div>
        </div>

        <div className="panel side-box">
          <h2 className="shadow" style={{ fontSize: 17 }}>
            {t('side.events')}
          </h2>
          {events.length === 0 && <span className="muted small">{t('side.noEvents')}</span>}
          {events
            .slice(-8)
            .reverse()
            .map((event, index) => (
              <div key={`${event.time}-${index}`} className="small" style={{ display: 'flex', gap: 8 }}>
                <span className="muted">{new Date(event.time).toLocaleTimeString()}</span>
                <span>{event.message}</span>
              </div>
            ))}
        </div>
      </aside>
    </div>
  )
}

function InstallTab({ instance }: { instance: Instance }) {
  const { t } = useTranslation()
  const [loaders, setLoaders] = useState<Loader[]>([])
  const [loader, setLoader] = useState(instance.loaderType ?? 'paper')
  const [mcList, setMcList] = useState<{ stable: string[]; known: string[] } | null>(null)
  const [mcVersion, setMcVersion] = useState(instance.mcVersion ?? '')
  const [bases, setBases] = useState<{ base: string; label: string }[]>([])
  const [base, setBase] = useState('')
  const [versions, setVersions] = useState<LoaderVersions | null>(null)
  const [loaderVersion, setLoaderVersion] = useState('')
  const [error, setError] = useState<unknown>(null)
  const [loadingVersions, setLoadingVersions] = useState(false)
  const busy = instance.job?.state === 'running'
  const active = isActive(instance.status.state)

  useEffect(() => {
    api.loaders().then(setLoaders, setError)
  }, [])

  useEffect(() => {
    setMcList(null)
    setVersions(null)
    api.mcVersions(loader).then(setMcList, setError)
  }, [loader])

  // la version del loader solo se busca cuando la de Minecraft es una que el
  // loader publico
  const effectiveMc = mcVersion.trim() || mcList?.stable[0] || ''
  const mcKnown = Boolean(mcList?.known.includes(effectiveMc))

  useEffect(() => {
    setBases([])
    if (loader !== 'arclight' || !mcKnown) return
    api.arclightBases(effectiveMc).then((found) => {
      setBases(found)
      setBase((current) => (found.some((item) => item.base === current) ? current : (found[0]?.base ?? '')))
    }, setError)
  }, [loader, effectiveMc, mcKnown])

  useEffect(() => {
    setVersions(null)
    setLoaderVersion('')
    if (loader === 'vanilla' || !mcKnown || (loader === 'arclight' && !base)) return
    setLoadingVersions(true)
    api
      .loaderVersions(loader, effectiveMc, loader === 'arclight' ? base : '')
      .then(setVersions, setError)
      .finally(() => setLoadingVersions(false))
  }, [loader, effectiveMc, mcKnown, base])

  async function submit(event: FormEvent) {
    event.preventDefault()
    setError(null)
    try {
      await api.install(instance.name, {
        loaderType: loader,
        mcVersion: mcVersion.trim(),
        loaderVersion,
        arclightBase: loader === 'arclight' ? base : '',
      })
    } catch (err) {
      setError(err)
    }
  }

  const range = mcList && mcList.stable.length > 0 ? t('install.mcVersionRange', { oldest: mcList.stable[mcList.stable.length - 1], newest: mcList.stable[0] }) : ''
  const otherVersions = (versions?.known ?? []).filter((v) => v !== versions?.default && v !== versions?.latest).slice(0, 40)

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
        <ErrorAlert error={error} />

        <div className="grid-2">
          <div className="form-row">
            <label htmlFor="loader">{t('install.loader')}</label>
            <select id="loader" className="field" value={loader} onChange={(e) => setLoader(e.target.value)}>
              {loaders.map((item) => (
                <option key={item.type} value={item.type}>
                  {item.label} — {t(`install.supports.${item.supports}`)}
                </option>
              ))}
            </select>
          </div>

          <div className="form-row">
            <label htmlFor="mc-version">
              {t('install.mcVersion')} {range && <span className="small">({range})</span>}
            </label>
            <input
              id="mc-version"
              className="field"
              list="mc-versions"
              value={mcVersion}
              placeholder={mcList?.stable[0] ?? ''}
              onChange={(e) => setMcVersion(e.target.value)}
              aria-describedby="mc-version-hint"
            />
            <datalist id="mc-versions">
              {mcList?.stable.slice(0, 80).map((version) => <option key={version} value={version} />)}
            </datalist>
            <span id="mc-version-hint" className="muted small">
              {t('install.mcVersionHint')}
            </span>
          </div>

          {loader === 'arclight' && bases.length > 0 && (
            <div className="form-row">
              <label htmlFor="base">{t('install.base')}</label>
              <select id="base" className="field" value={base} onChange={(e) => setBase(e.target.value)}>
                {bases.map((item) => (
                  <option key={item.base} value={item.base}>
                    {item.label}
                  </option>
                ))}
              </select>
            </div>
          )}

          {loader !== 'vanilla' && (
            <div className="form-row">
              <label htmlFor="loader-version">{t('install.loaderVersion')}</label>
              <select
                id="loader-version"
                className="field"
                value={loaderVersion}
                onChange={(e) => setLoaderVersion(e.target.value)}
                disabled={!versions}
              >
                {!versions && <option value="">{loadingVersions ? t('install.loadingVersions') : '—'}</option>}
                {versions && <option value="">{t('install.loaderVersionDefault', { version: versions.default })}</option>}
                {versions?.latest && versions.latest !== versions.default && (
                  <option value={versions.latest}>{t('install.loaderVersionLatest', { version: versions.latest })}</option>
                )}
                {otherVersions.map((version) => (
                  <option key={version} value={version}>
                    {version}
                  </option>
                ))}
              </select>
            </div>
          )}
        </div>

        <div>
          <button type="submit" className="btn btn-green" disabled={busy || active || !loader}>
            {busy ? t('install.running') : t('install.submit')}
          </button>
        </div>
      </div>
    </form>
  )
}

function PropertiesSetup({ instance, onSaved }: { instance: Instance; onSaved: () => Promise<void> }) {
  const { t } = useTranslation()
  const [form, setForm] = useState<PropertiesForm | null>(null)
  const [worldTypes, setWorldTypes] = useState<string[]>([])
  const [error, setError] = useState<unknown>(null)

  useEffect(() => {
    api.propertiesDefaults(instance.name).then(setForm, setError)
    api.worldTypes().then(setWorldTypes, setError)
  }, [instance.name])

  if (!form) return <ErrorAlert error={error} />

  const update = (patch: Partial<PropertiesForm>) => setForm({ ...form, ...patch })
  const difficultyValue = form.hardcore ? 'hardcore' : form.difficulty

  async function submit(event: FormEvent) {
    event.preventDefault()
    setError(null)
    try {
      await api.writeProperties(instance.name, form!)
      await onSaved()
    } catch (err) {
      setError(err)
    }
  }

  return (
    <form className="panel" onSubmit={submit}>
      <div className="grass-edge" />
      <div className="section form">
        <h2>{t('properties.title')}</h2>
        <p className="muted" style={{ margin: 0 }}>
          {t('detail.needsProperties')} {t('properties.intro')}
        </p>
        <ErrorAlert error={error} />
        <div className="grid-2">
          <div className="form-row">
            <label htmlFor="motd">{t('properties.motd')}</label>
            <input id="motd" className="field" value={form.motd} onChange={(e) => update({ motd: e.target.value })} />
          </div>
          <div className="form-row">
            <label htmlFor="difficulty">{t('properties.difficulty')}</label>
            <select
              id="difficulty"
              className="field"
              value={difficultyValue}
              onChange={(e) =>
                e.target.value === 'hardcore' ? update({ difficulty: 'hard', hardcore: true }) : update({ difficulty: e.target.value, hardcore: false })
              }
            >
              {['peaceful', 'easy', 'normal', 'hard', 'hardcore'].map((value) => (
                <option key={value} value={value}>
                  {t(`properties.difficulty.${value}`)}
                </option>
              ))}
            </select>
          </div>
          <div className="form-row">
            <label htmlFor="world-type">{t('properties.worldType')}</label>
            <select id="world-type" className="field" value={form.worldType} onChange={(e) => update({ worldType: e.target.value })}>
              {worldTypes.map((value) => (
                <option key={value} value={value}>
                  {t(`properties.worldType.${value}`)}
                </option>
              ))}
            </select>
          </div>
          <div className="form-row">
            <label htmlFor="max-players">{t('properties.maxPlayers')}</label>
            <input
              id="max-players"
              type="number"
              min={1}
              className="field"
              value={form.maxPlayers}
              onChange={(e) => update({ maxPlayers: Number(e.target.value) })}
            />
          </div>
          <div className="form-row">
            <label htmlFor="port">{t('properties.port')}</label>
            <input id="port" type="number" min={1} max={65535} className="field" value={form.port} onChange={(e) => update({ port: Number(e.target.value) })} />
          </div>
        </div>
        <label className="check">
          <input type="checkbox" checked={form.onlineMode} onChange={(e) => update({ onlineMode: e.target.checked })} />
          {t('properties.onlineMode')}
        </label>
        <div>
          <button type="submit" className="btn btn-green">
            {t('properties.submit')}
          </button>
        </div>
      </div>
    </form>
  )
}

function SettingsTab({ instance, onSaved }: { instance: Instance; onSaved: (instance: Instance) => void }) {
  const { t } = useTranslation()
  const [ram, setRam] = useState(instance.ramGB)
  const [keepMin, setKeepMin] = useState(instance.backupKeepMin)
  const [tunnel, setTunnel] = useState<string>(instance.tunnel)
  const [port, setPort] = useState(instance.port ?? 25565)
  const [error, setError] = useState<unknown>(null)
  const [saved, setSaved] = useState(false)
  const locked = isActive(instance.status.state) || instance.job?.state === 'running'

  async function submit(event: FormEvent) {
    event.preventDefault()
    setError(null)
    setSaved(false)
    try {
      const updated = await api.updateSettings(instance.name, {
        ramGB: ram,
        backupKeepMin: keepMin,
        tunnel,
        ...(instance.propertiesReady ? { port } : {}),
      })
      onSaved(updated)
      setSaved(true)
    } catch (err) {
      setError(err)
    }
  }

  return (
    <form className="panel" onSubmit={submit}>
      <div className="grass-edge" />
      <div className="section form">
        <h2>{t('settings.title')}</h2>
        {locked && <div className="alert alert-warn">{t('settings.stopFirst')}</div>}
        <ErrorAlert error={error} />
        {saved && (
          <div className="alert alert-ok" role="status">
            {t('settings.saved')}
          </div>
        )}
        <fieldset disabled={locked} style={{ border: 0, padding: 0, margin: 0 }} className="grid-2">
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
          <div className="form-row">
            <label htmlFor="settings-keep">{t('settings.keepMin')}</label>
            <input
              id="settings-keep"
              type="number"
              min={0}
              className="field"
              value={keepMin}
              onChange={(e) => setKeepMin(Number(e.target.value))}
              aria-describedby="settings-keep-hint"
            />
            <span id="settings-keep-hint" className="muted small">
              {t('settings.keepMinHint')}
            </span>
          </div>
          <div className="form-row">
            <label htmlFor="settings-tunnel">{t('settings.tunnel')}</label>
            <select id="settings-tunnel" className="field" value={tunnel} onChange={(e) => setTunnel(e.target.value)}>
              <option value="playit">{t('tunnel.playit')}</option>
              <option value="ngrok">{t('tunnel.ngrok')}</option>
              <option value="none">{t('tunnel.none')}</option>
            </select>
          </div>
          {instance.propertiesReady && (
            <div className="form-row">
              <label htmlFor="settings-port">{t('settings.port')}</label>
              <input
                id="settings-port"
                type="number"
                min={1}
                max={65535}
                className="field"
                value={port}
                onChange={(e) => setPort(Number(e.target.value))}
                aria-describedby="settings-port-hint"
              />
              <span id="settings-port-hint" className="muted small">
                {t('settings.portHint')}
              </span>
            </div>
          )}
        </fieldset>
        <div>
          <button type="submit" className="btn btn-green" disabled={locked}>
            {t('common.save')}
          </button>
        </div>
      </div>
    </form>
  )
}

function DangerTab({ instance }: { instance: Instance }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const [confirm, setConfirm] = useState('')
  const [error, setError] = useState<unknown>(null)
  const locked = isActive(instance.status.state) || instance.job?.state === 'running'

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
    <form className="panel" onSubmit={submit}>
      <div className="grass-edge" style={{ background: '#a12722' }} />
      <div className="section form">
        <h2>{t('danger.title')}</h2>
        <p style={{ margin: 0, color: '#ffb4b4' }}>{t('danger.warning')}</p>
        {locked && <div className="alert alert-warn">{t('settings.stopFirst')}</div>}
        <ErrorAlert error={error} />
        <div className="form-row">
          <label htmlFor="confirm">{t('danger.confirm', { name: instance.name })}</label>
          <input id="confirm" className="field" value={confirm} onChange={(e) => setConfirm(e.target.value)} autoComplete="off" disabled={locked} />
        </div>
        <div>
          <button type="submit" className="btn btn-red" disabled={locked || confirm !== instance.name}>
            {t('danger.submit')}
          </button>
        </div>
      </div>
    </form>
  )
}

// MemoryBar es la RAM que usa el proceso contra la que tiene asignada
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

const avatarColors = ['#55ff55', '#55ffff', '#ffff55', '#ff55ff', '#ffaa00', '#5555ff', '#ff5555']

// avatarColor le da a cada jugador siempre el mismo color
function avatarColor(name: string): string {
  let hash = 0
  for (const char of name) hash = (hash * 31 + char.charCodeAt(0)) >>> 0
  return avatarColors[hash % avatarColors.length]
}
