import { useTranslation } from 'react-i18next'
import type { Job } from '../api'
import { formatBytes } from './helpers'

export function JobBanner({ job }: { job: Job }) {
  const { t, i18n } = useTranslation()
  const labels: Record<Job['kind'], string> = {
    install: t('install.running'),
    java: t('java.running'),
    download: t('tool.downloading'),
    plugin: t('plugins.installing'),
    backup: t('backups.running'),
    'backup-auto': t('backups.running'),
    'backup-pin': t('backups.pinning'),
    'backup-check': t('backups.checking'),
    'backup-check-auto': t('backups.checking'),
    update: t('update.running'),
    restore: t('backups.restoring'),
    'backup-delete': t('backups.deleting'),
    world: t('worlds.importing'),
    mod: t('mods.installing'),
  }
  const progress = job.progress
  const percent = progress && progress.total > 0 ? Math.min(100, (progress.read / progress.total) * 100) : null

  return (
    <div className="alert alert-info" role="status" style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
      {/* al instalar, lo que avanza sin ser una descarga es la copia de antes */}
      <span>{job.kind === 'install' && progress && !progress.file ? t('install.backingUp') : labels[job.kind]}</span>
      {progress && (progress.file || progress.total > 0) && (
        <>
          <span className="small">
            {t(progress.file ? 'job.progress' : 'job.progressBytes', {
              file: progress.file,
              done: formatBytes(progress.read, i18n.language),
              total: progress.total > 0 ? formatBytes(progress.total, i18n.language) : '?',
            })}
          </span>
          {percent !== null && (
            <div className="slot bar" role="progressbar" aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(percent)}>
              <div style={{ width: `${percent}%` }} />
            </div>
          )}
        </>
      )}
    </div>
  )
}
