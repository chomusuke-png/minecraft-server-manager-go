import { type FormEvent, useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api } from '../../api'
import { PixelIcon } from '../../components/PixelIcon'
import { ErrorAlert, Modal } from '../../components/ui'
import type { IntegrationWindowProps } from '../types'
import './style.css'

interface SparkState {
  running: boolean
  profile: { left: number; seconds: number; uploading: boolean } | null
  reports: { time: string; seconds?: number; url?: string; file?: string }[]
}

interface Reading {
  tps: { now: number; minutes5: number; minutes15: number }
  tick: { median: number; max: number } | null
  systemCpu: number
  processCpu: number
}

const integrationID = 'spark'
const refreshMs = 2000
const durations = [30, 60, 300]

type Verdict = 'good' | 'spikes' | 'slow'

// un servidor va a 20 ticks por segundo. un tick suelto de mas de 150 ms se nota
// como un tiron aunque el promedio este bien
function verdictOf({ tps, tick }: Reading): Verdict {
  if (tps.now < 18) return 'slow'
  return tick && tick.max > 150 ? 'spikes' : 'good'
}

const verdictLook: Record<Verdict, { alert: string; color: string }> = {
  good: { alert: 'alert alert-ok', color: 'var(--green)' },
  spikes: { alert: 'alert alert-warn', color: 'var(--yellow)' },
  slow: { alert: 'alert alert-error', color: '#ffc4bc' },
}

// SparkWindow muestra como anda el servidor y mide que lo frena, con spark
export function SparkWindow({ instance, onClose }: IntegrationWindowProps) {
  const { t } = useTranslation()
  const [state, setState] = useState<SparkState | null>(null)
  const [reading, setReading] = useState<Reading | null>(null)
  const [error, setError] = useState<unknown>(null)
  const [measuring, setMeasuring] = useState(false)
  const [busy, setBusy] = useState(false)
  const { name } = instance
  const running = instance.status.state === 'running'

  // esto solo lee la consola, asi que se puede repetir
  const load = useCallback(() => api.integration<SparkState>(name, integrationID).then(setState, setError), [name])
  useEffect(() => {
    void load()
    const timer = setInterval(() => void load(), refreshMs)
    return () => clearInterval(timer)
  }, [load, running])

  // y esto manda un comando: solo al abrir y cuando se pide
  const measure = useCallback(async () => {
    setMeasuring(true)
    setError(null)
    try {
      setReading(await api.runIntegration<Reading>(name, integrationID, 'measure', {}))
    } catch (err) {
      setError(err)
    }
    setMeasuring(false)
  }, [name])
  useEffect(() => {
    if (running) void measure()
  }, [measure, running])

  async function run(action: string, input: object = {}) {
    setBusy(true)
    setError(null)
    try {
      await api.runIntegration(name, integrationID, action, input)
    } catch (err) {
      setError(err)
    }
    await load()
    setBusy(false)
  }

  return (
    <Modal
      wide
      title={t('spark.title')}
      actions={
        <button type="button" className="toast-close" aria-label={t('common.close')} onClick={onClose}>
          <PixelIcon name="close" />
        </button>
      }
      onClose={onClose}
    >
      <p className="muted" style={{ margin: 0 }}>{t('spark.about')}</p>
      <ErrorAlert error={error} />
      {!state && !error && <p className="muted" style={{ margin: 0 }}>{t('common.loading')}</p>}
      {state && !state.running && <div className="alert alert-warn">{t('spark.notRunning')}</div>}
      {state?.running && (
        <>
          <Performance reading={reading} measuring={measuring} onMeasure={() => void measure()} />
          <section className="slot win-item">
            <h3 style={{ margin: 0 }}>{t('spark.find')}</h3>
            {state.profile ? <Progress profile={state.profile} busy={busy} onRun={(action) => void run(action)} /> : <StartForm busy={busy} onStart={(input) => void run('start', input)} />}
          </section>
          <Reports reports={state.reports} />
        </>
      )}
    </Modal>
  )
}

