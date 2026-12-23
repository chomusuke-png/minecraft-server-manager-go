import { Fragment, useCallback, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router-dom'
import { api, type FileEntry, type FileText, type Instance } from '../api'
import { DropHint } from '../components/DropHint'
import { formatBytes, isActive } from '../components/helpers'
import { PixelIcon } from '../components/PixelIcon'
import { ErrorAlert } from '../components/ui'
import { useFileDrop } from '../components/useFileDrop'
import { can } from '../session'

const join = (folder: string, name: string) => (folder ? `${folder}/${name}` : name)

// lo que se abre como texto. el resto se descarga: el servidor igual revisa
const textFile = /\.(txt|log|json5?|ya?ml|properties|toml|cfg|conf|ini|md|csv|xml|sh|bat|cmd|mcmeta|mcfunction|snbt|lang|js|kts?|sk)$/i

// FilesTab recorre toda la carpeta de la instancia. la carpeta y el archivo
// abiertos van en la URL, para que el boton de volver del navegador funcione
export function FilesTab({ instance }: { instance: Instance }) {
  const [params, setParams] = useSearchParams()
  const folder = params.get('path') ?? ''
  const file = params.get('file')

  const go = useCallback((path: string, open?: string) => setParams({ tab: 'files', ...(path && { path }), ...(open && { file: open }) }), [setParams])

  if (file) return <FileEditor key={join(folder, file)} instance={instance} folder={folder} name={file} onClose={() => go(folder)} />
  return <FileList key={folder} instance={instance} folder={folder} onOpen={go} />
}

function FileList({ instance, folder, onOpen }: { instance: Instance; folder: string; onOpen: (path: string, file?: string) => void }) {
  const { t, i18n } = useTranslation()
  const [entries, setEntries] = useState<FileEntry[] | null>(null)
  const [error, setError] = useState<unknown>(null)
  const [uploading, setUploading] = useState(false)
  // carpetas que se soltaron: no se pueden subir
  const [skipped, setSkipped] = useState<string[]>([])
  const input = useRef<HTMLInputElement>(null)
  const manage = can(instance, 'files.manage')
  const busy = instance.job?.state === 'running'
  const active = isActive(instance.status.state)
  const date = new Intl.DateTimeFormat(i18n.language, { dateStyle: 'short', timeStyle: 'short' })

  const load = useCallback(() => api.files(instance.name, folder).then(setEntries, setError), [instance.name, folder])
  useEffect(() => {
    void load()
  }, [load])

  const drop = useFileDrop(manage && !uploading && !busy, (files, folders) => void upload(files, folders))

  async function upload(files: File[], folders: string[] = []) {
    setSkipped(folders)
    if (files.length === 0) return
    // Windows no distingue mayusculas: se avisa igual aunque cambien
    const taken = new Set((entries ?? []).map((entry) => entry.name.toLowerCase()))
    const repeated = files.filter((file) => taken.has(file.name.toLowerCase())).map((file) => file.name)
    if (repeated.length > 0 && !window.confirm(t('files.confirmOverwrite', { names: repeated.join(', ') }))) return
    setError(null)
    setUploading(true)
    try {
      setEntries(await api.uploadFiles(instance.name, folder, files, repeated.length > 0))
    } catch (err) {
      setError(err)
      // los anteriores al que fallo si se subieron
      void load()
    } finally {
      setUploading(false)
    }
  }

  async function remove(entry: FileEntry) {
    if (!window.confirm(t(entry.dir ? 'files.confirmDeleteFolder' : 'files.confirmDelete', { name: entry.name }))) return
    setError(null)
    try {
      await api.deleteFile(instance.name, join(folder, entry.name))
      await load()
    } catch (err) {
      setError(err)
    }
  }

  const parts = folder ? folder.split('/') : []

  return (
    <section className="panel drop-zone" {...drop.zone}>
      {drop.over && <DropHint text={t('files.drop', { folder: join(instance.name, folder && `${folder}/`) })} />}
      <div className="grass-edge" />
      <div className="section">
        <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', justifyContent: 'space-between', gap: 12 }}>
          <h2>{t('files.title')}</h2>
          {manage && (
            <div>
              <input
                ref={input}
                type="file"
                multiple
                hidden
                onChange={(e) => {
                  const files = Array.from(e.target.files ?? [])
                  e.target.value = ''
                  void upload(files)
                }}
              />
              <button type="button" className="btn btn-green btn-small" disabled={uploading || busy} onClick={() => input.current?.click()}>
                <PixelIcon name="upload-file" />
                {t(uploading ? 'addons.uploading' : 'files.upload')}
              </button>
            </div>
          )}
        </div>

        <nav aria-label={t('files.path')} style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 6 }}>
          <button type="button" className="link" disabled={parts.length === 0} onClick={() => onOpen('')}>
            {instance.name}
          </button>
          {parts.map((part, index) => (
            <Fragment key={index}>
              <span className="muted">/</span>
              <button type="button" className="link" disabled={index === parts.length - 1} onClick={() => onOpen(parts.slice(0, index + 1).join('/'))}>
                {part}
              </button>
            </Fragment>
          ))}
        </nav>

        {manage && active && <div className="alert alert-warn">{t('files.stopToDelete')}</div>}
        {skipped.length > 0 && (
          <div className="alert alert-warn" role="status">
            {t('files.noFolders', { names: skipped.join(', ') })}
          </div>
        )}
        <ErrorAlert error={error} />
        {!entries && !error && <p className="muted" style={{ margin: 0 }}>{t('common.loading')}</p>}
        {entries?.length === 0 && <p className="muted" style={{ margin: 0 }}>{t('files.empty')}</p>}
        <div className="file-list">
          {entries?.map((entry) => {
            const path = join(folder, entry.name)
            const opens = entry.dir || textFile.test(entry.name)
            return (
              <div key={entry.name} className="slot file-row">
                <span className="file-icon" data-dir={entry.dir}>
                  <PixelIcon name={entry.dir ? 'folder' : 'file'} />
                </span>
                {opens ? (
                  <button type="button" className="link file-name" onClick={() => (entry.dir ? onOpen(path) : onOpen(folder, entry.name))}>
                    {entry.name}
                    {entry.dir && '/'}
                  </button>
                ) : (
                  <span className="file-name">{entry.name}</span>
                )}
                <span className="muted small file-size">{entry.dir ? '' : formatBytes(entry.size, i18n.language)}</span>
                <span className="muted small file-date">{date.format(new Date(entry.modified))}</span>
                <span className="file-actions">
                  {!entry.dir && (
                    <a
                      className="btn btn-small btn-pixel"
                      href={api.fileURL(instance.name, path)}
                      download
                      aria-label={t('files.downloadName', { name: entry.name })}
                      title={t('files.download')}
                    >
                      <PixelIcon name="download" />
                    </a>
                  )}
                  {manage && (
                    <button
                      type="button"
                      className="btn btn-red btn-small btn-pixel"
                      disabled={active || busy || path === 'instance.lock'}
                      onClick={() => void remove(entry)}
                      aria-label={t('files.deleteName', { name: entry.name })}
                      title={t('files.delete')}
                    >
                      <PixelIcon name="trash" />
                    </button>
                  )}
                </span>
              </div>
            )
          })}
        </div>
      </div>
    </section>
  )
}

