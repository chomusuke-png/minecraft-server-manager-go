import { useEffect, useState } from 'react'
import { api, type Loader, type LoaderVersions, type ServerChoice } from '../api'

// lo que se trajo, con para que se pidio: al cambiar de servidor lo anterior ya
// no vale, aunque todavia no llegue lo nuevo
interface Fetched<T> {
  key: string
  data?: T
  error?: unknown
}

// useFetched pide algo cada vez que cambia key, y da solo lo que corresponde a
// la actual. con key vacia no pide nada
function useFetched<T>(key: string, load: () => Promise<T>): { data: T | null; error: unknown; loading: boolean } {
  const [fetched, setFetched] = useState<Fetched<T>>({ key: '' })
  useEffect(() => {
    if (!key) return
    let active = true
    load().then(
      (data) => active && setFetched({ key, data }),
      (error) => active && setFetched({ key, error }),
    )
    return () => {
      active = false
    }
    // load sale de lo mismo que key
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key])
  const current = key !== '' && fetched.key === key
  return { data: (current && fetched.data) || null, error: current ? fetched.error : null, loading: key !== '' && !current }
}

// useServerChoice guarda el servidor elegido y va buscando las versiones que
// existen para esa combinacion. lo usan la pestaña Instalación y el asistente
export function useServerChoice(initialLoader = 'paper', initialMc = '') {
  const [loader, setLoader] = useState(initialLoader)
  const [mcVersion, setMcVersion] = useState(initialMc)
  const [chosenBase, setBase] = useState('')
  const [chosenVersion, setChosenVersion] = useState({ key: '', version: '' })

  const loaders = useFetched<Loader[]>('loaders', () => api.loaders())
  const mcList = useFetched(loader, () => api.mcVersions(loader))

  // la version del loader solo se busca cuando la de Minecraft es una que el
  // loader publico
  const typed = mcVersion.trim()
  const effectiveMc = typed || mcList.data?.stable[0] || ''
  const mcKnown = Boolean(mcList.data?.known.includes(effectiveMc))

  const isArclight = loader === 'arclight'
  const bases = useFetched(isArclight && mcKnown ? effectiveMc : '', () => api.arclightBases(effectiveMc))
  const base = !isArclight ? '' : (bases.data?.find((item) => item.base === chosenBase) ?? bases.data?.[0])?.base ?? ''

  const versionsKey = loader === 'vanilla' || !mcKnown || (isArclight && !base) ? '' : `${loader} ${effectiveMc} ${base}`
  const versions = useFetched<LoaderVersions>(versionsKey, () => api.loaderVersions(loader, effectiveMc, base))
  // elegida para otra combinacion no sirve
  const loaderVersion = chosenVersion.key === versionsKey ? chosenVersion.version : ''

  const choice: ServerChoice = { loaderType: loader, mcVersion: typed, loaderVersion, arclightBase: base }

  return {
    loaders: loaders.data ?? [],
    loader,
    setLoader,
    mcList: mcList.data,
    mcVersion,
    setMcVersion,
    effectiveMc,
    // se escribio una version que este servidor no tiene
    unsupportedMc: typed !== '' && mcList.data !== null && !mcKnown,
    bases: bases.data ?? [],
    base,
    setBase,
    versions: versions.data,
    loaderVersion,
    setLoaderVersion: (version: string) => setChosenVersion({ key: versionsKey, version }),
    loadingVersions: versions.loading,
    error: loaders.error ?? mcList.error ?? bases.error ?? versions.error,
    choice,
  }
}

export type ServerChoiceState = ReturnType<typeof useServerChoice>
