import { useEffect, useState } from 'react'
import type { Instance, State } from '../api'

// displayState junta el estado del servidor con lo que le falta a la instancia
export function displayState(instance: Instance): State | 'installing' | 'notInstalled' {
  if (instance.job?.state === 'running') return 'installing'
  if (!instance.installed && instance.status.state === 'stopped') return 'notInstalled'
  return instance.status.state
}

export function isActive(state: State): boolean {
  return state === 'starting' || state === 'running' || state === 'stopping' || state === 'restarting'
}

// uptime da el tiempo encendido de forma corta: "3 h 12 min", "26 min", "40 s"
export function uptime(startedAt: string | undefined, now: number): string {
  if (!startedAt) return '—'
  const seconds = Math.max(0, Math.floor((now - Date.parse(startedAt)) / 1000))
  const hours = Math.floor(seconds / 3600)
  const minutes = Math.floor((seconds % 3600) / 60)
  if (hours > 0) return `${hours} h ${minutes} min`
  if (minutes > 0) return `${minutes} min`
  return `${seconds} s`
}

export function tunnelAddress(instance: Instance, t: (key: string) => string): string {
  if (instance.tunnel === 'none') return t('tunnel.lan')
  if (instance.status.tunnel.address) return instance.status.tunnel.address
  if (instance.tunnel === 'playit' && instance.status.tunnel.provider === 'playit') return t('tunnel.playitAddress')
  return t('tunnel.inactive')
}

// useNow refresca cada tantos milisegundos, para los relojes en pantalla
export function useNow(every = 1000): number {
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), every)
    return () => clearInterval(timer)
  }, [every, setNow])
  return now
}
