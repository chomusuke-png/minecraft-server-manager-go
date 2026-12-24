import { useCallback, useState } from 'react'
import { api, type Instance } from '../api'
import { useStream } from '../stream'

export function useServers() {
  const [servers, setServers] = useState<Instance[] | null>(null)
  const [error, setError] = useState<unknown>(null)

  const load = useCallback(async () => {
    try {
      setServers(await api.instances())
      setError(null)
    } catch (err) {
      setError(err)
    }
  }, [])

  useStream(undefined, {
    onEvent: (event, status) => {
      setServers((current) => current?.map((item) => (item.name === event.instance ? { ...item, status } : item)) ?? current)
    },
    // al terminar una tarea cambia si esta instalada, la version, el java...
    onJob: (job) => {
      if (job.state === 'running') {
        setServers((current) => current?.map((item) => (item.name === job.instance ? { ...item, job } : item)) ?? current)
      } else {
        void load()
      }
    },
    onStatus: (status) => {
      setServers((current) => current?.map((item) => (item.name === status.name ? { ...item, status } : item)) ?? current)
    },
    onReconnect: () => void load(),
  })

  return { servers, error, load }
}
