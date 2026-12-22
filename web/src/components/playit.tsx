import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api, type PlayitStatus } from '../api'
import { useSession } from '../session'

// usePlayitStatus consulta el estado de Playit cada tanto: el link de
// vinculacion aparece unos segundos despues de que arranca el agente. solo lo
// puede ver un administrador, porque quien lo abre se queda con el tunel
export function usePlayitStatus(every = 10000): PlayitStatus | null {
  const { admin } = useSession()
  const [status, setStatus] = useState<PlayitStatus | null>(null)

  useEffect(() => {
    if (!admin) return
    let active = true
    const load = () =>
      api.playitStatus().then(
        (next) => active && setStatus(next),
        () => undefined,
      )
    void load()
    const timer = setInterval(load, every)
    return () => {
      active = false
      clearInterval(timer)
    }
  }, [every, admin])

  return status
}

// PlayitClaim es el aviso para vincular el agente, solo mientras haga falta
export function PlayitClaim({ status }: { status: PlayitStatus | null }) {
  const { t } = useTranslation()
  if (!status?.claimURL) return null
  return (
    <div className="alert alert-warn" role="status" style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
      <strong>{t('playit.claimTitle')}</strong>
      <span>{t('playit.claimText')}</span>
      <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 12 }}>
        <a className="btn btn-green btn-small" href={status.claimURL} target="_blank" rel="noreferrer">
          {t('playit.claimOpen')}
        </a>
        <span className="mono-aqua small" style={{ overflowWrap: 'anywhere' }}>
          {status.claimURL}
        </span>
      </div>
    </div>
  )
}
