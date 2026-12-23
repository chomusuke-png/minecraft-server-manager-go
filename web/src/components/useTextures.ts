import { useCallback, useEffect, useState } from 'react'
import { api, type Job, type Textures } from '../api'
import { applyBackdrop } from '../backdrop'
import { useStream } from '../stream'

const textureJob = 'tool:textures'

// useTextures dice si estan las texturas de Minecraft para el fondo, y las
// descarga. si la descarga empezo en otra parte del panel tambien se entera
export function useTextures() {
  const [textures, setTextures] = useState<Textures | null>(null)
  const [job, setJob] = useState<Job | null>(null)
  const [error, setError] = useState<unknown>(null)

  const load = useCallback(() => api.textures().then(setTextures, setError), [])
  useEffect(() => {
    void load()
  }, [load])

  useStream(undefined, {
    onJob: (update) => {
      if (update.instance !== textureJob) return
      setJob(update)
      if (update.state !== 'succeeded') return
      applyBackdrop()
      void load()
    },
  })

  async function download() {
    setError(null)
    try {
      const started = await api.downloadTool('textures')
      // el stream pudo avisar antes que esta respuesta
      setJob((known) => (known?.id === started.id ? known : started))
    } catch (err) {
      setError(err)
    }
  }

  const progress = job?.progress
  return {
    textures,
    error,
    // por que fallo la descarga, si fallo
    failure: job?.state === 'failed' ? job.error?.message : undefined,
    running: job?.state === 'running',
    done: job?.state === 'succeeded',
    percent: progress && progress.total > 0 ? Math.floor((progress.read / progress.total) * 100) : null,
    download,
  }
}
