import { type FormEvent, type ReactNode, useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useLocation } from 'react-router-dom'
import { api, type Job, type PlayitAgentTunnel, type Settings, type SettingsPatch } from '../api'
import { useStream } from '../stream'
import { PlayitClaim } from './playit'
import { ErrorAlert } from './ui'

type Tool = 'playit' | 'ngrok'
type Save = (patch: SettingsPatch) => Promise<void>

const good = 'var(--green)'
const pending = 'var(--gold)'
const off = 'var(--muted)'

export function ConnectionSettings({ settings, onSaved, reload }: { settings: Settings; onSaved: (settings: Settings) => void; reload: () => Promise<void> }) {
  const { t } = useTranslation()
  const { hash } = useLocation()
  const [open, setOpen] = useState(hash.slice(1))
  const [downloads, setDownloads] = useState<Record<string, Job>>({})
  const [error, setError] = useState<unknown>(null)

  useStream(undefined, {
    onJob: (job) => {
      if (!job.instance.startsWith('tool:')) return
      setDownloads((current) => ({ ...current, [job.instance.slice(5)]: job }))
      if (job.state !== 'running') void reload()
    },
  })

  async function download(tool: Tool) {
    setError(null)
    try {
      const job = await api.downloadTool(tool)
      setDownloads((current) => ({ ...current, [tool]: job }))
    } catch (err) {
      setError(err)
    }
  }

  const save: Save = async (patch) => onSaved(await api.updateGlobalSettings(patch))
  const row = (id: string) => ({ id, open: open === id, onToggle: () => setOpen((current) => (current === id ? '' : id)) })
  const { playit, ngrok } = settings

  return (
    <section className="panel">
      <div className="grass-edge" />
      <div className="section">
        <h2>{t('connections.title')}</h2>
        <p className="muted" style={{ margin: 0 }}>
          {t('connections.intro')}
        </p>
        <PlayitClaim status={playit} />
        <ErrorAlert error={error} />

        <h3 className="shadow">{t('connections.internet')}</h3>
        <div className="file-list">
          <Connection
            {...row('playit')}
            name={t('playit.title')}
            what={t('playit.what')}
            state={t(settings.playitLinked || playit.approved ? 'playit.linked' : playit.installed ? 'playit.unlinked' : 'connections.notDownloaded')}
            color={settings.playitLinked || playit.approved ? good : playit.installed ? pending : off}
          >
            <span className="muted">{t('playit.intro')}</span>
            {!settings.playitLinked && playit.approved && playit.tunnels === 0 && <div className="alert alert-warn">{t('playit.noTunnels')}</div>}
            {!settings.playitLinked && playit.approved && (
              <div className="kv">
                <span className="muted">{t('playit.tunnels')}</span>
                <span>{playit.tunnels >= 0 ? playit.tunnels : t('playit.unknown')}</span>
              </div>
            )}
            <DownloadResult job={downloads.playit} />
            <div className="connection-actions">
              {!playit.installed && <DownloadButton job={downloads.playit} onClick={() => void download('playit')} />}
              <a className="btn" href="https://playit.gg/account/tunnels" target="_blank" rel="noreferrer">
                {t('playit.dashboard')}
              </a>
            </div>
            {settings.playitLinked && <PlayitTunnels />}
          </Connection>

          <Connection
            {...row('ngrok')}
            name={t('ngrok.title')}
            what={t('ngrok.what')}
            state={t(!settings.ngrokTokenSet ? 'connections.unset' : ngrok.installed ? 'connections.set' : 'connections.notDownloaded')}
            color={!settings.ngrokTokenSet ? off : ngrok.installed ? good : pending}
          >
            <span className="muted">{t('ngrok.intro')}</span>
            <DownloadResult job={downloads.ngrok} />
            {!ngrok.installed && (
              <div>
                <DownloadButton job={downloads.ngrok} onClick={() => void download('ngrok')} />
              </div>
            )}
            <SecretForm
              id="ngrok-token"
              label={t('ngrok.token')}
              link="https://dashboard.ngrok.com/get-started/your-authtoken"
              linkText={t('ngrok.tokenHelp')}
              saved={settings.ngrokTokenSet}
              save={(ngrokAuthToken) => save({ ngrokAuthToken })}
            />
          </Connection>

          <CloudflareConnection {...row('cloudflare')} saved={settings.cloudflareTokenSet} save={save} />
        </div>

        <h3 className="shadow">{t('connections.mods')}</h3>
        <div className="file-list">
          <Connection
            {...row('curseforge')}
            name={t('curseforge.title')}
            what={t('curseforge.what')}
            state={t(settings.curseForgeKeySet ? 'connections.set' : 'connections.unset')}
            color={settings.curseForgeKeySet ? good : off}
          >
            <SecretForm
              id="curseforge-key"
              label={t('curseforge.key')}
              hint={t('curseforge.hint')}
              link="https://console.curseforge.com/"
              linkText={t('curseforge.keyHelp')}
              saved={settings.curseForgeKeySet}
              save={(curseForgeKey) => save({ curseForgeKey })}
            />
          </Connection>
        </div>
      </div>
    </section>
  )
}

