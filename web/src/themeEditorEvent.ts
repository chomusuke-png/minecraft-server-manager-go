export const themeEditorAsked = 'msm:theme-editor'

// lo abre Ajustes, pero vive fuera de las paginas para seguir a la vista al
// recorrer el panel
export function openThemeEditor(id?: string) {
  window.dispatchEvent(new CustomEvent(themeEditorAsked, { detail: id }))
}
