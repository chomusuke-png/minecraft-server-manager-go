import { type FormEvent, type ReactNode, useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api } from '../api'
import { CopyButton } from './CopyButton'
import { ErrorAlert, Modal } from './ui'

type Dialog = 'enable' | 'recovery' | 'disable'

export function TwoFactor({ enabled, recoveryLeft, onChanged }: { enabled: boolean; recoveryLeft: number; onChanged: () => Promise<void> }) {
  const { t } = useTranslation()
  const [dialog, setDialog] = useState<Dialog | null>(null)
  const close = useCallback(() => {
    setDialog(null)
    void onChanged()
  }, [onChanged])

  return (
    <section className="panel">
      <div className="grass-edge" />
      <div className="section">
        <h2>
          {t('twoFactor.title')}
          {enabled && <span className="world-active">{t('twoFactor.on')}</span>}
        </h2>
        <p className="muted" style={{ margin: 0 }}>
          {t('twoFactor.intro')}
        </p>
        {enabled && (
          <span className={recoveryLeft > 2 ? 'muted small' : 'small'} style={recoveryLeft > 2 ? undefined : { color: 'var(--gold)' }}>
            {t('twoFactor.recoveryLeft', { count: recoveryLeft })}
          </span>
        )}
        <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8 }}>
          {enabled ? (
            <>
              <button type="button" className="btn" onClick={() => setDialog('recovery')}>
                {t('twoFactor.newRecovery')}
              </button>
              <button type="button" className="btn btn-red" onClick={() => setDialog('disable')}>
                {t('twoFactor.disable')}
              </button>
            </>
          ) : (
            <button type="button" className="btn btn-green" onClick={() => setDialog('enable')}>
              {t('twoFactor.enable')}
            </button>
          )}
        </div>
      </div>
      {dialog === 'enable' && <Enable onClose={close} />}
      {dialog === 'recovery' && <NewRecovery onClose={close} />}
      {dialog === 'disable' && <Disable onClose={close} />}
    </section>
  )
}

function useSubmit() {
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)
  const submit = (action: () => Promise<void>) => (event: FormEvent) => {
    event.preventDefault()
    setBusy(true)
    setError(null)
    action()
      .catch(setError)
      .finally(() => setBusy(false))
  }
  return { error, busy, submit }
}

