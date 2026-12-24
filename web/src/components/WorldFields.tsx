import { useCallback } from 'react'
import { useTranslation } from 'react-i18next'
import { api, type PropertiesForm } from '../api'
import { PortField } from './PortField'

// WorldFields son los valores con que se genera el server.properties inicial
export function WorldFields({
  instance,
  form,
  worldTypes,
  onChange,
}: {
  // si ya se creo
  instance?: string
  form: PropertiesForm
  worldTypes: string[]
  onChange: (patch: Partial<PropertiesForm>) => void
}) {
  const { t } = useTranslation()
  const loadPort = useCallback((port?: number) => (instance ? api.port(instance, port) : api.newPort(port)), [instance])
  const difficultyValue = form.hardcore ? 'hardcore' : form.difficulty

  return (
    <>
      <div className="grid-2">
        <div className="form-row">
          <label htmlFor="motd">{t('properties.motd')}</label>
          <input id="motd" className="field" value={form.motd} onChange={(e) => onChange({ motd: e.target.value })} />
        </div>
        <div className="form-row">
          <label htmlFor="difficulty">{t('properties.difficulty')}</label>
          <select
            id="difficulty"
            className="field"
            value={difficultyValue}
            onChange={(e) =>
              e.target.value === 'hardcore' ? onChange({ difficulty: 'hard', hardcore: true }) : onChange({ difficulty: e.target.value, hardcore: false })
            }
          >
            {['peaceful', 'easy', 'normal', 'hard', 'hardcore'].map((value) => (
              <option key={value} value={value}>
                {t(`properties.difficulty.${value}`)}
              </option>
            ))}
          </select>
        </div>
        <div className="form-row">
          <label htmlFor="world-type">{t('properties.worldType')}</label>
          <select id="world-type" className="field" value={form.worldType} onChange={(e) => onChange({ worldType: e.target.value })}>
            {worldTypes.map((value) => (
              <option key={value} value={value}>
                {t(`properties.worldType.${value}`)}
              </option>
            ))}
          </select>
        </div>
        <div className="form-row">
          <label htmlFor="max-players">{t('properties.maxPlayers')}</label>
          <input
            id="max-players"
            type="number"
            min={1}
            className="field"
            value={form.maxPlayers}
            onChange={(e) => onChange({ maxPlayers: Number(e.target.value) })}
          />
        </div>
        <PortField id="port" label={t('properties.port')} value={String(form.port)} load={loadPort} onChange={(port) => onChange({ port: Number(port) })} />
        <div className="form-row">
          <label htmlFor="seed">{t('properties.seed')}</label>
          <input
            id="seed"
            className="field"
            value={form.seed ?? ''}
            placeholder={t('properties.seedPlaceholder')}
            onChange={(e) => onChange({ seed: e.target.value })}
          />
        </div>
      </div>
      <label className="check">
        <input type="checkbox" checked={form.onlineMode} onChange={(e) => onChange({ onlineMode: e.target.checked })} />
        {t('properties.onlineMode')}
      </label>
    </>
  )
}
