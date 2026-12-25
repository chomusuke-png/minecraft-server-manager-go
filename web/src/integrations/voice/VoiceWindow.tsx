import { type FormEvent, type ReactNode, useCallback, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api, type Instance } from '../../api'
import { PixelIcon } from '../../components/PixelIcon'
import { ErrorAlert, Modal } from '../../components/ui'
import { can } from '../../session'
import './style.css'

export interface VoiceState<Settings> {
  running: boolean
  configured: boolean
  voice?: 'ok' | 'failed'
  port: number
  ownPort: boolean
  address: string
  clash?: string
  freePort?: number
  pending: boolean
  settings: Settings
}

interface Props<Settings> {
  id: 'voicechat' | 'plasmovoice'
  instance: Instance
  onClose: () => void
  // si puede compartir el puerto con Minecraft, que es TCP
  sharesPort?: boolean
  fields: (settings: Settings, change: (part: Partial<Settings>) => void) => ReactNode
  children?: (running: boolean) => ReactNode
}

const refreshMs = 3000

export function VoiceWindow<Settings>({ id, instance, onClose, sharesPort = false, fields, children }: Props<Settings>) {
  const { t } = useTranslation()
  const [state, setState] = useState<VoiceState<Settings> | null>(null)
  const [error, setError] = useState<unknown>(null)
  const { name } = instance

  // lo que se este escribiendo no se pisa: el formulario solo lee el primero
  const load = useCallback(() => api.integration<VoiceState<Settings>>(name, id).then(setState, setError), [name, id])
  useEffect(() => {
    void load()
    const timer = setInterval(() => void load(), refreshMs)
    return () => clearInterval(timer)
  }, [load])

  return (
    <Modal
      wide
      title={t(`${id}.title`)}
      actions={
        <button type="button" className="toast-close" aria-label={t('common.close')} onClick={onClose}>
          <PixelIcon name="close" />
        </button>
      }
      onClose={onClose}
    >
      <p className="muted" style={{ margin: 0 }}>{t(`${id}.about`)}</p>
      <ErrorAlert error={error} />
      {!state && !error && <p className="muted" style={{ margin: 0 }}>{t('common.loading')}</p>}
      {state && !state.configured && <div className="alert alert-warn">{t('voice.neverStarted')}</div>}
      {state?.configured && (
        <>
          <Status state={state} />
          <VoiceForm id={id} instance={instance} state={state} sharesPort={sharesPort} fields={fields} onSaved={setState} />
          {children?.(state.running)}
        </>
      )}
    </Modal>
  )
}

function Status<Settings>({ state }: { state: VoiceState<Settings> }) {
  const { t } = useTranslation()
  return (
    <>
      {state.running && state.voice && (
        <div className={state.voice === 'ok' ? 'alert alert-ok' : 'alert alert-error'} role="status">
          {t(`voice.status.${state.voice}`, { port: state.port })}
        </div>
      )}
      {state.pending && (
        <div className="alert alert-info" role="status">
          {t('voice.pending')}
        </div>
      )}
    </>
  )
}

function VoiceForm<Settings>({
  id,
  instance,
  state,
  sharesPort,
  fields,
  onSaved,
}: {
  id: string
  instance: Instance
  state: VoiceState<Settings>
  sharesPort: boolean
  fields: Props<Settings>['fields']
  onSaved: (state: VoiceState<Settings>) => void
}) {
  const { t } = useTranslation()
  const [port, setPort] = useState(state.port)
  const [samePort, setSamePort] = useState(!state.ownPort)
  const [address, setAddress] = useState(state.address)
  const [settings, setSettings] = useState(state.settings)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>(null)
  const [saved, setSaved] = useState(false)
  const addressInput = useRef<HTMLInputElement>(null)
  const shared = sharesPort && samePort
  const effective = shared ? (instance.port ?? port) : port

  function submit(event: FormEvent) {
    event.preventDefault()
    void save(address)
  }

  async function save(address: string) {
    setBusy(true)
    setError(null)
    setSaved(false)
    try {
      const next = await api.runIntegration<VoiceState<Settings>>(instance.name, id, 'save', { port, ...(sharesPort ? { samePort } : {}), address: address.trim(), settings })
      onSaved(next)
      setAddress(next.address)
      setSettings(next.settings)
      setSaved(true)
    } catch (err) {
      setError(err)
    }
    setBusy(false)
  }

  return (
    <form className="form" onSubmit={submit}>
      <section className="slot win-item voice-section">
        <h3 style={{ margin: 0 }}>{t('voice.connection')}</h3>
        {state.clash && effective === state.port && (
          <div className="alert alert-warn win-stack">
            <span>{t('voice.clash', { name: state.clash, port: state.port })}</span>
            {state.freePort && (
              <div>
                <button
                  type="button"
                  className="btn btn-small"
                  onClick={() => {
                    setSamePort(false)
                    setPort(state.freePort!)
                  }}
                >
                  {t('voice.useFree', { port: state.freePort })}
                </button>
              </div>
            )}
          </div>
        )}
        <Advice id={id} instance={instance} port={effective} address={address} onAddress={() => addressInput.current?.focus()} onTunnel={(created) => {
          setAddress(created)
          return save(created)
        }} />
        {sharesPort && (
          <label className="check">
            <input type="checkbox" checked={samePort} onChange={(e) => setSamePort(e.target.checked)} />
            {t('voice.samePort', { port: instance.port ?? 25565 })}
          </label>
        )}
        <div className="grid-2">
          {!shared && (
            <div className="form-row">
              <label htmlFor="voice-port">{t('voice.port')}</label>
              <input id="voice-port" type="number" min={1} max={65535} required className="field" value={port} onChange={(e) => setPort(Number(e.target.value))} aria-describedby="voice-port-hint" />
              <span id="voice-port-hint" className="muted small">{t('voice.portHint')}</span>
            </div>
          )}
          <div className="form-row">
            <label htmlFor="voice-address">{t('voice.address')}</label>
            <input
              id="voice-address"
              ref={addressInput}
              className="field"
              value={address}
              onChange={(e) => setAddress(e.target.value)}
              placeholder="147.185.221.10:25732"
              autoComplete="off"
              spellCheck={false}
              aria-describedby="voice-address-hint"
            />
            <span id="voice-address-hint" className="muted small">{t('voice.addressHint')}</span>
          </div>
        </div>
      </section>
      <section className="slot win-item voice-section">
        <h3 style={{ margin: 0 }}>{t('voice.settings')}</h3>
        {fields(settings, (part) => setSettings((current) => ({ ...current, ...part })))}
      </section>
      <ErrorAlert error={error} />
      {saved && (
        <div className="alert alert-ok" role="status">
          {t('settings.saved')}
        </div>
      )}
      <div>
        <button type="submit" className="btn btn-green" disabled={busy}>
          {t('common.save')}
        </button>
      </div>
    </form>
  )
}

