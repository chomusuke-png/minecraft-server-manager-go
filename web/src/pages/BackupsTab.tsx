import { type FormEvent, useCallback, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router-dom'
import { ApiError, api, type Backup, type BackupManifest, type Backups, type Instance } from '../api'
import { formatBytes, isActive } from '../components/helpers'
import { PixelIcon } from '../components/PixelIcon'
import { ErrorAlert, Modal } from '../components/ui'
import { can } from '../session'
import { useStream } from '../stream'

const backupKinds = ['backup', 'backup-auto', 'backup-pin', 'backup-check', 'backup-check-auto', 'restore', 'backup-delete']
const automatic: Partial<Record<Backup['kind'], string>> = {
  'before-restore': 'backups.beforeRestore',
  'before-install': 'backups.beforeInstall',
  scheduled: 'backups.scheduled',
}
const keepChoices = [3, 5, 10, 20, 50, 0]

function serverOf(item: { loaderType?: string; mcVersion?: string; loaderVersion?: string }): string {
  return [`${item.loaderType ?? ''} ${item.mcVersion ?? ''}`.trim(), item.loaderVersion].filter(Boolean).join(' · ')
}

export function BackupsTab({ instance }: { instance: Instance }) {
  const { t, i18n } = useTranslation()
  const [saved, setSaved] = useState<Backups | null>(null)
  const [error, setError] = useState<unknown>(null)
  const [done, setDone] = useState<string | null>(null)
  const [warning, setWarning] = useState<string | null>(null)
  const [note, setNote] = useState('')
  const [viewing, setViewing] = useState<Backup | null>(null)
  const [restoring, setRestoring] = useState<Backup | null>(null)
  const [incomplete, setIncomplete] = useState<string | null>(null)
  const lastRestored = useRef<string | null>(null)

  const manage = can(instance, 'backups.manage')
  const busy = instance.job?.state === 'running'
  const active = isActive(instance.status.state)
  const changing = active && instance.status.state !== 'running'
  const date = new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium', timeStyle: 'short' })

  const load = useCallback(() => api.backups(instance.name).then(setSaved, setError), [instance.name])
  useEffect(() => {
    void load()
  }, [load])

  useStream(instance.name, {
    onJob: (job) => {
      if (!backupKinds.includes(job.kind) || job.state === 'running') return
      if (job.state === 'failed' && job.error) {
        // para lo danado ya esta el aviso fijo
        if (job.error.code !== 'backup.damaged') setError(new ApiError(0, job.error))
        if (job.error.code === 'backup.plugins_unavailable') setIncomplete(lastRestored.current)
      } else if (job.warning && job.warning.code !== 'backup.damaged' && job.kind === 'backup') {
        setWarning(job.warning.message)
      } else if (!['backup-pin', 'backup-auto', 'backup-check-auto'].includes(job.kind)) {
        setDone(`backups.done.${job.kind}`)
      }
      void load()
    },
    onReconnect: () => void load(),
  })

  async function run(action: () => Promise<unknown>) {
    setError(null)
    setDone(null)
    setWarning(null)
    setIncomplete(null)
    try {
      await action()
    } catch (err) {
      setError(err)
    }
  }

  function create(event: FormEvent) {
    event.preventDefault()
    void run(async () => {
      await api.createBackup(instance.name, note)
      setNote('')
    })
  }

  function restore(id: string, skipMissing = false) {
    lastRestored.current = id
    setRestoring(null)
    void run(() => api.restoreBackup(instance.name, id, skipMissing))
  }

  function pin(item: Backup) {
    void run(async () => {
      await api.pinBackup(instance.name, item.id, !item.pinned)
      // restic tarda un poco: se muestra ya, y al terminar se vuelve a leer
      setSaved((current) => current && { ...current, backups: current.backups.map((each) => (each.id === item.id ? { ...each, pinned: !item.pinned } : each)) })
    })
  }

  const closeView = useCallback(() => setViewing(null), [])
  const closeRestore = useCallback(() => setRestoring(null), [])

  return (
    <section className="panel">
      <div className="grass-edge" />
      <div className="section">
        <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'baseline', justifyContent: 'space-between', gap: 12 }}>
          <h2>{t('backups.title')}</h2>
          {saved && saved.backups.length > 0 && <span className="muted small">{t('backups.total', { size: formatBytes(saved.bytes, i18n.language) })}</span>}
        </div>
        <p className="muted small" style={{ margin: 0 }}>
          {t('backups.intro')}
        </p>

        <form className="backup-form" onSubmit={create}>
          <input
            className="field"
            value={note}
            maxLength={80}
            onChange={(event) => setNote(event.target.value)}
            placeholder={t('backups.note')}
            aria-label={t('backups.note')}
          />
          <button type="submit" className="btn btn-green" disabled={busy || changing || Boolean(instance.lockedBy)}>
            {t('backups.create')}
          </button>
        </form>

        {saved && (
          <div className="backup-auto">
            <label htmlFor="backups-keep">{t('backups.keep')}</label>
            <select
              id="backups-keep"
              className="field"
              value={saved.keep}
              disabled={!manage}
              aria-describedby="backups-keep-hint"
              onChange={(event) => {
                const keep = Number(event.target.value)
                void run(async () => {
                  await api.keepBackups(instance.name, keep)
                  setSaved((current) => current && { ...current, keep })
                })
              }}
            >
              {[...new Set([...keepChoices, saved.keep])].map((value) => (
                <option key={value} value={value}>
                  {value === 0 ? t('backups.keepAll') : t('backups.keepLast', { count: value })}
                </option>
              ))}
            </select>
            {saved.next && <span>{t('backups.next', { date: date.format(new Date(saved.next)) })}</span>}
            {can(instance, 'tasks.manage') && (
              <Link className="btn btn-small" to="?tab=tasks" replace>
                {t(saved.next ? 'backups.seeTasks' : 'backups.schedule')}
              </Link>
            )}
            <span id="backups-keep-hint" className="muted small">
              {t('backups.keepHint')}
            </span>
          </div>
        )}

        {saved && saved.backups.length > 0 && (
          <div className="backup-auto">
            {manage && (
              <button
                type="button"
                className="btn btn-small"
                disabled={busy}
                title={t('backups.checkHint')}
                onClick={() => void run(() => api.checkBackups(instance.name))}
              >
                {t('backups.check')}
              </button>
            )}
            <span className="muted small">{saved.checked ? t('backups.checked', { date: date.format(new Date(saved.checked)) }) : t('backups.neverChecked')}</span>
          </div>
        )}
        {saved?.damaged && <div className="alert alert-error">{t('backups.damaged')}</div>}
        {manage && active && saved && saved.backups.length > 0 && <div className="alert alert-warn">{t('backups.stopToRestore')}</div>}
        <ErrorAlert error={error} />
        {incomplete && !busy && (
          <div>
            <button type="button" className="btn btn-red btn-small" disabled={active} onClick={() => restore(incomplete, true)}>
              {t('backups.restoreAnyway')}
            </button>
          </div>
        )}
        {warning && <div className="alert alert-warn">{warning}</div>}
        {done && !error && (
          <div className="alert alert-ok" role="status">
            {t(done)}
          </div>
        )}
        {!saved && !error && <p className="muted" style={{ margin: 0 }}>{t('common.loading')}</p>}
        {saved?.backups.length === 0 && <p className="muted" style={{ margin: 0 }}>{t('backups.empty')}</p>}

        <div className="file-list">
          {saved?.backups.map((item) => {
            const when = date.format(new Date(item.time))
            return (
              <div key={item.id} className="slot backup-row">
                <div className="backup-info">
                  <span>{when}</span>
                  {(item.note || automatic[item.kind]) && <span className="backup-note">{item.note || t(automatic[item.kind]!)}</span>}
                  <span className="muted small">
                    {[serverOf(item), t('backups.size', { size: formatBytes(item.size, i18n.language), added: formatBytes(item.added, i18n.language) })]
                      .filter(Boolean)
                      .join(' · ')}
                  </span>
                  {item.skipped && (
                    <span className="small" style={{ color: 'var(--gold)' }}>
                      {t('backups.skipped', { files: item.skipped.join(', ') })}
                    </span>
                  )}
                </div>
                <span className="file-actions">
                  {manage && (
                    <button
                      type="button"
                      className="btn btn-small btn-pixel backup-pin"
                      disabled={busy}
                      aria-pressed={item.pinned ?? false}
                      onClick={() => pin(item)}
                      aria-label={t('backups.pinName', { date: when })}
                      title={t(item.pinned ? 'backups.unpin' : 'backups.pin')}
                    >
                      <PixelIcon name="star" />
                    </button>
                  )}
                  <button
                    type="button"
                    className="btn btn-small btn-pixel"
                    onClick={() => setViewing(item)}
                    aria-label={t('backups.viewName', { date: when })}
                    title={t('backups.view')}
                  >
                    <PixelIcon name="list" />
                  </button>
                  {can(instance, 'files.view') && (
                    <a
                      className="btn btn-small btn-pixel"
                      href={api.backupURL(instance.name, item.id)}
                      download
                      aria-label={t('backups.downloadName', { date: when })}
                      title={t('backups.download')}
                    >
                      <PixelIcon name="download" />
                    </a>
                  )}
                  {manage && (
                    <>
                      <button
                        type="button"
                        className="btn btn-small btn-pixel"
                        disabled={active || busy || Boolean(instance.lockedBy)}
                        onClick={() => setRestoring(item)}
                        aria-label={t('backups.restoreName', { date: when })}
                        title={t('backups.restore')}
                      >
                        <PixelIcon name="restore" />
                      </button>
                      <button
                        type="button"
                        className="btn btn-red btn-small btn-pixel"
                        disabled={busy}
                        onClick={() => {
                          if (window.confirm(t('backups.confirmDelete', { date: when }))) void run(() => api.deleteBackup(instance.name, item.id))
                        }}
                        aria-label={t('backups.deleteName', { date: when })}
                        title={t('backups.delete')}
                      >
                        <PixelIcon name="trash" />
                      </button>
                    </>
                  )}
                </span>
              </div>
            )
          })}
        </div>
      </div>

      {viewing && <AddonList instance={instance} item={viewing} onClose={closeView} />}
      {restoring && (
        <Modal title={t('backups.restoreTitle')} onClose={closeRestore}>
          <p style={{ margin: 0 }}>{t('backups.restoreWarning', { date: date.format(new Date(restoring.time)) })}</p>
          {restoring.loaderType && serverOf(restoring) !== serverOf(instance) && (
            <div className="alert alert-warn">{t('backups.otherServer', { server: serverOf(restoring) })}</div>
          )}
          <p className="muted small" style={{ margin: 0 }}>
            {t('backups.restoreSafety')}
          </p>
          <div style={{ display: 'flex', gap: 10, justifyContent: 'flex-end' }}>
            <button type="button" className="btn" onClick={closeRestore}>
              {t('common.cancel')}
            </button>
            <button type="button" className="btn btn-green" onClick={() => restore(restoring.id)}>
              {t('backups.restore')}
            </button>
          </div>
        </Modal>
      )}
    </section>
  )
}

