import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { chooseConsoleFont, chooseFont, consoleFonts, currentConsoleFont, currentFont, fonts } from '../font'
import { themeChanged } from '../rotation'

export function FontPicker() {
  const { t } = useTranslation()
  const [font, setFont] = useState(currentFont)
  const [consoleFont, setConsoleFont] = useState(currentConsoleFont)

  useEffect(() => {
    const refresh = () => {
      setFont(currentFont())
      setConsoleFont(currentConsoleFont())
    }
    window.addEventListener(themeChanged, refresh)
    return () => window.removeEventListener(themeChanged, refresh)
  }, [])

  return (
    <div className="form readable">
      <FontCards
        id="font"
        label={t('font.label')}
        options={fonts}
        current={font}
        sample="Block Machine"
        onChoose={(next) => {
          chooseFont(next)
          setFont(next)
        }}
      />
      <FontCards
        id="console-font"
        label={t('font.console')}
        options={consoleFonts}
        current={consoleFont}
        sample="[12:00] 0O 1l"
        onChoose={(next) => {
          chooseConsoleFont(next)
          setConsoleFont(next)
        }}
      />
      {(font === 'galactic' || consoleFont === 'galactic') && <span className="muted small">{t('font.galacticHint')}</span>}
    </div>
  )
}

function FontCards<T extends string>({ id, label, options, current, sample, onChoose }: { id: string; label: string; options: readonly T[]; current: T; sample: string; onChoose: (font: T) => void }) {
  const { t } = useTranslation()
  return (
    <div className="form-row">
      <span id={`${id}-label`} className="muted">
        {label}
      </span>
      <div className="loader-cards font-cards" role="radiogroup" aria-labelledby={`${id}-label`}>
        {options.map((font) => (
          <button key={font} type="button" role="radio" aria-checked={font === current} className="slot loader-card" onClick={() => onChoose(font)}>
            {font !== 'same' && (
              <span className="font-sample" data-sample={font} aria-hidden="true">
                {sample}
              </span>
            )}
            <span className="shadow">{t(`font.${font as string}`)}</span>
          </button>
        ))}
      </div>
    </div>
  )
}
