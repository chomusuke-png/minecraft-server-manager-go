import { type FormEvent, useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api, type Grants, type Permission, type PermissionInfo, type Role, type User } from '../api'
import { ErrorAlert, Modal, PlayerAvatar } from '../components/ui'
import { useSession } from '../session'

// sin letras que se confunden al dictarla
const passwordAlphabet = 'abcdefghjkmnpqrstuvwxyz23456789'

function randomPassword(): string {
  // el alfabeto tiene 31 letras: con 5 bits alcanza, y el que sobra se descarta
  let password = ''
  while (password.length < 12) {
    const value = crypto.getRandomValues(new Uint8Array(1))[0] & 31
    if (value < passwordAlphabet.length) password += passwordAlphabet[value]
  }
  return password
}

type Dialog = { kind: 'create' } | { kind: 'edit'; user: User } | { kind: 'reset'; user: User } | { kind: 'role'; role?: Role }

export function UsersPage() {
  const { t } = useTranslation()
  const { username } = useSession()
  const [users, setUsers] = useState<User[] | null>(null)
  const [roles, setRoles] = useState<Role[]>([])
  const [permissions, setPermissions] = useState<PermissionInfo[]>([])
  const [instances, setInstances] = useState<string[]>([])
  const [error, setError] = useState<unknown>(null)
  const [dialog, setDialog] = useState<Dialog | null>(null)

  const load = useCallback(
    () =>
      Promise.all([api.users(), api.roles(), api.instances()]).then(([list, available, found]) => {
        setUsers(list)
        setRoles(available.roles)
        setPermissions(available.permissions)
        setInstances(found.map((instance) => instance.name))
      }, setError),
    [],
  )
  useEffect(() => {
    void load()
  }, [load])

  const close = useCallback(() => setDialog(null), [])
  const done = useCallback(() => {
    setDialog(null)
    void load()
  }, [load])

  async function remove(question: string, action: () => Promise<unknown>) {
    if (!window.confirm(question)) return
    setError(null)
    try {
      await action()
      await load()
    } catch (err) {
      setError(err)
    }
  }

  return (
    <>
      <header className="page-header">
        <div>
          <h1 className="page-title">{t('users.title')}</h1>
          <p className="muted shadow" style={{ margin: '4px 0 0' }}>
            {t('users.subtitle')}
          </p>
        </div>
        <button type="button" className="btn btn-green" onClick={() => setDialog({ kind: 'create' })}>
          + {t('users.new')}
        </button>
      </header>
      <ErrorAlert error={error} />
      {!users && !error && <p className="shadow">{t('common.loading')}</p>}

      {users && (
        <section className="panel">
          <div className="grass-edge" />
          <div className="section">
            {users.map((user) => (
              <div key={user.username} className="slot" style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 12, padding: '8px 10px' }}>
                <PlayerAvatar name={user.username} size={28} />
                <div style={{ flex: '1 1 220px', minWidth: 0, display: 'flex', flexDirection: 'column', gap: 4 }}>
                  <span style={{ overflowWrap: 'anywhere' }}>
                    {user.username} {user.username === username && <span className="muted small">{t('users.you')}</span>}
                  </span>
                  <span className="small" style={{ color: user.admin ? 'var(--gold)' : 'var(--muted)', overflowWrap: 'anywhere' }}>
                    {user.admin ? t('users.admin') : access(user) || t('users.noAccess')}
                  </span>
                  {user.twoFactor && <span className="small" style={{ color: 'var(--green)' }}>{t('users.twoFactor')}</span>}
                  {user.mustChange && (
                    <span className="small" style={{ color: 'var(--yellow)' }}>
                      {t('users.pending')}
                    </span>
                  )}
                </div>
                <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6 }}>
                  <button type="button" className="btn btn-small" onClick={() => setDialog({ kind: 'edit', user })}>
                    {t('users.edit')}
                  </button>
                  {user.username !== username && (
                    <>
                      <button type="button" className="btn btn-small" onClick={() => setDialog({ kind: 'reset', user })}>
                        {t('users.reset')}
                      </button>
                      {user.twoFactor && (
                        <button
                          type="button"
                          className="btn btn-small"
                          onClick={() => void remove(t('users.confirmTwoFactor', { name: user.username }), () => api.updateUser(user.username, { removeTwoFactor: true }))}
                        >
                          {t('users.removeTwoFactor')}
                        </button>
                      )}
                      <button type="button" className="btn btn-red btn-small" onClick={() => void remove(t('users.confirmDelete', { name: user.username }), () => api.deleteUser(user.username))}>
                        {t('users.delete')}
                      </button>
                    </>
                  )}
                </div>
              </div>
            ))}
          </div>
        </section>
      )}

      {users && (
        <section className="panel">
          <div className="grass-edge" />
          <div className="section">
            <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', justifyContent: 'space-between', gap: 12 }}>
              <h2>{t('roles.title')}</h2>
              <button type="button" className="btn btn-green btn-small" onClick={() => setDialog({ kind: 'role' })}>
                + {t('roles.new')}
              </button>
            </div>
            <p className="muted" style={{ margin: 0 }}>
              {t(roles.length === 0 ? 'roles.empty' : 'roles.intro')}
            </p>
            {roles.map((role) => (
              <div key={role.id} className="slot" style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 12, padding: '8px 10px' }}>
                <div style={{ flex: '1 1 260px', minWidth: 0, display: 'flex', flexDirection: 'column', gap: 4 }}>
                  <span style={{ overflowWrap: 'anywhere' }}>
                    {role.name} <span className="muted small">({t('roles.used', { count: usedBy(role).length })})</span>
                  </span>
                  <span className="muted small">{role.permissions.map((id) => t(`perm.${id}`)).join(' · ') || t('roles.onlyView')}</span>
                </div>
                <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6 }}>
                  <button type="button" className="btn btn-small" onClick={() => setDialog({ kind: 'role', role })}>
                    {t('roles.edit')}
                  </button>
                  <button
                    type="button"
                    className="btn btn-red btn-small"
                    onClick={() => void remove(t(usedBy(role).length > 0 ? 'roles.confirmDeleteUsed' : 'roles.confirmDelete', { name: role.name, users: usedBy(role).join(', ') }), () => api.deleteRole(role.id))}
                  >
                    {t('users.delete')}
                  </button>
                </div>
              </div>
            ))}
          </div>
        </section>
      )}

      {dialog?.kind === 'create' && <UserModal roles={roles} permissions={permissions} instances={instances} onClose={close} onDone={done} />}
      {dialog?.kind === 'edit' && <UserModal user={dialog.user} roles={roles} permissions={permissions} instances={instances} onClose={close} onDone={done} />}
      {dialog?.kind === 'reset' && <ResetModal user={dialog.user} onClose={close} onDone={done} />}
      {dialog?.kind === 'role' && <RoleModal role={dialog.role} permissions={permissions} onClose={close} onDone={done} />}
    </>
  )

  function usedBy(role: Role): string[] {
    return (users ?? []).filter((user) => Object.values(user.instances).includes(role.id)).map((user) => user.username)
  }

  function access(user: User): string {
    return Object.entries(user.instances)
      .flatMap(([instance, id]) => roles.filter((role) => role.id === id).map((role) => `${instance}: ${role.name}`))
      .join(' · ')
  }
}