// el puerto de la voz es otro y va por UDP: lo que ya este hecho para que entren
// al juego no alcanza
function Advice({ id, instance, port, address, onAddress, onTunnel }: { id: string; instance: Instance; port: number; address: string; onAddress: () => void; onTunnel: (address: string) => Promise<void> }) {
  const { t } = useTranslation()
  switch (instance.tunnel) {
    case 'none':
      return <p className="muted" style={{ margin: 0 }}>{t('voice.advice.lan')}</p>
    case 'ngrok':
      return <div className="alert alert-warn">{t('voice.advice.ngrok')}</div>
    case 'domain':
      if (instance.status.tunnel.extra?.some((extra) => extra.number === port && extra.protocol === 'UDP')) return <div className="alert alert-ok">{t('voice.advice.opened', { port })}</div>
      return <p style={{ margin: 0 }}>{t(instance.openPort ? 'voice.advice.auto' : 'voice.advice.router', { port })}</p>
    default:
      if (address) return <p className="muted" style={{ margin: 0 }}>{t('voice.advice.playitReady', { port })}</p>
      return <PlayitAdvice id={id} instance={instance} port={port} onAddress={onAddress} onTunnel={onTunnel} />
  }
}

function PlayitAdvice({ id, instance, port, onAddress, onTunnel }: { id: string; instance: Instance; port: number; onAddress: () => void; onTunnel: (address: string) => Promise<void> }) {
  const { t } = useTranslation()
  const [managed, setManaged] = useState(false)
  const [webOnly, setWebOnly] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>(null)
  const allowed = can(instance, 'instance.tunnel')

  useEffect(() => {
    if (allowed) api.playitTunnel(instance.name).then(
      (tunnel) => {
        setManaged(tunnel.managed)
        setWebOnly(tunnel.webOnly)
      },
      () => undefined,
    )
  }, [instance.name, allowed])

  async function create() {
    setBusy(true)
    setError(null)
    try {
      const { address } = await api.playitVoiceTunnel(instance.name, port)
      await onTunnel(address)
    } catch (err) {
      setError(err)
    }
    setBusy(false)
  }

  if (managed && !webOnly)
    return (
      <div className="alert alert-warn win-stack">
        <span>{t('voice.advice.playit')}</span>
        <span className="small">{t('voice.advice.playitAuto', { port })}</span>
        <ErrorAlert error={error} />
        <div>
          <button type="button" className="btn btn-green btn-small" disabled={busy} onClick={() => void create()}>
            {t(busy ? 'playitTunnel.working' : 'voice.advice.playitCreate')}
          </button>
        </div>
      </div>
    )
  return (
        <div className="alert alert-warn win-stack">
          <span>{t('voice.advice.playit')}</span>
          <ol className="voice-steps">
            <li>{t(`${id}.playit`, { port })}</li>
            <li>{t(managed ? 'voice.advice.playitFind' : 'voice.advice.playitPaste')}</li>
          </ol>
          <ErrorAlert error={error} />
          <div className="win-row">
            {managed && (
              <button type="button" className="btn btn-green btn-small" disabled={busy} onClick={() => void create()}>
                {t(busy ? 'playitTunnel.working' : 'voice.advice.playitCreated')}
              </button>
            )}
            <a className="btn btn-small" href="https://playit.gg/account/tunnels" target="_blank" rel="noreferrer">
              {t('playit.dashboard')}
            </a>
            <button type="button" className="btn btn-small" onClick={onAddress}>
              {t('voice.advice.write')}
            </button>
          </div>
        </div>
  )
}

export function NumberField({ id, label, hint, value, max = 1000, onChange }: { id: string; label: string; hint?: string; value: number; max?: number; onChange: (value: number) => void }) {
  return (
    <div className="form-row">
      <label htmlFor={id}>{label}</label>
      <input id={id} type="number" min={1} max={max} required className="field" value={value} onChange={(e) => onChange(Number(e.target.value))} aria-describedby={hint && `${id}-hint`} />
      {hint && <span id={`${id}-hint`} className="muted small">{hint}</span>}
    </div>
  )
}

export function Toggle({ label, checked, onChange }: { label: string; checked: boolean; onChange: (checked: boolean) => void }) {
  return (
    <label className="check">
      <input type="checkbox" checked={checked} onChange={(e) => onChange(e.target.checked)} />
      {label}
    </label>
  )
}
