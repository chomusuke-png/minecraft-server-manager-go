import { useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api } from '../../api'
import { ErrorAlert } from '../../components/ui'
import type { IntegrationTabProps } from '../types'
import { type BlueMapPage, integrationID, mapName } from './types'
import './style.css'

const refreshMs = 5000

// BlueMapTab muestra el mapa, que sirve BlueMap. va en un marco aislado: no puede
// tocar el panel ni usar la sesion
export function BlueMapTab({ instance, onManage }: IntegrationTabProps) {
  const { t, i18n } = useTranslation()
  const [page, setPage] = useState<BlueMapPage | null>(null)
  const [url, setURL] = useState('')
  const [error, setError] = useState<unknown>(null)
  const { name } = instance
  const { state } = instance.status

  const load = useCallback(
    () =>
      api.integrationTab<BlueMapPage>(name, integrationID).then((found) => {
        setPage(found)
        setError(null)
      }, setError),
    [name],
  )
  useEffect(() => {
    void load()
    const timer = setInterval(() => void load(), refreshMs)
    return () => clearInterval(timer)
  }, [load, state])

  // se pide de nuevo si se apago y volvio
  const ready = page?.phase === 'ready'
  useEffect(() => {
    if (!ready) return
    let active = true
    api.openIntegrationTab(name, integrationID).then((found) => active && setURL(found.url), setError)
    return () => {
      active = false
    }
  }, [name, ready])

  const manage = onManage && (
    <button type="button" className="btn btn-small" onClick={onManage}>
      {t(page?.phase === 'setup' ? 'bluemap.setup' : 'bluemap.manage')}
    </button>
  )

  if (!page) return error ? <ErrorAlert error={error} /> : <p className="shadow">{t('common.loading')}</p>
  if (!ready) {
    return (
      <div className="panel section">
        <ErrorAlert error={error} />
        <p role="status" style={{ margin: 0 }}>{t(`bluemap.phase.${page.phase}`)}</p>
        {page.phase === 'setup' && !onManage && <p className="muted" style={{ margin: 0 }}>{t('bluemap.askAdmin')}</p>}
        {manage && page.phase !== 'new' && <div>{manage}</div>}
      </div>
    )
  }

  return (
    <section className="panel bluemap-tab">
      <ErrorAlert error={error} />
      {url && <iframe className="bluemap-frame" src={url} title={t('bluemap.frame', { name })} sandbox="allow-scripts" referrerPolicy="no-referrer" />}
      <div className="win-row bluemap-foot">
        <span className="win-name muted small">
          {page.drawing
            ? t('bluemap.drawingNow', { map: mapName(page.drawing, t), percent: Math.round(page.drawing.percent).toLocaleString(i18n.language) })
            : t('bluemap.live')}
        </span>
        {manage}
        {url && (
          <a className="btn btn-small" href={url} target="_blank" rel="noreferrer">
            {t('bluemap.newTab')}
          </a>
        )}
      </div>
    </section>
  )
}