interface RowProps {
  id: string
  open: boolean
  onToggle: () => void
}

function Connection({ id, open, onToggle, name, what, state, color, children }: RowProps & { name: string; what: string; state: string; color: string; children: ReactNode }) {
  const { t } = useTranslation()
  // solo al llegar desde un enlace: al tocar la fila ya se esta mirando
  const [linked] = useState(open)
  const arrive = useCallback((element: HTMLElement | null) => {
    if (linked) element?.scrollIntoView({ block: 'center' })
  }, [linked])

  return (
    <div className="slot" ref={arrive}>
      <div className="connection-head">
        <div className="connection-name">
          <strong>{name}</strong>
          <span className="muted small">{what}</span>
        </div>
        <span style={{ color, overflowWrap: 'anywhere' }}>{state}</span>
        <button type="button" className="btn" aria-expanded={open} aria-controls={`${id}-body`} aria-label={t(open ? 'connections.closeName' : 'connections.openName', { name })} onClick={onToggle}>
          {t(open ? 'connections.close' : 'connections.open')}
        </button>
      </div>
      {open && (
        <div className="connection-body" id={`${id}-body`}>
          {children}
        </div>
      )}
    </div>
  )
}

function PlayitTunnels() {
  const { t } = useTranslation()
  const [tunnels, setTunnels] = useState<PlayitAgentTunnel[] | null>(null)
  const [error, setError] = useState<unknown>(null)

  useEffect(() => {
    api.playitTunnels().then((found) => setTunnels(found.tunnels), setError)
  }, [])

  return (
    <>
      <strong>{t('playit.tunnels')}</strong>
      <ErrorAlert error={error} />
      {!tunnels && !error && <span className="muted">{t('common.loading')}</span>}
      {tunnels?.length === 0 && <span className="muted">{t('playit.empty')}</span>}
      {tunnels?.map((tunnel) => (
        <div key={tunnel.id} className="kv">
          <span>
            {tunnel.server ? t(tunnel.voice ? 'playit.voiceOf' : 'playit.serverOf', { name: tunnel.server }) : tunnel.name || t('playit.unnamed')}{' '}
            <span className="muted small">{[tunnel.udp ? 'UDP' : 'TCP', tunnel.port || ''].filter(Boolean).join(' · ')}</span>
          </span>
          <span className={tunnel.state === 'ready' ? 'mono-aqua' : undefined} style={tunnel.state === 'ready' ? undefined : { color: pending }}>
            {tunnel.state === 'ready' ? tunnel.address : t(`playit.tunnelState.${tunnel.state}`)}
          </span>
        </div>
      ))}
    </>
  )
}

