import { type FormEvent, useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api, type Instance, type Permission, type Task, type TaskAction, type TaskInput, type Tasks } from '../api'
import { PixelIcon } from '../components/PixelIcon'
import { ErrorAlert, Modal } from '../components/ui'
import { can } from '../session'
import { useStream } from '../stream'

// lo que hay que poder hacer a mano para programarlo
const needs: Record<TaskAction, Permission> = {
  backup: 'backups.create',
  restart: 'server.restart',
  start: 'server.start',
  stop: 'server.stop',
  command: 'console.send',
}
const actions = Object.keys(needs) as TaskAction[]
const icons = { backup: 'copy', restart: 'reload', start: 'start', stop: 'stop', command: 'console' } as const

const units = { minutes: 1, hours: 60, days: 1440 }
type Unit = keyof typeof units

// splitEvery pasa los minutos a la unidad mas grande que quede justa
function splitEvery(minutes: number): { count: number; unit: Unit } {
  const unit = (['days', 'hours'] as const).find((each) => minutes % units[each] === 0) ?? 'minutes'
  return { count: minutes / units[unit], unit }
}

const warnings = [0, 1, 5, 10, 15, 30]
const refreshMs = 15000

// dayNames van desde el lunes, con el numero de Date.getDay
function dayNames(language: string, style: 'short' | 'long'): [number, string][] {
  const format = new Intl.DateTimeFormat(language, { weekday: style, timeZone: 'UTC' })
  // el 1 de enero de 2024 fue lunes
  return [1, 2, 3, 4, 5, 6, 0].map((day, index) => [day, format.format(new Date(Date.UTC(2024, 0, 1 + index)))])
}

const inputOf = ({ action, command, enabled, every, at, days, warn, message }: Task): TaskInput => ({ action, command, enabled, every, at, days, warn, message })

