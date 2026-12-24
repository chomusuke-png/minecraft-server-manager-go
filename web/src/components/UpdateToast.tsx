import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api, type Instance } from '../api'
import { noticeOn } from '../notices'
import { isActive } from './helpers'
import { PixelIcon } from './PixelIcon'
import { ErrorAlert, Modal } from './ui'
import type { UpdateState } from './useUpdate'

const answeredKey = 'msm.updateNotice'

export function UpdateToast({ update, asked, onAnswered }: { update: UpdateState; asked: boolean; onAnswered: () => void }) {
  const { t } = useTranslation()
  const { info, job, restarting, result, error, start, dismiss } = update
  const [answered, setAnswered] = useState(() => localStorage.getItem(answeredKey))
  const [stopping, setStopping] = useState<Instance[] | null>(null)
  const closeConfirm = useCallback(() => setStopping(null), [])

  const running = job?.state === 'running' || restarting
  const failure = job?.state === 'failed' ? job.error?.message : undefined
  const offered = info?.newer === true && (asked || (answered !== info.latest && noticeOn('update')))
  if (!running && !failure && !result && !offered) return null

  function close() {
    dismiss()
    onAnswered()
    // despues de actualizar ya puede haber otra, que todavia no se ofrecio
    if (result === 'done' || !info?.latest) return
    localStorage.setItem(answeredKey, info.latest)
    setAnswered(info.latest)
  }

  async function ask() {
    const active = await api.instances().then(
      (found) => found.filter((instance) => isActive(instance.status.state)),
      () => [],
    )
    if (active.length > 0) setStopping(active)
    else void start()
  }

  const progress = job?.progress
  const percent = progress && progress.total > 0 ? Math.floor((progress.read / progress.total) * 100) : null
  const step = restarting ? 'restarting' : (progress?.step ?? 'download')

  let title = t('update.available', { latest: info?.latest })
  if (running) title = t('update.running')
  else if (result === 'done') title = t('update.done', { version: info?.current })
  else if (result === 'failed') title = t('update.undone')

  let text = t(info?.canInstall ? 'update.text' : 'update.manual', { current: info?.current })
  if (running) text = t(`update.step.${step}`)
  else if (result === 'done') text = t('update.doneText')
  else if (result === 'failed') text = t('update.undoneText', { version: info?.result?.version, current: info?.current })

  return (
    <aside className={`panel toast ${result === 'failed' ? 'toast-bad' : ''}`} role="status">
      <div className="grass-edge" />
      <div className="toast-body">
        <div className="toast-head">
          <strong className="shadow">{title}</strong>
          {!running && (
            <button type="button" className="toast-close" aria-label={t('common.close')} title={t('common.close')} onClick={close}>
              <PixelIcon name="close" />
            </button>
          )}
        </div>
        <span className="small">{text}</span>
        <ErrorAlert error={error} />
        {failure && (
          <div className="alert alert-error" role="alert">
            {failure}
          </div>
        )}
        {running && step === 'download' && percent !== null && (
          <div className="slot bar" role="progressbar" aria-label={title} aria-valuemin={0} aria-valuemax={100} aria-valuenow={percent}>
            <div style={{ width: `${percent}%` }} />
          </div>
        )}
        {!running && !result && info?.newer && (
          <div className="toast-actions">
            {info.canInstall && (
              <button type="button" className="btn btn-green btn-small" onClick={() => void ask()}>
                <PixelIcon name="download" />
                {t(failure ? 'common.retry' : 'update.install')}
              </button>
            )}
            <a className="btn btn-small" href={info.url} target="_blank" rel="noreferrer">
              {t('update.news')}
            </a>
          </div>
        )}
      </div>
      {stopping && (
        <Modal title={t('update.confirm', { latest: info?.latest })} onClose={closeConfirm}>
          <p style={{ margin: 0 }}>{t('update.confirmText')}</p>
          <ul style={{ margin: 0, paddingLeft: 22 }}>
            {stopping.map((instance) => (
              <li key={instance.name}>
                {instance.name}
                {instance.status.players.length > 0 && <span className="muted"> · {t('update.playing', { count: instance.status.players.length })}</span>}
              </li>
            ))}
          </ul>
          {stopping.some((instance) => instance.status.players.length > 0) && <p className="muted small" style={{ margin: 0 }}>{t('update.warn')}</p>}
          <div style={{ display: 'flex', gap: 10, justifyContent: 'flex-end' }}>
            <button type="button" className="btn" onClick={closeConfirm}>
              {t('common.cancel')}
            </button>
            <button
              type="button"
              className="btn btn-green"
              onClick={() => {
                closeConfirm()
                void start()
              }}
            >
              {t('update.install')}
            </button>
          </div>
        </Modal>
      )}
    </aside>
  )
}
