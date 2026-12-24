import { useEffect, useRef, useState } from 'react'
import { type AddonKind, api, type Instance, type Job, type PluginOrigin } from '../api'

const jobEveryMs = 700

export interface PluginTarget extends PluginOrigin {
  // Modrinth tiene de los dos
  kind: AddonKind
  title: string
  // su pagina, si se sabe
  url?: string
}

// usePluginInstall instala un plugin o mod y sigue la descarga hasta que termina.
// onDone se llama cuando quedo instalado
export function usePluginInstall(instance: Instance, onDone: (target: PluginTarget) => void) {
  const [job, setJob] = useState<Job | null>(null)
  const [target, setTarget] = useState<PluginTarget | null>(null)
  const [error, setError] = useState<unknown>(null)
  const running = job?.state === 'running'
  const jobID = job?.id

  // en una ref: si cambiara en cada dibujo, la consulta se reiniciaria sin llegar
  // a hacerse
  const done = useRef(onDone)
  useEffect(() => {
    done.current = onDone
  })

  useEffect(() => {
    if (!running || !jobID || !target) return
    const check = (update: Job) => {
      setJob(update)
      if (update.state === 'succeeded') done.current(target)
    }
    const timer = setInterval(() => void api.job(jobID).then(check, setError), jobEveryMs)
    return () => clearInterval(timer)
  }, [running, jobID, target])

  async function install(plugin: PluginTarget, version?: string) {
    setError(null)
    setJob(null)
    setTarget(plugin)
    try {
      setJob(await api.installAddon(instance.name, plugin.kind, plugin.source, plugin.id, version))
    } catch (failure) {
      setError(failure)
    }
  }

  return { job, target, error, running, install }
}
