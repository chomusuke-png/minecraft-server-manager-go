import { type FormEvent, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api } from '../api'
import { ErrorAlert } from './ui'

// ChangePasswordForm cambia la contraseña propia. la usan Mi cuenta y la
// pantalla que obliga a cambiar una temporal
export function ChangePasswordForm({ username, temporary = false, onDone }: { username: string; temporary?: boolean; onDone?: () => void }) {
  const { t } = useTranslation()
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const [repeat, setRepeat] = useState('')
  const [error, setError] = useState<unknown>(null)
  const [saved, setSaved] = useState(false)
  const [busy, setBusy] = useState(false)
  const mismatch = repeat !== '' && next !== repeat

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (next !== repeat) return
    setBusy(true)
    setError(null)
    setSaved(false)
    try {
      await api.changePassword(current, next)
      setCurrent('')
      setNext('')
      setRepeat('')
      setSaved(true)
      onDone?.()
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  return (
    <form className="form" onSubmit={submit}>
      {/* para que el gestor de contraseñas sepa de que cuenta es */}
      <input type="text" name="username" value={username} autoComplete="username" readOnly hidden />
      <ErrorAlert error={error} />
      {saved && !temporary && (
        <div className="alert alert-ok" role="status">
          {t('account.saved')}
        </div>
      )}
      <div className={temporary ? 'form' : 'grid-2'}>
        <div className="form-row">
          <label htmlFor="current-password">{t(temporary ? 'account.temporary' : 'account.current')}</label>
          <input id="current-password" type="password" className="field" value={current} onChange={(e) => setCurrent(e.target.value)} autoComplete="current-password" required />
        </div>
        <div className="form-row">
          <label htmlFor="new-password">{t('account.new')}</label>
          <input
            id="new-password"
            type="password"
            className="field"
            value={next}
            onChange={(e) => setNext(e.target.value)}
            autoComplete="new-password"
            minLength={8}
            aria-describedby="new-password-hint"
            required
          />
          <span id="new-password-hint" className="muted small">
            {t('setup.passwordHint')}
          </span>
        </div>
        <div className="form-row">
          <label htmlFor="repeat-password">{t('account.repeat')}</label>
          <input
            id="repeat-password"
            type="password"
            className="field"
            value={repeat}
            onChange={(e) => setRepeat(e.target.value)}
            autoComplete="new-password"
            aria-invalid={mismatch}
            aria-describedby="repeat-password-hint"
            required
          />
          <span id="repeat-password-hint" className="small" style={{ color: 'var(--gold)' }}>
            {mismatch ? t('account.mismatch') : ''}
          </span>
        </div>
      </div>
      <div>
        <button type="submit" className="btn btn-green" disabled={busy || mismatch}>
          {t('account.submit')}
        </button>
      </div>
    </form>
  )
}
