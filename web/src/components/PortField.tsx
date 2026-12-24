import { type CSSProperties, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import type { PortUse } from '../api'
import { PixelIcon } from './PixelIcon'
import { ErrorAlert } from './ui'

const checkDelayMs = 350

// PortField es el campo de un puerto: avisa si ya esta usado, sin impedir
// guardarlo, y tiene un dado que pone uno libre al azar
export function PortField({
  id,
  label,
  labelStyle,
  value,
  hint,
  load,
  onChange,
}: {
  id: string
  label: string
  labelStyle?: CSSProperties
  value: string
  hint?: string
  // pregunta por un puerto. sin puerto, da uno libre. tiene que ser estable
  load: (port?: number) => Promise<PortUse>
  onChange: (port: string) => void
}) {
  const { t } = useTranslation()
  const [use, setUse] = useState<PortUse | null>(null)
  const [rolling, setRolling] = useState(false)
  const [error, setError] = useState<unknown>(null)
  const port = Number(value)
  const valid = Number.isInteger(port) && port >= 1 && port <= 65535

  useEffect(() => {
    if (!valid) return
    let active = true
    // si no se pudo averiguar, no se avisa
    const timer = setTimeout(() => void load(port).then((found) => active && setUse(found), () => undefined), checkDelayMs)
    return () => {
      active = false
      clearTimeout(timer)
    }
  }, [load, port, valid])

  async function roll() {
    setRolling(true)
    setError(null)
    try {
      const found = await load()
      setUse(found)
      onChange(String(found.port))
    } catch (failure) {
      setError(failure)
    }
    setRolling(false)
  }

  // lo que se supo de otro numero no cuenta
  const usedBy = valid && use?.port === port ? use.usedBy : undefined
  const warning = usedBy && (use?.instance ? t('port.instance', { port, name: use.instance }) : t(usedBy === 'program' ? 'port.program' : 'port.hidden', { port }))

  return (
    <div className="form-row">
      <label htmlFor={id} style={labelStyle}>
        {label}
      </label>
      <div className="port-field">
        <input id={id} type="number" min={1} max={65535} className="field" value={value} onChange={(event) => onChange(event.target.value)} aria-describedby={`${id}-help`} />
        <button type="button" className="btn btn-icon" disabled={rolling} aria-label={t('port.random')} title={t('port.random')} onClick={() => void roll()}>
          <PixelIcon name="dice" />
        </button>
      </div>
      <div id={`${id}-help`} className="port-help small">
        <span role="status" className="port-warning">
          {warning}
        </span>
        {hint && <span className="muted">{hint}</span>}
        <ErrorAlert error={error} />
      </div>
    </div>
  )
}
