import { useCallback, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api, type Instance, type PluginHit, type PluginSource } from '../api'
import { PixelIcon } from './PixelIcon'
import { PluginStatus } from './PluginStatus'
import { PluginVersions } from './PluginVersions'
import { ErrorAlert, Modal } from './ui'
import { usePluginInstall } from './usePluginInstall'

const searchDelayMs = 350

// cada sitio va en su pestaña. Hangar es el de Paper
const sources: [PluginSource, string][] = [
  ['modrinth', 'Modrinth'],
  ['hangar', 'Paper'],
  ['spigot', 'Spigot'],
]

// PluginSearch busca plugins, un sitio a la vez, y los instala. initial es lo
// que se busca al abrirlo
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
  const [source, setSource] = useState<PluginSource>('modrinth')
  const [choosing, setChoosing] = useState<PluginHit | null>(null)
  const closeVersions = useCallback(() => setChoosing(null), [])
  const [hits, setHits] = useState<PluginHit[] | null>(null)
  const [pages, setPages] = useState(1)
  const [hasMore, setHasMore] = useState(false)
  const [loadingMore, setLoadingMore] = useState(false)
  const [searchError, setSearchError] = useState<unknown>(null)
  const query = text.trim()
  // lo que se esta viendo, para descartar una respuesta que llega tarde
  const showing = useRef('')

  useEffect(() => {
    showing.current = `${source}:${query}`
    let active = true
    const timer = setTimeout(
      () => {
        api.searchPlugins(instance.name, source, query, 0).then(
          (results) => {
            if (!active) return
            setSearchError(null)
            setHits(results.hits)
            setPages(1)
            setHasMore(results.more)
            // Hangar es lento: se pide mientras se miran los otros, y el panel lo
            // guarda unos minutos
            if (source !== 'hangar') api.searchPlugins(instance.name, 'hangar', query, 0).catch(() => undefined)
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
  }, [instance.name, source, query])

  // vuelve a pedir lo que ya se ve, para marcar lo instalado: pudo traer otros
  // de la lista, que necesitaba
  const refresh = useCallback(() => {
    onInstalled()
    Promise.all(Array.from({ length: pages }, (_, page) => api.searchPlugins(instance.name, source, query, page))).then(
      (results) => {
        const fresh = new Map(results.flatMap((result) => result.hits).map((hit) => [hit.id, hit]))
        setHits((current) => current?.map((hit) => (hit.source === source && fresh.get(hit.id)) || hit) ?? null)
      },
      () => undefined,
    )
  }, [instance.name, source, query, pages, onInstalled])

  const { job, target, error: installError, running, install } = usePluginInstall(instance, (done) => {
    // la pagina puede llamarse distinto que el plugin: se marca igual
    setHits((current) => current?.map((hit) => (hit.source === done.source && hit.id === done.id ? { ...hit, installed: true } : hit)) ?? null)
    refresh()
  })
  const busy = running || instance.job?.state === 'running'

  function choose(next: PluginSource) {
    if (next === source) return
    setSource(next)
    // los de la otra pestaña no se quedan mientras carga
    setHits(null)
    setHasMore(false)
    setSearchError(null)
  }

  async function more() {
    const asked = showing.current
    setLoadingMore(true)
    try {
      const results = await api.searchPlugins(instance.name, source, query, pages)
      if (showing.current !== asked) {
        setLoadingMore(false)
        return
      }
      // la lista puede haberse movido entre una pagina y otra
      setHits((current) => [...(current ?? []), ...results.hits.filter((hit) => !current?.some((known) => known.id === hit.id))])
      setPages(pages + 1)
      setHasMore(results.more)
    } catch (error) {
      setSearchError(error)
    }
    setLoadingMore(false)
  }

  return (
    <>
    <Modal
      title={t('plugins.title')}
      onClose={onClose}
      wide
      actions={
        <div className="tabs" role="tablist" aria-label={t('plugins.sources')}>
          {sources.map(([id, name]) => (
            <button key={id} type="button" role="tab" className="btn btn-small" aria-selected={source === id} onClick={() => choose(id)}>
              {name}
            </button>
          ))}
        </div>
      }
    >
      <span className="search-field">
        <PixelIcon name="search" />
        <input
          type="search"
          className="field"
          value={text}
          placeholder={t('plugins.placeholder')}
          aria-label={t('plugins.placeholder')}
          onChange={(event) => setText(event.target.value)}
        />
      </span>
      {(source === 'spigot' || instance.loaderType === 'arclight') && (
        <p className="muted small" style={{ margin: 0 }}>
          {source === 'spigot' && t('plugins.spigotHint')} {instance.loaderType === 'arclight' && t('plugins.arclight')}
        </p>
      )}
      <ErrorAlert error={searchError} />
      <PluginStatus job={job} target={target} error={installError} />
      {!hits && !searchError && <p className="muted" style={{ margin: 0 }}>{t('common.loading')}</p>}
      {hits?.length === 0 && <p className="muted" style={{ margin: 0 }}>{t(hasMore ? 'plugins.emptyPage' : 'plugins.empty')}</p>}
      {hits && (hits.length > 0 || hasMore) && (
        <div className="plugin-list">
          {hits.map((hit) => (
            <div key={hit.id} className="slot plugin-row">
              {hit.icon ? <img src={hit.icon} alt="" width={40} height={40} loading="lazy" referrerPolicy="no-referrer" /> : <span className="plugin-noicon" />}
              <div className="plugin-text">
                <a href={hit.url} target="_blank" rel="noreferrer">
                  {hit.title}
                </a>
                <span className="muted small">
                  {[hit.author, t('plugins.downloads', { downloads: hit.downloads.toLocaleString(i18n.language) })].filter(Boolean).join(' · ')}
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
