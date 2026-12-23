import { useCallback, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api, type Instance, type Suspect } from '../api'
import { can } from '../session'
import { Flames } from './Flames'
import { isActive } from './helpers'
import { PixelIcon } from './PixelIcon'
import { ErrorAlert, Modal } from './ui'

// cada uno cierra el aviso para si mismo: se recuerda en este navegador
const dismissedKey = (instance: string) => `msm.crash.${instance}`

function formatWhen(value: string, language: string): string {
  const date = new Date(value)
  const today = date.toDateString() === new Date().toDateString()
  return new Intl.DateTimeFormat(language, today ? { timeStyle: 'short' } : { dateStyle: 'medium', timeStyle: 'short' }).format(date)
}

// CrashNotice avisa que el servidor se cayo: en rojo mientras siga caido, y en
// amarillo, con boton para cerrarlo, si despues se recupero
export function CrashNotice({ instance }: { instance: Instance }) {
  const { t, i18n } = useTranslation()
  const crash = instance.status.crash
  const [dismissed, setDismissed] = useState(() => localStorage.getItem(dismissedKey(instance.name)))
  const [showLog, setShowLog] = useState(false)
  const [suspect, setSuspect] = useState<Suspect | null>(null)
  const closeSuspect = useCallback(() => setSuspect(null), [])
  const closeLog = useCallback(() => setShowLog(false), [])
  if (!crash) return null

  const { state } = instance.status
  const down = state === 'crashed'
  const comingBack = state === 'restarting' || state === 'starting'
  if (!down && dismissed === crash.time) return null

  const when = formatWhen(crash.time, i18n.language)
  const title = down
    ? t('crash.down', { when })
    : comingBack
      ? t('crash.restarting', { when })
      : isActive(state)
        ? t('crash.recovered', { when })
        : t('crash.earlier', { when })

  function dismiss() {
    localStorage.setItem(dismissedKey(instance.name), crash!.time)
    setDismissed(crash!.time)
  }

  return (
    <>
      <div className={down ? 'crash-notice crash-down burning' : 'crash-notice'} role={down ? 'alert' : 'status'}>
        {down && <Flames />}
        <PixelIcon name="broken" />
        <div className="crash-text">
          <strong>{title}</strong>
          <span className="small">{crash.message}</span>
          {crash.reason && (
            <span className="small" style={{ overflowWrap: 'anywhere' }}>
              {t('crash.reason', { reason: crash.reason })}
            </span>
          )}
          {crash.suspects?.map((item) => (
            <div key={item.mod} className="crash-suspect">
              <span className="small">
                <strong>{item.mod}</strong> · {t(`crash.suspect.${item.why}`, { mods: item.needed_by?.join(', ') })}
              </span>
              {down && can(instance, 'addons.manage') && (
                <button type="button" className="btn btn-small" onClick={() => setSuspect(item)}>
                  {t(can(instance, 'server.start') ? 'crash.disableAndStart' : 'addons.disable')}
                </button>
              )}
            </div>
          ))}
        </div>
        <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8 }}>
          {crash.has_log && (
            <button type="button" className="btn btn-small" onClick={() => setShowLog(true)}>
              {t('crash.viewLog')}
            </button>
          )}
          {!down && !comingBack && (
            <button type="button" className="btn btn-small" onClick={dismiss}>
              {t('crash.dismiss')}
            </button>
          )}
        </div>
      </div>
      {/* afuera, para que no herede los colores del aviso */}
      {showLog && <CrashLog instance={instance.name} onClose={closeLog} />}
      {suspect && down && <DisableSuspect instance={instance} suspect={suspect} onClose={closeSuspect} />}
    </>
  )
}

function DisableSuspect({ instance, suspect, onClose }: { instance: Instance; suspect: Suspect; onClose: () => void }) {
  const { t } = useTranslation()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>(null)
  const starts = can(instance, 'server.start')

  async function disable() {
    setBusy(true)
    setError(null)
    try {
      await api.toggleAddon(instance.name, 'mods', suspect.mod, false)
      if (starts) await api.start(instance.name)
      onClose()
    } catch (failure) {
      setError(failure)
      setBusy(false)
    }
  }

  return (
    <Modal title={t('crash.disableTitle')} onClose={onClose}>
      <p style={{ margin: 0, overflowWrap: 'anywhere' }}>{t('crash.disableText', { mod: suspect.mod })}</p>
      {suspect.needed_by && (
        <p style={{ margin: 0, overflowWrap: 'anywhere' }}>{t('crash.disableNeeded', { mods: suspect.needed_by.join(', ') })}</p>
      )}
      <p style={{ margin: 0 }}>{t('crash.disableWarning')}</p>
      <ErrorAlert error={error} />
      <div style={{ display: 'flex', flexWrap: 'wrap', justifyContent: 'flex-end', gap: 8 }}>
        <button type="button" className="btn" onClick={onClose}>
          {t('common.cancel')}
        </button>
        <button type="button" className="btn btn-red" disabled={busy} onClick={() => void disable()}>
          {t(starts ? 'crash.disableAndStart' : 'addons.disable')}
        </button>
      </div>
    </Modal>
  )
}

export function CrashLog({ instance, onClose }: { instance: string; onClose: () => void }) {
  const { t } = useTranslation()
  const [log, setLog] = useState<{ source: string; text: string } | null>(null)
  const [error, setError] = useState<unknown>(null)
  const output = useRef<HTMLPreElement>(null)

  useEffect(() => {
    api.crash(instance).then(setLog, setError)
  }, [instance])

  // en el informe lo importante esta arriba; en la consola, al final
  useEffect(() => {
    if (log && !log.source && output.current) output.current.scrollTop = output.current.scrollHeight
  }, [log])

  return (
    <Modal title={t('crash.logTitle')} onClose={onClose} wide>
      <ErrorAlert error={error} />
      {!log && !error && <p className="muted" style={{ margin: 0 }}>{t('common.loading')}</p>}
      {log && (
        <>
          <p className="muted small" style={{ margin: 0, overflowWrap: 'anywhere' }}>
            {log.source || t('crash.fromConsole')}
          </p>
          <pre ref={output} className="slot crash-log" tabIndex={0}>
            {log.text}
          </pre>
        </>
      )}
      <div style={{ display: 'flex', justifyContent: 'flex-end' }}>
        <button type="button" className="btn" onClick={onClose}>
          {t('common.close')}
        </button>
      </div>
    </Modal>
  )
}
