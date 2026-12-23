import { useCallback, useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate } from 'react-router-dom'
import { api, type Instance } from '../api'
import { ErrorAlert, StatusBadge } from '../components/ui'
import { displayState, formatBytes, isActive, loaderName, setupDone, tunnelAddress, uptime, useNow } from '../components/helpers'
import { MemoryBar } from './InstancePage'
import { CopyButton } from '../components/CopyButton'
import { CrashNotice } from '../components/CrashNotice'
import { Flames } from '../components/Flames'
import { PixelIcon } from '../components/PixelIcon'
import { PlayitClaim, usePlayitStatus } from '../components/playit'
import { can, canSetUp, useSession } from '../session'
import { ServerIcon } from '../components/ServerIcon'
import { useDiskSizes } from '../components/useDiskSize'
import { useStream } from '../stream'

// desde que porcentaje de la maquina arden los totales de CPU y RAM
const burnsAt = 80
const machineEveryMs = 10000

export function Dashboard() {
  const { t, i18n } = useTranslation()
  const [instances, setInstances] = useState<Instance[] | null>(null)
  const [error, setError] = useState<unknown>(null)
  const [search, setSearch] = useState('')
  const { admin } = useSession()
  const playit = usePlayitStatus()
  // lo que usa la maquina con todos sus programas, no solo los servidores
  const [machine, setMachine] = useState({ cpuPercent: 0, memoryPercent: 0 })

  useEffect(() => {
    const load = () =>
      void api.machine().then(setMachine, () => undefined)
    load()
    const timer = setInterval(load, machineEveryMs)
    return () => clearInterval(timer)
  }, [])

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
  const active = list.filter((instance) => isActive(instance.status.state))
  const players = active.reduce((sum, instance) => sum + instance.status.players.length, 0)
  const memory = active.reduce((sum, instance) => sum + (instance.status.memory_bytes ?? 0), 0)
  const cpu = active.reduce((sum, instance) => sum + instance.status.cpu_percent, 0)
  const sizes = useDiskSizes(list)
  const measured = list.filter((instance) => instance.name in sizes)
  const disk = measured.reduce((sum, instance) => sum + sizes[instance.name], 0)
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
          <label className="slot" style={{ display: 'flex', alignItems: 'center', gap: 8, padding: '0 10px', background: '#000' }}>
            <PixelIcon name="search" />
            <span className="visually-hidden">{t('dashboard.search')}</span>
            <input
              type="search"
              placeholder={t('dashboard.search')}
              value={search}
              onChange={(event) => setSearch(event.target.value)}
              style={{ background: 'transparent', border: 0, outline: 'none', color: '#fff', height: 40, width: 200 }}
            />
          </label>
          {admin && (
            <Link className="btn btn-green" to="/new">
              + {t('dashboard.new')}
            </Link>
          )}
        </div>
      </header>

      <ErrorAlert error={error} />
      <PlayitClaim status={playit} />

      {(admin || list.some((instance) => can(instance, 'stats.view'))) && (
        <section className="stats" aria-label={t('stats.title')}>
          <Stat label={t('stats.players')} value={String(players)} color={players > 0 ? 'var(--green)' : undefined} />
          <Stat label={t('stats.disk')} value={list.length > 0 && measured.length === 0 ? '…' : formatBytes(disk, i18n.language)} />
          <Stat label={t('stats.cpu')} value={`${Math.round(cpu)} %`} machine={machine.cpuPercent} />
          <Stat
            label={t('stats.memory')}
            value={formatBytes(memory, i18n.language)}
            detail={assigned > 0 ? `/ ${t('common.gb', { value: assigned })}` : undefined}
            machine={machine.memoryPercent}
          />
        </section>
      )}

      {instances === null && !error && <p className="shadow">{t('common.loading')}</p>}
      {instances !== null && list.length === 0 && (
        <div className="panel empty">
          <p style={{ margin: admin ? '0 0 16px' : 0 }}>{t(admin ? 'dashboard.empty' : 'dashboard.noAccess')}</p>
          {admin && (
            <Link className="btn btn-green" to="/new">
              + {t('dashboard.new')}
            </Link>
          )}
        </div>
      )}
      {list.length > 0 && filtered.length === 0 && <p className="shadow">{t('dashboard.noMatches')}</p>}

      <section className="cards" aria-label={t('stats.instances')}>
        {filtered.map((instance) => (
          <InstanceCard key={instance.name} instance={instance} bytes={sizes[instance.name]} onChanged={load} />
        ))}
      </section>

    </>
  )
}

// Stat es un total de los servidores. machine es a cuanto esta la maquina
// entera, o 0 si no se sabe: arde si llega a burnsAt
function Stat({ label, value, color, detail, machine = 0 }: { label: string; value: string; color?: string; detail?: string; machine?: number }) {
  const { t } = useTranslation()
  const burning = machine >= burnsAt
  return (
    <div className={burning ? 'panel stat burning' : 'panel stat'}>
      {burning && <Flames />}
      <span className="muted">{label}</span>
      {machine > 0 && <span className={burning ? 'small' : 'muted small'} style={burning ? { color: 'var(--gold)' } : undefined}>{t('stats.machineAt', { percent: Math.round(machine) })}</span>}
      <span className="stat-value" style={color ? { color } : undefined}>
        {value} {detail && <span className="muted" style={{ fontSize: 16 }}>{detail}</span>}
      </span>
    </div>
  )
}

