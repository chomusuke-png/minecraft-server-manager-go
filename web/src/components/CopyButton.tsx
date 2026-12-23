import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { PixelIcon } from './PixelIcon'

export function CopyButton({ text }: { text: string }) {
  const { t } = useTranslation()
  const [copied, setCopied] = useState(false)

  useEffect(() => {
    if (!copied) return
    const timer = setTimeout(() => setCopied(false), 1500)
    return () => clearTimeout(timer)
  }, [copied])

  const label = copied ? t('card.copied') : t('card.copy')
  return (
    <button type="button" className="copy-button" aria-label={label} title={label} data-copied={copied || undefined} onClick={() => void copyText(text).then(setCopied)}>
      <PixelIcon name={copied ? 'check' : 'copy'} />
    </button>
  )
}

// copyText dice si pudo copiar. el portapapeles del navegador solo existe con
// HTTPS o en localhost; al entrar por la IP local se copia desde un campo
async function copyText(text: string): Promise<boolean> {
  if (window.isSecureContext) {
    return navigator.clipboard.writeText(text).then(
      () => true,
      () => false,
    )
  }
  const focused = document.activeElement
  const field = document.createElement('textarea')
  field.value = text
  field.readOnly = true
  field.style.cssText = 'position: fixed; top: 0; opacity: 0'
  document.body.append(field)
  field.select()
  const done = document.execCommand('copy')
  field.remove()
  if (focused instanceof HTMLElement) focused.focus({ preventScroll: true })
  return done
}
