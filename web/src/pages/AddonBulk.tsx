import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'
import type { Addon, AddonAction } from '../api'
import { PixelIcon } from '../components/PixelIcon'
import { Modal } from '../components/ui'

// AddonBulk es la barra para elegir todos los complementos de la lista y hacer
// algo con los marcados
export function AddonBulk({
  addons,
  selected,
  disabled,
  onSelect,
  onAction,
}: {
  addons: Addon[]
  selected: Addon[]
  disabled: boolean
  onSelect: (names: string[]) => void
  onAction: (action: AddonAction, names: string[]) => Promise<void>
}) {
  const { t } = useTranslation()
  const [confirming, setConfirming] = useState(false)
  const close = useCallback(() => setConfirming(false), [])
  const all = selected.length === addons.length
  const off = selected.filter((addon) => !addon.enabled)
  const on = selected.filter((addon) => addon.enabled)
  const names = (list: Addon[]) => list.map((addon) => addon.name)

  return (
    <div className="addon-bulk">
      <label className="check">
        <input
          type="checkbox"
          checked={all}
          disabled={disabled}
          ref={(input) => {
            if (input) input.indeterminate = selected.length > 0 && !all
          }}
          onChange={() => onSelect(all ? [] : names(addons))}
        />
        {selected.length > 0 ? t('addons.selected', { count: selected.length }) : t('addons.selectAll')}
      </label>
      {selected.length > 0 && (
        <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6 }}>
          <button type="button" className="btn btn-green btn-small" disabled={disabled || off.length === 0} onClick={() => void onAction('enable', names(off))}>
            <PixelIcon name="power" />
            {t('addons.enable')}
          </button>
          <button type="button" className="btn btn-small" disabled={disabled || on.length === 0} onClick={() => void onAction('disable', names(on))}>
            <PixelIcon name="power" />
            {t('addons.disable')}
          </button>
          <button type="button" className="btn btn-red btn-small" disabled={disabled} onClick={() => setConfirming(true)}>
            <PixelIcon name="trash" />
            {t('addons.delete')}
          </button>
        </div>
      )}
      {confirming && (
        <Modal title={t('addons.deleteTitle', { count: selected.length })} onClose={close}>
          <p style={{ margin: 0 }}>{t('addons.deleteWarning')}</p>
          <ul className="slot addon-names">
            {names(selected).map((name) => (
              <li key={name}>{name}</li>
            ))}
          </ul>
          <div style={{ display: 'flex', flexWrap: 'wrap', justifyContent: 'flex-end', gap: 8 }}>
            <button type="button" className="btn" onClick={close}>
              {t('common.cancel')}
            </button>
            <button
              type="button"
              className="btn btn-red"
              disabled={disabled}
              onClick={() => {
                close()
                void onAction('delete', names(selected))
              }}
            >
              {t('addons.delete')}
            </button>
          </div>
        </Modal>
      )}
    </div>
  )
}
