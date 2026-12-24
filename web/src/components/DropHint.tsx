import { PixelIcon } from './PixelIcon'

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
