import { type KeyboardEvent, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api, type Instance } from '../api'
import { integrationWindows } from '../integrations'
import { PixelIcon } from './PixelIcon'

// IntegrationShortcut abre las integraciones desde la consola. con una sola la
// abre directo, con varias deja elegir, y sin ninguna no se ve. la ventana la
// pone quien lo usa: no puede ir adentro del formulario de la consola
export function IntegrationShortcut({ instance, onOpen }: { instance: Instance; onOpen: (id: string) => void }) {
  const { t } = useTranslation()
  const [ids, setIDs] = useState<string[]>([])
  const [open, setOpen] = useState(false)
  const box = useRef<HTMLDivElement>(null)
  const button = useRef<HTMLButtonElement>(null)

  // al iniciar o detener pudieron cambiar los plugins. si falla no se muestra:
  // es solo un atajo
  useEffect(() => {
    let active = true
    api.integrations(instance.name).then(
      (found) => active && setIDs(found.integrations.filter((id) => id in integrationWindows)),
      () => active && setIDs([]),
    )
    return () => {
      active = false
    }
  }, [instance.name, instance.status.state])

  useEffect(() => {
    if (!open) return
    box.current?.querySelector<HTMLElement>('.shortcut-menu button')?.focus()
    const onDown = (event: PointerEvent) => {
      if (!box.current?.contains(event.target as Node)) setOpen(false)
    }
    document.addEventListener('pointerdown', onDown)
    return () => document.removeEventListener('pointerdown', onDown)
  }, [open])

  if (ids.length === 0) return null

  const single = ids.length === 1
  const label = single ? t('integration.openName', { name: t(`integration.${ids[0]}.title`) }) : t('integration.list')

  function choose(id: string) {
    setOpen(false)
    // la ventana devuelve el foco a donde estaba, y la opcion del menu ya no va a estar
    button.current?.focus()
    onOpen(id)
  }

  function onKeyDown(event: KeyboardEvent) {
    if (event.key !== 'Escape' || !open) return
    setOpen(false)
    button.current?.focus()
  }

  return (
    <div ref={box} className="shortcut" onKeyDown={onKeyDown}>
      <button
        ref={button}
        type="button"
        className="btn btn-icon"
        aria-label={label}
        title={label}
        aria-expanded={single ? undefined : open}
        onClick={() => (single ? choose(ids[0]) : setOpen(!open))}
      >
        <PixelIcon name="puzzle" />
      </button>
      {open && !single && (
        <div className="panel shortcut-menu">
          {ids.map((id) => (
            <button key={id} type="button" className="btn" onClick={() => choose(id)}>
              <span>{t(`integration.${id}.title`)}</span>
              <span className="small">{t(`integration.${id}.about`)}</span>
            </button>
          ))}
        </div>
      )}
    </div>
  )
}
