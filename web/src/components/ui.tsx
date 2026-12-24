import { type ReactNode, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { ApiError } from '../api'
import { type LanguagePreference, languagePreference, languages, setLanguagePreference, systemLanguage } from '../i18n'

const statusLook: Record<string, { color: string; lamp: string }> = {
  running: { color: 'var(--green)', lamp: '#ffd36a' },
  starting: { color: 'var(--yellow)', lamp: '#d98a2b' },
  restarting: { color: 'var(--yellow)', lamp: '#d98a2b' },
  stopping: { color: 'var(--gold)', lamp: '#d98a2b' },
  installing: { color: 'var(--aqua)', lamp: '#3f8fa8' },
  restoring: { color: 'var(--aqua)', lamp: '#3f8fa8' },
  crashed: { color: 'var(--red)', lamp: '#7a1f1f' },
  stopped: { color: 'var(--muted)', lamp: '#4a2e1f' },
  notInstalled: { color: 'var(--muted)', lamp: '#2a2a2a' },
  lockedCli: { color: 'var(--magenta)', lamp: '#8a3a8a' },
  lockedPanel: { color: 'var(--magenta)', lamp: '#8a3a8a' },
}

export function StatusBadge({ state }: { state: string }) {
  const { t } = useTranslation()
  const look = statusLook[state] ?? statusLook.stopped
  return (
    <span className="status" style={{ color: look.color }}>
      <span className="lamp" style={{ background: look.lamp }} aria-hidden="true" />
      {t(`status.${state}`)}
    </span>
  )
}

// el mismo color que su estado, donde el texto no entra
export function StateLamp({ state }: { state: string }) {
  const { t } = useTranslation()
  const look = statusLook[state] ?? statusLook.stopped
  return <span className="lamp" style={{ background: look.lamp }} role="img" aria-label={t(`status.${state}`)} title={t(`status.${state}`)} />
}

export function ErrorAlert({ error }: { error: unknown }) {
  const { t } = useTranslation()
  if (!error) return null
  let message = String(error)
  if (error instanceof ApiError) {
    message = error.code === 'network' ? t('error.network') : error.message
  }
  return (
    <div className="alert alert-error" role="alert">
      {message}
    </div>
  )
}

// lista desplegable y no botones, para que quepa igual con mas idiomas
export function LanguageSwitch({ id, className = 'field lang-switch' }: { id?: string; className?: string }) {
  const { t } = useTranslation()
  const [preference, setPreference] = useState<LanguagePreference>(languagePreference)
  return (
    <select
      id={id}
      className={className}
      aria-label={id ? undefined : t('language.label')}
      value={preference}
      onChange={(event) => {
        const value = event.target.value as LanguagePreference
        setLanguagePreference(value)
        setPreference(value)
      }}
    >
      <option value="system">{t('language.system', { language: t(`language.${systemLanguage()}`) })}</option>
      {languages.map((language) => (
        <option key={language} value={language}>
          {t(`language.${language}`)}
        </option>
      ))}
    </select>
  )
}

export function Modal({
  title,
  wide = false,
  actions,
  onClose,
  children,
}: {
  title: string
  wide?: boolean
  actions?: ReactNode
  onClose: () => void
  children: ReactNode
}) {
  const dialog = useRef<HTMLDivElement>(null)

  useEffect(() => {
    const previous = document.activeElement as HTMLElement | null
    const first = dialog.current?.querySelector<HTMLElement>('input, select') ?? dialog.current?.querySelector<HTMLElement>('button')
    first?.focus()
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') onClose()
    }
    dialog.current?.addEventListener('keydown', onKey)
    const node = dialog.current
    return () => {
      node?.removeEventListener('keydown', onKey)
      previous?.focus()
    }
  }, [onClose])

  return (
    <div className="modal-backdrop" onMouseDown={(event) => event.target === event.currentTarget && onClose()}>
      <div ref={dialog} className={wide ? 'modal modal-wide panel' : 'modal panel'} role="dialog" aria-modal="true" aria-labelledby="modal-title">
        <div className="grass-edge" />
        <div className="section">
          <div className="modal-head">
            <h2 id="modal-title">{title}</h2>
            {actions}
          </div>
          {children}
        </div>
      </div>
    </div>
  )
}

const avatarColors = ['#55ff55', '#55ffff', '#ffff55', '#ff55ff', '#ffaa00', '#5555ff', '#ff5555']

function avatarColor(name: string): string {
  let hash = 0
  for (const char of name) hash = (hash * 31 + char.charCodeAt(0)) >>> 0
  return avatarColors[hash % avatarColors.length]
}

// Floodgate le pone un prefijo a los de Bedrock, que no cuenta como inicial
export function PlayerAvatar({ name, size = 24 }: { name: string; size?: number }) {
  const initial = name.replace(/^[.*]/, '').charAt(0).toUpperCase()
  return (
    <span
      aria-hidden="true"
      style={{ width: size, height: size, flex: 'none', border: '2px solid #000', background: avatarColor(name), display: 'inline-flex', alignItems: 'center', justifyContent: 'center', color: '#000', fontWeight: 700, fontSize: size / 2 }}
    >
      {initial}
    </span>
  )
}
