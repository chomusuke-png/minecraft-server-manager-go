import { memo } from 'react'
import { parseAnsi } from './ansi'

function lineClass(text: string): string | undefined {
  if (text.startsWith('> ')) return 'line-command'
  if (/\bERROR\b|Exception|FATAL/.test(text)) return 'line-error'
  if (/\bWARN\b/.test(text)) return 'line-warn'
  if (/Done \([0-9.,]+s\)!/.test(text)) return 'line-ready'
  return undefined
}

// ConsoleLine es una linea de la consola con sus colores. va con memo porque
// hay hasta dos mil y cada una nueva las volveria a dibujar todas
export const ConsoleLine = memo(function ConsoleLine({ text }: { text: string }) {
  const pieces = parseAnsi(text)
  return (
    <div className={lineClass(pieces.map((piece) => piece.text).join(''))}>
      {pieces.map((piece, index) =>
        piece.style ? (
          <span key={index} style={piece.style}>
            {piece.text}
          </span>
        ) : (
          piece.text
        ),
      )}
    </div>
  )
})
