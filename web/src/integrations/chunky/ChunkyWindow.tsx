import { type FormEvent, useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api, type Instance } from '../../api'
import { duration, formatBytes } from '../../components/helpers'
import { PixelIcon } from '../../components/PixelIcon'
import { ErrorAlert, Modal } from '../../components/ui'

interface Task {
  world: string
  state: 'running' | 'paused' | 'done'
  // faltan en una recien empezada
  shape?: string
  radius?: number
  chunks: number
  percent: number
  // segundos que faltan y chunks por segundo, mientras corre
  left?: number
  rate?: number
}

interface ChunkyState {
  running: boolean
  worlds: string[]
  tasks: Task[]
  restart: boolean
  silent: boolean
}

interface Answer {
  message: string
  confirm: boolean
}

const refreshMs = 2000
// cuanto se espera el primer avance antes de mostrar lo que contesto Chunky
const startMs = 8000
const minRadius = 16
const maxRadius = 100000
const maxCenter = 30000000
// lo que ocupa un chunk en el disco, en promedio. es la misma cuenta que hace
// Chunky para avisar si no va a caber
const bytesPerChunk = 7031

// ChunkyWindow genera el mundo por adelantado con Chunky y muestra su avance
export function ChunkyWindow({ instance, onClose }: { instance: Instance; onClose: () => void }) {
  const { t } = useTranslation()
  const [state, setState] = useState<ChunkyState | null>(null)
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)
  // lo ultimo que se empezo, hasta que aparezca su avance
  const [started, setStarted] = useState<(Answer & { world: string; late: boolean }) | null>(null)
  const { name } = instance

  const load = useCallback(
    () =>
      api.integration<ChunkyState>(name, 'chunky').then(
        (found) => {
          setState(found)
          setStarted((last) => (last && found.tasks.some((task) => task.world === last.world && task.state === 'running') ? null : last))
        },
        setError,
      ),
    [name],
  )

  useEffect(() => {
    void load()
    const timer = setInterval(() => void load(), refreshMs)
    return () => clearInterval(timer)
  }, [load, instance.status.state])

  const waiting = started !== null && !started.confirm && !started.late
  useEffect(() => {
    if (!waiting) return
    const timer = setTimeout(() => setStarted((last) => last && { ...last, late: true }), startMs)
    return () => clearTimeout(timer)
  }, [waiting])

  async function run(action: string, world: string, input: object = {}) {
    setBusy(true)
    setError(null)
    setStarted(null)
    try {
      const answer = await api.runIntegration<Answer>(name, 'chunky', action, { world, ...input })
      if (action === 'start' || action === 'confirm') setStarted({ ...answer, world, late: false })
      await load()
    } catch (err) {
      setError(err)
    }
    setBusy(false)
  }

  const label = (world: string) => {
    if (/(_|:the_)nether$/.test(world)) return t('chunky.nether')
    if (/(_|:)the_end$/.test(world)) return t('chunky.end')
    return world === state?.worlds[0] ? t('chunky.overworld') : world
  }
  const free = (state?.worlds ?? []).filter((world) => !state?.tasks.some((task) => task.world === world && task.state !== 'done'))

  return (
    <Modal
      wide
      title={t('integration.chunky.title')}
      actions={
        <button type="button" className="toast-close" aria-label={t('common.close')} onClick={onClose}>
          <PixelIcon name="close" />
        </button>
      }
      onClose={onClose}
    >
      <p className="muted" style={{ margin: 0 }}>{t('integration.chunky.about')}</p>
      <ErrorAlert error={error} />
      {!state && !error && <p className="muted" style={{ margin: 0 }}>{t('common.loading')}</p>}
      {state && (
        <>
          {!state.running && <div className="alert alert-warn">{t('chunky.notRunning')}</div>}
          {state.restart && <div className="alert alert-warn">{t('chunky.restart')}</div>}
          {state.silent && <div className="alert alert-warn">{t('chunky.silent')}</div>}

          {state.tasks.length > 0 && (
            <div className="file-list">
              {state.tasks.map((task) => (
                <TaskRow key={task.world} task={task} label={label(task.world)} disabled={busy || !state.running} onRun={(action) => void run(action, task.world)} />
              ))}
            </div>
          )}

          {started?.confirm && (
            <div className="alert alert-warn" role="alert" style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
              <span>{t('chunky.asks')}</span>
              <span>{started.message}</span>
              <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8 }}>
                <button type="button" className="btn btn-green btn-small" disabled={busy} onClick={() => void run('confirm', started.world)}>
                  {t('chunky.confirm')}
                </button>
                <button type="button" className="btn btn-small" onClick={() => setStarted(null)}>
                  {t('common.cancel')}
                </button>
              </div>
            </div>
          )}
          {waiting && <p className="muted" role="status" style={{ margin: 0 }}>{t('chunky.starting')}</p>}
          {started?.late && !started.confirm && <div className="alert alert-warn">{t('chunky.said', { message: started.message })}</div>}

          {state.running && free.length > 0 && !started?.confirm && (
            <StartForm key={free.join('/')} worlds={free} label={label} disabled={busy || waiting} onStart={(world, input) => void run('start', world, input)} />
          )}
        </>
      )}
    </Modal>
  )
}

