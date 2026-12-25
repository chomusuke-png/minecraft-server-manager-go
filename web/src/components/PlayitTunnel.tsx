import { useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api, type Instance, type PlayitTunnel as Tunnel } from '../api'
import { CopyButton } from './CopyButton'
import { ErrorAlert } from './ui'

const fixable: Partial<Record<Tunnel['state'], string>> = {
  none: 'playitTunnel.create',
  port: 'playitTunnel.fixPort',
  disabled: 'playitTunnel.enable',
}

interface Props {
  instance: Instance
  // si se crea al mostrarse, porque ya lo pidieron antes
  create?: boolean
  onChanged?: (instance: Instance) => void
  onManaged?: (managed: boolean) => void
}

export function PlayitTunnel({ instance, create = false, onChanged, onManaged }: Props) {
  const { t } = useTranslation()
  const [tunnel, setTunnel] = useState<Tunnel | null>(null)
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(create)
  const { name, port, tunnel: provider, tunnelAddress } = instance

  const run = useCallback(
    async (action: (name: string) => Promise<Tunnel>) => {
      setBusy(true)
      setError(null)
      try {
        const next = await action(name)
        setTunnel(next)
        onManaged?.(next.managed)
        // el panel ya anoto la direccion en el servidor
        if (onChanged && next.state !== 'unset' && (next.address ?? '') !== (tunnelAddress ?? '')) onChanged(await api.instance(name))
      } catch (err) {
        setError(err)
        // si playit falla, queda la forma de pegarla a mano
        onManaged?.(false)
      }
      setBusy(false)
    },
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [name],
  )

  useEffect(() => {
    void run(create ? api.ensurePlayitTunnel : api.playitTunnel)
  }, [run, create, port, provider])

  if (!error && (tunnel?.state === 'unset' || (!tunnel && !create))) return null
  const onWeb = tunnel?.webOnly && tunnel.state in fixable
  const fix = tunnel && !tunnel.webOnly && fixable[tunnel.state]
  return (
    <div className="slot win-item win-stack" style={{ padding: 12 }}>
      <strong>{t('playitTunnel.title')}</strong>
      {!tunnel && busy && <span className="muted">{t('playitTunnel.creating')}</span>}
      {tunnel?.address && (
        <div className="win-row">
          <span className="mono-aqua" style={{ overflowWrap: 'anywhere' }}>
            {tunnel.address}
          </span>
          <CopyButton text={tunnel.address} />
        </div>
      )}
      {tunnel?.state === 'ready' && (
        <span className="small" style={{ color: 'var(--green)' }}>
          {t('playitTunnel.state.ready', { port: tunnel.port })}
        </span>
      )}
      {tunnel?.state === 'none' && (
        <>
          <span>{t('playitTunnel.state.none')}</span>
          {!onWeb && <span className="muted small">{t('playitTunnel.createHint', { port: tunnel.port })}</span>}
        </>
      )}
      {tunnel && !['ready', 'none', 'unset'].includes(tunnel.state) && (
        <div className={tunnel.state === 'limit' ? 'alert alert-error' : 'alert alert-warn'}>
          {t(`playitTunnel.state.${tunnel.state}`, { port: tunnel.port, tunnelPort: tunnel.tunnelPort, reason: tunnel.reason })}
        </div>
      )}
      {onWeb && (
        <>
          <span className="muted small">{t('playitTunnel.web.intro')}</span>
          <ol className="playit-steps">
            <li>{t(`playitTunnel.web.${tunnel.state}`)}</li>
            {tunnel.state !== 'disabled' && (
              <li>
                {t('playitTunnel.web.localPort')} <strong className="mono-aqua">{tunnel.port}</strong>
              </li>
            )}
            <li>{t('playitTunnel.web.check')}</li>
          </ol>
        </>
      )}
      <ErrorAlert error={error} />
      <div className="win-row">
        {fix && (
          <button type="button" className="btn btn-green btn-small" disabled={busy} onClick={() => void run(api.ensurePlayitTunnel)}>
            {t(busy ? 'playitTunnel.working' : fix)}
          </button>
        )}
        {(error || onWeb || tunnel?.state === 'pending') && (
          <button type="button" className="btn btn-small" disabled={busy} onClick={() => void run(api.playitTunnel)}>
            {t('playitTunnel.retry')}
          </button>
        )}
        {(error || onWeb || ['limit', 'problem', 'pending'].includes(tunnel?.state ?? '')) && (
          <a className={onWeb ? 'btn btn-green btn-small' : 'btn btn-small'} href="https://playit.gg/account/tunnels" target="_blank" rel="noreferrer">
            {t('playit.dashboard')}
          </a>
        )}
      </div>
    </div>
  )
}
