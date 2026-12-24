import { createContext, use } from 'react'

export interface MenuSlots {
  // lo que la pagina abierta agrega al menu del celular, como las pestañas de un
  // servidor
  sections: HTMLElement | null
  title: HTMLElement | null
  close: () => void
}

export const MenuContext = createContext<MenuSlots>({ sections: null, title: null, close: () => undefined })

export function useMenu(): MenuSlots {
  return use(MenuContext)
}
