import { type ReactNode, useEffect, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { ApiError } from '../api'
import { languages } from '../i18n'

// statusLook es como se ve cada estado: el color del texto y el de la lampara
const statusLook: Record<string, { color: string; lamp: string }> = {
  running: { color: 'var(--green)', lamp: '#ffd36a' },
  starting: { color: 'var(--yellow)', lamp: '#d98a2b' },
  restarting: { color: 'var(--yellow)', lamp: '#d98a2b' },
  stopping: { color: 'var(--gold)', lamp: '#d98a2b' },
  installing: { color: 'var(--aqua)', lamp: '#3f8fa8' },
  crashed: { color: 'var(--red)', lamp: '#7a1f1f' },
  stopped: { color: 'var(--muted)', lamp: '#4a2e1f' },
  notInstalled: { color: 'var(--muted)', lamp: '#2a2a2a' },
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

export function LanguageSwitch() {
  const { t, i18n } = useTranslation()
  return (
    <div className="lang-switch" role="group" aria-label={t('language.label')}>
      {languages.map((language) => (
        <button
          key={language}
          type="button"
          className="btn btn-small"
          aria-pressed={i18n.language === language}
          style={i18n.language === language ? { color: 'var(--yellow)' } : undefined}
          onClick={() => void i18n.changeLanguage(language)}
        >
          {t(`language.${language}`)}
        </button>
      ))}
    </div>
  )
}

export function Modal({ title, onClose, children }: { title: string; onClose: () => void; children: ReactNode }) {
  const dialog = useRef<HTMLDivElement>(null)

  useEffect(() => {
    const previous = document.activeElement as HTMLElement | null
    dialog.current?.querySelector<HTMLElement>('input, select, button')?.focus()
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
      <div ref={dialog} className="modal panel" role="dialog" aria-modal="true" aria-labelledby="modal-title">
        <div className="grass-edge" />
        <div className="section">
          <h2 id="modal-title">{title}</h2>
          {children}
        </div>
      </div>
    </div>
  )
}
