import i18n from 'i18next'
import { initReactI18next } from 'react-i18next'
import en from './locales/en.json'
import es from './locales/es.json'

export const languages = ['es', 'en'] as const
export type Language = (typeof languages)[number]

const storageKey = 'msm.language'

function isLanguage(value: string | null | undefined): value is Language {
  return (languages as readonly string[]).includes(value ?? '')
}

// el idioma guardado gana, despues el del navegador y por ultimo el español
function initialLanguage(): Language {
  const saved = localStorage.getItem(storageKey)
  if (isLanguage(saved)) return saved
  const browser = navigator.language.toLowerCase().split('-')[0]
  return isLanguage(browser) ? browser : 'es'
}

void i18n.use(initReactI18next).init({
  resources: { es: { translation: es }, en: { translation: en } },
  lng: initialLanguage(),
  fallbackLng: 'es',
  interpolation: { escapeValue: false },
})

i18n.on('languageChanged', (language) => {
  localStorage.setItem(storageKey, language)
  document.documentElement.lang = language
})
document.documentElement.lang = i18n.language

export function currentLanguage(): Language {
  return isLanguage(i18n.language) ? i18n.language : 'es'
}

export default i18n
