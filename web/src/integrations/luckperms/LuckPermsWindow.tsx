import { type FormEvent, type ReactNode, useCallback, useEffect, useId, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api } from '../../api'
import { duration } from '../../components/helpers'
import { PixelIcon } from '../../components/PixelIcon'
import { ErrorAlert, Modal } from '../../components/ui'
import type { IntegrationWindowProps } from '../types'
import { defaultGroup, type Group, type GroupPlayer, integrationID, type Limits, type LuckPermsState, type Permission } from './types'
import './style.css'

const tabs = ['groups', 'players', 'editor'] as const
type Tab = (typeof tabs)[number]

// Run hace un cambio y dice si salio bien
type Run = (action: string, input: object, done: string) => Promise<boolean>

const durations = ['', '7d', '30d']
// con mas jugadores hay que buscar
const maxPlayers = 50
const waitingMs = 2000

// los mismos formatos que valida el backend
const groupPattern = /^[a-z0-9_-]{1,36}$/
const permissionPattern = /^[^\s"']{1,200}$/
const playerPattern = /^[.*]?[A-Za-z0-9_]{1,16}$/

// LuckPermsWindow maneja los grupos de LuckPerms y quien esta en cada uno. lo
// demas se hace en su editor web
export function LuckPermsWindow({ instance, player, onClose }: IntegrationWindowProps) {
  const { t } = useTranslation()
  const [state, setState] = useState<LuckPermsState | null>(null)
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)
  const [done, setDone] = useState('')
  const [tab, setTab] = useState<Tab>(player ? 'players' : 'groups')
  // lo que se cambio en el editor web no avisa: se vuelve a leer al salir de ahi
  const edited = useRef(false)
  const { name } = instance

  const load = useCallback(async () => {
    setBusy(true)
    setError(null)
    try {
      setState(await api.integration<LuckPermsState>(name, integrationID))
    } catch (err) {
      setError(err)
    }
    setBusy(false)
  }, [name])

  // leer deja unas lineas en la consola, asi que solo se hace al abrir, con cada
  // cambio y cuando se pide
  const running = instance.status.state === 'running'
  useEffect(() => {
    void load()
  }, [load, running])

  const run: Run = async (action, input, message) => {
    setBusy(true)
    setError(null)
    setDone('')
    let ok = true
    try {
      setState(await api.runIntegration<LuckPermsState>(name, integrationID, action, input))
      setDone(message)
    } catch (err) {
      setError(err)
      ok = false
    }
    setBusy(false)
    return ok
  }

  function choose(next: Tab) {
    setTab(next)
    setDone('')
    setError(null)
    if (next !== 'editor' && edited.current) {
      edited.current = false
      void load()
    }
  }

  return (
    <Modal
      wide
      title={t('luckperms.title')}
      actions={
        <button type="button" className="toast-close" aria-label={t('common.close')} onClick={onClose}>
          <PixelIcon name="close" />
        </button>
      }
      onClose={onClose}
    >
      <p className="muted" style={{ margin: 0 }}>{t('luckperms.about')}</p>
      {state?.running && (
        <div className="win-head">
          <div className="tabs" role="tablist" aria-label={t('luckperms.title')}>
            {tabs.map((id) => (
              <button key={id} type="button" role="tab" className="btn btn-small" aria-selected={tab === id} onClick={() => choose(id)}>
                {t(`luckperms.tab.${id}`)}
              </button>
            ))}
          </div>
          {tab !== 'editor' && (
            <button type="button" className="btn btn-small btn-icon" aria-label={t('luckperms.reload')} title={t('luckperms.reload')} disabled={busy} onClick={() => void load()}>
              <PixelIcon name="reload" />
            </button>
          )}
        </div>
      )}
      <ErrorAlert error={error} />
      <p className="lp-done" role="status">{busy ? t(state ? 'luckperms.working' : 'common.loading') : done}</p>
      {state && !state.running && <div className="alert alert-warn">{t('luckperms.notRunning')}</div>}
      {state?.running && tab === 'groups' && <Groups groups={state.groups} busy={busy} run={run} />}
      {state?.running && tab === 'players' && <PlayerGroups state={state} initial={player ?? ''} busy={busy} run={run} />}
      {state?.running && tab === 'editor' && (
        <WebEditor
          name={name}
          onError={setError}
          onOpen={() => {
            edited.current = true
          }}
        />
      )}
    </Modal>
  )
}

