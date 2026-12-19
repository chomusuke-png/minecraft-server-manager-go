import { useEffect, useState } from 'react'
import { api, type Loader, type LoaderVersions, type ServerChoice } from '../api'

// useServerChoice guarda el servidor elegido y va buscando las versiones que
// existen para esa combinacion. lo usan la pestaña Instalación y el asistente
export function useServerChoice(initialLoader = 'paper', initialMc = '') {
  const [loaders, setLoaders] = useState<Loader[]>([])
  const [loader, setLoader] = useState(initialLoader)
  const [mcList, setMcList] = useState<{ stable: string[]; known: string[] } | null>(null)
  const [mcVersion, setMcVersion] = useState(initialMc)
  const [bases, setBases] = useState<{ base: string; label: string }[]>([])
  const [base, setBase] = useState('')
  const [versions, setVersions] = useState<LoaderVersions | null>(null)
  const [loaderVersion, setLoaderVersion] = useState('')
  const [loadingVersions, setLoadingVersions] = useState(false)
  const [error, setError] = useState<unknown>(null)

  useEffect(() => {
    api.loaders().then(setLoaders, setError)
  }, [])

  useEffect(() => {
    setMcList(null)
    setVersions(null)
    api.mcVersions(loader).then(setMcList, setError)
  }, [loader])

  // la version del loader solo se busca cuando la de Minecraft es una que el
  // loader publico
  const effectiveMc = mcVersion.trim() || mcList?.stable[0] || ''
  const mcKnown = Boolean(mcList?.known.includes(effectiveMc))

  useEffect(() => {
    setBases([])
    if (loader !== 'arclight' || !mcKnown) return
    api.arclightBases(effectiveMc).then((found) => {
      setBases(found)
      setBase((current) => (found.some((item) => item.base === current) ? current : (found[0]?.base ?? '')))
    }, setError)
  }, [loader, effectiveMc, mcKnown])

  useEffect(() => {
    setVersions(null)
    setLoaderVersion('')
    if (loader === 'vanilla' || !mcKnown || (loader === 'arclight' && !base)) return
    setLoadingVersions(true)
    api
      .loaderVersions(loader, effectiveMc, loader === 'arclight' ? base : '')
      .then(setVersions, setError)
      .finally(() => setLoadingVersions(false))
  }, [loader, effectiveMc, mcKnown, base])

  const choice: ServerChoice = {
    loaderType: loader,
    mcVersion: mcVersion.trim(),
    loaderVersion,
    arclightBase: loader === 'arclight' ? base : '',
  }

  return {
    loaders,
    loader,
    setLoader,
    mcList,
    mcVersion,
    setMcVersion,
    effectiveMc,
    bases,
    base,
    setBase,
    versions,
    loaderVersion,
    setLoaderVersion,
    loadingVersions,
    error,
    choice,
  }
}

export type ServerChoiceState = ReturnType<typeof useServerChoice>