// TasksTab programa lo que la instancia hace sola. solo corre con el panel
// abierto
export function TasksTab({ instance }: { instance: Instance }) {
  const { t, i18n } = useTranslation()
  const [saved, setSaved] = useState<Tasks | null>(null)
  const [error, setError] = useState<unknown>(null)
  const [editing, setEditing] = useState<Task | 'new' | null>(null)
  const [busy, setBusy] = useState(false)

  const load = useCallback(() => api.tasks(instance.name).then(setSaved, setError), [instance.name])
  useEffect(() => {
    void load()
    const timer = setInterval(() => void load(), refreshMs)
    return () => clearInterval(timer)
  }, [load])
  useStream(instance.name, { onJob: (job) => void (job.state !== 'running' && load()), onReconnect: () => void load() })

  const allowed = actions.filter((action) => can(instance, needs[action]))
  const close = useCallback(() => setEditing(null), [])
  const date = new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium', timeStyle: 'short' })

  async function run(action: () => Promise<Tasks>) {
    setError(null)
    setBusy(true)
    try {
      setSaved(await action())
    } catch (err) {
      setError(err)
    }
    setBusy(false)
  }

  function when(task: Task): string {
    if (!task.at) {
      const { count, unit } = splitEvery(task.every ?? 0)
      return t(`tasks.every.${unit}`, { count })
    }
    const days = task.days ?? []
    if (days.length === 0) return t('tasks.daily', { at: task.at })
    const names = dayNames(i18n.language, days.length === 1 ? 'long' : 'short').filter(([day]) => days.includes(day))
    return t('tasks.onDays', { days: names.map(([, name]) => name).join(', '), at: task.at })
  }

  // las horas se eligen en la de la maquina del panel
  const elsewhere = saved && otherZone(saved.utcOffset)

  return (
    <section className="panel">
      <div className="grass-edge" />
      <div className="section">
        <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', justifyContent: 'space-between', gap: 12 }}>
          <h2>{t('tasks.title')}</h2>
          <button type="button" className="btn btn-green" disabled={!saved || allowed.length === 0} onClick={() => setEditing('new')}>
            {t('tasks.new')}
          </button>
        </div>
        <p className="muted small" style={{ margin: 0 }}>
          {t('tasks.intro')}
        </p>
        {elsewhere && <p className="small" style={{ margin: 0, color: 'var(--gold)' }}>{t('tasks.otherZone', { time: machineTime(saved.utcOffset, i18n.language) })}</p>}
        <ErrorAlert error={error} />
        {!saved && !error && <p className="muted" style={{ margin: 0 }}>{t('common.loading')}</p>}
        {saved?.tasks.length === 0 && <p className="muted" style={{ margin: 0 }}>{t('tasks.empty')}</p>}

        <div className="file-list">
          {saved?.tasks.map((task) => {
            const title = t(`tasks.action.${task.action}`)
            const name = `${title}, ${when(task)}`
            const locked = busy || !allowed.includes(task.action)
            return (
              <div key={task.id} className="slot backup-row">
                <span style={{ color: task.enabled ? 'var(--green)' : 'var(--muted)' }}>
                  <PixelIcon name={icons[task.action]} />
                </span>
                <div className="backup-info" style={{ opacity: task.enabled ? 1 : 0.7 }}>
                  <span>
                    {title} {task.command && <span className="mono-aqua">{task.command}</span>}
                  </span>
                  <span className="backup-note">
                    {[when(task), task.warn ? t('tasks.warns', { count: task.warn }) : ''].filter(Boolean).join(' · ')}
                  </span>
                  {task.message && <span className="small">«{task.message}»</span>}
                  <span className="muted small">{task.next ? t('tasks.next', { date: date.format(new Date(task.next)) }) : t('tasks.off')}</span>
                  {task.last && (
                    <span className={task.last.state === 'failed' ? 'small' : 'muted small'} style={task.last.state === 'failed' ? { color: 'var(--red)' } : undefined}>
                      {t('tasks.last', { date: date.format(new Date(task.last.time)), result: task.last.error || t(`tasks.state.${task.last.state}`) })}
                    </span>
                  )}
                </div>
                <span className="file-actions">
                  <button
                    type="button"
                    className="btn btn-small btn-pixel"
                    disabled={locked}
                    onClick={() => setEditing(task)}
                    aria-label={t('tasks.editName', { name })}
                    title={t('tasks.edit')}
                  >
                    <PixelIcon name="pencil" />
                  </button>
                  <button
                    type="button"
                    className={`btn btn-small btn-pixel ${task.enabled ? '' : 'btn-green'}`}
                    disabled={locked}
                    onClick={() => void run(() => api.updateTask(instance.name, task.id, { ...inputOf(task), enabled: !task.enabled }))}
                    aria-label={t(task.enabled ? 'addons.disableName' : 'addons.enableName', { name })}
                    title={t(task.enabled ? 'addons.disable' : 'addons.enable')}
                  >
                    <PixelIcon name="power" />
                  </button>
                  <button
                    type="button"
                    className="btn btn-red btn-small btn-pixel"
                    disabled={locked}
                    onClick={() => {
                      if (window.confirm(t('tasks.confirmDelete', { name }))) void run(() => api.deleteTask(instance.name, task.id))
                    }}
                    aria-label={t('tasks.deleteName', { name })}
                    title={t('tasks.delete')}
                  >
                    <PixelIcon name="trash" />
                  </button>
                </span>
              </div>
            )
          })}
        </div>
      </div>
      {editing && (
        <TaskForm
          instance={instance}
          task={editing === 'new' ? null : editing}
          allowed={allowed}
          onClose={close}
          onSaved={(tasks) => {
            setSaved(tasks)
            setError(null)
            setEditing(null)
          }}
        />
      )}
    </section>
  )
}

const otherZone = (utcOffset: number) => utcOffset !== -new Date().getTimezoneOffset()

function machineTime(utcOffset: number, language: string): string {
  return new Intl.DateTimeFormat(language, { timeStyle: 'short', timeZone: 'UTC' }).format(new Date(Date.now() + utcOffset * 60000))
}

