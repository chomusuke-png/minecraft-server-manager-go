import { type FormEvent, useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api, type AddonAction, type AddonKind, type Addons, type Instance, type PluginAddon, type PropertyEntry } from '../api'
import { DropHint } from '../components/DropHint'
import { formatBytes, isActive } from '../components/helpers'
import { PixelIcon } from '../components/PixelIcon'
import { PluginSearch } from '../components/PluginSearch'
import { PluginVersions } from '../components/PluginVersions'
import { PortField } from '../components/PortField'
import { ErrorAlert } from '../components/ui'
import { useFileDrop } from '../components/useFileDrop'
import { integrationWindows } from '../integrations'
import { can } from '../session'
import { AddonBulk } from './AddonBulk'

// AddonsTab maneja plugins y mods. subir se puede con el servidor andando
// (se cargan al reiniciar); activar, desactivar y borrar piden detenerlo
export function AddonsTab({ instance }: { instance: Instance }) {
  const { t } = useTranslation()
  const [addons, setAddons] = useState<Addons | null>(null)
  const [error, setError] = useState<unknown>(null)
  // que se busca y donde, o null si el buscador esta cerrado
  const [searching, setSearching] = useState<{ kind: AddonKind; text: string } | null>(null)
  const [changing, setChanging] = useState<{ kind: AddonKind; addon: PluginAddon } | null>(null)
  // el ID de la integracion que tiene la ventana abierta
  const [integration, setIntegration] = useState<string | null>(null)
  const closeSearch = useCallback(() => setSearching(null), [])
  const closeVersions = useCallback(() => setChanging(null), [])
  const closeIntegration = useCallback(() => setIntegration(null), [])
  const locked = isActive(instance.status.state) || instance.job?.state === 'running'

  const load = useCallback(() => api.addons(instance.name).then(setAddons, setError), [instance.name])
  useEffect(() => {
    void load()
  }, [load, instance.loaderType])

  if (!addons) return error ? <ErrorAlert error={error} /> : <p className="shadow">{t('common.loading')}</p>
  if (addons.kinds.length === 0) {
    return (
      <div className="panel section">
        <p style={{ margin: 0 }}>{t('addons.none')}</p>
      </div>
    )
  }

  const IntegrationWindow = integration ? integrationWindows[integration] : undefined

  return (
    <>
      <ErrorAlert error={error} />
      {locked && <div className="alert alert-warn">{t('addons.stopToChange')}</div>}
      {addons.kinds.map((kind) => {
        const canSearch = kind === 'plugins' ? addons.pluginSearch : addons.modSearch
        return (
          <AddonList
            key={kind}
            instance={instance}
            kind={kind}
            addons={kind === 'plugins' ? addons.plugins : addons.mods}
            locked={locked}
            onChange={setAddons}
            onError={setError}
            onReload={load}
            // usarlas equivale a mandar comandos
            integrations={can(instance, 'console.send') ? addons.integrations : {}}
            onIntegration={setIntegration}
            onSearch={canSearch ? () => setSearching({ kind, text: '' }) : undefined}
            // sin saber de donde salio, se busca por su nombre
            onVersion={canSearch ? (addon) => (addon.origin ? setChanging({ kind, addon }) : setSearching({ kind, text: addon.title ?? '' })) : undefined}
          />
        )
      })}
      {IntegrationWindow && <IntegrationWindow instance={instance} onClose={closeIntegration} />}
      {searching && <PluginSearch instance={instance} kind={searching.kind} initial={searching.text} onInstalled={load} onClose={closeSearch} />}
      {changing?.addon.origin && (
        <PluginVersions
          instance={instance}
          plugin={{ ...changing.addon.origin, kind: changing.kind, title: changing.addon.title ?? changing.addon.name }}
          current={changing.addon.version ?? ''}
          onInstalled={load}
          onClose={closeVersions}
        />
      )}
    </>
  )
}

