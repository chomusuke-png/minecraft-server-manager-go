import { type ChangeEvent, type FormEvent, useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api, type AddonKind, type Addons, type Backup, type Instance, type PropertyEntry } from '../api'
import { formatBytes, formatDate, isActive } from '../components/helpers'
import { ErrorAlert } from '../components/ui'

// AddonsTab maneja plugins y mods. subir se puede con el servidor andando
// (se cargan al reiniciar); activar, desactivar y borrar piden detenerlo
export function AddonsTab({ instance }: { instance: Instance }) {
  const { t } = useTranslation()
  const [addons, setAddons] = useState<Addons | null>(null)
  const [error, setError] = useState<unknown>(null)
  const locked = isActive(instance.status.state) || instance.job?.state === 'running'

  const load = useCallback(() => api.addons(instance.name).then(setAddons, setError), [instance.name])
  useEffect(() => {
    void load()
  }, [load, instance.loaderType])

  if (!addons) return error ? <ErrorAlert error={error} /> : <p className="shadow">{t('common.loading')}</p>
  if (addons.kinds.length === 0) {
    return (
      <div className="panel section">
        <p style={{ margin: 0 }}>{t('addons.none')}</p>
      </div>
    )
  }

  return (
    <>
      <ErrorAlert error={error} />
      {locked && <div className="alert alert-warn">{t('addons.stopToChange')}</div>}
      {addons.kinds.map((kind) => (
        <AddonList
          key={kind}
          instance={instance}
          kind={kind}
          addons={kind === 'plugins' ? addons.plugins : addons.mods}
          locked={locked}
          onChange={setAddons}
          onError={setError}
        />
      ))}
    </>
  )
}

function AddonList({
  instance,
  kind,
  addons,
  locked,
  onChange,
  onError,
}: {
  instance: Instance
  kind: AddonKind
  addons: Addons['plugins']
  locked: boolean
  onChange: (addons: Addons) => void
  onError: (error: unknown) => void
}) {
  const { t, i18n } = useTranslation()
  const input = useRef<HTMLInputElement>(null)
  const [uploading, setUploading] = useState(false)

  async function run(action: () => Promise<Addons>) {
    onError(null)
    try {
      onChange(await action())
    } catch (err) {
      onError(err)
    }
  }

  async function upload(event: ChangeEvent<HTMLInputElement>) {
    const files = Array.from(event.target.files ?? [])
    event.target.value = ''
    if (files.length === 0) return
    setUploading(true)
    await run(() => api.uploadAddons(instance.name, kind, files))
    setUploading(false)
  }

  return (
    <section className="panel">
      <div className="grass-edge" />
      <div className="section">
        <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', justifyContent: 'space-between', gap: 12 }}>
          <h2>{t(`addons.title.${kind}`)}</h2>
          <div>
            <input ref={input} type="file" accept=".jar" multiple hidden onChange={(e) => void upload(e)} />
            <button
              type="button"
              className="btn btn-green btn-small"
              disabled={uploading || instance.job?.state === 'running'}
              onClick={() => input.current?.click()}
            >
              {uploading ? t('addons.uploading') : t('addons.upload')}
            </button>
          </div>
        </div>
        <p className="muted small" style={{ margin: 0 }}>
          {t('addons.hint')} {kind === 'mods' && t('addons.modsHint')}
        </p>
        {addons.length === 0 && <p className="muted" style={{ margin: 0 }}>{t('addons.empty')}</p>}
        {addons.map((addon) => (
          <div key={addon.name} className="slot" style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 12, padding: '8px 10px' }}>
            <span style={{ flex: '1 1 200px', minWidth: 0, overflowWrap: 'anywhere', color: addon.enabled ? 'var(--text)' : 'var(--muted)' }}>
              {addon.name}
            </span>
            <span className="small" style={{ color: addon.enabled ? 'var(--green)' : 'var(--muted)' }}>
              {addon.enabled ? t('addons.enabled') : t('addons.disabled')}
            </span>
            <span className="muted small">{formatBytes(addon.size, i18n.language)}</span>
            <div style={{ display: 'flex', gap: 6 }}>
              <button
                type="button"
                className="btn btn-small"
                disabled={locked}
                onClick={() => void run(() => api.toggleAddon(instance.name, kind, addon.name, !addon.enabled))}
              >
                {addon.enabled ? t('addons.disable') : t('addons.enable')}
              </button>
              <button
                type="button"
                className="btn btn-red btn-small"
                disabled={locked}
                onClick={() => {
                  if (window.confirm(t('addons.confirmDelete', { name: addon.name }))) {
                    void run(() => api.deleteAddon(instance.name, kind, addon.name))
                  }
                }}
              >
                {t('addons.delete')}
              </button>
            </div>
          </div>
        ))}
      </div>
    </section>
  )
}