function Groups({ groups, busy, run }: { groups: Group[]; busy: boolean; run: Run }) {
  const { t } = useTranslation()
  const [open, setOpen] = useState<string | null>(null)

  return (
    <>
      <div className="file-list">
        {groups.map((group) => (
          <div key={group.name} className="slot win-item">
            <div className="win-row">
              <div className="win-name">
                <span>{group.name}</span>
                <span className="muted small">
                  {[
                    group.name === defaultGroup && t('luckperms.everyone'),
                    group.weight > 0 && t('luckperms.weight', { weight: group.weight }),
                    group.parents.length > 0 && t('luckperms.inherits', { groups: group.parents.join(', ') }),
                    group.name !== defaultGroup && t('luckperms.members', { count: group.members }),
                  ]
                    .filter(Boolean)
                    .join(' · ')}
                </span>
              </div>
              <button type="button" className="btn btn-small" aria-expanded={open === group.name} aria-label={t('luckperms.permissionsOf', { group: group.name })} onClick={() => setOpen(open === group.name ? null : group.name)}>
                {t(open === group.name ? 'luckperms.hide' : 'luckperms.permissions')}
              </button>
              {group.name !== defaultGroup && (
                <button
                  type="button"
                  className="btn btn-red btn-small"
                  aria-label={t('luckperms.deleteGroup', { group: group.name })}
                  disabled={busy}
                  onClick={() => {
                    if (window.confirm(t('luckperms.confirmDelete', { group: group.name, count: group.members }))) {
                      void run('delete-group', { group: group.name }, t('luckperms.done.deleted', { group: group.name }))
                    }
                  }}
                >
                  {t('luckperms.delete')}
                </button>
              )}
            </div>
            {open === group.name && <Permissions group={group} busy={busy} run={run} />}
          </div>
        ))}
      </div>
      <AddForm
        label={t('luckperms.newGroup')}
        placeholder="vip"
        button={t('luckperms.create')}
        busy={busy}
        check={(value) => {
          if (!groupPattern.test(value.toLowerCase())) return t('luckperms.groupInvalid')
          return groups.some((group) => group.name === value.toLowerCase()) ? t('luckperms.groupExists') : ''
        }}
        onAdd={(value) => run('create-group', { group: value.toLowerCase() }, t('luckperms.done.created', { group: value.toLowerCase() }))}
      />
    </>
  )
}

function Permissions({ group, busy, run }: { group: Group; busy: boolean; run: Run }) {
  const { t } = useTranslation()
  const all = group.permissions.some((permission) => permission.key === '*' && permission.value)

  function toggle({ key, value }: Permission) {
    void run('set-permission', { group: group.name, permission: key, value: !value }, t('luckperms.done.changed', { permission: key }))
  }

  return (
    <div className="win-stack">
      {all && <div className="alert alert-warn">{t('luckperms.all')}</div>}
      {group.permissions.length === 0 && <p className="muted small" style={{ margin: 0 }}>{t('luckperms.noPermissions')}</p>}
      {group.permissions.map((permission, index) => (
        <div key={`${permission.key}/${index}`} className="win-row">
          <div className="win-name">
            <span>{permission.key}</span>
            <LimitsNote limits={permission} />
          </div>
          {permission.scoped || permission.expires ? (
            <span className="small" style={{ color: permission.value ? '#b9f5c2' : '#ffc4bc' }}>{t(permission.value ? 'luckperms.allowed' : 'luckperms.denied')}</span>
          ) : (
            <button
              type="button"
              className="btn btn-small"
              style={{ color: permission.value ? '#b9f5c2' : '#ffc4bc' }}
              aria-label={t(permission.value ? 'luckperms.deny' : 'luckperms.allow', { permission: permission.key })}
              title={t(permission.value ? 'luckperms.deny' : 'luckperms.allow', { permission: permission.key })}
              disabled={busy}
              onClick={() => toggle(permission)}
            >
              {t(permission.value ? 'luckperms.allowed' : 'luckperms.denied')}
            </button>
          )}
          {!permission.scoped && (
            <RemoveButton
              label={t('luckperms.removePermission', { permission: permission.key })}
              disabled={busy}
              onClick={() =>
                void run('unset-permission', { group: group.name, permission: permission.key, temporary: Boolean(permission.expires) }, t('luckperms.done.unset', { permission: permission.key, group: group.name }))
              }
            />
          )}
        </div>
      ))}
      {group.permissions.some((permission) => !permission.value) && <p className="muted small" style={{ margin: 0 }}>{t('luckperms.deniedHint')}</p>}
      <AddForm
        label={t('luckperms.newPermission')}
        placeholder="essentials.fly"
        button={t('luckperms.add')}
        busy={busy}
        check={(value) => {
          if (!permissionPattern.test(value)) return t('luckperms.permissionInvalid')
          return group.permissions.some((permission) => permission.key === value && !permission.scoped && !permission.expires) ? t('luckperms.permissionExists') : ''
        }}
        onAdd={(value) => run('set-permission', { group: group.name, permission: value, value: true }, t('luckperms.done.set', { permission: value, group: group.name }))}
      />
    </div>
  )
}

