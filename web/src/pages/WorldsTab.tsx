import { type FormEvent, useCallback, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { ApiError, api, type Instance, type World } from '../api'
import { DropHint } from '../components/DropHint'
import { formatBytes, isActive } from '../components/helpers'
import { PixelIcon } from '../components/PixelIcon'
import { RulesWindow } from '../components/RulesWindow'
import { ErrorAlert, Modal } from '../components/ui'
import { useFileDrop } from '../components/useFileDrop'
import { IntegrationWindow } from '../integrations/IntegrationWindow'
import { useWorldTools } from '../integrations/useWorldTools'
import { can } from '../session'
import { useStream } from '../stream'
import { clearUploadError, uploadWorld, useWorldUpload } from '../worldUploads'

export function WorldsTab({ instance }: { instance: Instance }) {
  const { t, i18n } = useTranslation()
  const [worlds, setWorlds] = useState<World[] | null>(null)
  const [error, setError] = useState<unknown>(null)
  const [done, setDone] = useState<string | null>(null)
  const [rejected, setRejected] = useState<string[]>([])
  const [creating, setCreating] = useState(false)
  const [renaming, setRenaming] = useState<World | null>(null)
  const [changing, setChanging] = useState(false)
  const [tool, setTool] = useState<{ id: string; world: World } | null>(null)
  const [rulesOf, setRulesOf] = useState<string | null>(null)
  const closeRules = useCallback(() => setRulesOf(null), [])
  const closeTool = useCallback(() => setTool(null), [])
  const toolsOf = useWorldTools(instance, worlds)
  const input = useRef<HTMLInputElement>(null)
  const upload = useWorldUpload(instance.name)

  const busy = instance.job?.state === 'running' || changing
  const active = isActive(instance.status.state)
  const locked = active || busy || Boolean(instance.lockedBy)
  const canUpload = !busy && !upload.file
  const date = new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium' })

  const load = useCallback(() => api.worlds(instance.name).then(setWorlds, setError), [instance.name])
  // al iniciar se crea el que estaba pendiente
  useEffect(() => {
    void load()
  }, [load, instance.status.state])

  async function imported() {
    try {
      const next = await api.worlds(instance.name)
      const added = next.filter((world) => world.exists && !worlds?.some((before) => before.name === world.name && before.exists))
      setWorlds(next)
      if (added.length > 0) setDone(t('worlds.imported', { names: added.map((world) => world.name).join(', ') }))
    } catch (err) {
      setError(err)
    }
  }

  useStream(instance.name, {
    onJob: (job) => {
      if (job.state === 'running') return
      if (job.kind === 'world') {
        if (job.state === 'failed' && job.error) setError(new ApiError(0, job.error))
        else void imported()
      } else if (job.kind === 'restore') {
        void load()
      }
    },
    onReconnect: () => void load(),
  })

  function clear() {
    setError(null)
    setDone(null)
    setRejected([])
    clearUploadError(instance.name)
  }

  async function change(action: () => Promise<World[]>): Promise<boolean> {
    clear()
    setChanging(true)
    try {
      setWorlds(await action())
      return true
    } catch (err) {
      setError(err)
      return false
    } finally {
      setChanging(false)
    }
  }

  function choose(files: File[], folders: string[] = []) {
    clear()
    const zips = files.filter((file) => /\.zip$/i.test(file.name))
    setRejected([...folders, ...files.filter((file) => file !== zips[0]).map((file) => file.name)])
    if (zips[0]) uploadWorld(instance.name, zips[0])
  }

  async function use(world: World) {
    if (world.newer && !window.confirm(t('worlds.confirmNewer', { name: world.name, version: world.version, server: instance.mcVersion }))) return
    if (await change(() => api.useWorld(instance.name, world.name))) setDone(t('worlds.used', { name: world.name }))
  }

  const drop = useFileDrop(canUpload, choose)
  const closeCreate = useCallback(() => setCreating(false), [])
  const closeRename = useCallback(() => setRenaming(null), [])

  function details(world: World): string {
    if (!world.exists) return t('worlds.pending')
    return [
      world.version && t('worlds.version', { version: world.version }),
      typeof world.days === 'number' && t('worlds.days', { count: world.days }),
      (world.hardcore || world.difficulty) && t(`properties.difficulty.${world.hardcore ? 'hardcore' : world.difficulty}`),
      formatBytes(world.bytes, i18n.language),
      world.lastPlayed && t('worlds.lastPlayed', { date: date.format(new Date(world.lastPlayed)) }),
    ]
      .filter(Boolean)
      .join(' · ')
  }

  return (
    <section className="panel drop-zone" {...drop.zone}>
      {drop.over && <DropHint text={t('worlds.drop')} />}
      <div className="grass-edge" />
      <div className="section">
        <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', justifyContent: 'space-between', gap: 12 }}>
          <h2>{t('worlds.title')}</h2>
          <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8 }}>
            <input
              ref={input}
              type="file"
              accept=".zip"
              hidden
              onChange={(event) => {
                const files = Array.from(event.target.files ?? [])
                event.target.value = ''
                choose(files)
              }}
            />
            <button type="button" className="btn btn-small" disabled={locked || !instance.propertiesReady} onClick={() => setCreating(true)}>
              {t('worlds.create')}
            </button>
            <button type="button" className="btn btn-green btn-small" disabled={!canUpload} onClick={() => input.current?.click()}>
              <PixelIcon name="upload-file" />
              {t('worlds.upload')}
            </button>
          </div>
        </div>
        <p className="muted small" style={{ margin: 0 }}>
          {t('worlds.intro')}
        </p>

        {active && <div className="alert alert-warn">{t('worlds.stopFirst')}</div>}
        {!active && !instance.propertiesReady && <div className="alert alert-warn">{t('worlds.notReady')}</div>}
        {upload.file && (
          <div className="alert alert-info world-upload" role="status">
            <span>
              {t('worlds.uploading', {
                name: upload.file.name,
                done: formatBytes(upload.file.sent, i18n.language),
                total: formatBytes(upload.file.total, i18n.language),
              })}
            </span>
            <button type="button" className="btn btn-small" onClick={upload.file.cancel}>
              {t('common.cancel')}
            </button>
            <div
              className="slot bar"
              role="progressbar"
              aria-valuemin={0}
              aria-valuemax={100}
              aria-valuenow={Math.round((upload.file.sent / Math.max(1, upload.file.total)) * 100)}
            >
              <div style={{ width: `${(upload.file.sent / Math.max(1, upload.file.total)) * 100}%` }} />
            </div>
          </div>
        )}
        {rejected.length > 0 && (
          <div className="alert alert-warn" role="status">
            {t('worlds.onlyZip', { names: rejected.join(', ') })}
          </div>
        )}
        <ErrorAlert error={error ?? upload.error} />
        {done && !error && (
          <div className="alert alert-ok" role="status">
            {done}
          </div>
        )}
        {!worlds && !error && <p className="muted" style={{ margin: 0 }}>{t('common.loading')}</p>}

        <div className="file-list">
          {worlds?.map((world) => (
            <div key={world.name} className="slot backup-row">
              <div className="backup-info">
                <span>
                  {world.name}
                  {world.active && <span className="world-active">{t('worlds.active')}</span>}
                </span>
                <span className="muted small">{details(world)}</span>
                {world.newer && (
                  <span className="small" style={{ color: 'var(--gold)' }}>
                    {t('worlds.newer', { version: world.version, server: instance.mcVersion })}
                  </span>
                )}
                {toolsOf(world).map(({ id, notes }) =>
                  notes.map((note) => (
                    <span key={id + note.text} className="small world-note">
                      {note.text}
                      {note.percent !== undefined && (
                        <span className="slot bar" aria-hidden="true">
                          <span style={{ width: `${note.percent}%` }} />
                        </span>
                      )}
                    </span>
                  )),
                )}
              </div>
              {world.exists && (
                <span className="file-actions">
                  {world.active && can(instance, 'console.send') && (
                    <button type="button" className="btn btn-small" onClick={() => setRulesOf(world.name)} aria-label={t('rules.of', { name: world.name })}>
                      {t('rules.title')}
                    </button>
                  )}
                  {toolsOf(world)
                    .filter((found) => found.usable)
                    .map(({ id }) => (
                      <button key={id} type="button" className="btn btn-small" onClick={() => setTool({ id, world })} title={t(`${id}.worldAction`, { name: world.name })}>
                        <PixelIcon name="puzzle" />
                        {t(`${id}.title`)}
                      </button>
                    ))}
                  {!world.active && (
                    <button
                      type="button"
                      className="btn btn-green btn-small"
                      disabled={locked || !instance.propertiesReady}
                      onClick={() => void use(world)}
                      aria-label={t('worlds.useName', { name: world.name })}
                    >
                      {t('worlds.use')}
                    </button>
                  )}
                  <button
                    type="button"
                    className="btn btn-small btn-pixel"
                    disabled={locked}
                    onClick={() => {
                      clear()
                      setRenaming(world)
                    }}
                    aria-label={t('worlds.renameName', { name: world.name })}
                    title={t('worlds.rename')}
                  >
                    <PixelIcon name="pencil" />
                  </button>
                  {(world.active && active) || busy ? (
                    <button type="button" className="btn btn-small btn-pixel" disabled aria-label={t('worlds.downloadName', { name: world.name })} title={t(active ? 'worlds.downloadStop' : 'worlds.download')}>
                      <PixelIcon name="download" />
                    </button>
                  ) : (
                    <a
                      className="btn btn-small btn-pixel"
                      href={api.worldURL(instance.name, world.name)}
                      download
                      aria-label={t('worlds.downloadName', { name: world.name })}
                      title={t('worlds.download')}
                    >
                      <PixelIcon name="download" />
                    </a>
                  )}
                  <button
                    type="button"
                    className="btn btn-red btn-small btn-pixel"
                    disabled={locked}
                    onClick={() => {
                      if (window.confirm(t(world.active ? 'worlds.confirmDeleteActive' : 'worlds.confirmDelete', { name: world.name }))) {
                        void change(() => api.deleteWorld(instance.name, world.name))
                      }
                    }}
                    aria-label={t('worlds.deleteName', { name: world.name })}
                    title={t('worlds.delete')}
                  >
                    <PixelIcon name="trash" />
                  </button>
                </span>
              )}
            </div>
          ))}
        </div>
      </div>

      {tool && <IntegrationWindow id={tool.id} instance={instance} world={tool.world} onClose={closeTool} />}
      {rulesOf && <RulesWindow instance={instance} world={rulesOf} onClose={closeRules} />}
      {creating && <CreateWorld instance={instance} onCreated={setWorlds} onClose={closeCreate} />}
      {renaming && <RenameWorld instance={instance} world={renaming} onRenamed={setWorlds} onClose={closeRename} />}
    </section>
  )
}

