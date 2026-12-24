import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router-dom'
import { api, type DomainCheck, type DomainRecords, type DomainStep, type Instance } from '../api'
import { useSession } from '../session'
import { ErrorAlert } from './ui'

const stepColor: Record<DomainStep['state'], string> = {
  ok: 'var(--green)',
  missing: 'var(--red)',
  wrong: 'var(--red)',
  proxied: 'var(--red)',
  stopped: 'var(--gold)',
  unknown: 'var(--gold)',
}

export function DomainPanel({ instance }: { instance: Instance }) {
  const { t } = useTranslation()
  return (
    <section className="panel">
      <div className="grass-edge" />
      <div className="section">
        <h2>{t('domain.title')}</h2>
        <DomainGuide
          key={[instance.domain, instance.port, instance.tunnel, instance.tunnelAddress, instance.status.tunnel.address, instance.domainReady].join()}
          tunnel={instance.tunnel}
          openPort={instance.openPort}
          router={instance.status.tunnel.router}
          onApply={(replace) => api.applyDomain(instance.name, replace)}
          load={() => api.domainRecords(instance.name)}
          onCheck={() => api.checkDomain(instance.name)}
        />
      </div>
    </section>
  )
}

// los pide una sola vez: si cambia el dominio o el puerto hay que montarla de
// nuevo, con otra key
export function DomainGuide({
  load,
  onCheck,
  onApply,
  openPort,
  router,
  tunnel = 'domain',
}: {
  load: () => Promise<DomainRecords>
  onCheck: () => Promise<DomainCheck>
  onApply?: (replace: boolean) => Promise<DomainRecords>
  openPort: boolean
  router?: Instance['status']['tunnel']['router']
  tunnel?: Instance['tunnel']
}) {
  const { t } = useTranslation()
  const [records, setRecords] = useState<DomainRecords | null>(null)
  const [result, setResult] = useState<DomainCheck | null>(null)
  const [checking, setChecking] = useState(false)
  const [applying, setApplying] = useState(false)
  const [error, setError] = useState<unknown>(null)

  useEffect(() => {
    let active = true
    load().then(
      (found) => {
        if (!active) return
        setError(null)
        setRecords(found)
      },
      (failure) => active && setError(failure),
    )
    return () => {
      active = false
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  async function check() {
    setError(null)
    setChecking(true)
    try {
      setResult(await onCheck())
    } catch (failure) {
      setError(failure)
    }
    setChecking(false)
  }

  async function apply(replace: boolean) {
    if (!onApply) return
    setError(null)
    setApplying(true)
    try {
      setRecords(await onApply(replace))
      setResult(null)
    } catch (failure) {
      setError(failure)
      load().then(setRecords, () => undefined)
    }
    setApplying(false)
  }

  const own = tunnel === 'domain'
  const waiting = records?.records.length === 0

  const step = (name: 'address' | 'service' | 'reach', found: DomainStep) => (
    <div className="slot domain-step">
      <span className="muted small">{t(`domain.step.${name}`)}</span>
      <span style={{ color: stepColor[found.state] }}>{t(`domain.${name}.${found.state}`, { found: found.found, ip: result?.publicIP, port: records?.port })}</span>
    </div>
  )

  return (
    <>
      {own && <div className="alert alert-warn">{t('domain.exposed')}</div>}

      {waiting && <p style={{ margin: 0 }}>{t(records.cloudflare ? 'domain.ngrokLater' : 'domain.ngrokNeedsToken')}</p>}
      {!waiting && <p style={{ margin: 0 }}>{t(records?.cloudflare?.state === 'current' ? 'domain.recordsAuto' : !own ? 'domain.tunnelIntro' : records?.cloudflare ? 'domain.recordsNeeded' : 'domain.recordsIntro')}</p>}
      {!records && !error && <p className="muted" style={{ margin: 0 }}>{t('common.loading')}</p>}
      {records?.records.map((record) => (
        <div key={record.type} className="slot domain-record">
          <span style={{ color: 'var(--gold)' }}>{record.type}</span>
          <Field label={t('domain.name')} value={record.name} />
          <Field label={t(record.type === 'SRV' ? 'domain.target' : 'domain.value')} value={record.value} />
          {record.type === 'SRV' && <Field label={t('domain.srvNumbers')} value={`${record.priority ?? 0} · ${record.weight ?? 0} · ${record.port}`} />}
        </div>
      ))}
      {records && !waiting && <CloudflareStatus records={records} applying={applying} onApply={onApply && ((replace) => void apply(replace))} />}
      {records && !waiting && !records.cloudflare && !records.automatic && (
        <p className="muted small" style={{ margin: 0 }}>
          {t('domain.cloudflare')}
        </p>
      )}
      {records && own && (
        <p style={{ margin: 0 }}>
          {t(openPort ? 'domain.routerAuto' : 'domain.router', { port: records.port })}
          {router && (
            <>
              {' '}
              <span style={{ color: router === 'open' ? 'var(--green)' : 'var(--red)' }}>{t(`domain.routerState.${router}`)}</span>
            </>
          )}
        </p>
      )}

      <ErrorAlert error={error} />
      <div>
        <button type="button" className="btn btn-green" disabled={checking || waiting} onClick={() => void check()}>
          {t(checking ? 'domain.checking' : 'domain.check')}
        </button>
      </div>
      <p className="muted small" style={{ margin: 0 }}>
        {t('domain.checkHint')}
      </p>
      {result && (
        <div className="file-list" role="status">
          {result.address && step('address', result.address)}
          {step('service', result.service)}
          {step('reach', result.reach)}
        </div>
      )}
    </>
  )
}

function CloudflareStatus({ records, applying, onApply }: { records: DomainRecords; applying: boolean; onApply?: (replace: boolean) => void }) {
  const { t } = useTranslation()
  const { admin } = useSession()
  const cloudflare = records.cloudflare
  if (!cloudflare) {
    return (
      <p className="muted small" style={{ margin: 0 }}>
        {t(records.automatic ? 'domain.autoLater' : 'domain.autoOffer')}
        {admin && !records.automatic && (
          <>
            {' '}
            <Link className="link" to="/settings/connections#cloudflare">
              {t('domain.autoSettings')}
            </Link>
          </>
        )}
      </p>
    )
  }
  if (cloudflare.error) return <div className="alert alert-error">{cloudflare.error}</div>
  if (cloudflare.state === 'current') return null
  const conflict = cloudflare.state === 'conflict'
  return (
    <>
      {conflict && (
        <div className="alert alert-warn">
          <p style={{ margin: 0 }}>{t(admin ? 'domain.conflict' : 'domain.conflictAskAdmin')}</p>
          {cloudflare.found?.map((found) => (
            <div key={`${found.type}${found.name}${found.value}`} style={{ overflowWrap: 'anywhere' }}>
              {found.type} · {found.name} → {found.value}
            </div>
          ))}
        </div>
      )}
      {(!conflict || admin) && (
        <div>
          <button type="button" className={conflict ? 'btn btn-red' : 'btn btn-green'} disabled={applying} onClick={() => onApply?.(conflict)}>
            {t(applying ? 'domain.applying' : conflict ? 'domain.replace' : cloudflare.state === 'outdated' ? 'domain.update' : 'domain.create')}
          </button>
        </div>
      )}
    </>
  )
}

export function OpenPortCheck({ checked, disabled, onChange }: { checked: boolean; disabled?: boolean; onChange: (open: boolean) => void }) {
  const { t } = useTranslation()
  return (
    <div>
      <label className="check">
        <input type="checkbox" checked={checked} disabled={disabled} onChange={(e) => onChange(e.target.checked)} aria-describedby="open-port-hint" />
        {t('settings.openPort')}
      </label>
      <span id="open-port-hint" className="muted small">
        {t('settings.openPortHint')}
      </span>
    </div>
  )
}

function Field({ label, value }: { label: string; value: string }) {
  return (
    <span className="domain-field">
      <span className="muted small">{label}</span>
      <span>{value}</span>
    </span>
  )
}
