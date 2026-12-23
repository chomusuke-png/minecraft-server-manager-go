import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api } from '../api'
import { currentBackdrop } from '../backdrop'
import { useSession } from '../session'
import { PixelIcon } from './PixelIcon'
import { ErrorAlert } from './ui'
import { useTextures } from './useTextures'

// que ya se respondio al aviso en este navegador
const answeredKey = 'msm.texturesNotice'
const goodbyeMs = 4000

// TextureToast ofrece descargar los bloques de Minecraft del fondo, la primera
// vez que se abre el panel en un dispositivo. solo a quien los puede descargar,
// y si todavia no estan
export function TextureToast() {
  const { admin } = useSession()
  const [needed, setNeeded] = useState(false)

  useEffect(() => {
    if (!admin || localStorage.getItem(answeredKey) || currentBackdrop() === 'none') return
    api.textures().then(
      (textures) => setNeeded(!textures.installed),
      () => undefined,
    )
  }, [admin])

  function close() {
    localStorage.setItem(answeredKey, '1')
    setNeeded(false)
  }

  // aparte, para no tener abierta otra conexion con el panel si no hace falta
  return needed ? <Offer onClose={close} /> : null
}

function Offer({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation()
  const { error, failure, running, done, percent, download } = useTextures()

  useEffect(() => {
    if (!done) return
    const timer = setTimeout(onClose, goodbyeMs)
    return () => clearTimeout(timer)
    // onClose cambia en cada dibujo, y volveria a empezar la cuenta
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [done])

  return (
    <aside className="panel toast" role="status">
      <div className="grass-edge" />
      <div className="toast-body">
        <div className="toast-head">
          <strong className="shadow">{t(done ? 'textures.doneTitle' : 'textures.title')}</strong>
          <button type="button" className="toast-close" aria-label={t('common.close')} title={t('common.close')} onClick={onClose}>
            <PixelIcon name="close" />
          </button>
        </div>
        <span className="small">{t(done ? 'textures.doneText' : 'textures.text')}</span>
        <ErrorAlert error={error} />
        {failure && (
          <div className="alert alert-error" role="alert">
            {failure}
          </div>
        )}
        {running && percent !== null && (
          <div className="slot bar" role="progressbar" aria-label={t('tool.downloading')} aria-valuemin={0} aria-valuemax={100} aria-valuenow={percent}>
            <div style={{ width: `${percent}%` }} />
          </div>
        )}
        {!done && (
          <div className="toast-actions">
            <button type="button" className="btn btn-green btn-small" disabled={running} onClick={() => void download()}>
              <PixelIcon name="download" />
              {t(running ? 'tool.downloading' : failure ? 'common.retry' : 'textures.download')}
            </button>
            {!running && (
              <button type="button" className="btn btn-small" onClick={onClose}>
                {t('textures.later')}
              </button>
            )}
          </div>
        )}
        {!done && !running && <span className="muted small">{t('textures.where')}</span>}
      </div>
    </aside>
  )
}
