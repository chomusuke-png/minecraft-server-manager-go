import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { type Backdrop, chooseBackdrop, currentBackdrop, setShade, shade, textureURL } from '../backdrop'
import { themeChanged } from '../rotation'
import { useSession } from '../session'
import { ShadeSlider } from './ShadeSlider'
import { ErrorAlert } from './ui'
import { useTextures } from './useTextures'

// las texturas son de Mojang y no vienen con el programa: un administrador las
// descarga una vez para todos
export function BackdropPicker() {
  const { t } = useTranslation()
  const { admin } = useSession()
  const { textures, error, failure, running, percent, download } = useTextures()
  const [current, setCurrent] = useState<Backdrop>(currentBackdrop)
  const [darkness, setDarkness] = useState(shade)

  // el editor de temas tambien la cambia
  useEffect(() => {
    const refresh = () => {
      setDarkness(shade())
      setCurrent(currentBackdrop())
    }
    window.addEventListener(themeChanged, refresh)
    return () => window.removeEventListener(themeChanged, refresh)
  }, [])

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
      {textures?.installed && current !== 'none' && (
        <ShadeSlider
          id="backdrop-shade"
          value={darkness}
          onChange={(value) => {
            setDarkness(value)
            setShade(value)
          }}
        />
      )}
    </div>
  )
}
