import { type FormEvent, useCallback, useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate } from 'react-router-dom'
import { api, type Instance } from '../api'
import { ErrorAlert, Modal, StatusBadge } from '../components/ui'
import { displayState, formatBytes, isActive, tunnelAddress, uptime, useNow } from '../components/helpers'
import { MemoryBar } from './InstancePage'
import { PlayitClaim, usePlayitStatus } from '../components/playit'
import { useStream } from '../stream'

export function Dashboard() {
  const { t, i18n } = useTranslation()
  const [instances, setInstances] = useState<Instance[] | null>(null)
  const [error, setError] = useState<unknown>(null)
  const [search, setSearch] = useState('')
  const [creating, setCreating] = useState(false)
  const playit = usePlayitStatus()

  const load = useCallback(async () => {
    try {
      setInstances(await api.instances())
      setError(null)
    } catch (err) {
      setError(err)
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  useStream(undefined, {
    onEvent: (event, status) => {
      setInstances((current) => current?.map((item) => (item.name === event.instance ? { ...item, status } : item)) ?? current)
    },
    // al terminar una tarea cambia si esta instalada, la version, el java...
    onJob: (job) => {
      if (job.state === 'running') {
        setInstances((current) => current?.map((item) => (item.name === job.instance ? { ...item, job } : item)) ?? current)
      } else {
        void load()
      }
    },
    onStatus: (status) => {
      setInstances((current) => current?.map((item) => (item.name === status.name ? { ...item, status } : item)) ?? current)
    },
    onReconnect: () => void load(),
  })

  const filtered = useMemo(
    () => (instances ?? []).filter((instance) => instance.name.toLowerCase().includes(search.trim().toLowerCase())),
    [instances, search],
  )

  const list = instances ?? []
  const online = list.filter((instance) => instance.status.state === 'running').length
  const active = list.filter((instance) => isActive(instance.status.state))
  const players = active.reduce((sum, instance) => sum + instance.status.players.length, 0)
  const memory = active.reduce((sum, instance) => sum + (instance.status.memory_bytes ?? 0), 0)
  const assigned = active.reduce((sum, instance) => sum + instance.effectiveRamGB, 0)

  return (
    <>
      <header className="page-header">
        <div>
          <h1 className="page-title">{t('dashboard.title')}</h1>
          <p className="muted shadow" style={{ margin: '4px 0 0' }}>
            {t('dashboard.subtitle')}
          </p>
        </div>
        <div style={{ display: 'flex', flexWrap: 'wrap', gap: 12 }}>
          <label className="slot" style={{ display: 'flex', alignItems: 'center', padding: '0 10px', background: '#000' }}>
            <span className="visually-hidden">{t('dashboard.search')}</span>
            <input
              type="search"
              placeholder={t('dashboard.search')}
              value={search}
              onChange={(event) => setSearch(event.target.value)}
              style={{ background: 'transparent', border: 0, outline: 'none', color: '#fff', height: 40, width: 200 }}
            />
          </label>
          <button type="button" className="btn btn-green" onClick={() => setCreating(true)}>
            + {t('dashboard.new')}
          </button>
        </div>
      </header>

      <ErrorAlert error={error} />
      <PlayitClaim status={playit} />

      <section className="stats" aria-label={t('dashboard.title')}>
        <Stat label={t('stats.instances')} value={String(list.length)} />
        <Stat label={t('stats.online')} value={String(online)} color="var(--green)" />
        <Stat label={t('stats.players')} value={String(players)} />
        <Stat
          label={t('stats.memory')}
          value={memory > 0 ? formatBytes(memory, i18n.language) : '0'}
          detail={assigned > 0 ? `/ ${t('common.gb', { value: assigned })}` : undefined}
        />
      </section>

      {instances === null && !error && <p className="shadow">{t('common.loading')}</p>}
      {instances !== null && list.length === 0 && (
        <div className="panel empty">
          <p style={{ margin: '0 0 16px' }}>{t('dashboard.empty')}</p>
          <button type="button" className="btn btn-green" onClick={() => setCreating(true)}>
            + {t('dashboard.new')}
          </button>
        </div>
      )}
      {list.length > 0 && filtered.length === 0 && <p className="shadow">{t('dashboard.noMatches')}</p>}

      <section className="cards" aria-label={t('stats.instances')}>
        {filtered.map((instance) => (
          <InstanceCard key={instance.name} instance={instance} onChanged={load} />
        ))}
      </section>

      {creating && <CreateInstanceModal onClose={() => setCreating(false)} />}
    </>
  )
}

function Stat({ label, value, color, detail }: { label: string; value: string; color?: string; detail?: string }) {
  return (
    <div className="panel stat">
      <span className="muted">{label}</span>
      <span className="stat-value" style={color ? { color } : undefined}>
        {value} {detail && <span className="muted" style={{ fontSize: 16 }}>{detail}</span>}
      </span>
    </div>
  )
}

function InstanceCard({ instance, onChanged }: { instance: Instance; onChanged: () => Promise<void> }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const now = useNow()
  const [error, setError] = useState<unknown>(null)
  const [copied, setCopied] = useState(false)

  const state = displayState(instance)
  const active = isActive(instance.status.state)
  const ready = instance.installed && instance.propertiesReady && instance.eulaAccepted && !instance.lockedBy
  const address = tunnelAddress(instance, t)
  const copyable = Boolean(instance.status.tunnel.address)

  async function toggle() {
    setError(null)
    try {
      if (active) await api.stop(instance.name)
      else await api.start(instance.name)
    } catch (err) {
      setError(err)
      void onChanged()
    }
  }

  async function restart() {
    setError(null)
    try {
      await api.restart(instance.name)
    } catch (err) {
      setError(err)
    }
  }

  async function copy() {
    await navigator.clipboard.writeText(instance.status.tunnel.address ?? '')
    setCopied(true)
    setTimeout(() => setCopied(false), 1500)
  }

  return (
    <article className="panel card">
      <div className="grass-edge" />
      <div className="card-body">
        <div className="card-head">
          <div style={{ display: 'flex', flexDirection: 'column', gap: 8, minWidth: 0 }}>
            <h2 className="shadow" style={{ fontSize: 20, overflowWrap: 'anywhere' }}>
              <Link to={`/instances/${encodeURIComponent(instance.name)}`}>{instance.name}</Link>
            </h2>
            <div className="chips">
              {instance.loaderType && (
                <span className="slot chip" style={{ color: 'var(--gold)' }}>
                  {instance.loaderType}
                </span>
              )}
              {instance.mcVersion && <span className="slot chip">MC {instance.mcVersion}</span>}
              {instance.port && <span className="slot chip">:{instance.port}</span>}
            </div>
          </div>
          <StatusBadge state={state} />
        </div>

        <div className="card-stats">
          <div style={{ display: 'flex', flexDirection: 'column', gap: 4 }}>
            <span className="muted small">{t('card.players')}</span>
            <span>
              {active
                ? `${instance.status.players.length}${instance.status.max_players ? ` / ${instance.status.max_players}` : ''}`
                : '—'}
            </span>
          </div>
          <div style={{ display: 'flex', flexDirection: 'column', gap: 4 }}>
            <span className="muted small">{t('card.uptime')}</span>
            <span>{instance.status.state === 'running' ? uptime(instance.status.started_at, now) : '—'}</span>
          </div>
          <div style={{ display: 'flex', flexDirection: 'column', gap: 4 }}>
            <span className="muted small">{t('card.cpu')}</span>
            <span>{active ? `${Math.round(instance.status.cpu_percent)} %` : '—'}</span>
          </div>
        </div>

        <MemoryBar instance={instance} />

        <div className="slot address-row">
          <div style={{ display: 'flex', alignItems: 'baseline', gap: 10, minWidth: 0 }}>
            <span className="muted small">{t(`tunnel.${instance.tunnel}`)}</span>
            <span className="value mono-aqua">{address}</span>
          </div>
          {copyable && (
            <button type="button" className="btn btn-small" onClick={() => void copy()}>
              {copied ? t('card.copied') : t('card.copy')}
            </button>
          )}
        </div>

        <ErrorAlert error={error} />

        <div className="card-actions">
          {ready ? (
            <button
              type="button"
              className={active ? 'btn' : 'btn btn-green'}
              disabled={instance.status.state === 'stopping' || instance.job?.state === 'running'}
              onClick={() => void toggle()}
            >
              {active ? t('action.stop') : t('action.start')}
            </button>
          ) : (
            <button type="button" className="btn btn-green" onClick={() => navigate(`/instances/${encodeURIComponent(instance.name)}`)}>
              {t('card.setup')}
            </button>
          )}
          <Link className="btn" to={`/instances/${encodeURIComponent(instance.name)}`}>
            {t('card.console')}
          </Link>
          <button
            type="button"
            className="btn btn-icon"
            aria-label={t('card.restart')}
            title={t('card.restart')}
            disabled={!ready || instance.job?.state === 'running'}
            onClick={() => void restart()}
          >
            <svg width="18" height="18" viewBox="0 0 8 8" fill="currentColor" shape-rendering="crispEdges" aria-hidden="true">
              <path d="M2 1h4v1h1v1H6V2H2v1H1v2h1v1h4V5h1v1H6v1H2V6H1V5H0V3h1V2h1zM5 3h3v1H5z" />
            </svg>
          </button>
        </div>
      </div>
    </article>
  )
}

function CreateInstanceModal({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const [name, setName] = useState('')
  const [ram, setRam] = useState(0)
  const [tunnel, setTunnel] = useState('playit')
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)

  async function submit(event: FormEvent) {
    event.preventDefault()
    setBusy(true)
    setError(null)
    try {
      const created = await api.createInstance(name.trim(), ram, tunnel)
      navigate(`/instances/${encodeURIComponent(created.name)}?tab=install`)
    } catch (err) {
      setError(err)
      setBusy(false)
    }
  }

  return (
    <Modal title={t('create.title')} onClose={onClose}>
      <form className="form" onSubmit={submit}>
        <ErrorAlert error={error} />
        <div className="form-row">
          <label htmlFor="new-name">{t('create.name')}</label>
          <input
            id="new-name"
            className="field"
            value={name}
            onChange={(e) => setName(e.target.value)}
            pattern="[^\s/\\:]+"
            aria-describedby="new-name-hint"
            required
          />
          <span id="new-name-hint" className="muted small">
            {t('create.nameHint')}
          </span>
        </div>
        <div className="form-row">
          <label htmlFor="new-ram">{t('create.ram')}</label>
          <input
            id="new-ram"
            type="number"
            min={0}
            className="field"
            value={ram}
            onChange={(e) => setRam(Number(e.target.value))}
            aria-describedby="new-ram-hint"
          />
          <span id="new-ram-hint" className="muted small">
            {t('create.ramHint')}
          </span>
        </div>
        <div className="form-row">
          <label htmlFor="new-tunnel">{t('create.tunnel')}</label>
          <select id="new-tunnel" className="field" value={tunnel} onChange={(e) => setTunnel(e.target.value)} aria-describedby="new-tunnel-hint">
            <option value="playit">{t('tunnel.playit')}</option>
            <option value="ngrok">{t('tunnel.ngrok')}</option>
            <option value="none">{t('tunnel.none')}</option>
          </select>
          <span id="new-tunnel-hint" className="muted small">
            {t('create.tunnelHint')}
          </span>
        </div>
        <div style={{ display: 'flex', gap: 10, justifyContent: 'flex-end' }}>
          <button type="button" className="btn" onClick={onClose}>
            {t('common.cancel')}
          </button>
          <button type="submit" className="btn btn-green" disabled={busy}>
            {t('common.create')}
          </button>
        </div>
      </form>
    </Modal>
  )
}
