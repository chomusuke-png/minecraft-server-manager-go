import { type CSSProperties, type FormEvent, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { applyShade, blockOf, chooseBackdrop, currentBackdrop, previewBlock, shade as savedShade, setShade, textureURL } from '../backdrop'
import { chooseTheme, holdTheme, themeChanged } from '../rotation'
import { allThemes, builtinThemes, currentThemeId, findTheme, maxNameLength, paintColors, saveTheme, type Theme, type ThemeColors, ThemeError } from '../theme'
import { derive, hardToRead, type Pick, type Picked, picks, toHex } from '../themeColors'
import { PixelIcon } from './PixelIcon'
import { ShadeSlider } from './ShadeSlider'
import { useTextures } from './useTextures'

const asVars = (colors: ThemeColors) => Object.fromEntries(Object.entries(colors).map(([key, value]) => [`--${key}`, value])) as CSSProperties

// la ventana no usa el tema que se edita: si queda ilegible, tiene que poder
// arreglarse
const ownColors = asVars(builtinThemes.find((theme) => theme.id === 'slate')!.colors)

const nameOf = (theme: Theme, t: (key: string) => string) => theme.name ?? t(`theme.${theme.id}`)

export function ThemeEditor({ editing, onClose }: { editing?: string; onClose: () => void }) {
  const { t } = useTranslation()
  const [startId, setStartId] = useState(editing ?? currentThemeId)
  const [name, setName] = useState(() => (editing ? (findTheme(editing).name ?? '') : t('themeEditor.defaultName')))
  const [block, setBlock] = useState(() => blockOf(findTheme(startId)) ?? 'none')
  const [picked, setPicked] = useState<Picked>({})
  const [typed, setTyped] = useState<Picked>({})
  const [shade, setShadeValue] = useState(savedShade)
  const [folded, setFolded] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const { textures } = useTextures()
  const nameInput = useRef<HTMLInputElement>(null)

  const start = findTheme(startId)
  const colors = derive(start.colors, picked)
  const hard = hardToRead(colors)
  const withBlock = block !== 'none' && textures?.installed === true

  useEffect(() => {
    // en el celular abriria el teclado encima
    if (window.matchMedia('(min-width: 821px)').matches) nameInput.current?.focus()
    holdTheme(true)
    return () => {
      previewBlock(null)
      holdTheme(false)
      applyShade()
    }
  }, [])

  // elegir otro tema en Ajustes es dejar este
  useEffect(() => {
    window.addEventListener(themeChanged, onClose)
    return () => window.removeEventListener(themeChanged, onClose)
  }, [onClose])

  useEffect(() => paintColors(colors))
  useEffect(() => previewBlock(block), [block])
  useEffect(() => applyShade(shade), [shade])

  function pick(key: Pick, color: string) {
    const value = color.toLowerCase()
    setPicked((current) => ({ ...current, [key]: value === toHex(start.colors[key]) ? undefined : value }))
    setTyped((current) => ({ ...current, [key]: undefined }))
  }

  function type(key: Pick, text: string) {
    if (/^#[0-9a-f]{6}$/i.test(text.trim())) pick(key, text.trim())
    else setTyped((current) => ({ ...current, [key]: text }))
  }

  function submit(event: FormEvent) {
    event.preventDefault()
    try {
      const saved = saveTheme({ id: editing, name: name.trim() || t('themeEditor.defaultName'), colors, block: block === 'none' ? undefined : block })
      setShade(shade)
      // si no, el elegido para todos los temas taparia al de este
      if (currentBackdrop() !== block) chooseBackdrop('auto')
      chooseTheme(saved.id)
    } catch (err) {
      setError(err instanceof ThemeError ? t(`theme.error.${err.code}`, { key: err.key }) : String(err))
    }
  }

  return (
    <form className="panel theme-editor" style={ownColors} role="dialog" aria-label={t(editing ? 'themeEditor.edit' : 'themeEditor.create')} data-folded={folded} onSubmit={submit}>
      <div className="grass-edge" />
      <div className="theme-sample" style={asVars(colors)} aria-hidden="true">
        <div className="panel">
          <div className="grass-edge" />
          <div className="theme-sample-body">
            <div className="kv">
              <span className="shadow">survival</span>
              <span className="muted">{t('status.stopped')}</span>
            </div>
            <div className="theme-sample-buttons">
              <span className="btn btn-green">{t('common.save')}</span>
              <span className="btn">{t('themeEditor.cancel')}</span>
              <span className="btn btn-red">{t('connections.clear')}</span>
            </div>
          </div>
        </div>
      </div>
      <div className="theme-editor-head">
        <h2>{t(editing ? 'themeEditor.edit' : 'themeEditor.create')}</h2>
        <button type="button" className="btn btn-pixel" aria-expanded={!folded} aria-label={t(folded ? 'themeEditor.unfold' : 'themeEditor.fold')} onClick={() => setFolded(!folded)}>
          <PixelIcon name={folded ? 'down' : 'up'} />
        </button>
      </div>
      <div className="theme-editor-body">
        <div className="form-row">
          <label htmlFor="theme-name">{t('themeEditor.name')}</label>
          <input id="theme-name" ref={nameInput} className="field" value={name} maxLength={maxNameLength} onChange={(e) => setName(e.target.value)} autoComplete="off" />
        </div>
        {!editing && (
          <div className="form-row">
            <label htmlFor="theme-start">{t('themeEditor.start')}</label>
            <select
              id="theme-start"
              className="field"
              value={startId}
              onChange={(e) => {
                setStartId(e.target.value)
                setBlock(blockOf(findTheme(e.target.value)) ?? 'none')
                setPicked({})
                setTyped({})
              }}
            >
              {allThemes().map((theme) => (
                <option key={theme.id} value={theme.id}>
                  {nameOf(theme, t)}
                </option>
              ))}
            </select>
          </div>
        )}
        <div className="file-list">
          {picks.map((key) => {
            // con un bloque de fondo ese color no se ve detras
            const label = t(key === 'bg' && withBlock ? 'themeEditor.color.edges' : `themeEditor.color.${key}`)
            const value = picked[key] ?? toHex(start.colors[key])
            return (
              <div key={key} className="slot theme-pick">
                <input type="color" aria-label={label} value={value} onChange={(e) => pick(key, e.target.value)} />
                <span>{label}</span>
                {picked[key] && (
                  <button
                    type="button"
                    className="btn btn-pixel"
                    title={t('themeEditor.undo')}
                    aria-label={t('themeEditor.undoColor', { color: label })}
                    onClick={() => pick(key, toHex(start.colors[key]))}
                  >
                    <PixelIcon name="restore" />
                  </button>
                )}
                <input className="field" aria-label={t('themeEditor.code', { color: label })} value={typed[key] ?? value} spellCheck={false} onChange={(e) => type(key, e.target.value)} onBlur={() => setTyped({})} />
              </div>
            )
          })}
        </div>
        {textures && (textures.installed ? (
          <div className="form-row">
            <span id="theme-block-label">
              <span className="muted">{t('themeEditor.block')}</span> {t(`backdrop.${block}`, { defaultValue: block })}
            </span>
            <div className="theme-blocks" role="radiogroup" aria-labelledby="theme-block-label">
              {['none', ...textures.blocks].map((id) => (
                <button
                  key={id}
                  type="button"
                  role="radio"
                  aria-checked={id === block}
                  aria-label={t(`backdrop.${id}`)}
                  title={t(`backdrop.${id}`)}
                  style={id === 'none' ? { background: colors.bg } : { backgroundImage: `url("${textureURL(id)}")` }}
                  onClick={() => setBlock(id)}
                />
              ))}
            </div>
          </div>
        ) : (
          <p className="muted small" style={{ margin: 0 }}>
            {t('themeEditor.noBlocks')}
          </p>
        ))}
        {withBlock && <ShadeSlider id="theme-shade" value={shade} onChange={setShadeValue} />}
        <div className={hard.length > 0 ? 'alert alert-warn' : 'alert alert-ok'} role="status">
          {hard.length > 0 ? t('themeEditor.hard', { where: hard.map((key) => t(`themeEditor.hard.${key}`)).join(', ') }) : t('themeEditor.readable')}
        </div>
        {error && (
          <div className="alert alert-error" role="alert">
            {error}
          </div>
        )}
      </div>
      <div className="theme-editor-actions">
        <button type="submit" className="btn btn-green">
          {t('themeEditor.save')}
        </button>
        <button type="button" className="btn" onClick={onClose}>
          {t('themeEditor.cancel')}
        </button>
      </div>
    </form>
  )
}

