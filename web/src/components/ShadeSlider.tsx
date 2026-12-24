import { useTranslation } from 'react-i18next'
import { maxShade, minShade } from '../backdrop'

export function ShadeSlider({ id, value, onChange }: { id: string; value: number; onChange: (value: number) => void }) {
  const { t } = useTranslation()
  return (
    <div className="form-row shade">
      <label htmlFor={id}>{t('backdrop.shade')}</label>
      <span>{value} %</span>
      <input id={id} type="range" min={minShade} max={maxShade} value={value} onChange={(e) => onChange(Number(e.target.value))} aria-describedby={`${id}-hint`} />
      <span id={`${id}-hint`} className="muted small">
        {t('backdrop.shadeHint')}
      </span>
    </div>
  )
}