function TaskForm({
  instance,
  task,
  allowed,
  onClose,
  onSaved,
}: {
  instance: Instance
  task: Task | null
  allowed: TaskAction[]
  onClose: () => void
  onSaved: (tasks: Tasks) => void
}) {
  const { t, i18n } = useTranslation()
  const [action, setAction] = useState<TaskAction>(task?.action ?? allowed[0])
  const [command, setCommand] = useState(task?.command ?? '')
  const [mode, setMode] = useState<'at' | 'every'>(task?.every ? 'every' : 'at')
  const [at, setAt] = useState(task?.at ?? '04:00')
  const [days, setDays] = useState<number[]>(task?.days?.length ? task.days : [0, 1, 2, 3, 4, 5, 6])
  const [every, setEvery] = useState(() => splitEvery(task?.every || 360))
  const [warn, setWarn] = useState(task?.warn ?? (task ? 0 : 5))
  const [message, setMessage] = useState(task?.message ?? '')
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)

  const warned = action === 'restart' || action === 'stop'
  const minutes = every.count * units[every.unit]
  const choices = warnings.filter((value) => mode === 'at' || value === 0 || value < minutes)
  const chosenWarn = choices.includes(warn) ? warn : choices[choices.length - 1]

  async function submit(event: FormEvent) {
    event.preventDefault()
    setBusy(true)
    setError(null)
    const input: TaskInput = {
      action,
      command: action === 'command' ? command : '',
      enabled: task?.enabled ?? true,
      warn: warned ? chosenWarn : 0,
      message: warned ? message : '',
      ...(mode === 'at' ? { at, days } : { every: minutes }),
    }
    try {
      onSaved(task ? await api.updateTask(instance.name, task.id, input) : await api.createTask(instance.name, input))
    } catch (err) {
      setError(err)
      setBusy(false)
    }
  }

  return (
    <Modal title={t(task ? 'tasks.edit' : 'tasks.new')} onClose={onClose}>
      <form className="form" onSubmit={submit}>
        <ErrorAlert error={error} />
        <div className="form-row">
          <label htmlFor="task-action">{t('tasks.what')}</label>
          <select id="task-action" className="field" value={action} onChange={(event) => setAction(event.target.value as TaskAction)}>
            {allowed.map((each) => (
              <option key={each} value={each}>
                {t(`tasks.action.${each}`)}
              </option>
            ))}
          </select>
          <span className="muted small">{t(`tasks.hint.${action}`)}</span>
        </div>
        {action === 'command' && (
          <div className="form-row">
            <label htmlFor="task-command">{t('console.commandLabel')}</label>
            <input
              id="task-command"
              className="field"
              value={command}
              required
              maxLength={1000}
              onChange={(event) => setCommand(event.target.value)}
              placeholder="time set day"
              autoComplete="off"
              spellCheck={false}
            />
          </div>
        )}
        <div className="form-row">
          <label htmlFor="task-mode">{t('tasks.when')}</label>
          <div className="task-when">
            <select id="task-mode" className="field" value={mode} onChange={(event) => setMode(event.target.value as 'at' | 'every')}>
              <option value="at">{t('tasks.modeAt')}</option>
              <option value="every">{t('tasks.modeEvery')}</option>
            </select>
            {mode === 'at' ? (
              <input type="time" className="field" value={at} required onChange={(event) => setAt(event.target.value)} aria-label={t('tasks.time')} />
            ) : (
              <>
                <input
                  type="number"
                  className="field"
                  min={every.unit === 'minutes' ? 5 : 1}
                  max={(30 * units.days) / units[every.unit]}
                  value={every.count || ''}
                  required
                  onChange={(event) => setEvery({ ...every, count: Number(event.target.value) })}
                  aria-label={t('tasks.count')}
                />
                <select className="field" value={every.unit} onChange={(event) => setEvery({ ...every, unit: event.target.value as Unit })} aria-label={t('tasks.unit')}>
                  {(Object.keys(units) as Unit[]).map((unit) => (
                    <option key={unit} value={unit}>
                      {t(`tasks.unit.${unit}`)}
                    </option>
                  ))}
                </select>
              </>
            )}
          </div>
        </div>
        {mode === 'at' && (
          <fieldset className="task-days">
            <legend className="muted">{t('tasks.days')}</legend>
            {dayNames(i18n.language, 'short').map(([day, name]) => (
              <label key={day} className="check">
                <input
                  type="checkbox"
                  checked={days.includes(day)}
                  onChange={() => setDays(days.includes(day) ? days.filter((each) => each !== day) : [...days, day])}
                />
                {name}
              </label>
            ))}
          </fieldset>
        )}
        {warned && (
          <div className="form-row">
            <label htmlFor="task-warn">{t('tasks.warn')}</label>
            <select id="task-warn" className="field" value={chosenWarn} onChange={(event) => setWarn(Number(event.target.value))}>
              {choices.map((value) => (
                <option key={value} value={value}>
                  {value === 0 ? t('tasks.noWarn') : t('tasks.warnBefore', { count: value })}
                </option>
              ))}
            </select>
          </div>
        )}
        {warned && chosenWarn > 0 && (
          <div className="form-row">
            <label htmlFor="task-message">{t('tasks.message')}</label>
            <input
              id="task-message"
              className="field"
              value={message}
              maxLength={200}
              onChange={(event) => setMessage(event.target.value)}
              placeholder={t(`tasks.defaultMessage.${action}`)}
              autoComplete="off"
              aria-describedby="task-message-hint"
            />
            <span id="task-message-hint" className="muted small">
              {t('tasks.messageHint')}
            </span>
          </div>
        )}
        <div style={{ display: 'flex', gap: 10, justifyContent: 'flex-end' }}>
          <button type="button" className="btn" onClick={onClose}>
            {t('common.cancel')}
          </button>
          <button type="submit" className="btn btn-green" disabled={busy || (mode === 'at' && days.length === 0)}>
            {t('common.save')}
          </button>
        </div>
      </form>
    </Modal>
  )
}
