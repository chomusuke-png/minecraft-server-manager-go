import { type FormEvent, useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Navigate, useLocation, useParams } from 'react-router-dom'
import { api, type Settings } from '../api'
import { AppearanceSettings } from '../components/Appearance'
import { ChangePasswordForm } from '../components/ChangePassword'
import { ConnectionSettings } from '../components/Connections'
import { IntegrationSettings } from '../components/IntegrationSettings'
import { NoticeSettings } from '../components/NoticeSettings'
import { ErrorAlert } from '../components/ui'
import { useSession } from '../session'
import { visibleSections } from '../settingsSections'

export function SettingsPage() {
  const { t } = useTranslation()
  const { username, admin } = useSession()
  const { section } = useParams()
  const known = visibleSections(admin).find(({ id }) => id === section)
  const { hash } = useLocation()

  useEffect(() => {
    // con hash, la conexion a la que apunta se pone a la vista sola
    if (!hash) window.scrollTo(0, 0)
  }, [section, hash])

  if (!known) return <Navigate to="/settings/appearance" replace />

  return (
    <>
      <header>
        <h1 className="page-title">{t('global.title')}</h1>
        <p className="muted shadow" style={{ margin: '4px 0 0' }}>
          {t(admin ? 'global.subtitle' : 'account.subtitle')}
        </p>
      </header>
      {known.id === 'appearance' && <AppearanceSettings />}
      {known.id === 'notices' && <NoticeSettings />}
      {known.id === 'account' && (
        <section className="panel">
          <div className="grass-edge" />
          <div className="section">
            <h2>{t('account.title')}</h2>
            <p className="muted" style={{ margin: 0 }}>
              {t('account.intro', { name: username })}
            </p>
            <ChangePasswordForm username={username} />
          </div>
        </section>
      )}
      {known.admin && <AdminSettings section={known.id} />}
    </>
  )
}

function AdminSettings({ section }: { section: 'program' | 'integrations' | 'connections' }) {
  const { t } = useTranslation()
  const [settings, setSettings] = useState<Settings | null>(null)
  const [error, setError] = useState<unknown>(null)

  const load = useCallback(async () => {
    try {
      setSettings(await api.settings())
      setError(null)
    } catch (err) {
      setError(err)
    }
  }, [])

  useEffect(() => {
    void load()
    const timer = setInterval(() => void load(), 10000)
    return () => clearInterval(timer)
  }, [load])

  if (!settings) return error ? <ErrorAlert error={error} /> : <p className="shadow">{t('common.loading')}</p>
  return (
    <>
      <ErrorAlert error={error} />
      {section === 'program' && <ProgramForm settings={settings} onSaved={setSettings} />}
      {section === 'integrations' && <IntegrationSettings settings={settings} onSaved={setSettings} />}
      {section === 'connections' && <ConnectionSettings settings={settings} onSaved={setSettings} reload={load} />}
    </>
  )
}

function ProgramForm({ settings, onSaved }: { settings: Settings; onSaved: (settings: Settings) => void }) {
  const { t } = useTranslation()
  const [javaPath, setJavaPath] = useState(settings.javaPath)
  const [ram, setRam] = useState(settings.ramGB)
  const [language, setLanguage] = useState(settings.language)
  const [backupsPath, setBackupsPath] = useState(settings.backupsPath)
  const [updateCheck, setUpdateCheck] = useState(!settings.disableUpdateCheck)
  const [error, setError] = useState<unknown>(null)
  const [saved, setSaved] = useState(false)

  async function submit(event: FormEvent) {
    event.preventDefault()
    setError(null)
    setSaved(false)
    try {
      onSaved(
        await api.updateGlobalSettings({
          javaPath,
          ramGB: ram,
          language,
          backupsPath,
          disableUpdateCheck: !updateCheck,
        }),
      )
      setSaved(true)
    } catch (err) {
      setError(err)
    }
  }

  return (
    <form className="panel" onSubmit={submit}>
      <div className="grass-edge" />
      <div className="section form">
        <h2>{t('program.servers')}</h2>
        <p className="muted" style={{ margin: 0 }}>
          {t('global.appliesNext')}
        </p>
        <ErrorAlert error={error} />
        {saved && (
          <div className="alert alert-ok" role="status">
            {t('global.saved')}
          </div>
        )}
        <div className="grid-2">
          <div className="form-row">
            <label htmlFor="java-path">{t('global.javaPath')}</label>
            <input id="java-path" className="field" value={javaPath} onChange={(e) => setJavaPath(e.target.value)} aria-describedby="java-path-hint" />
            <span id="java-path-hint" className="muted small">
              {t('global.javaPathHint')}
            </span>
          </div>
          <div className="form-row">
            <label htmlFor="global-ram">{t('global.ramGB')}</label>
            <input
              id="global-ram"
              type="number"
              min={1}
              className="field"
              value={ram}
              onChange={(e) => setRam(Number(e.target.value))}
              aria-describedby="global-ram-hint"
            />
            <span id="global-ram-hint" className="muted small">
              {t('global.ramGBHint')}
            </span>
          </div>
        </div>
        <h3 className="shadow">{t('program.backups')}</h3>
        <div className="form-row">
          <label htmlFor="backups-path">{t('global.backupsPath')}</label>
          <input
            id="backups-path"
            className="field"
            value={backupsPath}
            onChange={(e) => setBackupsPath(e.target.value)}
            placeholder={settings.defaultBackupsPath}
            aria-describedby="backups-path-hint"
          />
          <span id="backups-path-hint" className="muted small">
            {t('global.backupsPathHint')}
          </span>
        </div>
        <h3 className="shadow">{t('program.program')}</h3>
        <div className="grid-2">
          <div className="form-row">
            <label htmlFor="cli-language">{t('global.cliLanguage')}</label>
            <select id="cli-language" className="field" value={language} onChange={(e) => setLanguage(e.target.value)}>
              <option value="">{t('language.system', { language: t(`language.${settings.systemLanguage}`) })}</option>
              <option value="es">{t('language.es')}</option>
              <option value="en">{t('language.en')}</option>
            </select>
          </div>
        </div>
        <label className="check">
          <input type="checkbox" checked={updateCheck} onChange={(e) => setUpdateCheck(e.target.checked)} />
          {t('global.updateCheck')}
        </label>
        <div>
          <button type="submit" className="btn btn-green">
            {t('common.save')}
          </button>
        </div>
      </div>
    </form>
  )
}