function PlayerGroups({ state, initial, busy, run }: { state: LuckPermsState; initial: string; busy: boolean; run: Run }) {
  const { t } = useTranslation()
  const [search, setSearch] = useState(initial)
  const id = useId()
  const text = search.trim()
  const found = state.players.filter((player) => player.name.toLowerCase().includes(text.toLowerCase()))
  const groups = state.groups.filter((group) => group.name !== defaultGroup).map((group) => group.name)
  const missing = playerPattern.test(text) && !state.players.some((player) => player.name.toLowerCase() === text.toLowerCase())

  return (
    <>
      <div className="form-row">
        <label htmlFor={id}>{t('luckperms.search')}</label>
        <input id={id} className="field" value={search} onChange={(event) => setSearch(event.target.value)} placeholder={t('players.name')} maxLength={40} autoComplete="off" spellCheck={false} />
      </div>
      {groups.length === 0 && <div className="alert alert-info">{t('luckperms.noGroups')}</div>}
      {state.players.length === 0 && text === '' && <p className="muted" style={{ margin: 0 }}>{t('luckperms.noPlayers')}</p>}
      <div className="file-list">
        {found.slice(0, maxPlayers).map((player) => (
          <PlayerItem key={player.id} player={player} groups={groups} busy={busy} run={run} />
        ))}
        {/* alguien que no esta en ninguna lista del servidor: LuckPerms dice si lo conoce */}
        {missing && groups.length > 0 && (
          <div className="slot win-item">
            <div className="win-name">
              <span>{text}</span>
              <span className="muted small">{t('luckperms.unlisted')}</span>
            </div>
            <JoinForm player={text} name={text} groups={groups} busy={busy} run={run} />
          </div>
        )}
      </div>
      {found.length > maxPlayers && <p className="muted small" style={{ margin: 0 }}>{t('luckperms.more', { count: found.length - maxPlayers })}</p>}
    </>
  )
}

function PlayerItem({ player, groups, busy, run }: { player: GroupPlayer; groups: string[]; busy: boolean; run: Run }) {
  const { t } = useTranslation()
  const free = groups.filter((name) => !player.groups.some((group) => group.name === name && !group.scoped))

  return (
    <div className="slot win-item">
      <div className="win-row">
        <span className="win-name">{player.name}</span>
        {player.online && <span className="small" style={{ color: 'var(--green)' }}>{t('luckperms.online')}</span>}
      </div>
      <div className="win-row">
        {player.groups.length === 0 && <span className="muted small">{t('luckperms.onlyDefault')}</span>}
        {player.groups.map((group, index) => (
          <span key={`${group.name}/${index}`} className="lp-group">
            <span>{group.name}</span>
            <LimitsNote limits={group} />
            {!group.scoped && (
              <RemoveButton
                label={t('luckperms.removePlayer', { player: player.name, group: group.name })}
                disabled={busy}
                onClick={() => void run('remove-player', { player: player.id, group: group.name, temporary: Boolean(group.expires) }, t('luckperms.done.left', { player: player.name, group: group.name }))}
              />
            )}
          </span>
        ))}
      </div>
      {free.length > 0 && <JoinForm key={free.join('/')} player={player.id} name={player.name} groups={free} busy={busy} run={run} />}
    </div>
  )
}

function JoinForm({ player, name, groups, busy, run }: { player: string; name: string; groups: string[]; busy: boolean; run: Run }) {
  const { t } = useTranslation()
  const [group, setGroup] = useState(groups[0])
  const [time, setTime] = useState('')

  function submit(event: FormEvent) {
    event.preventDefault()
    void run('add-player', { player, group, duration: time }, t('luckperms.done.joined', { player: name, group }))
  }

  return (
    <form className="win-row" onSubmit={submit}>
      <select className="field" aria-label={t('luckperms.groupFor', { player: name })} value={group} onChange={(event) => setGroup(event.target.value)}>
        {groups.map((item) => (
          <option key={item} value={item}>
            {item}
          </option>
        ))}
      </select>
      <select className="field" aria-label={t('luckperms.timeFor', { player: name })} value={time} onChange={(event) => setTime(event.target.value)}>
        {durations.map((item) => (
          <option key={item} value={item}>
            {t(`luckperms.time.${item || 'forever'}`)}
          </option>
        ))}
      </select>
      <button type="submit" className="btn btn-green btn-small" disabled={busy}>
        {t('luckperms.add')}
      </button>
    </form>
  )
}

interface Waiting {
  session: string
  browser: string
}

