import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api, type Settings } from '../api'
import { ErrorAlert } from './ui'

export function IntegrationSettings({ settings, onSaved }: { settings: Settings; onSaved: (settings: Settings) => void }) {
  const { t } = useTranslation()
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<unknown>(null)

  async function toggle(id: string, enabled: boolean) {
    setError(null)
    setSaving(true)
    const disabled = settings.integrations.filter((item) => (item.id === id ? !enabled : !item.enabled)).map((item) => item.id)
    try {
      onSaved(await api.updateGlobalSettings({ disabledIntegrations: disabled }))
    } catch (err) {
      setError(err)
    }
    setSaving(false)
  }

  return (
    <section className="panel">
      <div className="grass-edge" />
      <div className="section">
        <h2>{t('integrations.title')}</h2>
        <p className="muted" style={{ margin: 0 }}>
          {t('integrations.intro')}
        </p>
        <ErrorAlert error={error} />
        <div className="file-list">
          {settings.integrations.map(({ id, enabled }) => (
            <label key={id} className="slot check integration-row">
              <input type="checkbox" checked={enabled} disabled={saving} onChange={(e) => void toggle(id, e.target.checked)} />
              <span className="connection-name">
                <strong>{t(`${id}.title`)}</strong>
                <span className="muted small">{t(`${id}.about`)}</span>
              </span>
            </label>
          ))}
        </div>
      </div>
    </section>
  )
}
