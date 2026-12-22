import { useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import {
  allThemes,
  applyTheme,
  currentThemeId,
  deleteTheme,
  exportTheme,
  findTheme,
  importTheme,
  maxThemeFileBytes,
  type Theme,
  ThemeError,
} from '../theme'
import { applyBackdrop } from '../backdrop'
import { BackdropPicker } from './BackdropPicker'
import { LanguageSwitch } from './ui'

// colores que se muestran como muestra en cada tarjeta de tema
const swatchKeys = ['bg', 'sidebar', 'panel', 'grass', 'btn', 'accent'] as const

export function AppearanceSettings() {
  const { t } = useTranslation()
  const [themes, setThemes] = useState(allThemes)
  const [current, setCurrent] = useState(currentThemeId)
  const [message, setMessage] = useState<{ ok: boolean; text: string } | null>(null)
  const fileInput = useRef<HTMLInputElement>(null)

  const themeName = (theme: Theme) => theme.name ?? t(`theme.${theme.id}`)
  const selected = findTheme(current)
  const isCustom = selected.id.startsWith('custom:')

  function choose(id: string) {
    applyTheme(id)
    applyBackdrop()
    setCurrent(id)
  }

  async function importFile(file: File) {
    setMessage(null)
    try {
      if (file.size > maxThemeFileBytes) throw new ThemeError('tooBig')
      const theme = importTheme(await file.text(), file.name.replace(/\.json$/i, ''))
      setThemes(allThemes())
      choose(theme.id)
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
    // nombre de archivo sin acentos ni simbolos: "Océano" queda "oceano"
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
    applyBackdrop()
    setThemes(allThemes())
    setCurrent(currentThemeId())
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
        <div className="form-row">
          <span id="theme-label" style={{ color: 'var(--muted)' }}>
            {t('appearance.theme')}
          </span>
          <div className="loader-cards theme-cards" role="radiogroup" aria-labelledby="theme-label">
            {themes.map((theme) => (
              <button
                key={theme.id}
                type="button"
                role="radio"
                aria-checked={theme.id === current}
                className="slot loader-card"
                onClick={() => choose(theme.id)}
              >
                <span className="swatches" aria-hidden="true">
                  {swatchKeys.map((key) => (
                    <span key={key} style={{ background: theme.colors[key] }} />
                  ))}
                </span>
                <span className="shadow">{themeName(theme)}</span>
                {theme.id.startsWith('custom:') && <span className="muted small">{t('appearance.custom')}</span>}
              </button>
            ))}
          </div>
        </div>
        {message && (
          <div className={`alert ${message.ok ? 'alert-ok' : 'alert-error'}`} role={message.ok ? 'status' : 'alert'}>
            {message.text}
          </div>
        )}
        <div style={{ display: 'flex', flexWrap: 'wrap', gap: 10 }}>
          <button type="button" className="btn" onClick={() => fileInput.current?.click()}>
            {t('appearance.import')}
          </button>
          <button type="button" className="btn" onClick={exportSelected}>
            {t('appearance.export')}
          </button>
          {isCustom && (
            <button type="button" className="btn btn-red" onClick={removeSelected}>
              {t('appearance.delete')}
            </button>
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
      </div>
    </section>
  )
}
