import { useTranslation } from 'react-i18next'
import type { Job } from '../api'
import { JobBanner } from './JobBanner'
import { ErrorAlert } from './ui'
import type { PluginTarget } from './usePluginInstall'

// PluginStatus muestra como va la instalacion de un plugin
export function PluginStatus({ job, target, error }: { job: Job | null; target: PluginTarget | null; error: unknown }) {
  const { t } = useTranslation()
  return (
    <>
      <ErrorAlert error={error} />
      {job?.state === 'running' && <JobBanner job={job} />}
      {job?.state === 'failed' && job.error && (
        <div className="alert alert-error" role="alert">
          {job.error.message}{' '}
          {target?.url && (
            <a href={target.url} target="_blank" rel="noreferrer">
              {t('plugins.page')}
            </a>
          )}
        </div>
      )}
      {job?.state === 'succeeded' && (
        <div className="alert alert-info" role="status">
          {t('plugins.done', { name: target?.title })}
        </div>
      )}
    </>
  )
}
