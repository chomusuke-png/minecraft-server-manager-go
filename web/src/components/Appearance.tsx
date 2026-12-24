import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import {
  allThemes,
  chosenThemeId,
  currentThemeId,
  deleteTheme,
  exportTheme,
  favoriteThemes,
  findTheme,
  importTheme,
  isCustom,
  maxThemeFileBytes,
  randomTheme,
  type Theme,
  ThemeError,
  toggleFavorite,
} from '../theme'
import { onlyHere, setOnlyHere } from '../accountAppearance'
import { chooseTheme, maxSeconds, minSeconds, rotationPool, rotationSeconds, setRotationSeconds, themeChanged } from '../rotation'
import { BackdropPicker } from './BackdropPicker'
import { FontPicker } from './FontPicker'
import { openThemeEditor } from '../themeEditorEvent'
import { PixelIcon } from './PixelIcon'
import { LanguageSwitch } from './ui'

const swatchKeys = ['bg', 'sidebar', 'panel', 'grass', 'btn', 'accent'] as const

export function AppearanceSettings() {
  const { t } = useTranslation()
  const [themes, setThemes] = useState(allThemes)
  const [chosen, setChosen] = useState(chosenThemeId)
  const [current, setCurrent] = useState(currentThemeId)
  const [favorites, setFavorites] = useState(favoriteThemes)
  const [local, setLocal] = useState(onlyHere)
  const [message, setMessage] = useState<{ ok: boolean; text: string } | null>(null)
  const fileInput = useRef<HTMLInputElement>(null)

  const themeName = (theme: Theme) => theme.name ?? t(`theme.${theme.id}`)
  const selected = findTheme(current)
  const rotating = chosen === randomTheme
  const own = !rotating && isCustom(selected.id)

  useEffect(() => {
    const refresh = () => {
      setChosen(chosenThemeId())
      setCurrent(currentThemeId())
      setFavorites(favoriteThemes())
      setThemes(allThemes())
    }
    window.addEventListener(themeChanged, refresh)
    return () => window.removeEventListener(themeChanged, refresh)
  }, [])

  function toggle(id: string) {
    toggleFavorite(id)
    setFavorites(favoriteThemes())
  }

  async function importFile(file: File) {
    setMessage(null)
    try {
      if (file.size > maxThemeFileBytes) throw new ThemeError('tooBig')
      const theme = importTheme(await file.text(), file.name.replace(/\.json$/i, ''))
      setThemes(allThemes())
      chooseTheme(theme.id)
      setMessage({ ok: true, text: t('appearance.imported', { name: themeName(theme) }) })
    } catch (err) {
      const text = err instanceof ThemeError ? t(`theme.error.${err.code}`, { key: err.key }) : String(err)
      setMessage({ ok: false, text })
    }
  }

  function exportSelected() {
    const name = themeName(selected)
    const url = URL.createObjectURL(new Blob([exportTheme(selected, name)], { type: 'application/json' }))
    const link = document.createElement('a')
    link.href = url
    const slug = name
      .normalize('NFD')
      .replace(/[\u0300-\u036f]/g, '')
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, '-')
      .replace(/^-|-$/g, '')
    link.download = `msm-theme-${slug || 'custom'}.json`
    link.click()
    URL.revokeObjectURL(url)
  }

  function removeSelected() {
    if (!window.confirm(t('appearance.confirmDelete', { name: themeName(selected) }))) return
    deleteTheme(selected.id)
    chooseTheme(chosenThemeId())
    setThemes(allThemes())
    setChosen(chosenThemeId())
    setCurrent(currentThemeId())
    setFavorites(favoriteThemes())
    setMessage(null)
  }

  return (
    <section className="panel">
      <div className="grass-edge" />
      <div className="section form">
        <h2>{t('appearance.title')}</h2>
        <p className="muted" style={{ margin: 0 }}>
          {t('appearance.intro')}
        </p>
        <div className="grid-2">
          <div className="form-row">
            <label htmlFor="panel-language">{t('language.label')}</label>
            <LanguageSwitch id="panel-language" className="field" />
          </div>
        </div>
        <FontPicker />
        <div className="form-row">
          <span id="theme-label" style={{ color: 'var(--muted)' }}>
            {t('appearance.theme')}
          </span>
          <div className="loader-cards theme-cards" role="radiogroup" aria-labelledby="theme-label">
            {themes.map((theme) => {
              const favorite = favorites.includes(theme.id)
              return (
                <div key={theme.id} className="theme-card">
                  <button
                    type="button"
                    role="radio"
                    aria-checked={theme.id === chosen}
                    className="slot loader-card"
                    onClick={() => chooseTheme(theme.id)}
                  >
                    <span className="swatches" aria-hidden="true">
                      {swatchKeys.map((key) => (
                        <span key={key} style={{ background: theme.colors[key] }} />
                      ))}
                    </span>
                    <span className="shadow">{themeName(theme)}</span>
                    {isCustom(theme.id) && <span className="muted small">{t('appearance.custom')}</span>}
                  </button>
                  <button
                    type="button"
                    className="theme-star"
                    aria-pressed={favorite}
                    aria-label={t('appearance.favorite', { name: themeName(theme) })}
                    title={t(favorite ? 'appearance.unmark' : 'appearance.mark')}
                    onClick={() => toggle(theme.id)}
                  >
                    <PixelIcon name="star" />
                  </button>
                </div>
              )
            })}
            <button type="button" role="radio" aria-checked={rotating} className="slot loader-card" onClick={() => chooseTheme(randomTheme)}>
              <span className="swatches" aria-hidden="true">
                {rotationPool().map((id) => (
                  <span key={id} style={{ background: findTheme(id).colors.grass }} />
                ))}
              </span>
              <span className="shadow">{t('theme.random')}</span>
            </button>
          </div>
          {rotating && <Rotation current={themeName(selected)} favorites={favorites.length} />}
        </div>
        {message && (
          <div className={`alert ${message.ok ? 'alert-ok' : 'alert-error'}`} role={message.ok ? 'status' : 'alert'}>
            {message.text}
          </div>
        )}
        <div style={{ display: 'flex', flexWrap: 'wrap', gap: 10 }}>
          <button type="button" className="btn btn-green" onClick={() => openThemeEditor()}>
            {t('themeEditor.create')}
          </button>
          <button type="button" className="btn" onClick={() => fileInput.current?.click()}>
            {t('appearance.import')}
          </button>
          <button type="button" className="btn" onClick={exportSelected}>
            {t('appearance.export')}
          </button>
          {own && (
            <>
              <button type="button" className="btn" onClick={() => openThemeEditor(selected.id)}>
                {t('themeEditor.edit')}
              </button>
              <button type="button" className="btn btn-red" onClick={removeSelected}>
                {t('appearance.delete')}
              </button>
            </>
          )}
          <input
            ref={fileInput}
            type="file"
            accept="application/json,.json"
            className="visually-hidden"
            tabIndex={-1}
            aria-hidden="true"
            onChange={(e) => {
              const file = e.target.files?.[0]
              e.target.value = ''
              if (file) void importFile(file)
            }}
          />
        </div>
        <p className="muted small" style={{ margin: 0 }}>
          {t('appearance.formatHint')}
        </p>
        <BackdropPicker />
        <div>
          <label className="check">
            <input
              type="checkbox"
              checked={local}
              onChange={(e) => {
                setLocal(e.target.checked)
                setOnlyHere(e.target.checked)
              }}
              aria-describedby="appearance-local-hint"
            />
            {t('appearance.onlyHere')}
          </label>
          <span id="appearance-local-hint" className="muted small">
            {t('appearance.onlyHereHint')}
          </span>
        </div>
      </div>
    </section>
  )
}