function CreateWorld({ instance, onCreated, onClose }: { instance: Instance; onCreated: (worlds: World[]) => void; onClose: () => void }) {
  const { t } = useTranslation()
  const [name, setName] = useState('')
  const [seed, setSeed] = useState('')
  const [types, setTypes] = useState<string[]>([])
  const [worldType, setWorldType] = useState('normal')
  const [error, setError] = useState<unknown>(null)
  const [saving, setSaving] = useState(false)

  useEffect(() => {
    api.worldTypes().then(setTypes, setError)
  }, [])

  async function submit(event: FormEvent) {
    event.preventDefault()
    setSaving(true)
    setError(null)
    try {
      onCreated(await api.createWorld(instance.name, { name: name.trim(), seed, worldType }))
      onClose()
    } catch (err) {
      setError(err)
      setSaving(false)
    }
  }

  return (
    <Modal title={t('worlds.create')} onClose={onClose}>
      <form className="form" onSubmit={submit}>
        <p className="muted small" style={{ margin: 0 }}>
          {t('worlds.createHint')}
        </p>
        <ErrorAlert error={error} />
        <NameField value={name} onChange={setName} />
        <div className="form-row">
          <label htmlFor="world-type">{t('properties.worldType')}</label>
          <select id="world-type" className="field" value={worldType} onChange={(event) => setWorldType(event.target.value)}>
            {types.map((value) => (
              <option key={value} value={value}>
                {t(`properties.worldType.${value}`)}
              </option>
            ))}
          </select>
        </div>
        <div className="form-row">
          <label htmlFor="world-seed">{t('properties.seed')}</label>
          <input id="world-seed" className="field" value={seed} placeholder={t('properties.seedPlaceholder')} onChange={(event) => setSeed(event.target.value)} />
        </div>
        <Buttons label={t('worlds.create')} disabled={saving || !name.trim()} onClose={onClose} />
      </form>
    </Modal>
  )
}

