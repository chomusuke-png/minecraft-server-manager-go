import { type FormEvent, useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api, type Instance } from '../../api'
import { PixelIcon } from '../../components/PixelIcon'
import { ErrorAlert } from '../../components/ui'
import type { IntegrationWindowProps } from '../types'
import { Toggle, VoiceWindow } from '../voice/VoiceWindow'

interface Settings {
  distances: number[]
  default: number
  required: boolean
}

interface Players {
  voice: string[]
  muted: { player: string; until?: string }[]
}

const id = 'plasmovoice'
const durations = ['15m', '1h', '1d', 'permanent'] as const

export function PlasmoVoiceWindow({ instance, onClose }: IntegrationWindowProps) {
  return (
    <VoiceWindow<Settings>
      id={id}
      instance={instance}
      onClose={onClose}
      sharesPort
      fields={(settings, change) => <Fields settings={settings} onChange={change} />}
    >
      {(running) => <Muting instance={instance} running={running} />}
    </VoiceWindow>
  )
}

const readDistances = (text: string) => [...new Set(text.split(/[\s,]+/).map(Number).filter((blocks) => Number.isInteger(blocks) && blocks > 0))].sort((a, b) => a - b)

function Fields({ settings, onChange }: { settings: Settings; onChange: (part: Partial<Settings>) => void }) {
  const { t } = useTranslation()
  const [text, setText] = useState(settings.distances.join(', '))

  function type(next: string) {
    setText(next)
    const distances = readDistances(next)
    if (distances.length === 0) return
    onChange({ distances, default: distances.includes(settings.default) ? settings.default : distances[0] })
  }

  return (
    <>
      <div className="grid-2">
        <div className="form-row">
          <label htmlFor="voice-distances">{t('plasmovoice.distances')}</label>
          <input id="voice-distances" className="field" value={text} required inputMode="numeric" onChange={(e) => type(e.target.value)} onBlur={() => setText(settings.distances.join(', '))} aria-describedby="voice-distances-hint" />
          <span id="voice-distances-hint" className="muted small">{t('plasmovoice.distancesHint')}</span>
        </div>
        <div className="form-row">
          <label htmlFor="voice-default">{t('plasmovoice.default')}</label>
          <select id="voice-default" className="field" value={settings.default} onChange={(e) => onChange({ default: Number(e.target.value) })}>
            {settings.distances.map((blocks) => (
              <option key={blocks} value={blocks}>
                {t('plasmovoice.blocks', { blocks })}
              </option>
            ))}
          </select>
        </div>
      </div>
      <Toggle label={t('voice.required')} checked={settings.required} onChange={(required) => onChange({ required })} />
    </>
  )
}

function Muting({ instance, running }: { instance: Instance; running: boolean }) {
  const { t } = useTranslation()
  const [players, setPlayers] = useState<Players | null>(null)
  const [player, setPlayer] = useState('')
  const [duration, setDuration] = useState<string>('1h')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>(null)
  const { name } = instance
  const online = instance.status.players
  // el elegido pudo haberse ido
  const target = online.includes(player) ? player : (online[0] ?? '')

  // manda comandos y deja lineas en la consola: solo al abrir y cuando se pide
  const run = useCallback(
    async (action: 'players' | 'mute' | 'unmute', input: object = {}) => {
      setBusy(true)
      setError(null)
      try {
        setPlayers(await api.runIntegration<Players>(name, id, action, input))
      } catch (err) {
        setError(err)
      }
      setBusy(false)
    },
    [name],
  )
  useEffect(() => {
    if (running) void run('players')
  }, [run, running])

  function submit(event: FormEvent) {
    event.preventDefault()
    void run('mute', { player: target, duration })
  }

  return (
    <section className="slot win-item voice-section">
      <div className="win-head">
        <h3 style={{ margin: 0 }}>{t('plasmovoice.players')}</h3>
        {running && (
          <button type="button" className="btn btn-small btn-icon" aria-label={t('plasmovoice.refresh')} title={t('plasmovoice.refresh')} disabled={busy} onClick={() => void run('players')}>
            <PixelIcon name="reload" />
          </button>
        )}
      </div>
      {!running && <span className="muted">{t('plasmovoice.startFirst')}</span>}
      <ErrorAlert error={error} />
      {running && players && (
        <>
          <span className="muted">{players.voice.length > 0 ? t('plasmovoice.withMod', { names: players.voice.join(', ') }) : t(online.length > 0 ? 'plasmovoice.nobody' : 'plasmovoice.empty')}</span>
          {online.length > 0 && (
            <form className="win-row" onSubmit={submit}>
              <select className="field voice-player" aria-label={t('plasmovoice.player')} value={target} onChange={(e) => setPlayer(e.target.value)}>
                {online.map((connected) => (
                  <option key={connected} value={connected}>
                    {connected}
                  </option>
                ))}
              </select>
              <select className="field" aria-label={t('plasmovoice.duration')} value={duration} onChange={(e) => setDuration(e.target.value)}>
                {durations.map((item) => (
                  <option key={item} value={item}>
                    {t(`plasmovoice.time.${item}`)}
                  </option>
                ))}
              </select>
              <button type="submit" className="btn btn-red" disabled={busy}>
                {t('plasmovoice.mute')}
              </button>
            </form>
          )}
          {players.muted.length > 0 && (
            <div className="file-list">
              {players.muted.map((mute) => (
                <div key={mute.player} className="slot win-item">
                  <div className="win-row">
                    <span className="win-name">
                      <span>{mute.player}</span>
                      <span className="muted small">{mute.until ? t('plasmovoice.until', { time: mute.until.replace(' at ', ' ') }) : t('plasmovoice.forever')}</span>
                    </span>
                    <button type="button" className="btn btn-small" disabled={busy} onClick={() => void run('unmute', { player: mute.player })}>
                      {t('plasmovoice.unmute')}
                    </button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </>
      )}
    </section>
  )
}
