import { type FormEvent, useCallback, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useLocation } from 'react-router-dom'
import { api, type Job, type Settings } from '../api'
import { AppearanceSettings } from '../components/Appearance'
import { ChangePasswordForm } from '../components/ChangePassword'
import { NoticeSettings } from '../components/NoticeSettings'
import { PlayitClaim } from '../components/playit'
import { ErrorAlert } from '../components/ui'
import { useSession } from '../session'
import { useStream } from '../stream'

// SettingsPage tiene lo de cada uno para todos, y la configuracion del programa
// solo para los administradores
export function SettingsPage() {
  const { t } = useTranslation()
  const { username, admin } = useSession()
  return (
    <>
      <header>
        <h1 className="page-title">{t('global.title')}</h1>
        <p className="muted shadow" style={{ margin: '4px 0 0' }}>
          {t(admin ? 'global.subtitle' : 'account.subtitle')}
        </p>
      </header>
      <AppearanceSettings />
      <NoticeSettings />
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
      {admin && <ProgramSettings />}
    </>
  )
}

function ProgramSettings() {
  const { t } = useTranslation()
  const [settings, setSettings] = useState<Settings | null>(null)
  const [error, setError] = useState<unknown>(null)
  const [downloads, setDownloads] = useState<Record<string, Job>>({})

  const load = useCallback(async () => {
    try {
      setSettings(await api.settings())
    } catch (err) {
      setError(err)
    }
  }, [])

  useEffect(() => {
    void load()
    const timer = setInterval(() => void load(), 10000)
    return () => clearInterval(timer)
  }, [load])

  useStream(undefined, {
    onJob: (job) => {
      if (!job.instance.startsWith('tool:')) return
      setDownloads((current) => ({ ...current, [job.instance.slice(5)]: job }))
      if (job.state !== 'running') void load()
    },
  })

  async function download(tool: 'playit' | 'ngrok') {
    setError(null)
    try {
      const job = await api.downloadTool(tool)
      setDownloads((current) => ({ ...current, [tool]: job }))
    } catch (err) {
      setError(err)
    }
  }

  if (!settings) return error ? <ErrorAlert error={error} /> : <p className="shadow">{t('common.loading')}</p>

  return (
    <>
      <ErrorAlert error={error} />
      <GeneralSettings settings={settings} onSaved={setSettings} />

      <section className="panel">
        <div className="grass-edge" />
        <div className="section">
          <h2>{t('playit.title')}</h2>
          <p className="muted" style={{ margin: 0 }}>
            {t('playit.intro')}
          </p>
          <PlayitClaim status={settings.playit} />
          {settings.playit.approved && settings.playit.tunnels === 0 && <div className="alert alert-warn">{t('playit.noTunnels')}</div>}
          <div className="grid-2">
            <YesNo label={t('playit.installed')} value={settings.playit.installed} />
            <YesNo label={t('playit.running')} value={settings.playit.running} />
            <YesNo label={t('playit.linked')} value={settings.playit.approved} />
            <div className="kv">
              <span className="muted">{t('playit.tunnels')}</span>
              <span>{settings.playit.tunnels >= 0 ? settings.playit.tunnels : t('playit.unknown')}</span>
            </div>
          </div>
          <div style={{ display: 'flex', flexWrap: 'wrap', gap: 10 }}>
            {!settings.playit.installed && <DownloadButton job={downloads.playit} onClick={() => void download('playit')} />}
            <a className="btn btn-small" href="https://playit.gg/account/tunnels" target="_blank" rel="noreferrer">
              {t('playit.dashboard')}
            </a>
          </div>
          <DownloadResult job={downloads.playit} />
        </div>
      </section>

      <CurseForgeSettings settings={settings} onSaved={setSettings} />

      <NgrokSettings settings={settings} onSaved={setSettings} download={() => void download('ngrok')} job={downloads.ngrok} />
    </>
  )
}

function YesNo({ label, value }: { label: string; value: boolean }) {
  const { t } = useTranslation()
  return (
    <div className="kv">
      <span className="muted">{label}</span>
      <span style={{ color: value ? 'var(--green)' : 'var(--muted)' }}>{value ? t('common.yes') : t('common.no')}</span>
    </div>
  )
}

function DownloadButton({ job, onClick }: { job?: Job; onClick: () => void }) {
  const { t } = useTranslation()
  const running = job?.state === 'running'
  return (
    <button type="button" className="btn btn-green btn-small" disabled={running} onClick={onClick}>
      {running ? t('tool.downloading') : t('tool.download')}
    </button>
  )
}

function DownloadResult({ job }: { job?: Job }) {
  const { t } = useTranslation()
  if (job?.state === 'failed' && job.error) {
    return (
      <div className="alert alert-error" role="alert">
        {job.error.message}
      </div>
    )
  }
  if (job?.state === 'succeeded') {
    return (
      <div className="alert alert-ok" role="status">
        {t('tool.downloaded')}
      </div>
    )
  }
  return null
}