// BackupsTab lista los backups del mundo. crear y restaurar piden el servidor
// detenido, porque con el mundo en uso puede quedar a medio guardar
export function BackupsTab({ instance, keepMin }: { instance: Instance; keepMin: number }) {
  const { t, i18n } = useTranslation()
  const [backups, setBackups] = useState<Backup[] | null>(null)
  const [error, setError] = useState<unknown>(null)
  const [restored, setRestored] = useState(false)
  const locked = isActive(instance.status.state) || instance.job?.state === 'running'
  const previousJob = useRef(instance.job)

  const load = useCallback(() => api.backups(instance.name).then(setBackups, setError), [instance.name])
  useEffect(() => {
    void load()
  }, [load])

  // al terminar un backup o una restauracion cambia la lista
  useEffect(() => {
    const before = previousJob.current
    previousJob.current = instance.job
    if (before?.state === 'running' && instance.job?.state !== 'running') {
      if (before.kind === 'restore' && instance.job?.state !== 'failed') setRestored(true)
      void load()
    }
  }, [instance.job, load])

  async function run(action: () => Promise<unknown>) {
    setError(null)
    setRestored(false)
    try {
      await action()
      await load()
    } catch (err) {
      setError(err)
    }
  }

  return (
    <section className="panel">
      <div className="grass-edge" />
      <div className="section">
        <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', justifyContent: 'space-between', gap: 12 }}>
          <h2>{t('backups.title')}</h2>
          <button type="button" className="btn btn-green btn-small" disabled={locked} onClick={() => void run(() => api.createBackup(instance.name))}>
            {t('backups.create')}
          </button>
        </div>
        <p className="muted small" style={{ margin: 0 }}>
          {t('backups.intro', { keep: keepMin })}
        </p>
        {locked && <div className="alert alert-warn">{t('backups.stopFirst')}</div>}
        {restored && (
          <div className="alert alert-ok" role="status">
            {t('backups.restored')}
          </div>
        )}
        <ErrorAlert error={error} />
        {backups?.length === 0 && <p className="muted" style={{ margin: 0 }}>{t('backups.empty')}</p>}
        {backups?.map((backup) => {
          const date = formatDate(backup.created, i18n.language)
          return (
            <div key={backup.name} className="slot" style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 12, padding: '8px 10px' }}>
              <span style={{ flex: '1 1 180px' }}>{date}</span>
              <span className="muted small">{formatBytes(backup.size, i18n.language)}</span>
              <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6 }}>
                <a className="btn btn-small" href={api.backupURL(instance.name, backup.name)} download>
                  {t('backups.download')}
                </a>
                <button
                  type="button"
                  className="btn btn-small"
                  disabled={locked}
                  onClick={() => {
                    if (window.confirm(t('backups.confirmRestore', { date }))) void run(() => api.restoreBackup(instance.name, backup.name))
                  }}
                >
                  {t('backups.restore')}
                </button>
                <button
                  type="button"
                  className="btn btn-red btn-small"
                  onClick={() => {
                    if (window.confirm(t('backups.confirmDelete', { date }))) void run(() => api.deleteBackup(instance.name, backup.name))
                  }}
                >
                  {t('backups.delete')}
                </button>
              </div>
            </div>
          )
        })}
      </div>
    </section>
  )
}

