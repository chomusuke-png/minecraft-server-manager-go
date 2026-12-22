import { useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api, type Instance, type PluginFilters as Filters, type PluginHit, type PluginSource } from '../api'
import { PluginFilters } from './PluginFilters'
import { PluginStatus } from './PluginStatus'
import { PluginVersions } from './PluginVersions'
import { ErrorAlert, Modal } from './ui'
import { usePluginInstall } from './usePluginInstall'

const searchDelayMs = 350

const sourceNames: Record<PluginSource, string> = { hangar: 'Hangar', spigot: 'SpigotMC' }
const keyOf = (hit: { source: PluginSource; id: number }) => `${hit.source}:${hit.id}`

// PluginSearch busca plugins en Hangar y SpigotMC a la vez, y los instala.
// initial es lo que se busca al abrirlo
export function PluginSearch({
  instance,
  initial,
  onInstalled,
  onClose,
}: {
  instance: Instance
  initial: string
  onInstalled: () => void
  onClose: () => void
}) {
  const { t, i18n } = useTranslation()
  const [text, setText] = useState(initial)
  const [filters, setFilters] = useState<Filters>({})
  const [choosing, setChoosing] = useState<PluginHit | null>(null)
  const closeVersions = useCallback(() => setChoosing(null), [])
  const [hits, setHits] = useState<PluginHit[] | null>(null)
  const [pages, setPages] = useState(1)
  const [hasMore, setHasMore] = useState(false)
  const [failed, setFailed] = useState<PluginSource[]>([])
  const [loadingMore, setLoadingMore] = useState(false)
  const [searchError, setSearchError] = useState<unknown>(null)
  const query = text.trim()

  useEffect(() => {
    let active = true
    const timer = setTimeout(
      () => {
        api.searchPlugins(instance.name, query, filters, 0).then(
          (results) => {
            if (!active) return
            setSearchError(null)
            setHits(results.hits)
            setPages(1)
            setHasMore(results.more)
            setFailed(results.failed)
          },
          (error) => active && setSearchError(error),
        )
      },
      query ? searchDelayMs : 0,
    )
    return () => {
      active = false
      clearTimeout(timer)
    }
  }, [instance.name, query, filters])

  // vuelve a pedir lo que ya se ve, para marcar lo instalado: pudo traer otros
  // de la lista, que necesitaba
  const refresh = useCallback(() => {
    onInstalled()
    Promise.all(Array.from({ length: pages }, (_, page) => api.searchPlugins(instance.name, query, filters, page))).then(
      (results) => {
        const fresh = new Map(results.flatMap((result) => result.hits).map((hit) => [keyOf(hit), hit]))
        setHits((current) => current?.map((hit) => fresh.get(keyOf(hit)) ?? hit) ?? null)
      },
      () => undefined,
    )
  }, [instance.name, query, filters, pages, onInstalled])

  const { job, target, error: installError, running, install } = usePluginInstall(instance, (done) => {
    // la pagina puede llamarse distinto que el plugin: se marca igual
    setHits((current) => current?.map((hit) => (keyOf(hit) === keyOf(done) ? { ...hit, installed: true } : hit)) ?? null)
    refresh()
  })
  const busy = running || instance.job?.state === 'running'

  async function more() {
    setLoadingMore(true)
    try {
      const results = await api.searchPlugins(instance.name, query, filters, pages)
      // la lista puede haberse movido entre una pagina y otra
      setHits((current) => [...(current ?? []), ...results.hits.filter((hit) => !current?.some((known) => keyOf(known) === keyOf(hit)))])
      setPages(pages + 1)
      setHasMore(results.more)
      setFailed(results.failed)
    } catch (error) {
      setSearchError(error)
    }
    setLoadingMore(false)
  }

  return (
    <>
    <Modal title={t('plugins.title')} onClose={onClose} wide>
      <input
        type="search"
        className="field"
        value={text}
        placeholder={t('plugins.placeholder')}
        aria-label={t('plugins.placeholder')}
        onChange={(event) => setText(event.target.value)}
      />
      <PluginFilters filters={filters} version={instance.mcVersion} onChange={setFilters} />
      <p className="muted small" style={{ margin: 0 }}>
        {t('plugins.hint')} {instance.loaderType === 'arclight' && t('plugins.arclight')}
      </p>
      <ErrorAlert error={searchError} />
      {failed.length > 0 && !searchError && (
        <div className="alert alert-warn">{t('plugins.sourceFailed', { source: failed.map((source) => sourceNames[source]).join(', ') })}</div>
      )}
      <PluginStatus job={job} target={target} error={installError} />
      {!hits && !searchError && <p className="muted" style={{ margin: 0 }}>{t('common.loading')}</p>}
      {hits?.length === 0 && <p className="muted" style={{ margin: 0 }}>{t(hasMore ? 'plugins.emptyPage' : 'plugins.empty')}</p>}
      {hits && (hits.length > 0 || hasMore) && (
        <div className="plugin-list">
          {hits.map((hit) => (
            <div key={keyOf(hit)} className="slot plugin-row">
              {hit.icon ? <img src={hit.icon} alt="" width={40} height={40} loading="lazy" referrerPolicy="no-referrer" /> : <span className="plugin-noicon" />}
              <div className="plugin-text">
                <a href={hit.url} target="_blank" rel="noreferrer">
                  {hit.title}
                </a>
                <span className="muted small">
                  {[sourceNames[hit.source], hit.author, t('plugins.downloads', { downloads: hit.downloads.toLocaleString(i18n.language) })].filter(Boolean).join(' · ')}
                </span>
                <span className="small">{hit.description}</span>
                {hit.installed && (
                  <span className="small" style={{ color: 'var(--green)' }}>
                    {t('plugins.installed')} {hit.installedVersion}
                  </span>
                )}
                {!hit.compatible && <span className="small plugin-warning">{t('plugins.untested', { version: instance.mcVersion })}</span>}
              </div>
              {hit.external && !hit.installed ? (
                <a className="btn btn-small" href={hit.url} target="_blank" rel="noreferrer">
                  {t('plugins.page')}
                </a>
              ) : (
                <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6 }}>
                  {!hit.installed && (
                    <button type="button" className="btn btn-green btn-small" disabled={busy} onClick={() => void install(hit)}>
                      {t('plugins.install')}
                    </button>
                  )}
                  <button type="button" className="btn btn-small" disabled={busy} onClick={() => setChoosing(hit)}>
                    {t(hit.installed ? 'versions.change' : 'versions.choose')}
                  </button>
                </div>
              )}
            </div>
          ))}
          {hasMore && (
            <button type="button" className="btn btn-small" disabled={loadingMore} onClick={() => void more()}>
              {t(loadingMore ? 'common.loading' : 'plugins.more')}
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
    {/* afuera, para que Escape cierre solo este */}
    {choosing && (
      <PluginVersions
        instance={instance}
        plugin={choosing}
        current={choosing.installed ? (choosing.installedVersion ?? '') : undefined}
        onInstalled={refresh}
        onClose={closeVersions}
      />
    )}
    </>
  )
}
