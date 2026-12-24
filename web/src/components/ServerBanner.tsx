import { type ChangeEvent, type CSSProperties, useCallback, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api, type Instance } from '../api'
import {
  centerMotd,
  decodeMotd,
  encodeMotd,
  fromEditable,
  hasFreeColor,
  lineWidths,
  motdColors,
  motdWidth,
  parseMotd,
  toEditable,
  uncenterMotd,
} from './motd'
import { PixelIcon } from './PixelIcon'
import { IconImage } from './ServerIcon'
import { ErrorAlert } from './ui'

const iconSize = 64
// lo que Minecraft muestra: el resto lo corta
const maxLines = 2

// NewIcon es un icono recien elegido, todavia sin guardar
export interface NewIcon {
  file: Blob
  // para mostrarlo: la politica del panel no deja usar blob:
  src: string
}

// toIcon recorta la imagen al centro y la deja en la medida que pide Minecraft
async function toIcon(file: File): Promise<NewIcon> {
  const image = await createImageBitmap(file)
  const canvas = document.createElement('canvas')
  canvas.width = canvas.height = iconSize
  const context = canvas.getContext('2d')!
  const side = Math.min(image.width, image.height)
  // una imagen chica es pixel art: suavizarla la dejaria borrosa
  context.imageSmoothingEnabled = side > iconSize
  context.imageSmoothingQuality = 'high'
  context.drawImage(image, (image.width - side) / 2, (image.height - side) / 2, side, side, 0, 0, iconSize, iconSize)
  image.close()
  const png = await new Promise<Blob>((resolve, reject) => canvas.toBlob((blob) => (blob ? resolve(blob) : reject(new Error('png'))), 'image/png'))
  return { file: png, src: canvas.toDataURL('image/png') }
}

// ServerBanner cambia el icono y el mensaje de una instancia, y los guarda al
// momento
export function ServerBanner({ instance, onSaved }: { instance: Instance; onSaved: (instance: Instance) => void }) {
  const { t } = useTranslation()
  const [motd, setMotd] = useState<string | null>(null)
  const [error, setError] = useState<unknown>(null)
  const [changed, setChanged] = useState(false)

  useEffect(() => {
    if (!instance.propertiesReady) return
    api.properties(instance.name).then((entries) => setMotd(decodeMotd(entries.find((entry) => entry.key === 'motd')?.value ?? '')), setError)
  }, [instance.name, instance.propertiesReady])

  async function run(action: () => Promise<Instance>) {
    setError(null)
    setChanged(false)
    try {
      onSaved(await action())
      setChanged(true)
    } catch (err) {
      setError(err)
    }
  }

  async function saveMotd(text: string) {
    await api.updateProperties(instance.name, { motd: encodeMotd(text) })
    setMotd(text)
    setChanged(true)
  }

  return (
    <section className="panel" aria-label={t('banner.label')}>
      <BannerEditor
        name={instance.name}
        icon={instance.icon && api.iconURL(instance.name, instance.icon)}
        motd={motd}
        disabled={instance.job?.state === 'running'}
        freeColors={instance.loaderType === 'paper'}
        onIcon={(icon) => void run(() => (icon ? api.setIcon(instance.name, icon.file) : api.deleteIcon(instance.name)))}
        onSaveMotd={saveMotd}
      />
      {Boolean(error || changed) && (
        <div className="section" style={{ paddingTop: 0 }}>
          <ErrorAlert error={error} />
          {changed && !error && (
            <div className="alert alert-ok" role="status">
              {t('banner.saved')}
            </div>
          )}
        </div>
      )}
    </section>
  )
}