function AddonList({
  instance,
  kind,
  addons,
  locked,
  onChange,
  onError,
  onReload,
  integrations,
  onIntegration,
  onSearch,
  onVersion,
}: {
  instance: Instance
  kind: AddonKind
  addons: PluginAddon[]
  locked: boolean
  onChange: (addons: Addons) => void
  onError: (error: unknown) => void
  onReload: () => Promise<void>
  integrations: Record<string, string>
  onIntegration: (id: string) => void
  onSearch?: () => void
  onVersion?: (plugin: PluginAddon) => void
}) {
  const { t, i18n } = useTranslation()
  const input = useRef<HTMLInputElement>(null)
  const [uploading, setUploading] = useState(false)
  // lo que se solto y no es un .jar
  const [skipped, setSkipped] = useState<string[]>([])
  const [marked, setMarked] = useState<string[]>([])
  const [working, setWorking] = useState(false)
  // los que ya no estan dejan de contar
  const selected = addons.filter((addon) => marked.includes(addon.name))

  async function run(action: () => Promise<Addons>) {
    onError(null)
    try {
      onChange(await action())
    } catch (err) {
      onError(err)
    }
  }

  async function bulk(action: AddonAction, files: string[]) {
    setWorking(true)
    onError(null)
    try {
      onChange(await api.bulkAddons(instance.name, kind, action, files))
      setMarked([])
    } catch (err) {
      // pudo haber hecho una parte
      await onReload()
      onError(err)
    }
    setWorking(false)
  }

  const canUpload = !uploading && instance.job?.state !== 'running'
  const drop = useFileDrop(canUpload, (files, folders) => void upload(files, folders))

  async function upload(chosen: File[], folders: string[] = []) {
    const files = chosen.filter((file) => /\.jar$/i.test(file.name))
    setSkipped([...folders, ...chosen.filter((file) => !files.includes(file)).map((file) => file.name)])
    if (files.length === 0) return
    setUploading(true)
    await run(() => api.uploadAddons(instance.name, kind, files))
    setUploading(false)
  }

  return (
    <section className="panel drop-zone" {...drop.zone}>
      {drop.over && <DropHint text={t(`addons.drop.${kind}`)} />}
      <div className="grass-edge" />
      <div className="section">
        <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', justifyContent: 'space-between', gap: 12 }}>
          <h2>{t(`addons.title.${kind}`)}</h2>
          <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8 }}>
            {onSearch && (
              <button type="button" className="btn btn-small" onClick={onSearch}>
                <PixelIcon name="search" />
                {t(`${kind}.search`)}
              </button>
            )}
            <input
              ref={input}
              type="file"
              accept=".jar"
              multiple
              hidden
              onChange={(e) => {
                const files = Array.from(e.target.files ?? [])
                e.target.value = ''
                void upload(files)
              }}
            />
            <button
              type="button"
              className="btn btn-green btn-small"
              disabled={!canUpload}
              onClick={() => input.current?.click()}
            >
              <PixelIcon name="upload-file" />
              {uploading ? t('addons.uploading') : t('addons.upload')}
            </button>
          </div>
        </div>
        <p className="muted small" style={{ margin: 0 }}>
          {t('addons.hint')} {kind === 'mods' && t('addons.modsHint')}
        </p>
        {skipped.length > 0 && (
          <div className="alert alert-warn" role="status">
            {t('addons.onlyJar', { names: skipped.join(', ') })}
          </div>
        )}
        {addons.length === 0 && <p className="muted" style={{ margin: 0 }}>{t('addons.empty')}</p>}
        {addons.length > 0 && (
          <div className="file-list">
            {addons.length > 1 && (
              <AddonBulk addons={addons} selected={selected} disabled={locked || working} onSelect={setMarked} onAction={bulk} />
            )}
            {addons.map((addon) => (
              <div key={addon.name} className="slot addon-row">
                {addons.length > 1 && (
                  <input
                    type="checkbox"
                    className="addon-mark"
                    checked={marked.includes(addon.name)}
                    disabled={locked || working}
                    aria-label={t('addons.select', { name: addon.name })}
                    onChange={(e) => setMarked(e.target.checked ? [...marked, addon.name] : marked.filter((name) => name !== addon.name))}
                  />
                )}
                <span style={{ flex: '1 1 200px', minWidth: 0, overflowWrap: 'anywhere', color: addon.enabled ? 'var(--text)' : 'var(--muted)' }}>
                  {addon.name}
                </span>
                <span className="small" style={{ color: addon.enabled ? 'var(--green)' : 'var(--muted)' }}>
                  {addon.enabled ? t('addons.enabled') : t('addons.disabled')}
                </span>
                <span className="muted small">{formatBytes(addon.size, i18n.language)}</span>
                {integrationWindows[integrations[addon.name]] && (
                  <button
                    type="button"
                    className="btn btn-green btn-small"
                    aria-label={t('integration.openName', { name: t(`integration.${integrations[addon.name]}.title`) })}
                    onClick={() => onIntegration(integrations[addon.name])}
                  >
                    {t('integration.open')}
                  </button>
                )}
                {onVersion && addon.version && (
                  <button
                    type="button"
                    className="btn btn-small addon-version"
                    disabled={working || instance.job?.state === 'running'}
                    onClick={() => onVersion(addon)}
                    aria-label={t('versions.changeName', { name: addon.title, version: addon.version })}
                    title={t('versions.change')}
                  >
                    {/* sin la compilacion, que algunos agregan al final */}
                    <span>{addon.version.split('+')[0]}</span>
                    <PixelIcon name="down" />
                  </button>
                )}
                <div style={{ display: 'flex', gap: 6 }}>
                  <button
                    type="button"
                    className={`btn btn-small btn-pixel ${addon.enabled ? '' : 'btn-green'}`}
                    disabled={locked}
                    onClick={() => void run(() => api.toggleAddon(instance.name, kind, addon.name, !addon.enabled))}
                    aria-label={t(addon.enabled ? 'addons.disableName' : 'addons.enableName', { name: addon.name })}
                    title={t(addon.enabled ? 'addons.disable' : 'addons.enable')}
                  >
                    <PixelIcon name="power" />
                  </button>
                  <button
                    type="button"
                    className="btn btn-red btn-small btn-pixel"
                    disabled={locked}
                    onClick={() => {
                      if (window.confirm(t('addons.confirmDelete', { name: addon.name }))) {
                        void run(() => api.deleteAddon(instance.name, kind, addon.name))
                      }
                    }}
                    aria-label={t('addons.deleteName', { name: addon.name })}
                    title={t('addons.delete')}
                  >
                    <PixelIcon name="trash" />
                  </button>
                </div>
              </div>
            ))}
          </div>
        )}
      </div>
    </section>
  )
}