function WebEditor({ name, onError, onOpen }: { name: string; onError: (error: unknown) => void; onOpen: () => void }) {
  const { t } = useTranslation()
  const [url, setURL] = useState('')
  const [opening, setOpening] = useState(false)
  const [waiting, setWaiting] = useState<Waiting | null>(null)
  const [trusted, setTrusted] = useState(false)

  // la primera vez en cada navegador, LuckPerms pregunta por la consola si confia
  useEffect(() => {
    if (!url) return
    const timer = setInterval(() => {
      api.runIntegration<Waiting>(name, integrationID, 'editor-status', {}).then(
        (found) => setWaiting(found.session ? found : null),
        () => {},
      )
    }, waitingMs)
    return () => clearInterval(timer)
  }, [name, url])

  async function open() {
    setOpening(true)
    setTrusted(false)
    setWaiting(null)
    setURL('')
    onError(null)
    // se abre ya y no al tener la direccion, porque el navegador la bloquearia
    const page = window.open('', '_blank')
    if (page) page.opener = null
    try {
      const editor = await api.runIntegration<{ url: string }>(name, integrationID, 'editor', {})
      if (page) page.location.href = editor.url
      setURL(editor.url)
      onOpen()
    } catch (err) {
      page?.close()
      onError(err)
    }
    setOpening(false)
  }

  async function trust(session: string) {
    onError(null)
    try {
      await api.runIntegration(name, integrationID, 'trust', { session })
      setWaiting(null)
      setTrusted(true)
    } catch (err) {
      onError(err)
    }
  }

  return (
    <>
      <p style={{ margin: 0 }}>{t('luckperms.editor.about')}</p>
      <div className="alert alert-warn">{t('luckperms.editor.upload')}</div>
      <div className="win-row">
        <button type="button" className="btn btn-green" disabled={opening} onClick={() => void open()}>
          {t(opening ? 'luckperms.editor.opening' : 'luckperms.editor.open')}
        </button>
        {url && (
          <a className="lp-link" href={url} target="_blank" rel="noreferrer">
            {t('luckperms.editor.link')}
          </a>
        )}
      </div>
      {waiting && (
        <div className="alert alert-warn win-stack" role="alert">
          <span>{t(waiting.browser ? 'luckperms.editor.trustBrowser' : 'luckperms.editor.trust', { browser: waiting.browser, code: waiting.session })}</span>
          <div>
            <button type="button" className="btn btn-green btn-small" onClick={() => void trust(waiting.session)}>
              {t('luckperms.editor.isMe')}
            </button>
          </div>
        </div>
      )}
      {trusted && !waiting && <p role="status" style={{ margin: 0, color: 'var(--green)' }}>{t('luckperms.editor.trusted')}</p>}
    </>
  )
}

function LimitsNote({ limits }: { limits: Limits }) {
  const { t } = useTranslation()
  const [now] = useState(() => Date.now() / 1000)
  const left = Math.max(0, Math.round((limits.expires ?? 0) - now))
  const days = Math.round(left / 86400)
  const notes: ReactNode[] = [limits.expires && (days > 0 ? t('luckperms.daysLeft', { count: days }) : t('luckperms.left', { time: duration(left) })), limits.scoped && t('luckperms.scoped')].filter(Boolean)
  return notes.length > 0 ? <span className="muted small">{notes.join(' · ')}</span> : null
}

function RemoveButton({ label, disabled, onClick }: { label: string; disabled: boolean; onClick: () => void }) {
  return (
    <button type="button" className="btn btn-small lp-remove" aria-label={label} title={label} disabled={disabled} onClick={onClick}>
      <PixelIcon name="close" />
    </button>
  )
}

function AddForm({ label, placeholder, button, busy, check, onAdd }: { label: string; placeholder: string; button: string; busy: boolean; check: (value: string) => string; onAdd: (value: string) => Promise<boolean> }) {
  const [value, setValue] = useState('')
  const [problem, setProblem] = useState('')
  const id = useId()

  async function submit(event: FormEvent) {
    event.preventDefault()
    const text = value.trim()
    const found = check(text)
    setProblem(found)
    if (!found && (await onAdd(text))) setValue('')
  }

  return (
    <form className="form-row" onSubmit={(event) => void submit(event)}>
      <label htmlFor={id}>{label}</label>
      <div className="win-row">
        <input
          id={id}
          className="field"
          style={{ flex: '1 1 160px', width: 'auto', minWidth: 0 }}
          value={value}
          onChange={(event) => {
            setValue(event.target.value)
            setProblem('')
          }}
          placeholder={placeholder}
          aria-invalid={problem !== ''}
          aria-describedby={problem ? `${id}-problem` : undefined}
          maxLength={200}
          autoComplete="off"
          autoCapitalize="none"
          spellCheck={false}
        />
        <button type="submit" className="btn btn-green btn-small" disabled={busy || !value.trim()}>
          {button}
        </button>
      </div>
      {problem && (
        <span id={`${id}-problem`} className="small" role="alert" style={{ color: 'var(--red)' }}>
          {problem}
        </span>
      )}
    </form>
  )
}
