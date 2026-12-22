import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api, type Instance } from '../api'
import { can } from '../session'
import { formatBytes } from './helpers'

// useDiskSize es lo que ocupa toda la carpeta de la instancia, ya como texto. el
// panel la mide a lo sumo una vez por minuto, asi que no hace falta pedirla mas
// seguido
export function useDiskSize(instance: Instance): string {
  const { i18n } = useTranslation()
  const [bytes, setBytes] = useState<number | null>(null)
  const working = instance.job?.state === 'running'
  const allowed = can(instance, 'stats.view')

  useEffect(() => {
    if (working || !allowed) return
    let current = true
    const load = () =>
      api.size(instance.name).then(
        (size) => current && setBytes(size.bytes),
        () => undefined,
      )
    void load()
    const timer = setInterval(load, 60000)
    return () => {
      current = false
      clearInterval(timer)
    }
  }, [instance.name, working, allowed])

  return bytes === null ? '…' : formatBytes(bytes, i18n.language)
}
