import atlas from '../assets/icons.png'

// los iconos propios, en el orden del atlas: de izquierda a derecha y de arriba
// a abajo. son de 9x9 puntos, dibujados para ir con Monocraft
const icons = [
  ...(['start', 'stop', 'reload', 'console', 'power'] as const),
  ...(['upload', 'download', 'restore', 'trash', 'pencil'] as const),
  ...(['folder', 'file', 'list', 'up', 'down'] as const),
  ...(['menu', 'close', 'broken', 'upload-file', 'search'] as const),
  ...(['star', 'copy', 'check', 'puzzle', 'send', 'dice'] as const),
]

// cuantos entran por lado. el atlas es cuadrado
const perSide = 6

// PixelIcon mide 18px: dos por punto, para que los bordes queden nitidos. el
// atlas es blanco y se usa de molde, asi toma el color del texto. es decorativo,
// asi que el boton tiene que llevar su propio aria-label o texto
export function PixelIcon({ name }: { name: (typeof icons)[number] }) {
  const index = icons.indexOf(name)
  const at = (cell: number) => `${(cell / (perSide - 1)) * 100}%`
  return (
    // la sombra va en el de afuera: en el mismo, el molde la recortaria
    <span className="pixel-icon" aria-hidden="true">
      <span
        style={{
          maskImage: `url("${atlas}")`,
          maskSize: `${perSide * 100}%`,
          maskPosition: `${at(index % perSide)} ${at(Math.floor(index / perSide))}`,
        }}
      />
    </span>
  )
}
