import { useEffect, useLayoutEffect, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { type Alert, checkSession, type Job, type Line, type ServerEvent, type Status, streamURL } from './api'

export interface StreamHandlers {
  onLine?: (instance: string, line: Line) => void
  onEvent?: (event: ServerEvent, status: Status) => void
  onJob?: (job: Job) => void
  onAlert?: (alert: Alert) => void
  onStatus?: (status: Status) => void
  onReconnect?: () => void
}

interface Listener {
  instance: string | undefined
  handlers: () => StreamHandlers
}

// todo el panel comparte una conexion: el navegador deja abrir pocas por sitio,
// contando las de las otras pestanas
const listeners = new Set<Listener>()
let source: EventSource | null = null
let openURL = ''

function tell(instance: string, notify: (handlers: StreamHandlers) => void) {
  for (const listener of [...listeners]) {
    if (listener.instance === undefined || listener.instance === instance) notify(listener.handlers())
  }
}

function connect() {
  // el idioma va en la URL: al cambiarlo se reconecta para recibir los mensajes
  // traducidos
  const url = streamURL()
  if (source && openURL === url && source.readyState !== EventSource.CLOSED) return
  source?.close()
  const opening = new EventSource(url)
  source = opening
  openURL = url
  let opened = false

  opening.onopen = () => {
    if (opened) for (const listener of [...listeners]) listener.handlers().onReconnect?.()
    opened = true
  }
  opening.onerror = () => {
    // cerrado del todo es que el panel respondio con un error, no que se corto
    if (opening.readyState === EventSource.CLOSED) checkSession()
  }
  const on = <T>(kind: string, receive: (data: T) => void) =>
    opening.addEventListener(kind, (message) => receive(JSON.parse((message as MessageEvent).data)))
  on<Line & { instance: string }>('line', ({ instance, seq, time, text }) => tell(instance, (handlers) => handlers.onLine?.(instance, { seq, time, text })))
  on<{ event: ServerEvent; status: Status }>('event', ({ event, status }) => tell(event.instance, (handlers) => handlers.onEvent?.(event, status)))
  on<Status>('status', (status) => tell(status.name, (handlers) => handlers.onStatus?.(status)))
  on<Job>('job', (job) => tell(job.instance, (handlers) => handlers.onJob?.(job)))
  on<Alert>('alert', (alert) => tell(alert.instance, (handlers) => handlers.onAlert?.(alert)))
}

export function useStream(instance: string | undefined, handlers: StreamHandlers) {
  const { i18n } = useTranslation()
  const current = useRef(handlers)
  // los handlers cambian en cada render: se guardan sin volver a suscribirse
  useLayoutEffect(() => {
    current.current = handlers
  })

  useEffect(() => {
    const listener: Listener = { instance, handlers: () => current.current }
    listeners.add(listener)
    connect()
    return () => {
      listeners.delete(listener)
      // al cambiar de pagina se va uno y llega otro enseguida
      setTimeout(() => {
        if (listeners.size > 0) return
        source?.close()
        source = null
      })
    }
  }, [instance, i18n.language])
}
