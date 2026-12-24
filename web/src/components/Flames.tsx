import { textureURL } from '../backdrop'

// cada columna va en otro punto de la animacion, para que no ardan todas a la vez
const delays = [0, -0.95, -0.4, -1.25, -0.7]

export function Flames() {
  const backgroundImage = `url("${textureURL('fire_0')}")`
  return (
    <span className="flames" aria-hidden="true">
      {delays.map((delay, column) => (
        <span key={delay} style={{ backgroundImage, animationDelay: `${delay}s`, maskPosition: `${column * 32}px 0` }} />
      ))}
    </span>
  )
}