function Rotation({ current, favorites }: { current: string; favorites: number }) {
  const { t } = useTranslation()
  const [seconds] = useState(rotationSeconds)
  const [unit, setUnit] = useState(seconds % 60 === 0 ? 60 : 1)
  const [amount, setAmount] = useState(String(seconds / unit))
  const total = Math.round(Number(amount) * unit)
  const valid = total >= minSeconds && total <= maxSeconds

  function change(nextAmount: string, nextUnit: number) {
    setAmount(nextAmount)
    setUnit(nextUnit)
    const next = Math.round(Number(nextAmount) * nextUnit)
    if (next >= minSeconds && next <= maxSeconds) setRotationSeconds(next)
  }

  return (
    <div className="slot rotation">
      <label htmlFor="rotation-amount">{t('rotation.every')}</label>
      <input id="rotation-amount" type="number" min={unit === 60 ? 1 : minSeconds} className="field" value={amount} onChange={(e) => change(e.target.value, unit)} />
      <select className="field" aria-label={t('rotation.unit')} value={unit} onChange={(e) => change(amount, Number(e.target.value))}>
        <option value={1}>{t('rotation.seconds')}</option>
        <option value={60}>{t('rotation.minutes')}</option>
      </select>
      <span className="muted">{t('rotation.now', { name: current })}</span>
      {!valid && (
        <p className="small" role="alert" style={{ color: 'var(--red)' }}>
          {t('rotation.invalid', { min: minSeconds })}
        </p>
      )}
      <p className="muted small">{t(favorites === 0 ? 'rotation.all' : favorites === 1 ? 'rotation.single' : 'rotation.favorites', { total: favorites })}</p>
    </div>
  )
}
