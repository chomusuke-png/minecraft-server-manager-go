// los avisos de la esquina que se pueden apagar. la eleccion se guarda en el
// navegador, igual que el tema
export const noticeKinds = ['started', 'crashed', 'install', 'backup', 'tasks', 'chunky', 'spark', 'disk'] as const
export type NoticeKind = (typeof noticeKinds)[number]

const storageKey = 'msm.noticesOff'

function turnedOff(): string[] {
  try {
    const saved: unknown = JSON.parse(localStorage.getItem(storageKey) ?? '[]')
    return Array.isArray(saved) ? saved : []
  } catch {
    return []
  }
}

export function noticeOn(kind: NoticeKind): boolean {
  return !turnedOff().includes(kind)
}

export function setNoticeOn(kind: NoticeKind, on: boolean) {
  const others = turnedOff().filter((item) => item !== kind)
  localStorage.setItem(storageKey, JSON.stringify(on ? others : [...others, kind]))
}
