import i18n from 'i18next'
import { initReactI18next } from 'react-i18next'
import en from './locales/en.json'
import es from './locales/es.json'

export const languages = ['es', 'en'] as const
export type Language = (typeof languages)[number]

const storageKey = 'msm.language'

// el idioma guardado gana, despues el del navegador y por ultimo el español
function initialLanguage(): Language {
  const saved = localStorage.getItem(storageKey)
  if (saved === 'es' || saved === 'en') return saved
  const browser = navigator.language.toLowerCase().split('-')[0]
  return browser === 'en' ? 'en' : 'es'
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
  return i18n.language === 'en' ? 'en' : 'es'
}

export default i18n
