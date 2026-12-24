import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api, type Instance, type PluginVersion } from '../api'
import { isActive } from './helpers'
import { PluginStatus } from './PluginStatus'
import { ErrorAlert, Modal } from './ui'
import { type PluginTarget, usePluginInstall } from './usePluginInstall'

// sameVersion compara la que publica el sitio con la que declara el .jar, que a
// veces lleva la compilacion al final: 7.3.9 y 7.3.9+6959
const sameVersion = (published: string, installed = '') => {
  const name = published.replace(/^v(?=\d)/, '')
  const own = installed.replace(/^v(?=\d)/, '')
  return own === name || own.startsWith(`${name}+`)
}

// PluginVersions deja elegir que version de un plugin instalar, o cambiar la
// instalada por otra
export function PluginVersions({
  instance,
  plugin,
  current,
  onInstalled,
  onClose,
}: {
  instance: Instance
  plugin: PluginTarget
  // la instalada, si hay
  current?: string
  onInstalled: () => void
  onClose: () => void
}) {
  const { t, i18n } = useTranslation()
  const [versions, setVersions] = useState<PluginVersion[] | null>(null)
  const [pages, setPages] = useState(1)
  const [hasMore, setHasMore] = useState(false)
  const [all, setAll] = useState(false)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<unknown>(null)
  const [installed, setInstalled] = useState(current)
  const [choice, setChoice] = useState<PluginVersion | null>(null)
  // la que se acaba de instalar, que manda sobre lo que decia la lista
  const [installedID, setInstalledID] = useState<PluginVersion['id'] | null>(null)
  const { job, target, error: installError, running, install } = usePluginInstall(instance, () => {
    setInstalled(choice?.name)
    setInstalledID(choice?.id ?? null)
    onInstalled()
  })
  const { kind, source, id } = plugin
  const date = new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium' })
  // cambiar un archivo en uso no se puede; instalar uno nuevo, si
  const stopFirst = installed !== undefined && isActive(instance.status.state)

  useEffect(() => {
    let active = true
    api.addonVersions(instance.name, kind, source, id, all, 0).then(
      (found) => {
        if (!active) return
        setError(null)
        setVersions(found.versions)
        setHasMore(found.more)
        setPages(1)
      },
      (failure) => active && setError(failure),
    )
    return () => {
      active = false
    }
  }, [instance.name, kind, source, id, all])

  const isInstalled = (version: PluginVersion) => (installedID === null ? version.installed || sameVersion(version.name, installed) : version.id === installedID)

  async function more() {
    setLoading(true)
    try {
      const found = await api.addonVersions(instance.name, kind, source, id, all, pages)
      setVersions((known) => [...(known ?? []), ...found.versions.filter((version) => !known?.some((item) => item.id === version.id))])
      setHasMore(found.more)
      setPages(pages + 1)
    } catch (failure) {
      setError(failure)
    }
    setLoading(false)
  }

  return (
    <Modal title={t('versions.title', { name: plugin.title })} onClose={onClose} wide>
      {installed && (
        <p className="muted small" style={{ margin: 0 }}>
          {t('versions.current', { version: installed })} {t(kind === 'mods' ? 'versions.backWarningMods' : 'versions.backWarning')}
        </p>
      )}
      {source === 'spigot' && (
        <p className="muted small" style={{ margin: 0 }}>
          {t('versions.spigot')}
        </p>
      )}
      {source !== 'spigot' && (
        <label className="check">
          <input type="checkbox" checked={all} onChange={(event) => setAll(event.target.checked)} />
          {t('versions.all', { version: instance.mcVersion })}
        </label>
      )}
      {stopFirst && <div className="alert alert-warn">{t('versions.stopFirst')}</div>}
      <ErrorAlert error={error} />
      <PluginStatus job={job} target={target} error={installError} />
      {!versions && !error && <p className="muted" style={{ margin: 0 }}>{t('common.loading')}</p>}
      {versions?.length === 0 && <p className="muted" style={{ margin: 0 }}>{t('versions.empty')}</p>}
      {versions && versions.length > 0 && (
        <div className="plugin-list">
          {versions.map((version) => (
            <div key={version.id} className="slot plugin-row">
              <div className="plugin-text">
                <span>
                  {version.name} {version.channel && <span className="small plugin-warning">{version.channel}</span>}
                </span>
                <span className="muted small">{date.format(new Date(version.date))}</span>
                {!version.compatible && <span className="small plugin-warning">{t('plugins.untested', { version: instance.mcVersion })}</span>}
              </div>
              {isInstalled(version) ? (
                <span className="small" style={{ color: 'var(--green)' }}>
                  {t('plugins.installed')}
                </span>
              ) : version.url ? (
                <a className="btn btn-small" href={version.url} target="_blank" rel="noreferrer">
                  {t('versions.browser')}
                </a>
              ) : (
                <button
                  type="button"
                  className="btn btn-green btn-small"
                  disabled={running || stopFirst || instance.job?.state === 'running'}
                  onClick={() => {
                    setChoice(version)
                    void install(plugin, version.id)
                  }}
                >
                  {t(installed === undefined ? 'plugins.install' : 'versions.use')}
                </button>
              )}
            </div>
          ))}
          {hasMore && (
            <button type="button" className="btn btn-small" disabled={loading} onClick={() => void more()}>
              {t(loading ? 'common.loading' : 'plugins.more')}
            </button>
          )}
        </div>
      )}
      <div style={{ display: 'flex', justifyContent: 'flex-end' }}>
        <button type="button" className="btn" onClick={onClose}>
          {t('common.close')}
        </button>
      </div>
    </Modal>
  )
}
