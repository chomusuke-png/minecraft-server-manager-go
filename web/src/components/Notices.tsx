import { type ReactNode, useCallback, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useLocation } from 'react-router-dom'
import { api, type Alert, type Job, type ServerEvent, type State, type Status } from '../api'
import { integrations } from '../integrations'
import { noticeOn } from '../notices'
import { useSession } from '../session'
import { useStream } from '../stream'
import { CrashLog } from './CrashNotice'
import { Flames } from './Flames'
import { duration, formatBytes } from './helpers'
import { PixelIcon } from './PixelIcon'
import { TextureToast } from './TextureToast'
import { UpdateToast } from './UpdateToast'
import type { UpdateState } from './useUpdate'

interface Notice {
  id: string
  kind: string
  title: string
  text?: string
  bad?: boolean
  page?: string
  log?: string
}

const showMs = 8000
const maxShown = 3
const diskEveryMs = 60000
const diskClosedKey = 'msm.diskNotice'

const instancePage = (name: string) => `/instances/${encodeURIComponent(name)}`

export function Notices({ update, updateAsked, onUpdateAnswered }: { update: UpdateState; updateAsked: boolean; onUpdateAnswered: () => void }) {
  const { t, i18n } = useTranslation()
  const { admin } = useSession()
  const { pathname } = useLocation()
  const [notices, setNotices] = useState<Notice[]>([])
  const [log, setLog] = useState<string | null>(null)
  const closeLog = useCallback(() => setLog(null), [])
  const servers = useRef(new Map<string, { state: State; crash?: string }>())
  const title = useRef(document.title)

  // al entrar a la pagina de un aviso ya se esta viendo
  const [lastPath, setLastPath] = useState(pathname)
  if (pathname !== lastPath) {
    setLastPath(pathname)
    setNotices(notices.filter((notice) => notice.page?.split('?')[0] !== pathname))
  }

  const close = useCallback((id: string) => {
    if (id === 'disk') localStorage.setItem(diskClosedKey, '1')
    setNotices((list) => without(list, id))
  }, [])

  const add = useCallback((notice: Notice) => {
    if (!noticeOn(notice.kind)) return
    setNotices((list) => [...list.filter((item) => item.id !== notice.id), notice])
    if (document.hidden) document.title = notice.title
  }, [])

  function follow(status: Status, event?: ServerEvent) {
    const { name, state, crash } = status
    const before = servers.current.get(name)
    servers.current.set(name, { state, crash: crash?.time })
    // la primera vez no se sabe si es nuevo
    if (!before) return
    const id = `server:${name}`

    if (crash && crash.time !== before.crash) {
      // en su pagina ya esta el aviso grande
      if (!looking(instancePage(name))) {
        add({
          id,
          kind: 'crashed',
          title: t(crash.final ? 'notice.crashed' : 'notice.crashedRestarting', { name }),
          text: crash.reason ?? crash.message,
          bad: true,
          page: instancePage(name),
          log: crash.has_log ? name : undefined,
        })
      }
    } else if (before.state === 'starting' && state === 'running') {
      // las dos horas son de la maquina del servidor: la de aca puede ser otra
      const took = event && status.started_at ? Math.max(0, Math.round((Date.parse(event.time) - Date.parse(status.started_at)) / 1000)) : undefined
      // si no lo quiere, igual se va el de la caida
      close(id)
      add({ id, kind: 'started', title: t('notice.started', { name }), text: took === undefined ? undefined : t('notice.took', { time: duration(took) }), page: instancePage(name) })
    } else if (before.state !== 'starting' && state === 'starting' && !crash) {
      close(id)
    }
  }

  function followJob(job: Job) {
    const name = job.instance
    if (job.state === 'running') {
      close(`job:${name}`)
      return
    }
    const page = instancePage(name)
    const failed = job.state === 'failed'
    const text = failed ? job.error?.message : undefined
    if (job.kind === 'install') {
      // tambien en el asistente, que cuelga de la misma direccion
      if (looking(page) || looking(`${page}/setup`) || looking('/new')) return
      add({ id: `job:${name}`, kind: 'install', title: t(failed ? 'notice.installFailed' : 'notice.installed', { name }), text, bad: failed, page })
    }
    const problem = failed ? job.error : job.warning
    const check = job.kind === 'backup-check' || job.kind === 'backup-check-auto'
    // de una programada a la que siempre le falta lo mismo se avisa la primera vez
    const news = problem && !(job.kind === 'backup-auto' && problem.params?.repeated)
    if (news && (check || job.kind === 'backup' || job.kind === 'backup-auto')) {
      const tab = `${page}?tab=backups`
      if (looking(tab)) return
      const what = problem.code === 'backup.damaged' ? 'Damaged' : check ? 'CheckFailed' : failed ? 'Failed' : 'Skipped'
      add({ id: `job:${name}`, kind: 'backup', title: t(`notice.backup${what}`, { name }), text: problem.message, bad: true, page: tab })
      return
    }
    // de las programadas solo se avisa si fallan: pueden ser varias por dia
    if (job.kind === 'backup' || job.kind === 'restore') {
      const what = job.kind === 'restore' ? 'restore' : 'backup'
      const tab = `${page}?tab=backups`
      if (looking(tab)) return
      add({ id: `job:${name}`, kind: 'backup', title: t(`notice.${what}${failed ? 'Failed' : ''}`, { name }), text, bad: failed, page: tab })
    }
  }

  function followAlert(alert: Alert) {
    const { instance, code, params } = alert
    if (code === 'task.failed') {
      const page = `${instancePage(instance)}?tab=tasks`
      if (looking(page)) return
      add({ id: `task:${instance}`, kind: 'tasks', title: t('notice.taskFailed', { name: instance, task: t(`tasks.action.${String(params.action)}`) }), text: String(params.error), bad: true, page })
      return
    }
    const id = code.split('.')[0]
    const notice = integrations[id]?.notice?.(alert, t)
    if (!notice) return
    const { key = '', title, text, tab } = notice
    add({ id: `${id}:${instance}:${key}`, kind: id, title, text, page: instancePage(instance) + (tab ? `?tab=${tab}` : '') })
  }

  useStream(undefined, {
    onEvent: (event, status) => follow(status, event),
    onStatus: (status) => follow(status),
    onJob: followJob,
    onAlert: followAlert,
    // no se sabe que paso mientras tanto
    onReconnect: () => servers.current.clear(),
  })

  useEffect(() => {
    if (!admin) return
    const check = () =>
      void api.disk().then(
        ({ free, low }) => {
          if (!low) {
            localStorage.removeItem(diskClosedKey)
            setNotices((list) => without(list, 'disk'))
          } else if (!localStorage.getItem(diskClosedKey)) {
            add({ id: 'disk', kind: 'disk', title: t('notice.disk'), text: t('notice.diskText', { free: formatBytes(free, i18n.language) }), bad: true })
          }
        },
        () => undefined,
      )
    check()
    const timer = setInterval(check, diskEveryMs)
    return () => clearInterval(timer)
  }, [admin, add, t, i18n.language])

  useEffect(() => {
    const original = title.current
    const restore = () => {
      if (!document.hidden) document.title = original
    }
    document.addEventListener('visibilitychange', restore)
    return () => document.removeEventListener('visibilitychange', restore)
  }, [])

  return (
    <>
      <div className="toasts">
        {notices.slice(0, maxShown).map((notice) => (
          <Toast key={notice.id} notice={notice} onClose={close}>
            {notice.log && (
              <button type="button" className="btn btn-small" onClick={() => setLog(notice.log!)}>
                {t('crash.viewLog')}
              </button>
            )}
            {notice.page && notice.page.split('?')[0] !== pathname && (
              <Link className="btn btn-small" to={notice.page} onClick={() => close(notice.id)}>
                {t('notice.open')}
              </Link>
            )}
          </Toast>
        ))}
        <UpdateToast update={update} asked={updateAsked} onAnswered={onUpdateAnswered} />
        <TextureToast />
      </div>
      {log && <CrashLog instance={log} onClose={closeLog} />}
    </>
  )
}

