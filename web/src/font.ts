import { keep } from './appearanceStore'

export const fonts = ['monocraft', 'atkinson', 'pixelify', 'jetbrains', 'vt323', 'galactic'] as const
export type Font = (typeof fonts)[number]

export const consoleFonts = ['same', ...fonts] as const
export type ConsoleFont = (typeof consoleFonts)[number]

const fontKey = 'msm.font'
const consoleFontKey = 'msm.consoleFont'

export function currentFont(): Font {
  return fonts.find((font) => font === localStorage.getItem(fontKey)) ?? 'monocraft'
}

export function currentConsoleFont(): ConsoleFont {
  return consoleFonts.find((font) => font === localStorage.getItem(consoleFontKey)) ?? 'same'
}

export function applyFont() {
  document.documentElement.dataset.font = currentFont()
  document.documentElement.dataset.consoleFont = currentConsoleFont()
}

export function chooseFont(font: Font) {
  keep(fontKey, font)
  applyFont()
}

export function chooseConsoleFont(font: ConsoleFont) {
  keep(consoleFontKey, font)
  applyFont()
}

applyFont()
