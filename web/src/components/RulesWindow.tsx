import { type FormEvent, useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api, type GameRule, type GameRules, type Instance } from '../api'
import { PixelIcon } from './PixelIcon'
import { commonOrder, ruleId, shortName } from './ruleNames'
import { ErrorAlert, Modal } from './ui'

type Draft = boolean | string

const isNumber = /^-?\d{1,10}$/

export function RulesWindow({ instance, world, onClose }: { instance: Instance; world: string; onClose: () => void }) {
  const { t, i18n } = useTranslation()
  const [state, setState] = useState<GameRules | null>(null)
  const [changes, setChanges] = useState<Record<string, Draft>>({})
  const [search, setSearch] = useState('')
  const [error, setError] = useState<unknown>(null)
  const [saving, setSaving] = useState(false)
  const [saved, setSaved] = useState(false)
  const { name } = instance
  const running = instance.status.state === 'running'

  const load = useCallback(() => api.rules(name).then(setState), [name])
  useEffect(() => {
    let current = true
    api.rules(name).then(
      (found) => {
        if (!current) return
        setState(found)
        setError(null)
      },
      (err) => current && setError(err),
    )
    return () => {
      current = false
    }
  }, [name, running])

  const label = (rule: GameRule) => {
    const key = `rule.${ruleId(rule.name)}`
    return i18n.exists(key) ? t(key) : shortName(rule.name)
  }

  function change(rule: GameRule, value: Draft) {
    setSaved(false)
    setChanges((last) => {
      const next = { ...last, [rule.name]: value }
      // si las dimensiones no coinciden, guardar el mismo valor las iguala
      if (String(rule.value) === String(value) && !rule.differs) delete next[rule.name]
      return next
    })
  }

  async function submit(event: FormEvent) {
    event.preventDefault()
    setSaving(true)
    setError(null)
    setSaved(false)
    const values = Object.fromEntries(Object.entries(changes).map(([rule, value]) => [rule, typeof value === 'string' ? Number(value) : value]))
    try {
      setState(await api.changeRules(name, values))
      setChanges({})
      setSaved(true)
    } catch (err) {
      setError(err)
      // pueden haber quedado algunas
      await load().catch(() => undefined)
    }
    setSaving(false)
  }

  const editable = running && state?.running === true && !saving
  const pending = Object.keys(changes).length
  const invalid = Object.values(changes).some((value) => typeof value === 'string' && !isNumber.test(value))
  const rules = (state?.rules ?? []).map((rule) => ({ rule, text: label(rule), order: commonOrder(rule.name) }))
  const query = search.trim().toLowerCase()
  const common = rules.filter((item) => item.order >= 0).sort((a, b) => a.order - b.order)
  const others = rules
    .filter((item) => item.order < 0)
    .filter((item) => !query || item.text.toLowerCase().includes(query) || item.rule.name.toLowerCase().includes(query))
    .sort((a, b) => a.text.localeCompare(b.text, i18n.language))

  function row({ rule, text }: { rule: GameRule; text: string }) {
    const value = changes[rule.name] ?? rule.value
    const id = `rule-${rule.name}`
    return (
      <div key={rule.name} className={`slot rule-row${rule.name in changes ? ' rule-changed' : ''}`}>
        <label htmlFor={id} className="connection-name">
          <span>{text}</span>
          {text !== shortName(rule.name) && <span className="muted small">{shortName(rule.name)}</span>}
        </label>
        {rule.differs && !(rule.name in changes) && (
          <span className="rule-differs small">
            {t('rules.differs')}
            <button type="button" className="btn btn-small" disabled={!editable} onClick={() => change(rule, typeof rule.value === 'boolean' ? rule.value : String(rule.value))}>
              {t('rules.match')}
            </button>
          </span>
        )}
        {typeof value === 'boolean' ? (
          <input id={id} type="checkbox" checked={value} disabled={!editable} onChange={(event) => change(rule, event.target.checked)} />
        ) : (
          <input
            id={id}
            className="field"
            inputMode="numeric"
            autoComplete="off"
            value={String(value)}
            disabled={!editable}
            aria-invalid={!isNumber.test(String(value))}
            onChange={(event) => change(rule, event.target.value.trim())}
          />
        )}
      </div>
    )
  }

  return (
    <Modal
      wide
      title={t('rules.of', { name: world })}
      actions={
        <button type="button" className="toast-close" aria-label={t('common.close')} onClick={onClose}>
          <PixelIcon name="close" />
        </button>
      }
      onClose={onClose}
    >
      <form className="form rules" onSubmit={submit}>
        <p className="muted small" style={{ margin: 0 }}>
          {t('rules.intro')}
        </p>
        {!state && <ErrorAlert error={error} />}
        {!state && !error && <p className="muted" style={{ margin: 0 }}>{t('common.loading')}</p>}
        {state && !running && <div className="alert alert-warn">{t('rules.notRunning')}</div>}
        {state && rules.length === 0 && <p className="muted" style={{ margin: 0 }}>{t('rules.none')}</p>}
        {state && rules.length > 0 && (
          <>
            <div className="file-list">{common.map(row)}</div>
            <h3 style={{ margin: 0 }}>{t('rules.others')}</h3>
            <label className="visually-hidden" htmlFor="rules-search">
              {t('rules.search')}
            </label>
            <span className="search-field">
              <PixelIcon name="search" />
              <input
                id="rules-search"
                className="field"
                type="search"
                placeholder={t('rules.search')}
                value={search}
                onChange={(event) => setSearch(event.target.value)}
                // si no, buscar guardaria los cambios
                onKeyDown={(event) => event.key === 'Enter' && event.preventDefault()}
              />
            </span>
            <div className="file-list">{others.map(row)}</div>
            {others.length === 0 && <p className="muted" style={{ margin: 0 }}>{t('rules.noMatch')}</p>}
            <div className="sticky-actions">
              <ErrorAlert error={error} />
              <button type="submit" className="btn btn-green" disabled={!editable || pending === 0 || invalid}>
                {t(saving ? 'rules.saving' : 'props.save')}
              </button>
              {saved && (
                <span className="small" role="status" style={{ color: 'var(--green)' }}>
                  {t('rules.saved')}
                </span>
              )}
              {pending > 0 && !saving && (
                <>
                  <button type="button" className="btn" onClick={() => setChanges({})}>
                    {t('props.discard')}
                  </button>
                  <span className="small" style={{ color: 'var(--yellow)' }}>
                    {t(invalid ? 'rules.onlyNumbers' : 'rules.changed', { count: pending })}
                  </span>
                </>
              )}
            </div>
          </>
        )}
      </form>
    </Modal>
  )
}
