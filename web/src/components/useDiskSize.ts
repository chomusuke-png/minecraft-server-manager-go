import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api, type Instance } from '../api'
import { can } from '../session'
import { formatBytes } from './helpers'

// useDiskSizes es lo que ocupa toda la carpeta de cada instancia, en bytes. el
// panel la mide a lo sumo una vez por minuto, asi que no hace falta pedirla mas
// seguido. falta la que todavia no se midio
export function useDiskSizes(instances: Instance[]): Record<string, number> {
  const [sizes, setSizes] = useState<Record<string, number>>({})
  // en un texto, para no pedirlas de nuevo con cada cambio de estado. los
  // nombres de instancia no llevan barras
  const wanted = instances
    .filter((instance) => can(instance, 'stats.view') && instance.job?.state !== 'running')
    .map((instance) => instance.name)
    .join('/')

  useEffect(() => {
    if (!wanted) return
    let current = true
    const load = () => {
      for (const name of wanted.split('/')) {
        api.size(name).then(
          (size) => current && setSizes((known) => ({ ...known, [name]: size.bytes })),
          () => undefined,
        )
      }
    }
    load()
    const timer = setInterval(load, 60000)
    return () => {
      current = false
      clearInterval(timer)
    }
  }, [wanted])

  return sizes
}

// useDiskSize es lo mismo para una sola, ya como texto
export function useDiskSize(instance: Instance): string {
  const { i18n } = useTranslation()
  const bytes = useDiskSizes([instance])[instance.name]
  return bytes === undefined ? '…' : formatBytes(bytes, i18n.language)
}
