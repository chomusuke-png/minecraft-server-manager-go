import { type DragEvent, useEffect, useState } from 'react'

const hasFiles = (transfer: DataTransfer | null) => transfer?.types.includes('Files') ?? false

// un archivo que cae fuera de la zona haria que el navegador lo abra y se salga
// del panel. va en window, asi corre despues que las zonas
function ignoreStray(event: globalThis.DragEvent) {
  if (event.defaultPrevented || !hasFiles(event.dataTransfer)) return
  event.preventDefault()
  event.dataTransfer!.dropEffect = 'none'
}

export interface FileDrop {
  // hay archivos encima, listos para soltar
  over: boolean
  zone: {
    onDragEnter: (event: DragEvent) => void
    onDragOver: (event: DragEvent) => void
    onDragLeave: (event: DragEvent) => void
    onDrop: (event: DragEvent) => void
  }
}

// useFileDrop deja soltar archivos sobre un elemento. las carpetas no se pueden
// subir: llegan aparte, por su nombre, para poder avisar
export function useFileDrop(enabled: boolean, onFiles: (files: File[], folders: string[]) => void): FileDrop {
  const [over, setOver] = useState(false)

  useEffect(() => {
    window.addEventListener('dragover', ignoreStray)
    window.addEventListener('drop', ignoreStray)
    return () => {
      window.removeEventListener('dragover', ignoreStray)
      window.removeEventListener('drop', ignoreStray)
    }
  }, [])

  function hover(event: DragEvent) {
    if (!enabled || !hasFiles(event.dataTransfer)) return
    event.preventDefault()
    event.dataTransfer.dropEffect = 'copy'
    setOver(true)
  }

  return {
    over: over && enabled,
    zone: {
      onDragEnter: hover,
      onDragOver: hover,
      onDragLeave: (event) => {
        // pasar de un hijo a otro no es salir
        if (!event.currentTarget.contains(event.relatedTarget as Node | null)) setOver(false)
      },
      onDrop: (event) => {
        setOver(false)
        if (!enabled || !hasFiles(event.dataTransfer)) return
        event.preventDefault()
        const files: File[] = []
        const folders: string[] = []
        for (const item of event.dataTransfer.items) {
          const file = item.getAsFile()
          if (!file) continue
          if (item.webkitGetAsEntry()?.isDirectory) folders.push(file.name)
          else files.push(file)
        }
        if (files.length > 0 || folders.length > 0) onFiles(files, folders)
      },
    },
  }
}
