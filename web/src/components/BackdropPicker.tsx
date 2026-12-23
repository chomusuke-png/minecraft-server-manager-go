import { useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api, type Job, type Textures } from '../api'
import { applyBackdrop, type Backdrop, chooseBackdrop, currentBackdrop, textureURL } from '../backdrop'
import { useSession } from '../session'
import { useStream } from '../stream'
import { ErrorAlert } from './ui'

const textureJob = 'tool:textures'

// BackdropPicker elige el bloque del fondo. las texturas son de Mojang y no
// vienen con el programa: un administrador las descarga una vez para todos
export function BackdropPicker() {
  const { t } = useTranslation()
  const { admin } = useSession()
  const [textures, setTextures] = useState<Textures | null>(null)
  const [current, setCurrent] = useState<Backdrop>(currentBackdrop)
  const [job, setJob] = useState<Job | null>(null)
  const [error, setError] = useState<unknown>(null)

  const load = useCallback(async () => {
    try {
      setTextures(await api.textures())
    } catch (err) {
      setError(err)
    }
  }, [])

  useEffect(() => void load(), [load])

  useStream(undefined, {
    onJob: (update) => {
      if (update.instance !== textureJob) return
      setJob(update)
      if (update.state !== 'succeeded') return
      applyBackdrop()
      void load()
    },
  })

  async function download() {
    setError(null)
    try {
      const started = await api.downloadTool('textures')
      // el stream pudo avisar antes que esta respuesta
      setJob((known) => (known?.id === started.id ? known : started))
    } catch (err) {
      setError(err)
    }
  }

  function choose(backdrop: Backdrop) {
    chooseBackdrop(backdrop)
    setCurrent(backdrop)
  }

  const running = job?.state === 'running'
  const progress = job?.progress
  const percent = progress && progress.total > 0 ? Math.floor((progress.read / progress.total) * 100) : null

  return (
    <div className="form-row">
      <span id="backdrop-label" style={{ color: 'var(--muted)' }}>
        {t('backdrop.label')}
      </span>
      <ErrorAlert error={error} />
      {textures && !textures.installed && (
        <>
          <p className="muted small" style={{ margin: 0 }}>
            {t(admin ? 'backdrop.downloadIntro' : 'backdrop.askAdmin')}
          </p>
          {job?.state === 'failed' && job.error && (
            <div className="alert alert-error" role="alert">
              {job.error.message}
            </div>
          )}
          {admin && (
            <div>
              <button type="button" className="btn btn-green" disabled={running} onClick={() => void download()}>
                {running ? (percent === null ? t('tool.downloading') : t('backdrop.progress', { percent })) : t('backdrop.download')}
              </button>
            </div>
          )}
        </>
      )}
      {textures?.installed && (
        <div className="loader-cards backdrop-cards" role="radiogroup" aria-labelledby="backdrop-label">
          {['auto', 'none', ...textures.blocks].map((id) => (
            <button
              key={id}
              type="button"
              role="radio"
              aria-checked={id === current}
              className="slot loader-card"
              onClick={() => choose(id)}
            >
              {id !== 'auto' && id !== 'none' && (
                <span className="block-swatch" style={{ backgroundImage: `url("${textureURL(id)}")` }} aria-hidden="true" />
              )}
              <span className="shadow">{t(`backdrop.${id}`)}</span>
            </button>
          ))}
        </div>
      )}
    </div>
  )
}