function PasswordField({ value, onChange }: { value: string; onChange: (value: string) => void }) {
  const { t } = useTranslation()
  return (
    <div className="form-row">
      <label htmlFor="user-password">{t('users.password')}</label>
      <div style={{ display: 'flex', gap: 8 }}>
        {/* a la vista: hay que pasarsela a la persona, y dura hasta que entre */}
        <input
          id="user-password"
          className="field"
          style={{ minWidth: 0 }}
          value={value}
          onChange={(e) => onChange(e.target.value)}
          autoComplete="off"
          spellCheck={false}
          minLength={8}
          aria-describedby="user-password-hint"
          required
        />
        <button type="button" className="btn" onClick={() => onChange(randomPassword())}>
          {t('users.generate')}
        </button>
      </div>
      <span id="user-password-hint" className="muted small">
        {t('users.passwordHint')}
      </span>
    </div>
  )
}

function Buttons({ busy, label, onClose }: { busy: boolean; label: string; onClose: () => void }) {
  const { t } = useTranslation()
  return (
    <div style={{ display: 'flex', gap: 10, justifyContent: 'flex-end' }}>
      <button type="button" className="btn" onClick={onClose}>
        {t('common.cancel')}
      </button>
      <button type="submit" className="btn btn-green" disabled={busy}>
        {label}
      </button>
    </div>
  )
}

