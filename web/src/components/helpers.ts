import { useEffect, useState } from 'react'
import type { Instance, State } from '../api'

export function displayState(instance: Instance): State | 'installing' | 'restoring' | 'notInstalled' | 'lockedCli' | 'lockedPanel' {
  if (instance.job?.state === 'running' && !instance.job.kind.startsWith('backup')) return instance.job.kind === 'restore' ? 'restoring' : 'installing'
  if (instance.lockedBy && !isActive(instance.status.state)) return instance.lockedBy === 'cli' ? 'lockedCli' : 'lockedPanel'
  if (!instance.installed && instance.status.state === 'stopped') return 'notInstalled'
  return instance.status.state
}

// Arclight corre sobre otro loader, que va al principio de su version:
// "neoforge-1.0.1-8ec9529"
export function loaderName(instance: Instance): string {
  const loader = instance.loaderType ?? ''
  const base = loader === 'arclight' ? instance.loaderVersion?.split('-')[0] : ''
  return base ? `${loader} · ${base}` : loader
}

export function setupDone(instance: Instance): boolean {
  return instance.installed && instance.propertiesReady && instance.eulaAccepted
}

export function isActive(state: State): boolean {
  return state === 'starting' || state === 'running' || state === 'stopping' || state === 'restarting'
}

export function uptime(startedAt: string | undefined, now: number): string {
  if (!startedAt) return '—'
  return duration(Math.max(0, Math.floor((now - Date.parse(startedAt)) / 1000)))
}

export function duration(seconds: number): string {
  const hours = Math.floor(seconds / 3600)
  const minutes = Math.floor((seconds % 3600) / 60)
  if (hours > 0) return `${hours} h ${minutes} min`
  if (minutes > 0) return `${minutes} min`
  return `${seconds} s`
}

export function tunnelAddress(instance: Instance, t: (key: string) => string): string {
  if (instance.tunnel === 'none') return t('tunnel.lan')
  if (instance.domainReady && instance.domain) return instance.domain
  if (instance.status.tunnel.address) return instance.status.tunnel.address
  if (instance.tunnel === 'playit' && instance.tunnelAddress) return instance.tunnelAddress
  if (instance.tunnel === 'playit' && instance.status.tunnel.provider === 'playit') return t('tunnel.playitAddress')
  return t('tunnel.inactive')
}

// si tunnelAddress es una direccion de verdad, y no un aviso
export function hasAddress(instance: Instance): boolean {
  return Boolean(instance.status.tunnel.address) || instance.domainReady || (instance.tunnel === 'playit' && Boolean(instance.tunnelAddress))
}

export function useNow(every = 1000): number {
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), every)
    return () => clearInterval(timer)
  }, [every, setNow])
  return now
}

export function formatBytes(bytes: number, language: string): string {
  const mb = bytes / (1024 * 1024)
  const format = (value: number, digits: number) =>
    new Intl.NumberFormat(language, { maximumFractionDigits: digits, minimumFractionDigits: digits }).format(value)
  if (bytes < 1024) return `${format(bytes, 0)} B`
  if (mb < 1) return `${format(bytes / 1024, 0)} KB`
  if (mb >= 1024) return `${format(mb / 1024, 1)} GB`
  if (mb >= 10) return `${format(mb, 0)} MB`
  return `${format(mb, 1)} MB`
}
