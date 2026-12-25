import { type FormEvent, type ReactNode, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { ApiError, api } from '../api'
import { ChangePasswordForm } from '../components/ChangePassword'
import { CodeField } from '../components/TwoFactor'
import { ErrorAlert, LanguageSwitch } from '../components/ui'

function AuthFrame({ subtitle, children }: { subtitle: string; children: ReactNode }) {
  const { t } = useTranslation()
  // por http en la misma maquina nada sale a la red, pero tampoco va cifrado
  const local = ['localhost', '127.0.0.1', '[::1]'].includes(window.location.hostname)
  const connection = window.location.protocol === 'https:' ? 'secure' : local ? 'local' : 'insecure'
  return (
    <main className="center-page">
      <div className="center-box">
        <div className="center-head">
          <img src="/icon.png" alt="" width="64" height="64" />
          <h1 className="shadow" style={{ fontSize: 28, lineHeight: 1.15 }}>
            {t('app.name')}
          </h1>
          <p style={{ margin: 0, color: 'var(--yellow)' }} className="shadow">
            {subtitle}
          </p>
        </div>
        {children}
        <div style={{ display: 'flex', flexWrap: 'wrap', justifyContent: 'space-between', alignItems: 'center', gap: 12 }}>
          <span className="muted small shadow">{t(`login.${connection}`)}</span>
          <LanguageSwitch />
        </div>
      </div>
    </main>
  )
}

export function SetupPage({ onDone }: { onDone: () => void }) {
  const { t } = useTranslation()
  const [token, setToken] = useState('')
  const [username, setUsername] = useState('admin')
  const [password, setPassword] = useState('')
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)

  async function submit(event: FormEvent) {
    event.preventDefault()
    setBusy(true)
    setError(null)
    try {
      await api.setup(token.trim(), username, password)
      await api.login(username, password, false)
      onDone()
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  return (
    <AuthFrame subtitle={t('setup.title')}>
      <form className="panel" onSubmit={submit}>
        <div className="grass-edge" />
        <div className="section form">
          <p className="muted" style={{ margin: 0 }}>
            {t('setup.intro')}
          </p>
          <ErrorAlert error={error} />
          <div className="form-row">
            <label htmlFor="token">{t('setup.token')}</label>
            <input id="token" className="field" value={token} onChange={(e) => setToken(e.target.value)} autoComplete="one-time-code" required />
          </div>
          <div className="form-row">
            <label htmlFor="username">{t('setup.username')}</label>
            <input id="username" className="field" value={username} onChange={(e) => setUsername(e.target.value)} autoComplete="username" required />
          </div>
          <div className="form-row">
            <label htmlFor="password">{t('setup.password')}</label>
            <input
              id="password"
              type="password"
              className="field"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              autoComplete="new-password"
              aria-describedby="password-hint"
              minLength={8}
              required
            />
            <span id="password-hint" className="muted small">
              {t('setup.passwordHint')}
            </span>
          </div>
          <button type="submit" className="btn btn-green" disabled={busy}>
            {t('setup.submit')}
          </button>
        </div>
      </form>
    </AuthFrame>
  )
}

export function TemporaryPasswordPage({ username, onDone }: { username: string; onDone: () => void }) {
  const { t } = useTranslation()
  return (
    <AuthFrame subtitle={t('account.temporaryTitle', { name: username })}>
      <section className="panel">
        <div className="grass-edge" />
        <div className="section">
          <p className="muted" style={{ margin: 0 }}>
            {t('account.temporaryIntro')}
          </p>
          <ChangePasswordForm username={username} temporary onDone={onDone} />
        </div>
      </section>
    </AuthFrame>
  )
}

export function LoginPage({ onDone }: { onDone: () => void }) {
  const { t } = useTranslation()
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [remember, setRemember] = useState(false)
  const [asksCode, setAsksCode] = useState(false)
  const [code, setCode] = useState('')
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)

  async function submit(event: FormEvent) {
    event.preventDefault()
    setBusy(true)
    setError(null)
    try {
      await api.login(username, password, remember, code)
      onDone()
    } catch (err) {
      setCode('')
      if (err instanceof ApiError && err.code === 'auth.code_required') {
        setAsksCode(true)
        return
      }
      setError(err)
      if (err instanceof ApiError && err.code === 'auth.code_invalid') return
      setAsksCode(false)
      setPassword('')
    } finally {
      setBusy(false)
    }
  }

  if (asksCode) {
    return (
      <AuthFrame subtitle={t('login.subtitle')}>
        <form className="panel" onSubmit={submit}>
          <div className="grass-edge" />
          <div className="section form">
            <ErrorAlert error={error} />
            <CodeField value={code} hint={t('twoFactor.codeOrRecovery')} onChange={setCode} autoFocus />
            <button type="submit" className="btn btn-green" disabled={busy}>
              {t('login.submit')}
            </button>
            <button
              type="button"
              className="link"
              onClick={() => {
                setAsksCode(false)
                setPassword('')
                setError(null)
              }}
            >
              {t('login.back')}
            </button>
          </div>
        </form>
      </AuthFrame>
    )
  }

  return (
    <AuthFrame subtitle={t('login.subtitle')}>
      <form className="panel" onSubmit={submit}>
        <div className="grass-edge" />
        <div className="section form">
          <ErrorAlert error={error} />
          <div className="form-row">
            <label htmlFor="username">{t('login.username')}</label>
            <input id="username" className="field" value={username} onChange={(e) => setUsername(e.target.value)} autoComplete="username" required />
          </div>
          <div className="form-row">
            <label htmlFor="password">{t('login.password')}</label>
            <input
              id="password"
              type="password"
              className="field"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              autoComplete="current-password"
              required
            />
          </div>
          <label className="check">
            <input type="checkbox" checked={remember} onChange={(e) => setRemember(e.target.checked)} />
            {t('login.remember')}
          </label>
          <button type="submit" className="btn btn-green" disabled={busy}>
            {t('login.submit')}
          </button>
        </div>
      </form>
    </AuthFrame>
  )
}
