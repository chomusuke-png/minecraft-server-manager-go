import { type FormEvent, useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api } from '../../api'
import { PixelIcon } from '../../components/PixelIcon'
import { ErrorAlert, Modal } from '../../components/ui'
import type { IntegrationWindowProps } from '../types'
import { type BlueMapState, integrationID, mapName, type WorldMap } from './types'
import './style.css'

const refreshMs = 2000
// preguntarle como va deja unas lineas en la consola, asi que se hace menos
const askMs = 10000

// BlueMapWindow activa BlueMap y maneja lo que dibuja
export function BlueMapWindow({ instance, onClose }: IntegrationWindowProps) {
  const { t } = useTranslation()
  const [state, setState] = useState<BlueMapState | null>(null)
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)
  const { name } = instance
  const phase = state?.phase

  const load = useCallback(() => api.integration<BlueMapState>(name, integrationID).then(setState, setError), [name])
  useEffect(() => {
    void load()
    // mientras no esta listo, para ver cuando termina de cargar
    if (phase === 'ready') return
    const timer = setInterval(() => void load(), refreshMs)
    return () => clearInterval(timer)
  }, [load, phase, instance.status.state])

  const ask = useCallback(() => api.runIntegration<BlueMapState>(name, integrationID, 'refresh', {}).then(setState, setError), [name])
  // al dia y sin nada que esperar no hace falta seguir preguntando
  const working = state?.maps.some((map) => map.state === 'drawing' || map.state === 'waiting') ?? false
  useEffect(() => {
    if (phase === 'ready') void ask()
  }, [ask, phase])
  useEffect(() => {
    if (phase !== 'ready' || !working || state?.paused) return
    const timer = setInterval(() => void ask(), askMs)
    return () => clearInterval(timer)
  }, [ask, phase, working, state?.paused])

  async function run(action: string, input: object = {}) {
    setBusy(true)
    setError(null)
    try {
      setState(await api.runIntegration<BlueMapState>(name, integrationID, action, input))
    } catch (err) {
      setError(err)
    }
    setBusy(false)
  }

  return (
    <Modal
      wide
      title={t('bluemap.title')}
      actions={
        <button type="button" className="toast-close" aria-label={t('common.close')} onClick={onClose}>
          <PixelIcon name="close" />
        </button>
      }
      onClose={onClose}
    >
      <p className="muted" style={{ margin: 0 }}>{t('bluemap.about')}</p>
      <ErrorAlert error={error} />
      {!state && !error && <p className="muted" style={{ margin: 0 }}>{t('common.loading')}</p>}
      {state && phase === 'setup' && <Setup busy={busy} onAccept={() => void run('activate', { accept: true })} />}
      {state && phase !== 'setup' && phase !== 'ready' && (
        <div className={phase === 'loading' ? 'alert alert-info' : 'alert alert-warn'} role="status">
          {t(`bluemap.phase.${phase}`)}
        </div>
      )}
      {state?.openPort && (
        <div className="alert alert-warn win-stack">
          <span>{t('bluemap.openPort', { port: state.openPort })}</span>
          <div>
            <button type="button" className="btn btn-small" disabled={busy} onClick={() => void run('close-port')}>
              {t('bluemap.closePort')}
            </button>
          </div>
        </div>
      )}
      {state && phase === 'ready' && <Maps state={state} busy={busy} onAsk={() => void run('refresh')} onRun={(action, input) => void run(action, input)} />}
    </Modal>
  )
}

function Setup({ busy, onAccept }: { busy: boolean; onAccept: () => void }) {
  const { t } = useTranslation()
  const [accepted, setAccepted] = useState(false)

  return (
    <form
      className="form"
      onSubmit={(event: FormEvent) => {
        event.preventDefault()
        onAccept()
      }}
    >
      <div className="alert alert-warn win-stack">
        <span>{t('bluemap.download')}</span>
        <span>{t('bluemap.cost')}</span>
      </div>
      <label className="check">
        <input type="checkbox" required checked={accepted} onChange={(event) => setAccepted(event.target.checked)} />
        <span>
          {t('bluemap.accept')}{' '}
          <a className="bluemap-link" href="https://www.minecraft.net/eula" target="_blank" rel="noreferrer">
            {t('bluemap.readEULA')}
          </a>
        </span>
      </label>
      <div>
        <button type="submit" className="btn btn-green" disabled={busy || !accepted}>
          <PixelIcon name="start" />
          {t('bluemap.activate')}
        </button>
      </div>
    </form>
  )
}

function Maps({ state, busy, onAsk, onRun }: { state: BlueMapState; busy: boolean; onAsk: () => void; onRun: (action: string, input?: object) => void }) {
  const { t, i18n } = useTranslation()
  const drawing = state.maps.find((map) => map.state === 'drawing')
  const summary = state.paused ? t('bluemap.paused') : drawing ? t('bluemap.drawing', { map: mapName(drawing, t) }) : t('bluemap.upToDate')

  const details = (map: WorldMap) => {
    const percent = map.state === 'drawing' ? ` · ${map.percent.toLocaleString(i18n.language, { maximumFractionDigits: 1 })} %` : ''
    return t(`bluemap.state.${state.paused && map.state !== 'frozen' && map.state !== 'done' ? 'paused' : map.state}`) + percent
  }

  return (
    <>
      <div className="slot win-item">
        <div className="win-row">
          <span className="win-name">
            <span role="status">{summary}</span>
            {drawing && !state.paused && state.left && <span className="muted small">{t('bluemap.left', { time: state.left })}</span>}
          </span>
          <button type="button" className={state.paused ? 'btn btn-green btn-small' : 'btn btn-small'} disabled={busy} onClick={() => onRun(state.paused ? 'resume' : 'pause')}>
            {t(state.paused ? 'bluemap.resume' : 'bluemap.pause')}
          </button>
          <button type="button" className="btn btn-small btn-icon" aria-label={t('bluemap.refresh')} title={t('bluemap.refresh')} disabled={busy} onClick={onAsk}>
            <PixelIcon name="reload" />
          </button>
        </div>
      </div>
      <div className="file-list">
        {state.maps.map((map) => {
          const label = mapName(map, t)
          const frozen = map.state === 'frozen'
          return (
            <div key={map.id} className="slot win-item">
              <div className="win-row">
                <span className="win-name">
                  <span>{label}</span>
                  <span className="muted small">{details(map)}</span>
                </span>
                <button type="button" className="btn btn-small" aria-label={t(frozen ? 'bluemap.unfreezeMap' : 'bluemap.freezeMap', { map: label })} disabled={busy} onClick={() => onRun(frozen ? 'unfreeze' : 'freeze', { map: map.id })}>
                  {t(frozen ? 'bluemap.unfreeze' : 'bluemap.freeze')}
                </button>
                {!frozen && (
                  <button
                    type="button"
                    className="btn btn-red btn-small"
                    aria-label={t('bluemap.redrawMap', { map: label })}
                    disabled={busy}
                    onClick={() => {
                      if (window.confirm(t('bluemap.confirmRedraw', { map: label }))) onRun('redraw', { map: map.id })
                    }}
                  >
                    {t('bluemap.redraw')}
                  </button>
                )}
              </div>
              {map.state === 'drawing' && (
                <div className="slot bar" role="progressbar" aria-label={label} aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(map.percent)}>
                  <div style={{ width: `${map.percent}%` }} />
                </div>
              )}
            </div>
          )
        })}
      </div>
      <p className="muted small" style={{ margin: 0 }}>{t('bluemap.freezeHint')}</p>
    </>
  )
}
