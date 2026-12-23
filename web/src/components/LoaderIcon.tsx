import atlas from '../assets/loaders.png'

// un dibujo por tipo de servidor, en el orden del atlas. son propios, de 16x16,
// inspirados en lo que representa a cada uno
const loaders = ['paper', 'fabric', 'quilt', 'forge', 'neoforge', 'arclight', 'vanilla']

// LoaderIcon mide 32px: dos por punto
export function LoaderIcon({ type }: { type: string }) {
  const index = loaders.indexOf(type)
  if (index < 0) return null
  return <span className="loader-icon" aria-hidden="true" style={{ backgroundImage: `url("${atlas}")`, backgroundPosition: `${index * -32}px 0` }} />
}
