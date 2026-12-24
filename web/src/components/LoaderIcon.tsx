import atlas from '../assets/loaders.png'

const loaders = ['paper', 'fabric', 'quilt', 'forge', 'neoforge', 'arclight', 'vanilla']

export function LoaderIcon({ type }: { type: string }) {
  const index = loaders.indexOf(type)
  if (index < 0) return null
  return <span className="loader-icon" aria-hidden="true" style={{ backgroundImage: `url("${atlas}")`, backgroundPosition: `${index * -32}px 0` }} />
}