function CloudflareConnection({ saved, save, ...row }: RowProps & { saved: boolean; save: Save }) {
  const { t } = useTranslation()
  const [zones, setZones] = useState<string[] | null>(null)
  const [error, setError] = useState<unknown>(null)

  const load = useCallback(
    () =>
      api.cloudflareZones().then(
        (found) => {
          setError(null)
          setZones(found.zones)
        },
        (failure) => setError(failure),
      ),
    [],
  )

  useEffect(() => {
    if (saved) void load()
  }, [saved, load])

  const failed = saved && error !== null
  return (
    <Connection
      {...row}
      name={t('cloudflare.title')}
      what={t('cloudflare.what')}
      state={!saved ? t('connections.unset') : failed ? t('connections.failed') : (zones?.join(', ') ?? t('connections.set'))}
      color={!saved ? off : failed ? 'var(--red)' : good}
    >
      <span className="muted">{t('cloudflare.intro')}</span>
      {failed && <ErrorAlert error={error} />}
      <SecretForm
        id="cloudflare-token"
        label={t('cloudflare.token')}
        hint={t('cloudflare.tokenHint')}
        link="https://dash.cloudflare.com/profile/api-tokens"
        linkText={t('cloudflare.tokenHelp')}
        saved={saved}
        save={async (cloudflareToken) => {
          await save({ cloudflareToken })
          if (cloudflareToken) await load()
        }}
      />
    </Connection>
  )
}

function SecretForm({
  id,
  label,
  hint,
  link,
  linkText,
  saved,
  save,
}: {
  id: string
  label: string
  hint?: string
  link: string
  linkText: string
  saved: boolean
  save: (value: string) => Promise<void>
}) {
  const { t } = useTranslation()
  const [value, setValue] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>(null)

  async function send(next: string) {
    setError(null)
    setBusy(true)
    try {
      await save(next)
      setValue('')
    } catch (err) {
      setError(err)
    }
    setBusy(false)
  }

  function submit(event: FormEvent) {
    event.preventDefault()
    if (value.trim()) void send(value)
  }

  return (
    <form className="form" onSubmit={submit}>
      <ErrorAlert error={error} />
      <div className="form-row">
        <label htmlFor={id}>{label}</label>
        <input
          id={id}
          type="password"
          className="field"
          value={value}
          onChange={(e) => setValue(e.target.value)}
          placeholder={t(saved ? 'connections.replace' : 'connections.paste')}
          autoComplete="off"
          aria-describedby={hint && `${id}-hint`}
        />
        {hint && (
          <span id={`${id}-hint`} className="muted small">
            {hint}
          </span>
        )}
      </div>
      <div className="connection-actions">
        <button type="submit" className="btn btn-green" disabled={busy || !value.trim()}>
          {t(busy ? 'connections.checking' : 'common.save')}
        </button>
        <a className="btn" href={link} target="_blank" rel="noreferrer">
          {linkText}
        </a>
        {saved && (
          <button type="button" className="btn btn-red" disabled={busy} onClick={() => void send('')}>
            {t('connections.clear')}
          </button>
        )}
      </div>
    </form>
  )
}

function DownloadButton({ job, onClick }: { job?: Job; onClick: () => void }) {
  const { t } = useTranslation()
  const running = job?.state === 'running'
  return (
    <button type="button" className="btn btn-green" disabled={running} onClick={onClick}>
      {running ? t('tool.downloading') : t('tool.download')}
    </button>
  )
}

function DownloadResult({ job }: { job?: Job }) {
  const { t } = useTranslation()
  if (job?.state === 'failed' && job.error) {
    return (
      <div className="alert alert-error" role="alert">
        {job.error.message}
      </div>
    )
  }
  if (job?.state === 'succeeded') {
    return (
      <div className="alert alert-ok" role="status">
        {t('tool.downloaded')}
      </div>
    )
  }
  return null
}