function TaskRow({ task, label, disabled, onRun }: { task: Task; label: string; disabled: boolean; onRun: (action: 'pause' | 'continue' | 'cancel') => void }) {
  const { t, i18n } = useTranslation()
  const number = (value: number, digits = 0) => value.toLocaleString(i18n.language, { maximumFractionDigits: digits })
  const details = [
    t(`chunky.state.${task.state}`),
    t('chunky.chunks', { done: number(task.chunks) }),
    task.state === 'running' && task.left !== undefined && t('chunky.left', { time: duration(task.left) }),
    task.state === 'running' && task.rate !== undefined && t('chunky.rate', { rate: number(task.rate, 1) }),
  ]

  return (
    <div className="slot chunky-task">
      <div className="kv">
        <span>
          {label}
          {task.shape && task.radius && <span className="muted small"> {t('chunky.area', { shape: t(`chunky.shape.${task.shape}`, { defaultValue: task.shape }), radius: number(task.radius) })}</span>}
        </span>
        <span>{number(task.percent, 2)} %</span>
      </div>
      <div className="slot bar" role="progressbar" aria-label={label} aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(task.percent)}>
        <div style={{ width: `${task.percent}%` }} />
      </div>
      <div className="chunky-foot">
        <span className="muted small">{details.filter(Boolean).join(' · ')}</span>
        {task.state !== 'done' && (
          <div style={{ display: 'flex', gap: 6 }}>
            {task.state === 'running' ? (
              <button type="button" className="btn btn-small" disabled={disabled} onClick={() => onRun('pause')}>
                {t('chunky.pause')}
              </button>
            ) : (
              <button type="button" className="btn btn-green btn-small" disabled={disabled} onClick={() => onRun('continue')}>
                {t('chunky.continue')}
              </button>
            )}
            <button
              type="button"
              className="btn btn-red btn-small"
              disabled={disabled}
              onClick={() => {
                if (window.confirm(t('chunky.confirmCancel', { world: label }))) onRun('cancel')
              }}
            >
              {t('chunky.cancel')}
            </button>
          </div>
        )}
      </div>
    </div>
  )
}

function StartForm({ worlds, label, disabled, onStart }: { worlds: string[]; label: (world: string) => string; disabled: boolean; onStart: (world: string, input: object) => void }) {
  const { t, i18n } = useTranslation()
  const [world, setWorld] = useState(worlds[0])
  const [shape, setShape] = useState('circle')
  const [radius, setRadius] = useState('1000')
  const [x, setX] = useState('0')
  const [z, setZ] = useState('0')
  // Chunky trabaja en chunks enteros, contando el del centro
  const side = Math.ceil(Number(radius) / 16) * 2 + 1
  const chunks = Math.round(side * side * (shape === 'circle' ? Math.PI / 4 : 1))
  const valid = Number(radius) >= minRadius && Number(radius) <= maxRadius

  function submit(event: FormEvent) {
    event.preventDefault()
    onStart(world, { shape, radius: Number(radius), x: Number(x), z: Number(z) })
  }

  return (
    <form className="form" onSubmit={submit}>
      <h3 style={{ margin: 0 }}>{t('chunky.new')}</h3>
      <div className="chunky-form">
        <div className="form-row">
          <label htmlFor="chunky-world">{t('chunky.world')}</label>
          <select id="chunky-world" className="field" value={world} onChange={(e) => setWorld(e.target.value)}>
            {worlds.map((item) => (
              <option key={item} value={item}>
                {label(item)}
              </option>
            ))}
          </select>
        </div>
        <div className="form-row">
          <label htmlFor="chunky-shape">{t('chunky.shape')}</label>
          <select id="chunky-shape" className="field" value={shape} onChange={(e) => setShape(e.target.value)}>
            {['circle', 'square'].map((item) => (
              <option key={item} value={item}>
                {t(`chunky.shape.${item}`)}
              </option>
            ))}
          </select>
        </div>
        <div className="form-row">
          <label htmlFor="chunky-radius">{t('chunky.radius')}</label>
          <input id="chunky-radius" className="field" type="number" required min={minRadius} max={maxRadius} value={radius} onChange={(e) => setRadius(e.target.value)} />
        </div>
        <div className="form-row">
          <label htmlFor="chunky-x">{t('chunky.centerX')}</label>
          <input id="chunky-x" className="field" type="number" required min={-maxCenter} max={maxCenter} value={x} onChange={(e) => setX(e.target.value)} />
        </div>
        <div className="form-row">
          <label htmlFor="chunky-z">{t('chunky.centerZ')}</label>
          <input id="chunky-z" className="field" type="number" required min={-maxCenter} max={maxCenter} value={z} onChange={(e) => setZ(e.target.value)} />
        </div>
      </div>
      <p className="muted small" style={{ margin: 0 }}>
        {valid && t('chunky.estimate', { chunks: chunks.toLocaleString(i18n.language), size: formatBytes(chunks * bytesPerChunk, i18n.language) })} {t('chunky.load')}
      </p>
      <div>
        <button type="submit" className="btn btn-green" disabled={disabled}>
          <PixelIcon name="start" />
          {t('chunky.start')}
        </button>
      </div>
    </form>
  )
}