function Enable({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation()
  const { error, busy, submit } = useSubmit()
  const [password, setPassword] = useState('')
  const [code, setCode] = useState('')
  const [started, setStarted] = useState<{ secret: string; qr: string[] } | null>(null)
  const [codes, setCodes] = useState<string[] | null>(null)

  if (codes) return <RecoveryCodes codes={codes} onClose={onClose} />
  if (!started) {
    return (
      <Modal title={t('twoFactor.enableTitle')} onClose={onClose}>
        <form className="form" onSubmit={submit(async () => setStarted(await api.startTwoFactor(password)))}>
          <ErrorAlert error={error} />
          <PasswordField value={password} onChange={setPassword} />
          <Buttons busy={busy} label={t('twoFactor.next')} onClose={onClose} />
        </form>
      </Modal>
    )
  }
  return (
    <Modal title={t('twoFactor.enableTitle')} onClose={onClose}>
      <form className="form" onSubmit={submit(async () => setCodes((await api.confirmTwoFactor(code)).recoveryCodes))}>
        <p style={{ margin: 0 }}>{t('twoFactor.scan')}</p>
        <QR rows={started.qr} />
        <p className="muted small" style={{ margin: 0 }}>
          {t('twoFactor.manual')}
        </p>
        <div className="slot secret-key">
          <span>{started.secret.match(/.{1,4}/g)?.join(' ')}</span>
          <CopyButton text={started.secret} />
        </div>
        <ErrorAlert error={error} />
        <CodeField value={code} hint={t('twoFactor.codeFirst')} onChange={setCode} />
        <Buttons busy={busy} label={t('twoFactor.enable')} onClose={onClose} />
      </form>
    </Modal>
  )
}

function NewRecovery({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation()
  const [codes, setCodes] = useState<string[] | null>(null)
  if (codes) return <RecoveryCodes codes={codes} onClose={onClose} />
  return (
    <Confirm title={t('twoFactor.newRecovery')} label={t('twoFactor.newRecovery')} onClose={onClose} onConfirm={async (password, code) => setCodes((await api.newRecoveryCodes(password, code)).recoveryCodes)}>
      {t('twoFactor.newRecoveryHint')}
    </Confirm>
  )
}

function Disable({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation()
  return (
    <Confirm
      title={t('twoFactor.disableTitle')}
      label={t('twoFactor.disable')}
      danger
      onClose={onClose}
      onConfirm={async (password, code) => {
        await api.disableTwoFactor(password, code)
        onClose()
      }}
    >
      {t('twoFactor.disableHint')}
    </Confirm>
  )
}

function Confirm({
  title,
  label,
  danger = false,
  children,
  onConfirm,
  onClose,
}: {
  title: string
  label: string
  danger?: boolean
  children: ReactNode
  onConfirm: (password: string, code: string) => Promise<void>
  onClose: () => void
}) {
  const { t } = useTranslation()
  const { error, busy, submit } = useSubmit()
  const [password, setPassword] = useState('')
  const [code, setCode] = useState('')
  return (
    <Modal title={title} onClose={onClose}>
      <form className="form" onSubmit={submit(() => onConfirm(password, code))}>
        <p className="muted" style={{ margin: 0 }}>
          {children}
        </p>
        <ErrorAlert error={error} />
        <PasswordField value={password} onChange={setPassword} />
        <CodeField value={code} hint={t('twoFactor.codeOrRecovery')} onChange={setCode} />
        <Buttons busy={busy} label={label} danger={danger} onClose={onClose} />
      </form>
    </Modal>
  )
}

function RecoveryCodes({ codes, onClose }: { codes: string[]; onClose: () => void }) {
  const { t } = useTranslation()
  const text = codes.join('\n')
  return (
    <Modal title={t('twoFactor.recoveryTitle')} onClose={onClose}>
      <p style={{ margin: 0 }}>{t('twoFactor.recoveryIntro')}</p>
      <div className="slot secret-key">
        <div className="recovery-codes">
          {codes.map((code) => (
            <span key={code}>{code}</span>
          ))}
        </div>
        <CopyButton text={text} />
      </div>
      <div style={{ display: 'flex', flexWrap: 'wrap', gap: 10, justifyContent: 'flex-end' }}>
        <a className="btn" href={`data:text/plain;charset=utf-8,${encodeURIComponent(`Block Machine\n\n${text}\n`)}`} download="block-machine-codigos.txt">
          {t('twoFactor.download')}
        </a>
        <button type="button" className="btn btn-green" onClick={onClose}>
          {t('twoFactor.saved')}
        </button>
      </div>
    </Modal>
  )
}

// siempre negro sobre blanco y con su margen: con los colores del tema muchas
// camaras no lo leen
function QR({ rows }: { rows: string[] }) {
  const { t } = useTranslation()
  const margin = 4
  const size = rows.length + margin * 2
  const path = rows.flatMap((row, y) => [...row].map((cell, x) => (cell === '1' ? `M${x + margin} ${y + margin}h1v1h-1z` : ''))).join('')
  return (
    <svg className="qr" viewBox={`0 0 ${size} ${size}`} role="img" aria-label={t('twoFactor.qr')} shapeRendering="crispEdges">
      <path fill="#fff" d={`M0 0h${size}v${size}H0z`} />
      <path fill="#000" d={path} />
    </svg>
  )
}

function PasswordField({ value, onChange }: { value: string; onChange: (value: string) => void }) {
  const { t } = useTranslation()
  return (
    <div className="form-row">
      <label htmlFor="confirm-password">{t('twoFactor.password')}</label>
      <input id="confirm-password" type="password" className="field" value={value} onChange={(event) => onChange(event.target.value)} autoComplete="current-password" required />
    </div>
  )
}

export function CodeField({ value, hint, autoFocus, onChange }: { value: string; hint: string; autoFocus?: boolean; onChange: (value: string) => void }) {
  const { t } = useTranslation()
  return (
    <div className="form-row">
      <label htmlFor="second-step">{t('twoFactor.code')}</label>
      <input
        id="second-step"
        className="field"
        value={value}
        onChange={(event) => onChange(event.target.value)}
        autoComplete="one-time-code"
        autoCapitalize="none"
        spellCheck={false}
        maxLength={20}
        autoFocus={autoFocus}
        aria-describedby="second-step-hint"
        required
      />
      <span id="second-step-hint" className="muted small">
        {hint}
      </span>
    </div>
  )
}

function Buttons({ busy, label, danger = false, onClose }: { busy: boolean; label: string; danger?: boolean; onClose: () => void }) {
  const { t } = useTranslation()
  return (
    <div style={{ display: 'flex', gap: 10, justifyContent: 'flex-end' }}>
      <button type="button" className="btn" onClick={onClose}>
        {t('common.cancel')}
      </button>
      <button type="submit" className={danger ? 'btn btn-red' : 'btn btn-green'} disabled={busy}>
        {label}
      </button>
    </div>
  )
}