const booleanValues = new Set(['true', 'false'])

// lo que casi todos cambian, en el orden en que se muestra. lleva un nombre
// claro (prop.<clave>) y va siempre a la vista; el resto son las avanzadas. si
// la version de Minecraft no tiene alguna, no aparece. el motd se cambia en
// ServerBanner, con sus colores
const basicFields = ['gamemode', 'difficulty', 'max-players', 'view-distance', 'simulation-distance', 'spawn-protection']
const basicChecks = ['pvp', 'hardcore', 'white-list', 'online-mode', 'allow-flight', 'enable-command-block']
const choices: Record<string, string[]> = {
  gamemode: ['survival', 'creative', 'adventure', 'spectator'],
  difficulty: ['peaceful', 'easy', 'normal', 'hard'],
}

// PropertiesTab edita server.properties: lo esencial a la vista y lo demas
// detras de un boton. solo se mandan las claves que cambiaron
export function PropertiesTab({ instance }: { instance: Instance }) {
  const { t } = useTranslation()
  const [entries, setEntries] = useState<PropertyEntry[] | null>(null)
  const [changes, setChanges] = useState<Record<string, string>>({})
  const [search, setSearch] = useState('')
  const [expanded, setExpanded] = useState(false)
  const [error, setError] = useState<unknown>(null)
  const [saved, setSaved] = useState(false)
  const loadPort = useCallback((port?: number) => api.port(instance.name, port), [instance.name])

  useEffect(() => {
    if (!instance.propertiesReady) return
    api.properties(instance.name).then(setEntries, setError)
  }, [instance.name, instance.propertiesReady])

  const advanced = useMemo(() => (entries ?? []).filter((entry) => entry.key !== 'motd' && !basicFields.includes(entry.key) && !basicChecks.includes(entry.key)), [entries])
  const found = advanced.filter((entry) => entry.key.includes(search.trim().toLowerCase()))

  if (!instance.propertiesReady) {
    return (
      <div className="panel section">
        <p style={{ margin: 0 }}>{t('props.notReady')}</p>
      </div>
    )
  }
  if (!entries) return error ? <ErrorAlert error={error} /> : <p className="shadow">{t('common.loading')}</p>

  const pending = Object.keys(changes).length
  // los cambios que quedaron escondidos al contraer
  const hidden = expanded ? 0 : advanced.filter((entry) => entry.key in changes).length
  const pick = (keys: string[]) => keys.flatMap((key) => entries.filter((entry) => entry.key === key))

  async function submit(event: FormEvent) {
    event.preventDefault()
    setError(null)
    setSaved(false)
    try {
      setEntries(await api.updateProperties(instance.name, changes))
      setChanges({})
      setSaved(true)
    } catch (err) {
      setError(err)
    }
  }

  function change(key: string, original: string, value: string) {
    setSaved(false)
    setChanges((current) => {
      const next = { ...current }
      if (value === original) delete next[key]
      else next[key] = value
      return next
    })
  }

  function field(entry: PropertyEntry, label: string) {
    const value = changes[entry.key] ?? entry.value
    const id = `prop-${entry.key}`
    const color = entry.key in changes ? 'var(--yellow)' : undefined
    if (booleanValues.has(entry.value)) {
      return (
        <label key={entry.key} className="check" style={{ color }}>
          <input type="checkbox" checked={value === 'true'} onChange={(e) => change(entry.key, entry.value, String(e.target.checked))} />
          {label}
        </label>
      )
    }
    // consultar puertos pide el permiso de cambiarlo en Ajustes
    if (entry.key === 'server-port' && can(instance, 'instance.settings')) {
      return <PortField key={entry.key} id={id} label={label} labelStyle={{ color }} value={value} load={loadPort} onChange={(port) => change(entry.key, entry.value, port)} />
    }
    const options = choices[entry.key]
    return (
      <div key={entry.key} className="form-row">
        <label htmlFor={id} style={{ color }}>
          {label}
        </label>
        {options ? (
          <select id={id} className="field" value={value} onChange={(e) => change(entry.key, entry.value, e.target.value)}>
            {/* las versiones viejas los escriben con numeros: se deja lo que habia */}
            {!options.includes(entry.value) && <option value={entry.value}>{entry.value}</option>}
            {options.map((option) => (
              <option key={option} value={option}>
                {t(`prop.${entry.key}.${option}`)}
              </option>
            ))}
          </select>
        ) : (
          <input
            id={id}
            className="field"
            inputMode={/^-?\d+$/.test(entry.value) ? 'numeric' : undefined}
            value={value}
            onChange={(e) => change(entry.key, entry.value, e.target.value)}
          />
        )}
      </div>
    )
  }

  return (
    <form className="panel" onSubmit={submit}>
      <div className="grass-edge" />
      <div className="section form">
        <h2>{t('props.title')}</h2>
        <p className="muted small" style={{ margin: 0 }}>
          {t('props.intro')}
        </p>
        <ErrorAlert error={error} />
        {saved && (
          <div className="alert alert-ok" role="status">
            {t('props.saved')}
          </div>
        )}
        <div className="grid-2">{pick(basicFields).map((entry) => field(entry, t(`prop.${entry.key}`)))}</div>
        <div className="grid-2">{pick(basicChecks).map((entry) => field(entry, t(`prop.${entry.key}`)))}</div>

        <div>
          <button type="button" className="btn btn-small" aria-expanded={expanded} aria-controls="props-advanced" onClick={() => setExpanded(!expanded)}>
            <PixelIcon name={expanded ? 'up' : 'down'} />
            {t(expanded ? 'props.hideAdvanced' : 'props.showAdvanced', { count: advanced.length })}
          </button>
          {hidden > 0 && (
            <span className="small" style={{ marginLeft: 12, color: 'var(--yellow)' }}>
              {t('props.hiddenChanges', { count: hidden })}
            </span>
          )}
        </div>
        <div id="props-advanced" className="form" hidden={!expanded}>
          <label className="visually-hidden" htmlFor="props-search">
            {t('props.search')}
          </label>
          <span className="search-field">
            <PixelIcon name="search" />
            <input id="props-search" className="field" type="search" placeholder={t('props.search')} value={search} onChange={(e) => setSearch(e.target.value)} />
          </span>
          <div className="grid-2 grid-free">{found.map((entry) => field(entry, entry.key))}</div>
        </div>
        <div className="sticky-actions">
          <button type="submit" className="btn btn-green" disabled={pending === 0}>
            {t('props.save')}
          </button>
          {pending > 0 && (
            <>
              <button type="button" className="btn" onClick={() => setChanges({})}>
                {t('props.discard')}
              </button>
              <span className="small" style={{ color: 'var(--yellow)' }}>
                {t('props.changed', { count: pending })}
              </span>
            </>
          )}
          {expanded && (
            // la barra queda siempre a la vista: evita subir toda la lista para contraerla
            <button type="button" className="btn btn-small" style={{ marginLeft: 'auto' }} onClick={() => setExpanded(false)}>
              <PixelIcon name="up" />
              {t('props.hideAdvanced')}
            </button>
          )}
        </div>
      </div>
    </form>
  )
}