function RoleModal({ role, permissions, onClose, onDone }: { role?: Role; permissions: PermissionInfo[]; onClose: () => void; onDone: () => void }) {
  const { t, i18n } = useTranslation()
  const [name, setName] = useState(role?.name ?? '')
  const [chosen, setChosen] = useState<Permission[]>(role?.permissions ?? [])
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)
  const included = permissions.filter((info) => chosen.includes(info.id)).map((info) => info.requires)
  const runsCode = permissions.some((info) => info.runsCode && chosen.includes(info.id))

  function toggle(id: Permission) {
    setChosen((current) => (current.includes(id) ? current.filter((each) => each !== id) : [...current, id]))
  }

  async function submit(event: FormEvent) {
    event.preventDefault()
    setBusy(true)
    setError(null)
    try {
      const body = { name: name.trim(), permissions: chosen }
      if (role) await api.updateRole(role.id, body)
      else await api.createRole(body)
      onDone()
    } catch (err) {
      setError(err)
      setBusy(false)
    }
  }

  return (
    <Modal title={role ? t('roles.editTitle', { name: role.name }) : t('roles.new')} onClose={onClose}>
      <form className="form" onSubmit={submit}>
        <ErrorAlert error={error} />
        <div className="form-row">
          <label htmlFor="role-name">{t('roles.name')}</label>
          <input id="role-name" className="field" value={name} onChange={(e) => setName(e.target.value)} maxLength={32} autoComplete="off" required />
        </div>
        <fieldset style={{ border: 0, padding: 0, margin: 0, minWidth: 0 }}>
          <legend className="muted" style={{ padding: 0 }}>
            {t('roles.permissions')}
          </legend>
          {permissions.map((info) => (
            <label key={info.id} className="check" style={{ padding: '4px 0' }}>
              <input
                type="checkbox"
                checked={chosen.includes(info.id) || included.includes(info.id)}
                disabled={included.includes(info.id)}
                onChange={() => toggle(info.id)}
                style={{ flex: 'none' }}
              />
              <span>
                {t(`perm.${info.id}`)}
                {i18n.exists(`perm.${info.id}.hint`) && (
                  <span className="muted small" style={{ display: 'block' }}>
                    {t(`perm.${info.id}.hint`)}
                  </span>
                )}
              </span>
            </label>
          ))}
        </fieldset>
        <p className="muted small" style={{ margin: 0 }}>
          {t('roles.always')}
        </p>
        {runsCode && (
          <div className="alert alert-warn" role="status">
            {t('users.codeWarning')}
          </div>
        )}
        <Buttons busy={busy} label={role ? t('common.save') : t('roles.create')} onClose={onClose} />
      </form>
    </Modal>
  )
}

