import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api, type Session } from '../api'
import { deviceName } from './device'
import { ErrorAlert } from './ui'

export function Sessions({ sessions, onChanged }: { sessions: Session[]; onChanged: () => Promise<void> }) {
  const { t, i18n } = useTranslation()
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)
  const date = new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium', timeStyle: 'short' })

  async function close(action: () => Promise<void>) {
    setBusy(true)
    setError(null)
    try {
      await action()
    } catch (err) {
      setError(err)
    }
    await onChanged()
    setBusy(false)
  }

  return (
    <section className="panel">
      <div className="grass-edge" />
      <div className="section">
        <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', justifyContent: 'space-between', gap: 12 }}>
          <h2>{t('sessions.title')}</h2>
          {sessions.length > 1 && (
            <button type="button" className="btn btn-red btn-small" disabled={busy} onClick={() => window.confirm(t('sessions.confirmOthers')) && void close(api.closeOtherSessions)}>
              {t('sessions.closeOthers')}
            </button>
          )}
        </div>
        <p className="muted" style={{ margin: 0 }}>
          {t('sessions.intro')}
        </p>
        <ErrorAlert error={error} />
        <div className="file-list">
          {sessions.map((session) => {
            const name = session.device ? deviceName(session.device) : t('sessions.unknown')
            return (
              <div key={session.id} className="slot backup-row">
                <div className="backup-info">
                  <span>
                    {name}
                    {session.current && <span className="world-active">{t('sessions.current')}</span>}
                  </span>
                  <span className="muted small">
                    {[
                      session.ip,
                      session.opened && t('sessions.opened', { date: date.format(new Date(session.opened)) }),
                      !session.current && session.seen && t('sessions.seen', { date: date.format(new Date(session.seen)) }),
                    ]
                      .filter(Boolean)
                      .join(' · ')}
                  </span>
                </div>
                {!session.current && (
                  <button type="button" className="btn btn-small" disabled={busy} aria-label={t('sessions.closeName', { name })} onClick={() => void close(() => api.closeSession(session.id))}>
                    {t('sessions.close')}
                  </button>
                )}
              </div>
            )
          })}
        </div>
      </div>
    </section>
  )
}