function GeneralSettings({ settings, onSaved }: { settings: Settings; onSaved: (settings: Settings) => void }) {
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
        <h2>{t('global.general')}</h2>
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
          <div className="form-row">
            <label htmlFor="cli-language">{t('global.cliLanguage')}</label>
            <select id="cli-language" className="field" value={language} onChange={(e) => setLanguage(e.target.value)}>
              <option value="">{t('language.system', { language: t(`language.${settings.systemLanguage}`) })}</option>
              <option value="es">{t('language.es')}</option>
              <option value="en">{t('language.en')}</option>
            </select>
          </div>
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

function NgrokSettings({
  settings,
  onSaved,
  download,
  job,
}: {
  settings: Settings
  onSaved: (settings: Settings) => void
  download: () => void
  job?: Job
}) {
  const { t } = useTranslation()
  const [token, setToken] = useState('')
  const [error, setError] = useState<unknown>(null)

  async function saveToken(value: string) {
    setError(null)
    try {
      onSaved(await api.updateGlobalSettings({ ngrokAuthToken: value }))
      setToken('')
    } catch (err) {
      setError(err)
    }
  }

  return (
    <section className="panel">
      <div className="grass-edge" />
      <form
        className="section form"
        onSubmit={(event) => {
          event.preventDefault()
          if (token.trim()) void saveToken(token)
        }}
      >
        <h2>{t('ngrok.title')}</h2>
        <p className="muted" style={{ margin: 0 }}>
          {t('ngrok.intro')}
        </p>
        <ErrorAlert error={error} />
        <div className="grid-2">
          <YesNo label={t('ngrok.installed')} value={settings.ngrok.installed} />
          <div className="kv">
            <span className="muted">{t('ngrok.token')}</span>
            <span style={{ color: settings.ngrokTokenSet ? 'var(--green)' : 'var(--gold)' }}>
              {settings.ngrokTokenSet ? t('ngrok.tokenSet') : t('ngrok.tokenMissing')}
            </span>
          </div>
        </div>
        {!settings.ngrok.installed && (
          <div>
            <DownloadButton job={job} onClick={download} />
          </div>
        )}
        <DownloadResult job={job} />
        <div className="form-row">
          <label htmlFor="ngrok-token">{t('ngrok.token')}</label>
          <input
            id="ngrok-token"
            type="password"
            className="field"
            value={token}
            onChange={(e) => setToken(e.target.value)}
            placeholder={t('ngrok.tokenPlaceholder')}
            autoComplete="off"
          />
          <a className="small" style={{ color: 'var(--aqua)' }} href="https://dashboard.ngrok.com/get-started/your-authtoken" target="_blank" rel="noreferrer">
            {t('ngrok.tokenHelp')}
          </a>
        </div>
        <div style={{ display: 'flex', flexWrap: 'wrap', gap: 10 }}>
          <button type="submit" className="btn btn-green" disabled={!token.trim()}>
            {t('ngrok.tokenSave')}
          </button>
          {settings.ngrokTokenSet && (
            <button type="button" className="btn btn-red" onClick={() => void saveToken('')}>
              {t('ngrok.tokenClear')}
            </button>
          )}
        </div>
      </form>
    </section>
  )
}

function CurseForgeSettings({ settings, onSaved }: { settings: Settings; onSaved: (settings: Settings) => void }) {
  const { t } = useTranslation()
  const { hash } = useLocation()
  const [key, setKey] = useState('')
  const [error, setError] = useState<unknown>(null)
  const section = useRef<HTMLElement>(null)

  // el buscador de mods manda directo aqui
  useEffect(() => {
    if (hash === '#curseforge') section.current?.scrollIntoView()
  }, [hash])

  async function save(value: string) {
    setError(null)
    try {
      onSaved(await api.updateGlobalSettings({ curseForgeKey: value }))
      setKey('')
    } catch (err) {
      setError(err)
    }
  }

  return (
    <section className="panel" ref={section} id="curseforge">
      <div className="grass-edge" />
      <form
        className="section form"
        onSubmit={(event) => {
          event.preventDefault()
          if (key.trim()) void save(key)
        }}
      >
        <h2>{t('curseforge.title')}</h2>
        <p className="muted" style={{ margin: 0 }}>
          {t('curseforge.intro')}
        </p>
        <ErrorAlert error={error} />
        <div className="grid-2">
          <div className="kv">
            <span className="muted">{t('curseforge.key')}</span>
            <span style={{ color: settings.curseForgeKeySet ? 'var(--green)' : 'var(--gold)' }}>
              {settings.curseForgeKeySet ? t('curseforge.keySet') : t('curseforge.keyMissing')}
            </span>
          </div>
        </div>
        <div className="form-row">
          <label htmlFor="curseforge-key">{t('curseforge.key')}</label>
          <input
            id="curseforge-key"
            type="password"
            className="field"
            value={key}
            onChange={(e) => setKey(e.target.value)}
            placeholder={t('curseforge.keyPlaceholder')}
            autoComplete="off"
          />
          <a className="small" style={{ color: 'var(--aqua)' }} href="https://console.curseforge.com/" target="_blank" rel="noreferrer">
            {t('curseforge.keyHelp')}
          </a>
        </div>
        <div style={{ display: 'flex', flexWrap: 'wrap', gap: 10 }}>
          <button type="submit" className="btn btn-green" disabled={!key.trim()}>
            {t('curseforge.keySave')}
          </button>
          {settings.curseForgeKeySet && (
            <button type="button" className="btn btn-red" onClick={() => void save('')}>
              {t('curseforge.keyClear')}
            </button>
          )}
        </div>
      </form>
    </section>
  )
}