// BannerEditor muestra un servidor como se ve en la lista del juego, y deja
// cambiar ahi mismo el icono y el mensaje. el mensaje se guarda con onSaveMotd o,
// si es parte de un formulario, se va pasando con onMotd mientras se escribe
export function BannerEditor({
  name,
  icon,
  motd,
  disabled = false,
  freeColors,
  onIcon,
  onSaveMotd,
  onMotd,
}: {
  name: string
  // vacio si no tiene
  icon?: string
  // null si todavia no se puede cambiar
  motd: string | null
  disabled?: boolean
  freeColors: boolean
  // null lo quita
  onIcon: (icon: NewIcon | null) => void
  onSaveMotd?: (text: string) => Promise<void>
  // tiene que ser estable
  onMotd?: (text: string) => void
}) {
  const { t } = useTranslation()
  const [editing, setEditing] = useState(false)
  const [notImage, setNotImage] = useState(false)
  const input = useRef<HTMLInputElement>(null)
  const close = () => setEditing(false)

  async function choose(event: ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0]
    event.target.value = ''
    if (!file) return
    const chosen = await toIcon(file).catch(() => null)
    setNotImage(!chosen)
    if (chosen) onIcon(chosen)
  }

  return (
    <>
      <div className="server-banner">
        <div className="banner-icon">
          <input ref={input} type="file" accept="image/*" hidden onChange={(e) => void choose(e)} />
          <button type="button" disabled={disabled} title={t('banner.changeIcon')} aria-label={t('banner.changeIcon')} onClick={() => input.current?.click()}>
            <IconImage src={icon} size={iconSize} />
            <span className="banner-badge">
              <PixelIcon name="upload" />
            </span>
          </button>
        </div>
        <div className="banner-text">
          <strong className="banner-name">{name}</strong>
          {motd !== null && !editing && (
            <div className="banner-line">
              <Motd text={motd} />
              <button type="button" className="btn btn-pixel" title={t('banner.editMotd')} aria-label={t('banner.editMotd')} disabled={disabled} onClick={() => setEditing(true)}>
                <PixelIcon name="pencil" />
              </button>
            </div>
          )}
        </div>
        {icon && (
          <button type="button" className="btn btn-pixel" disabled={disabled} title={t('banner.removeIcon')} aria-label={t('banner.removeIcon')} onClick={() => onIcon(null)}>
            <PixelIcon name="trash" />
          </button>
        )}
      </div>
      {motd !== null && editing && <MotdEditor motd={motd} freeColors={freeColors} onSave={onSaveMotd} onChange={onMotd} onClose={close} />}
      {notImage && (
        <div className="section" style={{ paddingTop: 0 }}>
          <div className="alert alert-error" role="alert">
            {t('banner.notImage')}
          </div>
        </div>
      )}
    </>
  )
}

const magicLetters = 'ABCDEFGHJKMNOPQRSTUVWXYZabcdeghjmnopqrsuvwxyz0123456789'

// Magic es el texto que cambia de letras todo el tiempo. queda quieto si el
// sistema pide menos movimiento
function Magic({ text }: { text: string }) {
  const scramble = useCallback(() => text.replace(/\S/g, () => magicLetters[Math.floor(Math.random() * magicLetters.length)]), [text])
  const [shown, setShown] = useState(scramble)
  useEffect(() => {
    if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) return
    const timer = setInterval(() => setShown(scramble()), 90)
    return () => clearInterval(timer)
  }, [scramble])
  return <span aria-label={text}>{shown}</span>
}

function Motd({ text }: { text: string }) {
  const { t } = useTranslation()
  if (!text.trim()) return <span className="muted">{t('banner.noMotd')}</span>
  // centrado con CSS: los espacios miden otra cosa en la fuente del panel
  const motd = uncenterMotd(text)
  return (
    <span className="motd" data-centered={motd.centered}>
      {parseMotd(motd.text).map((part, index) => (
        <span
          key={index}
          style={{
            color: part.color,
            fontWeight: part.bold ? 700 : undefined,
            fontStyle: part.italic ? 'italic' : undefined,
            textDecoration: `${part.underline ? 'underline' : ''} ${part.strike ? 'line-through' : ''}`.trim() || undefined,
          }}
        >
          {part.magic ? <Magic text={part.text} /> : part.text}
        </span>
      ))}
    </span>
  )
}

const styles: [code: string, name: string, style: CSSProperties][] = [
  ['l', 'bold', { fontWeight: 700 }],
  ['o', 'italic', { fontStyle: 'italic' }],
  ['n', 'underline', { textDecoration: 'underline' }],
  ['m', 'strike', { textDecoration: 'line-through' }],
  ['k', 'magic', {}],
  ['r', 'reset', {}],
]

