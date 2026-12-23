import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { type Backdrop, chooseBackdrop, currentBackdrop, textureURL } from '../backdrop'
import { useSession } from '../session'
import { ErrorAlert } from './ui'
import { useTextures } from './useTextures'

// BackdropPicker elige el bloque del fondo. las texturas son de Mojang y no
// vienen con el programa: un administrador las descarga una vez para todos
export function BackdropPicker() {
  const { t } = useTranslation()
  const { admin } = useSession()
  const { textures, error, failure, running, percent, download } = useTextures()
  const [current, setCurrent] = useState<Backdrop>(currentBackdrop)

  function choose(backdrop: Backdrop) {
    chooseBackdrop(backdrop)
    setCurrent(backdrop)
  }

  return (
    <div className="form-row">
      <span id="backdrop-label" style={{ color: 'var(--muted)' }}>
        {t('backdrop.label')}
      </span>
      <ErrorAlert error={error} />
      {textures && (!textures.installed || (admin && !textures.fire)) && (
        <>
          <p className="muted small" style={{ margin: 0 }}>
            {t(!admin ? 'backdrop.askAdmin' : textures.installed ? 'backdrop.fireIntro' : 'backdrop.downloadIntro')}
          </p>
          {failure && (
            <div className="alert alert-error" role="alert">
              {failure}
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