const booleanValues = new Set(['true', 'false'])

// PropertiesTab edita server.properties: cada clave con un campo segun su
// valor, y solo se mandan las que cambiaron
export function PropertiesTab({ instance }: { instance: Instance }) {
  const { t } = useTranslation()
  const [entries, setEntries] = useState<PropertyEntry[] | null>(null)
  const [changes, setChanges] = useState<Record<string, string>>({})
  const [search, setSearch] = useState('')
  const [error, setError] = useState<unknown>(null)
  const [saved, setSaved] = useState(false)

  useEffect(() => {
    if (!instance.propertiesReady) return
    api.properties(instance.name).then(setEntries, setError)
  }, [instance.name, instance.propertiesReady])

  const visible = useMemo(
    () => (entries ?? []).filter((entry) => entry.key.includes(search.trim().toLowerCase())),
    [entries, search],
  )

  if (!instance.propertiesReady) {
    return (
      <div className="panel section">
        <p style={{ margin: 0 }}>{t('props.notReady')}</p>
      </div>
    )
  }
  if (!entries) return error ? <ErrorAlert error={error} /> : <p className="shadow">{t('common.loading')}</p>

  const pending = Object.keys(changes).length

  async function submit(event: FormEvent) {
    event.preventDefault()
    setError(null)
    setSaved(false)
    try {
      setEntries(await api.updateProperties(instance.name, changes))
      setChanges({})
      setSaved(true)
    } catch (err) {
      setError(err)
    }
  }

  function change(key: string, original: string, value: string) {
    setSaved(false)
    setChanges((current) => {
      const next = { ...current }
      if (value === original) delete next[key]
      else next[key] = value
      return next
    })
  }

  return (
    <form className="panel" onSubmit={submit}>
      <div className="grass-edge" />
      <div className="section form">
        <h2>{t('props.title')}</h2>
        <p className="muted small" style={{ margin: 0 }}>
          {t('props.intro')}
        </p>
        <ErrorAlert error={error} />
        {saved && (
          <div className="alert alert-ok" role="status">
            {t('props.saved')}
          </div>
        )}
        <label className="visually-hidden" htmlFor="props-search">
          {t('props.search')}
        </label>
        <input id="props-search" className="field" type="search" placeholder={t('props.search')} value={search} onChange={(e) => setSearch(e.target.value)} />
        <div className="grid-2">
          {visible.map((entry) => {
            const value = changes[entry.key] ?? entry.value
            const id = `prop-${entry.key}`
            const edited = entry.key in changes
            if (booleanValues.has(entry.value)) {
              return (
                <label key={entry.key} className="check" style={{ color: edited ? 'var(--yellow)' : undefined }}>
                  <input type="checkbox" checked={value === 'true'} onChange={(e) => change(entry.key, entry.value, String(e.target.checked))} />
                  {entry.key}
                </label>
              )
            }
            return (
              <div key={entry.key} className="form-row">
                <label htmlFor={id} style={{ color: edited ? 'var(--yellow)' : undefined }}>
                  {entry.key}
                </label>
                <input
                  id={id}
                  className="field"
                  inputMode={/^-?\d+$/.test(entry.value) ? 'numeric' : undefined}
                  value={value}
                  onChange={(e) => change(entry.key, entry.value, e.target.value)}
                />
              </div>
            )
          })}
        </div>
        <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 10, position: 'sticky', bottom: 0, paddingTop: 8 }}>
          <button type="submit" className="btn btn-green" disabled={pending === 0}>
            {t('props.save')}
          </button>
          {pending > 0 && (
            <>
              <button type="button" className="btn" onClick={() => setChanges({})}>
                {t('props.discard')}
              </button>
              <span className="small" style={{ color: 'var(--yellow)' }}>
                {t('props.changed', { count: pending })}
              </span>
            </>
          )}
        </div>
      </div>
    </form>
  )
}
