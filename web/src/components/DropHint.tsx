import { PixelIcon } from './PixelIcon'

// DropHint tapa la zona mientras hay archivos encima y dice donde van a quedar
export function DropHint({ text }: { text: string }) {
  return (
    <div className="drop-hint" aria-hidden="true">
      <span className="shadow">
        <PixelIcon name="upload-file" />
        {text}
      </span>
    </div>
  )
}
