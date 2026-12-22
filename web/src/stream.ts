import { useEffect, useLayoutEffect, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { checkSession, type Job, type Line, type ServerEvent, type Status, streamURL } from './api'

export interface StreamHandlers {
  onLine?: (instance: string, line: Line) => void
  onEvent?: (event: ServerEvent, status: Status) => void
  onJob?: (job: Job) => void
  // el estado de los servidores que corren, cada pocos segundos: jugadores y consumo
  onStatus?: (status: Status) => void
  // se llama cada vez que se reconecta, para recuperar lo que se perdio
  onReconnect?: () => void
}

// useStream escucha /api/stream mientras el componente este montado. el
// navegador reconecta solo si se corta la conexion
export function useStream(instance: string | undefined, handlers: StreamHandlers) {
  const { i18n } = useTranslation()
  const current = useRef(handlers)
  // los handlers cambian en cada render: se guardan sin reconectar el stream
  useLayoutEffect(() => {
    current.current = handlers
  })

  useEffect(() => {
    const source = new EventSource(streamURL(instance))
    let opened = false

    source.onopen = () => {
      if (opened) current.current.onReconnect?.()
      opened = true
    }
    source.onerror = () => {
      // cerrado del todo es que el panel respondio con un error, no que se corto
      if (source.readyState === EventSource.CLOSED) checkSession()
    }
    source.addEventListener('line', (message) => {
      const data = JSON.parse((message as MessageEvent).data)
      current.current.onLine?.(data.instance, { seq: data.seq, time: data.time, text: data.text })
    })
    source.addEventListener('event', (message) => {
      const data = JSON.parse((message as MessageEvent).data)
      current.current.onEvent?.(data.event, data.status)
    })
    source.addEventListener('status', (message) => {
      current.current.onStatus?.(JSON.parse((message as MessageEvent).data))
    })
    source.addEventListener('job', (message) => {
      current.current.onJob?.(JSON.parse((message as MessageEvent).data))
    })

    return () => source.close()
    // el idioma va en la URL: al cambiarlo se reconecta para recibir los
    // mensajes traducidos
  }, [instance, i18n.language])
}
