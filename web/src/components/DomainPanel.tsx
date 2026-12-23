import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api, type DomainCheck, type DomainRecords, type DomainStep, type Instance } from '../api'
import { ErrorAlert } from './ui'

const stepColor: Record<DomainStep['state'], string> = {
  ok: 'var(--green)',
  missing: 'var(--red)',
  wrong: 'var(--red)',
  proxied: 'var(--red)',
  stopped: 'var(--gold)',
  unknown: 'var(--gold)',
}

// DomainPanel es la guia para una instancia que ya tiene su dominio guardado
export function DomainPanel({ instance }: { instance: Instance }) {
  const { t } = useTranslation()
  return (
    <section className="panel">
      <div className="grass-edge" />
      <div className="section">
        <h2>{t('domain.title')}</h2>
        <DomainGuide
          key={`${instance.domain}:${instance.port}`}
          load={() => api.domainRecords(instance.name)}
          onCheck={() => api.checkDomain(instance.name)}
        />
      </div>
    </section>
  )
}

// DomainGuide dice que registros crear para que un dominio lleve al servidor, y
// si ya funcionan. los pide una sola vez: si cambia el dominio o el puerto hay
// que montarla de nuevo, con otra key
export function DomainGuide({ load, onCheck }: { load: () => Promise<DomainRecords>; onCheck: () => Promise<DomainCheck> }) {
  const { t } = useTranslation()
  const [records, setRecords] = useState<DomainRecords | null>(null)
  const [result, setResult] = useState<DomainCheck | null>(null)
  const [checking, setChecking] = useState(false)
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

  const step = (name: 'address' | 'service' | 'reach', found: DomainStep) => (
    <div className="slot domain-step">
      <span className="muted small">{t(`domain.step.${name}`)}</span>
      <span style={{ color: stepColor[found.state] }}>{t(`domain.${name}.${found.state}`, { found: found.found, ip: result?.publicIP, port: records?.port })}</span>
    </div>
  )

  return (
    <>
      <div className="alert alert-warn">{t('domain.exposed')}</div>

      <p style={{ margin: 0 }}>{t('domain.recordsIntro')}</p>
      {!records && !error && <p className="muted" style={{ margin: 0 }}>{t('common.loading')}</p>}
      {records?.records.map((record) => (
        <div key={record.type} className="slot domain-record">
          <span style={{ color: 'var(--gold)' }}>{record.type}</span>
          <Field label={t('domain.name')} value={record.name} />
          <Field label={t(record.type === 'SRV' ? 'domain.target' : 'domain.value')} value={record.value} />
          {record.type === 'SRV' && <Field label={t('domain.srvNumbers')} value={`${record.priority ?? 0} · ${record.weight ?? 0} · ${record.port}`} />}
        </div>
      ))}
      {records && (
        <p className="muted small" style={{ margin: 0 }}>
          {t('domain.cloudflare')}
        </p>
      )}
      {records && <p style={{ margin: 0 }}>{t('domain.router', { port: records.port })}</p>}

      <ErrorAlert error={error} />
      <div>
        <button type="button" className="btn btn-green" disabled={checking} onClick={() => void check()}>
          {t(checking ? 'domain.checking' : 'domain.check')}
        </button>
      </div>
      <p className="muted small" style={{ margin: 0 }}>
        {t('domain.checkHint')}
      </p>
      {result && (
        <div className="file-list" role="status">
          {step('address', result.address)}
          {step('service', result.service)}
          {step('reach', result.reach)}
        </div>
      )}
    </>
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