function FileEditor({ instance, folder, name, onClose }: { instance: Instance; folder: string; name: string; onClose: () => void }) {
  const { t } = useTranslation()
  const path = join(folder, name)
  const [file, setFile] = useState<FileText | null>(null)
  const [content, setContent] = useState('')
  const [error, setError] = useState<unknown>(null)
  const [saved, setSaved] = useState(false)
  const [saving, setSaving] = useState(false)
  const manage = can(instance, 'files.manage') && path !== 'instance.lock'
  // un textarea siempre usa \n: se compara igual para no marcar cambios de mas
  const original = file?.content.replaceAll('\r\n', '\n') ?? ''
  const changed = file !== null && content !== original

  const show = useCallback((next: FileText) => {
    setFile(next)
    setContent(next.content.replaceAll('\r\n', '\n'))
  }, [])

  useEffect(() => {
    api.readFile(instance.name, path).then(show, setError)
  }, [instance.name, path, show])

  // cerrar o recargar la pagina con cambios sin guardar pide confirmar
  useEffect(() => {
    if (!changed) return
    const warn = (event: BeforeUnloadEvent) => event.preventDefault()
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [changed])

  async function save() {
    if (!file || !changed) return
    setSaving(true)
    setError(null)
    setSaved(false)
    try {
      show(await api.writeFile(instance.name, path, content, file.modified))
      setSaved(true)
    } catch (err) {
      setError(err)
    } finally {
      setSaving(false)
    }
  }

  return (
    <section className="panel">
      <div className="grass-edge" />
      <div className="section">
        <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', justifyContent: 'space-between', gap: 12 }}>
          <h2 style={{ overflowWrap: 'anywhere', minWidth: 0 }}>{path}</h2>
          <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8 }}>
            <button
              type="button"
              className="btn btn-small"
              onClick={() => {
                if (!changed || window.confirm(t('files.confirmDiscard'))) onClose()
              }}
            >
              {t('files.back')}
            </button>
            <a className="btn btn-small" href={api.fileURL(instance.name, path)} download>
              <PixelIcon name="download" />
              {t('files.download')}
            </a>
            {manage && (
              <button type="button" className="btn btn-green btn-small" disabled={!changed || saving} onClick={() => void save()}>
                {t('common.save')}
              </button>
            )}
          </div>
        </div>
        <ErrorAlert error={error} />
        {saved && !changed && (
          <div className="alert alert-ok" role="status">
            {t('files.saved')}
          </div>
        )}
        {!file && !error && <p className="muted" style={{ margin: 0 }}>{t('common.loading')}</p>}
        {file && (
          <textarea
            className="field file-editor"
            aria-label={path}
            value={content}
            readOnly={!manage}
            spellCheck={false}
            wrap="off"
            onChange={(e) => setContent(e.target.value)}
            onKeyDown={(e) => {
              if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
                e.preventDefault()
                void save()
              }
            }}
          />
        )}
      </div>
    </section>
  )
}