function InstanceCard({ instance, bytes, onChanged }: { instance: Instance; bytes?: number; onChanged: () => Promise<void> }) {
  const { t, i18n } = useTranslation()
  const navigate = useNavigate()
  const now = useNow()
  const [error, setError] = useState<unknown>(null)

  const state = displayState(instance)
  const active = isActive(instance.status.state)
  const ready = setupDone(instance) && !instance.lockedBy
  const address = tunnelAddress(instance, t)
  const stats = can(instance, 'stats.view')
  const copyable = Boolean(instance.status.tunnel.address) || instance.tunnel === 'domain'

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

  return (
    <article className="panel card">
      <div className="grass-edge" />
      <div className="card-body">
        <div className="card-head">
          <ServerIcon instance={instance} size={48} />
          <div style={{ flex: 1, display: 'flex', flexDirection: 'column', gap: 8, minWidth: 0 }}>
            <h2 className="shadow" style={{ fontSize: 20, overflowWrap: 'anywhere' }}>
              <Link className="card-link" to={`/instances/${encodeURIComponent(instance.name)}`}>{instance.name}</Link>
            </h2>
            <div className="chips">
              {instance.loaderType && (
                <span className="slot chip" style={{ color: 'var(--gold)' }}>
                  {loaderName(instance)}
                </span>
              )}
              {instance.mcVersion && <span className="slot chip">MC {instance.mcVersion}</span>}
              {instance.port && <span className="slot chip">:{instance.port}</span>}
            </div>
          </div>
          <StatusBadge state={state} />
        </div>

        <CrashNotice instance={instance} />

        <div className="card-stats">
          {stats && (
            <div style={{ display: 'flex', flexDirection: 'column', gap: 4 }}>
              <span className="muted small">{t('card.players')}</span>
              <span>
                {active
                  ? `${instance.status.players.length}${instance.status.max_players ? ` / ${instance.status.max_players}` : ''}`
                  : '—'}
              </span>
            </div>
          )}
          <div style={{ display: 'flex', flexDirection: 'column', gap: 4 }}>
            <span className="muted small">{t('card.uptime')}</span>
            <span>{instance.status.state === 'running' ? uptime(instance.status.started_at, now) : '—'}</span>
          </div>
          {stats && (
            <div style={{ display: 'flex', flexDirection: 'column', gap: 4 }}>
              <span className="muted small">{t('card.cpu')}</span>
              <span>{active ? `${Math.round(instance.status.cpu_percent)} %` : '—'}</span>
            </div>
          )}
          {stats && (
            <div style={{ display: 'flex', flexDirection: 'column', gap: 4 }}>
              <span className="muted small">{t('card.size')}</span>
              <span>{bytes === undefined ? '…' : formatBytes(bytes, i18n.language)}</span>
            </div>
          )}
        </div>

        {stats && <MemoryBar instance={instance} />}

        <div className="slot address-row">
          <div style={{ display: 'flex', alignItems: 'baseline', gap: 10, minWidth: 0 }}>
            <span className="muted small">{t(`tunnel.${instance.tunnel}`)}</span>
            <span className="value mono-aqua">{address}</span>
          </div>
          {copyable && <CopyButton text={address} />}
        </div>

        <ErrorAlert error={error} />

        <div className="card-actions">
          {ready && can(instance, active ? 'server.stop' : 'server.start') && (
            <button
              type="button"
              className={active ? 'btn' : 'btn btn-green'}
              disabled={instance.status.state === 'stopping' || instance.job?.state === 'running'}
              onClick={() => void toggle()}
            >
              <PixelIcon name={active ? 'stop' : 'start'} />
              {active ? t('action.stop') : t('action.start')}
            </button>
          )}
          {!ready && canSetUp(instance) && (
            <button type="button" className="btn btn-green" onClick={() => navigate(`/instances/${encodeURIComponent(instance.name)}/setup`)}>
              {t('card.setup')}
            </button>
          )}
          <Link className="btn" to={`/instances/${encodeURIComponent(instance.name)}`}>
            {can(instance, 'console.read') && <PixelIcon name="console" />}
            {t(can(instance, 'console.read') ? 'card.console' : 'card.open')}
          </Link>
          {can(instance, 'server.restart') && (
            <button
              type="button"
              className="btn btn-icon"
              aria-label={t('card.restart')}
              title={t('card.restart')}
              disabled={!ready || !active || instance.job?.state === 'running'}
              onClick={() => void restart()}
            >
              <PixelIcon name="reload" />
            </button>
          )}
        </div>
      </div>
    </article>
  )
}
