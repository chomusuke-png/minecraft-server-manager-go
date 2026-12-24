import { integrations } from './integrations'

// los avisos de la esquina que se pueden apagar, con el texto que tienen en
// Ajustes. los de una integracion usan su ID. la eleccion se guarda en el
// navegador, igual que el tema
export const noticeKinds: { kind: string; label: string }[] = [
  ...['started', 'crashed', 'install', 'backup', 'tasks'].map((kind) => ({ kind, label: `notices.kind.${kind}` })),
  ...Object.entries(integrations).flatMap(([id, item]) => (item?.notice ? [{ kind: id, label: `${id}.notice.setting` }] : [])),
  { kind: 'disk', label: 'notices.kind.disk' },
]

const storageKey = 'msm.noticesOff'

function turnedOff(): string[] {
  try {
    const saved: unknown = JSON.parse(localStorage.getItem(storageKey) ?? '[]')
    return Array.isArray(saved) ? saved : []
  } catch {
    return []
  }
}

export function noticeOn(kind: string): boolean {
  return !turnedOff().includes(kind)
}

export function setNoticeOn(kind: string, on: boolean) {
  const others = turnedOff().filter((item) => item !== kind)
  localStorage.setItem(storageKey, JSON.stringify(on ? others : [...others, kind]))
}
