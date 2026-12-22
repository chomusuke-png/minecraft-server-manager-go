import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api, type Instance, type Job, type PluginHit } from '../api'
import { JobBanner } from './JobBanner'
import { ErrorAlert, Modal } from './ui'

const searchDelayMs = 350
const jobEveryMs = 700
// lo que trae el panel en cada busqueda
const pageSize = 20

// PluginSearch busca plugins en Hangar, el repositorio de PaperMC, y los
// instala con lo que necesiten
export function PluginSearch({ instance, onInstalled, onClose }: { instance: Instance; onInstalled: () => void; onClose: () => void }) {
  const { t, i18n } = useTranslation()
  const [text, setText] = useState('')
  const [hits, setHits] = useState<PluginHit[] | null>(null)
  const [total, setTotal] = useState(0)
  const [loadingMore, setLoadingMore] = useState(false)
  const [searchError, setSearchError] = useState<unknown>(null)
  const [job, setJob] = useState<Job | null>(null)
  const [target, setTarget] = useState<PluginHit | null>(null)
  const [installError, setInstallError] = useState<unknown>(null)
  const query = text.trim()

  useEffect(() => {
    let active = true
    const timer = setTimeout(
      () => {
        api.searchPlugins(instance.name, query, 0).then(
          (results) => {
            if (!active) return
            setSearchError(null)
            setHits(results.hits)
            setTotal(results.total)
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
  }, [instance.name, query])

  const running = job?.state === 'running'
  const jobID = job?.id
  const targetID = target?.id
  const loaded = hits?.length ?? 0
  useEffect(() => {
    if (!running || !jobID) return
    const check = (update: Job) => {
      setJob(update)
      if (update.state !== 'succeeded') return
      onInstalled()
      // tambien pudo traer otros de la lista, que necesitaba
      const pages = Array.from({ length: Math.ceil(loaded / pageSize) }, (_, page) => api.searchPlugins(instance.name, query, page * pageSize))
      Promise.all(pages).then(
        (results) => {
          const installed = new Set(results.flatMap((result) => result.hits.filter((hit) => hit.installed).map((hit) => hit.id)))
          setHits((current) => current?.map((hit) => ({ ...hit, installed: hit.installed || hit.id === targetID || installed.has(hit.id) })) ?? null)
        },
        () => setHits((current) => current?.map((hit) => (hit.id === targetID ? { ...hit, installed: true } : hit)) ?? null),
      )
    }
    const timer = setInterval(() => void api.job(jobID).then(check, setInstallError), jobEveryMs)
    return () => clearInterval(timer)
  }, [running, jobID, targetID, loaded, instance.name, query, onInstalled])

  async function more() {
    setLoadingMore(true)
    try {
      const results = await api.searchPlugins(instance.name, query, hits?.length ?? 0)
      // la lista puede haberse movido entre una pagina y otra
      setHits((current) => [...(current ?? []), ...results.hits.filter((hit) => !current?.some((known) => known.id === hit.id))])
      setTotal(results.total)
    } catch (error) {
      setSearchError(error)
    }
    setLoadingMore(false)
  }

  async function install(hit: PluginHit) {
    setInstallError(null)
    setJob(null)
    setTarget(hit)
    try {
      setJob(await api.installPlugin(instance.name, hit.id))
    } catch (error) {
      setInstallError(error)
    }
  }

  return (
    <Modal title={t('plugins.title')} onClose={onClose} wide>
      <input
        type="search"
        className="field"
        value={text}
        placeholder={t('plugins.placeholder')}
        aria-label={t('plugins.placeholder')}
        onChange={(event) => setText(event.target.value)}
      />
      <p className="muted small" style={{ margin: 0 }}>
        {t('plugins.hint', { version: instance.mcVersion })} {instance.loaderType === 'arclight' && t('plugins.arclight')}
      </p>
      <ErrorAlert error={searchError} />
      <ErrorAlert error={installError} />
      {running && job && <JobBanner job={job} />}
      {job?.state === 'failed' && job.error && (
        <div className="alert alert-error" role="alert">
          {job.error.message}{' '}
          {target && (
            <a href={target.url} target="_blank" rel="noreferrer">
              {t('plugins.page')}
            </a>
          )}
        </div>
      )}
      {job?.state === 'succeeded' && (
        <div className="alert alert-info" role="status">
          {t('plugins.done', { name: target?.title })}
        </div>
      )}
      {!hits && !searchError && <p className="muted" style={{ margin: 0 }}>{t('common.loading')}</p>}
      {hits?.length === 0 && <p className="muted" style={{ margin: 0 }}>{t('plugins.empty')}</p>}
      {hits && hits.length > 0 && (
        <div className="plugin-list">
          {hits.map((hit) => (
            <div key={hit.id} className="slot plugin-row">
              {hit.icon ? <img src={hit.icon} alt="" width={40} height={40} loading="lazy" referrerPolicy="no-referrer" /> : <span className="plugin-noicon" />}
              <div className="plugin-text">
                <a href={hit.url} target="_blank" rel="noreferrer">
                  {hit.title}
                </a>
                <span className="muted small">
                  {t('plugins.by', { author: hit.author, downloads: hit.downloads.toLocaleString(i18n.language) })}
                </span>
                <span className="small">{hit.description}</span>
              </div>
              <button
                type="button"
                className="btn btn-green btn-small"
                disabled={hit.installed || running || instance.job?.state === 'running'}
                onClick={() => void install(hit)}
              >
                {t(hit.installed ? 'plugins.installed' : 'plugins.install')}
              </button>
            </div>
          ))}
          {hits.length < total && (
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
  )
}