// MotdEditor no es un <form>: en el asistente va adentro de otro
function MotdEditor({
  motd,
  freeColors,
  onSave,
  onChange,
  onClose,
}: {
  motd: string
  freeColors: boolean
  onSave?: (text: string) => Promise<void>
  onChange?: (text: string) => void
  onClose: () => void
}) {
  const { t } = useTranslation()
  const [text, setText] = useState(() => toEditable(uncenterMotd(motd).text))
  const [centered, setCentered] = useState(() => uncenterMotd(motd).centered)
  const [color, setColor] = useState('#ff8800')
  const [error, setError] = useState<unknown>(null)
  const [saving, setSaving] = useState(false)
  const area = useRef<HTMLTextAreaElement>(null)

  const plain = fromEditable(text)
  const result = centered ? centerMotd(plain) : plain
  const long = lineWidths(centered ? plain : result).flatMap((width, index) => (width > motdWidth ? [index + 1] : []))

  useEffect(() => area.current?.focus(), [])
  useEffect(() => onChange?.(result), [onChange, result])

  function insert(code: string) {
    const node = area.current
    if (!node) return
    // va antes de lo seleccionado, y el cursor queda despues para seguir escribiendo
    const { selectionStart: start, selectionEnd: end } = node
    node.setRangeText(`&${code}`, start, start, 'end')
    setText(node.value)
    node.focus()
    const added = code.length + 1
    if (end > start) node.setSelectionRange(start + added, end + added)
  }

  async function save() {
    setSaving(true)
    setError(null)
    try {
      await onSave?.(result)
      onClose()
    } catch (err) {
      setError(err)
      setSaving(false)
    }
  }

  return (
    <div className="section form" style={{ paddingTop: 0 }}>
      <ErrorAlert error={error} />
      <div className="motd-tools" role="group" aria-label={t('banner.format')}>
        {Object.entries(motdColors).map(([code, value]) => (
          <button
            key={code}
            type="button"
            className="motd-color"
            style={{ background: value }}
            title={`${t(`motdColor.${code}`)} (&${code})`}
            aria-label={t(`motdColor.${code}`)}
            onClick={() => insert(code)}
          />
        ))}
        {freeColors && (
          <span className="motd-free">
            <input type="color" value={color} aria-label={t('banner.pickColor')} title={t('banner.pickColor')} onChange={(e) => setColor(e.target.value)} />
            <button type="button" className="btn btn-small" onClick={() => insert(color)}>
              {t('banner.useColor')}
            </button>
          </span>
        )}
      </div>
      <div className="motd-tools" role="group" aria-label={t('banner.styles')}>
        {styles.map(([code, name, style]) => (
          <button key={code} type="button" className="btn btn-small" style={style} title={`&${code}`} onClick={() => insert(code)}>
            {t(`banner.${name}`)}
          </button>
        ))}
      </div>
      <div className="form-row">
        <label htmlFor="motd-text">{t('banner.motd')}</label>
        <textarea
          id="motd-text"
          ref={area}
          className="field motd-field"
          rows={maxLines}
          maxLength={600}
          value={text}
          spellCheck={false}
          onChange={(e) => setText(e.target.value.split('\n').slice(0, maxLines).join('\n'))}
          aria-describedby="motd-hint"
        />
        <span id="motd-hint" className="muted small">
          {t('banner.motdHint')}
        </span>
      </div>
      <label className="check">
        <input type="checkbox" checked={centered} onChange={(e) => setCentered(e.target.checked)} />
        {t('banner.center')}
      </label>
      <div className="form-row">
        <span className="muted">{t('banner.preview')}</span>
        <div className="motd-preview">
          <Motd text={result} />
        </div>
      </div>
      {long.length > 0 && (
        <div className="alert alert-warn" role="status">
          {t(long.length > 1 ? 'banner.tooLongBoth' : 'banner.tooLong', { line: long[0] })}
        </div>
      )}
      {!freeColors && hasFreeColor(result) && (
        <div className="alert alert-warn" role="status">
          {t('banner.freeColorsPaper')}
        </div>
      )}
      <div style={{ display: 'flex', gap: 10 }}>
        {onSave ? (
          <>
            <button type="button" className="btn btn-green" disabled={saving || result === motd} onClick={() => void save()}>
              {t('common.save')}
            </button>
            <button type="button" className="btn" onClick={onClose}>
              {t('common.cancel')}
            </button>
          </>
        ) : (
          <button type="button" className="btn" onClick={onClose}>
            {t('banner.done')}
          </button>
        )}
      </div>
    </div>
  )
}
