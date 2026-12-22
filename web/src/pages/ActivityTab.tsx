import { useTranslation } from 'react-i18next'
import type { ServerEvent } from '../api'

// ActivityTab es lo que fue pasando en la instancia, de lo mas nuevo a lo mas
// viejo. el panel guarda los ultimos 200 mientras esta abierto
export function ActivityTab({ events }: { events: ServerEvent[] }) {
  const { t, i18n } = useTranslation()
  const dateTime = new Intl.DateTimeFormat(i18n.language, { dateStyle: 'short', timeStyle: 'medium' })

  return (
    <section className="panel">
      <div className="grass-edge" />
      <div className="section">
        <h2>{t('detail.tab.activity')}</h2>
        <p className="muted small" style={{ margin: 0 }}>
          {t('activity.hint')}
        </p>
        {events.length === 0 && <p className="muted" style={{ margin: 0 }}>{t('activity.empty')}</p>}
        {events.length > 0 && (
          <div className="file-list">
            {events.toReversed().map((event, index) => (
              <div key={events.length - index} className="slot activity-row">
                <time className="muted small" dateTime={event.time}>
                  {dateTime.format(new Date(event.time))}
                </time>
                <span>{event.message}</span>
              </div>
            ))}
          </div>
        )}
      </div>
    </section>
  )
}
