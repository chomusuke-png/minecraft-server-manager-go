// lo que se ve igual en todos los equipos de una cuenta. se guarda tambien en el
// navegador, para pintarlo antes de preguntarle al servidor. si cambia, tiene que
// cambiar appearanceKeys en appearance.go
export const appearanceKeys = ['msm.theme', 'msm.themeFavorites', 'msm.themeEvery', 'msm.customThemes', 'msm.backdrop', 'msm.backdropShade', 'msm.font', 'msm.consoleFont'] as const
export type AppearanceKey = (typeof appearanceKeys)[number]
export type Appearance = Record<string, string>

export const appearanceKept = 'msm:appearance'

export function keep(key: AppearanceKey, value: string) {
  if (localStorage.getItem(key) === value) return
  localStorage.setItem(key, value)
  window.dispatchEvent(new Event(appearanceKept))
}

export function localAppearance(): Appearance {
  const values: Appearance = {}
  for (const key of appearanceKeys) {
    const value = localStorage.getItem(key)
    if (value !== null) values[key] = value
  }
  return values
}

// true si algo cambio
export function replaceLocalAppearance(values: Appearance): boolean {
  let changed = false
  for (const key of appearanceKeys) {
    const value = values[key] ?? null
    if (localStorage.getItem(key) === value) continue
    changed = true
    if (value === null) localStorage.removeItem(key)
    else localStorage.setItem(key, value)
  }
  return changed
}