function UserModal({
  user,
  roles,
  permissions,
  instances,
  onClose,
  onDone,
}: {
  user?: User
  roles: Role[]
  permissions: PermissionInfo[]
  instances: string[]
  onClose: () => void
  onDone: () => void
}) {
  const { t } = useTranslation()
  const [username, setUsername] = useState(user?.username ?? '')
  const [password, setPassword] = useState(randomPassword)
  const [admin, setAdmin] = useState(user?.admin ?? false)
  const [grants, setGrants] = useState<Grants>(() =>
    Object.fromEntries(instances.map((name) => [name, roles.find((role) => role.id === user?.instances[name])?.id ?? ''])),
  )
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)
  const runsCode =
    admin ||
    roles.some((role) => Object.values(grants).includes(role.id) && permissions.some((info) => info.runsCode && role.permissions.includes(info.id)))

  async function submit(event: FormEvent) {
    event.preventDefault()
    setBusy(true)
    setError(null)
    try {
      if (user) await api.updateUser(user.username, { admin, instances: grants })
      else await api.createUser({ username: username.trim(), password, admin, instances: grants })
      onDone()
    } catch (err) {
      setError(err)
      setBusy(false)
    }
  }

  return (
    <Modal title={user ? t('users.editTitle', { name: user.username }) : t('users.new')} onClose={onClose}>
      <form className="form" onSubmit={submit}>
        <ErrorAlert error={error} />
        {!user && (
          <>
            <div className="form-row">
              <label htmlFor="user-name">{t('login.username')}</label>
              <input id="user-name" className="field" value={username} onChange={(e) => setUsername(e.target.value)} maxLength={32} autoComplete="off" spellCheck={false} required />
            </div>
            <PasswordField value={password} onChange={setPassword} />
          </>
        )}
        <label className="check">
          <input type="checkbox" checked={admin} onChange={(e) => setAdmin(e.target.checked)} />
          <span>
            {t('users.admin')}
            <span className="muted small" style={{ display: 'block' }}>
              {t('users.adminHint')}
            </span>
          </span>
        </label>
        {!admin && (instances.length === 0 || roles.length === 0) && (
          <p className="muted" style={{ margin: 0 }}>{t(instances.length === 0 ? 'users.noInstances' : 'users.noRoles')}</p>
        )}
        {!admin &&
          roles.length > 0 &&
          instances.map((name) => (
            <div key={name} className="form-row">
              <label htmlFor={`role-${name}`} style={{ overflowWrap: 'anywhere' }}>
                {name}
              </label>
              <select id={`role-${name}`} className="field" value={grants[name]} onChange={(e) => setGrants((current) => ({ ...current, [name]: e.target.value }))}>
                <option value="">{t('users.noAccess')}</option>
                {roles.map((role) => (
                  <option key={role.id} value={role.id}>
                    {role.name}
                  </option>
                ))}
              </select>
            </div>
          ))}
        {runsCode && (
          <div className="alert alert-warn" role="status">
            {t('users.codeWarning')}
          </div>
        )}
        <Buttons busy={busy} label={user ? t('common.save') : t('users.create')} onClose={onClose} />
      </form>
    </Modal>
  )
}

function ResetModal({ user, onClose, onDone }: { user: User; onClose: () => void; onDone: () => void }) {
  const { t } = useTranslation()
  const [password, setPassword] = useState(randomPassword)
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)

  async function submit(event: FormEvent) {
    event.preventDefault()
    setBusy(true)
    setError(null)
    try {
      await api.updateUser(user.username, { password })
      onDone()
    } catch (err) {
      setError(err)
      setBusy(false)
    }
  }

  return (
    <Modal title={t('users.resetTitle', { name: user.username })} onClose={onClose}>
      <form className="form" onSubmit={submit}>
        <p className="muted" style={{ margin: 0 }}>
          {t('users.resetHint')}
        </p>
        <ErrorAlert error={error} />
        <PasswordField value={password} onChange={setPassword} />
        <Buttons busy={busy} label={t('users.reset')} onClose={onClose} />
      </form>
    </Modal>
  )
}
