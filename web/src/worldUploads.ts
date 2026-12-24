import { useSyncExternalStore } from 'react'
import { ApiError, api } from './api'

export interface WorldUpload {
  file?: { name: string; sent: number; total: number; cancel: () => void }
  error?: unknown
}

// un mundo tarda en subir: va aparte de la pestaña para que siga, y se vea su
// avance, aunque se pase a otra parte del panel
const uploads = new Map<string, WorldUpload>()
const listeners = new Set<() => void>()
const none: WorldUpload = {}

const warn = (event: BeforeUnloadEvent) => event.preventDefault()

function set(instance: string, upload: WorldUpload) {
  uploads.set(instance, upload)
  if ([...uploads.values()].some((each) => each.file)) window.addEventListener('beforeunload', warn)
  else window.removeEventListener('beforeunload', warn)
  for (const listener of [...listeners]) listener()
}

export function uploadWorld(instance: string, file: File) {
  if (uploads.get(instance)?.file) return
  const cancelled = new AbortController()
  const progress = (sent: number) => set(instance, { file: { name: file.name, sent, total: file.size, cancel: () => cancelled.abort() } })
  progress(0)
  api.uploadWorld(instance, file, progress, cancelled.signal).then(
    () => set(instance, {}),
    (error: unknown) => set(instance, error instanceof ApiError && error.code === 'cancelled' ? {} : { error }),
  )
}

export function clearUploadError(instance: string) {
  if (uploads.get(instance)?.error) set(instance, {})
}

function subscribe(listener: () => void) {
  listeners.add(listener)
  return () => listeners.delete(listener)
}

export function useWorldUpload(instance: string): WorldUpload {
  return useSyncExternalStore(subscribe, () => uploads.get(instance) ?? none)
}