function Performance({ reading, measuring, onMeasure }: { reading: Reading | null; measuring: boolean; onMeasure: () => void }) {
  const { t, i18n } = useTranslation()
  const number = (value: number, digits = 1) => value.toLocaleString(i18n.language, { maximumFractionDigits: digits })
  const verdict = reading && verdictOf(reading)

  return (
    <>
      <div className="win-head">
        <h3 style={{ margin: 0 }}>{t('spark.performance')}</h3>
        <button type="button" className="btn btn-small btn-icon" aria-label={t('spark.refresh')} title={t('spark.refresh')} disabled={measuring} onClick={onMeasure}>
          <PixelIcon name="reload" />
        </button>
      </div>
      {!reading && measuring && <p className="muted" role="status" style={{ margin: 0 }}>{t('spark.asking')}</p>}
      {reading && verdict && (
        <>
          <div className={verdictLook[verdict].alert} role="status">{t(`spark.verdict.${verdict}`)}</div>
          <div className="spark-stats">
            <div className="slot win-item">
              <span className="muted small">{t('spark.tps')}</span>
              <span className="spark-value" style={{ color: verdict === 'slow' ? verdictLook.slow.color : 'var(--green)' }}>{number(reading.tps.now)}</span>
              <span className="muted small">{t('spark.tpsBefore', { minutes5: number(reading.tps.minutes5), minutes15: number(reading.tps.minutes15) })}</span>
            </div>
            {reading.tick && (
              <div className="slot win-item">
                <span className="muted small">{t('spark.tick')}</span>
                <span className="spark-value" style={{ color: reading.tick.median > 50 ? verdictLook.slow.color : 'var(--green)' }}>{number(reading.tick.median)} ms</span>
                <span className="small" style={{ color: verdict === 'spikes' ? verdictLook.spikes.color : 'var(--muted)' }}>{t('spark.worst', { ms: number(reading.tick.max, 0) })}</span>
              </div>
            )}
            <div className="slot win-item">
              <span className="muted small">{t('spark.cpu')}</span>
              <span className="spark-value">{number(reading.processCpu, 0)} %</span>
              <span className="muted small">{t('spark.systemCpu', { percent: number(reading.systemCpu, 0) })}</span>
            </div>
          </div>
        </>
      )}
    </>
  )
}

function StartForm({ busy, onStart }: { busy: boolean; onStart: (input: object) => void }) {
  const { t } = useTranslation()
  const [seconds, setSeconds] = useState(60)
  const [onlyLag, setOnlyLag] = useState(false)

  function submit(event: FormEvent) {
    event.preventDefault()
    onStart({ seconds, onlyLag })
  }

  return (
    <form className="win-stack" onSubmit={submit}>
      <div className="win-row">
        <label htmlFor="spark-seconds">{t('spark.duration')}</label>
        <select id="spark-seconds" className="field" value={seconds} onChange={(event) => setSeconds(Number(event.target.value))}>
          {durations.map((item) => (
            <option key={item} value={item}>
              {t(`spark.time.${item}`)}
            </option>
          ))}
        </select>
      </div>
      <label className="check">
        <input type="checkbox" checked={onlyLag} onChange={(event) => setOnlyLag(event.target.checked)} />
        <span>
          {t('spark.onlyLag')} <span className="muted small">{t('spark.onlyLagHint')}</span>
        </span>
      </label>
      <div className="alert alert-warn">{t('spark.upload')}</div>
      <div>
        <button type="submit" className="btn btn-green" disabled={busy}>
          <PixelIcon name="start" />
          {t(busy ? 'spark.starting' : 'spark.start')}
        </button>
      </div>
    </form>
  )
}

function Progress({ profile, busy, onRun }: { profile: NonNullable<SparkState['profile']>; busy: boolean; onRun: (action: 'stop' | 'cancel') => void }) {
  const { t } = useTranslation()
  if (profile.uploading) return <p role="status" style={{ margin: 0 }}>{t('spark.uploading')}</p>
  const percent = profile.seconds > 0 ? Math.min(100, Math.round(((profile.seconds - profile.left) / profile.seconds) * 100)) : 0

  return (
    <>
      {profile.seconds > 0 && (
        <div className="slot bar" role="progressbar" aria-label={t('spark.progress')} aria-valuemin={0} aria-valuemax={100} aria-valuenow={percent}>
          <div style={{ width: `${percent}%` }} />
        </div>
      )}
      <div className="win-row">
        <span className="win-name">
          <span>{profile.seconds > 0 ? t('spark.left', { seconds: profile.left }) : t('spark.byHand')}</span>
          <span className="muted small">{t('spark.keepsGoing')}</span>
        </span>
        {profile.seconds === 0 && (
          <button type="button" className="btn btn-green btn-small" disabled={busy} onClick={() => onRun('stop')}>
            {t('spark.stop')}
          </button>
        )}
        <button type="button" className="btn btn-red btn-small" disabled={busy} onClick={() => onRun('cancel')}>
          {t('common.cancel')}
        </button>
      </div>
    </>
  )
}

function Reports({ reports }: { reports: SparkState['reports'] }) {
  const { t, i18n } = useTranslation()
  if (reports.length === 0) return null
  return (
    <section className="win-stack">
      <h3 style={{ margin: 0 }}>{t('spark.reports')}</h3>
      <div className="file-list">
        {reports.map((report) => (
          <div key={report.time} className="slot win-item">
            <div className="win-row">
              <span className="win-name">
                <span>{new Date(report.time).toLocaleTimeString(i18n.language, { hour: '2-digit', minute: '2-digit' })}</span>
                <span className="muted small">
                  {report.file ? t('spark.saved', { file: report.file }) : report.seconds && durations.includes(report.seconds) ? t('spark.measured', { time: t(`spark.time.${report.seconds}`) }) : ''}
                </span>
              </span>
              {report.url && (
                <a className="btn btn-small" href={report.url} target="_blank" rel="noreferrer">
                  {t('spark.open')}
                </a>
              )}
            </div>
          </div>
        ))}
      </div>
      <p className="muted small" style={{ margin: 0 }}>{t('spark.reportsHint')}</p>
    </section>
  )
}
