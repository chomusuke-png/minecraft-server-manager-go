import i18n from 'i18next'
import { initReactI18next } from 'react-i18next'
import en from './locales/en.json'
import es from './locales/es.json'

export const languages = ['es', 'en'] as const
export type Language = (typeof languages)[number]
export type LanguagePreference = Language | 'system'

const catalogs = import.meta.glob<Record<string, string>>('./integrations/*/locales/*.json', { eager: true, import: 'default' })

function textsOf(language: Language, own: Record<string, string>) {
  const others = Object.entries(catalogs).filter(([path]) => path.endsWith(`/${language}.json`))
  return Object.assign({}, own, ...others.map(([, texts]) => texts)) as Record<string, string>
}

const storageKey = 'msm.language'

export const fallbackLanguage: Language = 'en'

function isLanguage(value: string | null | undefined): value is Language {
  return (languages as readonly string[]).includes(value ?? '')
}

export function systemLanguage(): Language {
  const preferred = navigator.languages?.length ? navigator.languages : [navigator.language]
  for (const tag of preferred) {
    const base = tag.toLowerCase().split('-')[0]
    if (isLanguage(base)) return base
  }
  return fallbackLanguage
}

export function languagePreference(): LanguagePreference {
  const saved = localStorage.getItem(storageKey)
  return isLanguage(saved) ? saved : 'system'
}

function resolve(preference: LanguagePreference): Language {
  return preference === 'system' ? systemLanguage() : preference
}

void i18n.use(initReactI18next).init({
  resources: { es: { translation: textsOf('es', es) }, en: { translation: textsOf('en', en) } },
  lng: resolve(languagePreference()),
  fallbackLng: fallbackLanguage,
  interpolation: { escapeValue: false },
})

i18n.on('languageChanged', (language) => {
  document.documentElement.lang = language
})
document.documentElement.lang = i18n.language

export function setLanguagePreference(preference: LanguagePreference) {
  if (preference === 'system') localStorage.removeItem(storageKey)
  else localStorage.setItem(storageKey, preference)
  void i18n.changeLanguage(resolve(preference))
}

window.addEventListener('languagechange', () => {
  if (languagePreference() === 'system') void i18n.changeLanguage(systemLanguage())
})

export function currentLanguage(): Language {
  return isLanguage(i18n.language) ? i18n.language : fallbackLanguage
}

export default i18n