function AddonList({ instance, item, onClose }: { instance: Instance; item: Backup; onClose: () => void }) {
  const { t, i18n } = useTranslation()
  const [manifest, setManifest] = useState<BackupManifest | null>(null)
  const [error, setError] = useState<unknown>(null)

  useEffect(() => {
    api.backup(instance.name, item.id).then(setManifest, setError)
  }, [instance.name, item.id])

  return (
    <Modal wide title={t('backups.addonsTitle')} onClose={onClose}>
      <ErrorAlert error={error} />
      {!manifest && !error && <p className="muted" style={{ margin: 0 }}>{t('common.loading')}</p>}
      {manifest?.addons.length === 0 && <p className="muted" style={{ margin: 0 }}>{t('backups.noAddons')}</p>}
      {manifest && manifest.addons.length > 0 && (
        <div className="file-list">
          {manifest.addons.map((addon) => (
            <div key={`${addon.kind}/${addon.file}`} className="slot backup-row">
              <div className="backup-info">
                <span>
                  {addon.title || addon.file} {addon.version && <span className="muted">{addon.version}</span>}
                </span>
                <span className="muted small">
                  {[addon.title && addon.file, formatBytes(addon.size, i18n.language), !addon.enabled && t('addons.disabled')].filter(Boolean).join(' · ')}
                </span>
              </div>
              <span className="small" style={{ color: addon.saved ? 'var(--green)' : 'var(--aqua)' }}>
                {t(addon.saved ? 'backups.addonSaved' : 'backups.addonListed')}
              </span>
            </div>
          ))}
        </div>
      )}
      <div style={{ display: 'flex', justifyContent: 'flex-end' }}>
        <button type="button" className="btn" onClick={onClose}>
          {t('common.close')}
        </button>
      </div>
    </Modal>
  )
}