function RenameWorld({ instance, world, onRenamed, onClose }: { instance: Instance; world: World; onRenamed: (worlds: World[]) => void; onClose: () => void }) {
  const { t } = useTranslation()
  const [name, setName] = useState(world.name)
  const [error, setError] = useState<unknown>(null)
  const [saving, setSaving] = useState(false)

  async function submit(event: FormEvent) {
    event.preventDefault()
    setSaving(true)
    setError(null)
    try {
      onRenamed(await api.renameWorld(instance.name, world.name, name.trim()))
      onClose()
    } catch (err) {
      setError(err)
      setSaving(false)
    }
  }

  return (
    <Modal title={t('worlds.renameName', { name: world.name })} onClose={onClose}>
      <form className="form" onSubmit={submit}>
        <ErrorAlert error={error} />
        <NameField value={name} onChange={setName} />
        <p className="muted small" style={{ margin: 0 }}>
          {t('worlds.renameHint')}
        </p>
        <Buttons label={t('common.save')} disabled={saving || !name.trim() || name.trim() === world.name} onClose={onClose} />
      </form>
    </Modal>
  )
}

function NameField({ value, onChange }: { value: string; onChange: (value: string) => void }) {
  const { t } = useTranslation()
  return (
    <div className="form-row">
      <label htmlFor="world-name">{t('worlds.name')}</label>
      <input
        id="world-name"
        className="field"
        value={value}
        maxLength={48}
        required
        autoComplete="off"
        spellCheck={false}
        aria-describedby="world-name-hint"
        onChange={(event) => onChange(event.target.value)}
      />
      <span id="world-name-hint" className="muted small">
        {t('worlds.nameHint')}
      </span>
    </div>
  )
}

function Buttons({ label, disabled, onClose }: { label: string; disabled: boolean; onClose: () => void }) {
  const { t } = useTranslation()
  return (
    <div style={{ display: 'flex', gap: 10, justifyContent: 'flex-end' }}>
      <button type="button" className="btn" onClick={onClose}>
        {t('common.cancel')}
      </button>
      <button type="submit" className="btn btn-green" disabled={disabled}>
        {label}
      </button>
    </div>
  )
}