// without devuelve la misma lista si no estaba, para no dibujar de nuevo
function without(list: Notice[], id: string): Notice[] {
  return list.some((notice) => notice.id === id) ? list.filter((notice) => notice.id !== id) : list
}

function looking(page: string): boolean {
  if (document.hidden) return false
  const [path, query] = page.split('?')
  return location.pathname === path && (query === undefined || location.search === `?${query}`)
}

function Toast({ notice, onClose, children }: { notice: Notice; onClose: (id: string) => void; children: ReactNode }) {
  const { t } = useTranslation()
  const { id, bad = false } = notice

  useEffect(() => {
    if (bad) return
    let timer = 0
    const count = () => {
      if (document.hidden || timer) return
      timer = window.setTimeout(() => onClose(id), showMs)
    }
    count()
    document.addEventListener('visibilitychange', count)
    return () => {
      clearTimeout(timer)
      document.removeEventListener('visibilitychange', count)
    }
  }, [notice, id, bad, onClose])

  const burning = notice.kind === 'crashed'
  return (
    <aside className={`panel toast ${bad ? 'toast-bad' : ''} ${burning ? 'burning' : ''}`} role={bad ? 'alert' : 'status'}>
      {burning && <Flames />}
      <div className="grass-edge" />
      <div className="toast-body">
        <div className="toast-head">
          <strong className="shadow" style={{ color: bad ? 'var(--red)' : 'var(--green)', overflowWrap: 'anywhere' }}>
            {notice.title}
          </strong>
          <button type="button" className="toast-close" aria-label={t('common.close')} title={t('common.close')} onClick={() => onClose(id)}>
            <PixelIcon name="close" />
          </button>
        </div>
        {notice.text && <span className="small toast-text">{notice.text}</span>}
        <div className="toast-actions">{children}</div>
      </div>
    </aside>
  )
}
