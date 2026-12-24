import { useCallback, useEffect, useRef, useState } from 'react'
import { api, type Job, type UpdateInfo } from '../api'
import { useStream } from '../stream'

const updateJob = 'tool:update'
const checkEveryMs = 60 * 60 * 1000
const pollMs = 2000
// en sessionStorage: despues de recargar, esta pestaña dice como salio
const waitingKey = 'msm.updating'

export interface UpdateState {
  info: UpdateInfo | null
  job: Job | null
  // el panel se cerro o se esta por cerrar para abrir la version nueva
  restarting: boolean
  // como salio, recien recargada la pagina
  result: 'done' | 'failed' | null
  error: unknown
  start: () => Promise<void>
  dismiss: () => void
}

export function useUpdate(admin: boolean): UpdateState {
  const [info, setInfo] = useState<UpdateInfo | null>(null)
  const [job, setJob] = useState<Job | null>(null)
  const [result, setResult] = useState<'done' | 'failed' | null>(null)
  const [error, setError] = useState<unknown>(null)
  const boot = useRef('')
  // cuando termina, lo que queda es que el panel se cierre
  const restarting = job !== null && (job.state === 'succeeded' || job.progress?.step === 'restarting')

  useEffect(() => {
    if (!admin) return
    const check = () =>
      void api.updateInfo().then(
        (found) => {
          boot.current ||= found.boot
          setInfo(found)
          if (found.job) setJob((known) => known ?? found.job ?? null)
          if (sessionStorage.getItem(waitingKey) && !found.job) {
            sessionStorage.removeItem(waitingKey)
            if (found.result) setResult(found.result.failed ? 'failed' : 'done')
          }
        },
        () => undefined,
      )
    check()
    const timer = setInterval(check, checkEveryMs)
    return () => clearInterval(timer)
  }, [admin])

  useStream(undefined, {
    onJob: (update) => {
      if (update.instance === updateJob) setJob(update)
    },
  })

  // se pregunta hasta que conteste otro arranque: un proxy puede responder con un
  // error mientras tanto, y el stream no volveria a conectar
  useEffect(() => {
    if (!restarting) return
    sessionStorage.setItem(waitingKey, '1')
    const timer = setInterval(() => {
      api.updateInfo().then(
        (found) => {
          if (found.boot !== boot.current) location.reload()
        },
        () => undefined,
      )
    }, pollMs)
    return () => clearInterval(timer)
  }, [restarting])

  async function start() {
    if (!info?.latest) return
    setError(null)
    setJob(null)
    try {
      const started = await api.startUpdate(info.latest)
      // el stream pudo avisar antes que esta respuesta
      setJob((known) => (known?.id === started.id ? known : started))
    } catch (err) {
      setError(err)
    }
  }

  return { info, job, restarting, result, error, start, dismiss: useCallback(() => {
      setResult(null)
      setError(null)
      setJob((known) => (known?.state === 'failed' ? null : known))
    }, []) }
}
