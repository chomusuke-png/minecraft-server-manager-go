import { type ReactNode, useCallback, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useLocation } from 'react-router-dom'
import { api, type Alert, type Job, type ServerEvent, type State, type Status } from '../api'
import { worldName } from '../integrations/chunky/worldName'
import { type NoticeKind, noticeOn } from '../notices'
import { useSession } from '../session'
import { useStream } from '../stream'
import { CrashLog } from './CrashNotice'
import { Flames } from './Flames'
import { duration, formatBytes } from './helpers'
import { PixelIcon } from './PixelIcon'
import { TextureToast } from './TextureToast'

interface Notice {
  // uno nuevo con el mismo id reemplaza al anterior
  id: string
  kind: NoticeKind
  title: string
  text?: string
  // un problema se queda hasta que lo cierren; lo demas se va solo
  bad?: boolean
  // donde se ve de que habla
  page?: string
  // de que instancia se puede ver el registro
  log?: string
}

const showMs = 8000
const maxShown = 3
const diskEveryMs = 60000
// que ya se cerro el aviso de poco disco, hasta que vuelva a haber
const diskClosedKey = 'msm.diskNotice'

const instancePage = (name: string) => `/instances/${encodeURIComponent(name)}`

// Notices son los avisos de la esquina: algo que se estaba esperando termino, o
// algo necesita atencion. salen en cualquier pagina, y si el panel esta en otra
// pestana tambien cambia su titulo
export function Notices() {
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
      // se volvio a intentar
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
    // de las programadas solo se avisa si fallan: pueden ser varias por dia
    if (job.kind === 'backup' || job.kind === 'restore' || (job.kind === 'backup-auto' && failed)) {
      const what = job.kind === 'restore' ? 'restore' : 'backup'
      const tab = `${page}?tab=backups`
      if (looking(tab)) return
      add({ id: `job:${name}`, kind: 'backup', title: t(`notice.${what}${failed ? 'Failed' : ''}`, { name }), text, bad: failed, page: tab })
    }
  }

  function followAlert({ instance, code, params }: Alert) {
    if (code === 'task.failed') {
      const page = `${instancePage(instance)}?tab=tasks`
      if (looking(page)) return
      add({ id: `task:${instance}`, kind: 'tasks', title: t('notice.taskFailed', { name: instance, task: t(`tasks.action.${String(params.action)}`) }), text: String(params.error), bad: true, page })
      return
    }
    if (code === 'spark.done') {
      add({ id: `spark:${instance}`, kind: 'spark', title: t('notice.spark', { name: instance }), text: t('notice.sparkText'), page: instancePage(instance) })
      return
    }
    if (code !== 'chunky.done') return
    const world = String(params.world)
    add({
      id: `chunky:${instance}:${world}`,
      kind: 'chunky',
      title: t('notice.chunky', { name: instance }),
      text: t('notice.chunkyWorld', { world: worldName(world, params.main === true, t) }),
      page: `${instancePage(instance)}?tab=addons`,
    })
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

// looking es si esa pagina esta a la vista. con ?tab= tiene que ser esa pestana
function looking(page: string): boolean {
  if (document.hidden) return false
  const [path, query] = page.split('?')
  return location.pathname === path && (query === undefined || location.search === `?${query}`)
}

function Toast({ notice, onClose, children }: { notice: Notice; onClose: (id: string) => void; children: ReactNode }) {
  const { t } = useTranslation()
  const { id, bad = false } = notice

  // la cuenta empieza cuando se puede ver, y otra vez si cambio lo que dice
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
