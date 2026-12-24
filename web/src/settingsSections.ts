export const settingsSections = [
  { id: 'appearance', label: 'appearance.title', admin: false },
  { id: 'notices', label: 'notices.title', admin: false },
  { id: 'program', label: 'program.title', admin: true },
  { id: 'integrations', label: 'integrations.title', admin: true },
  { id: 'connections', label: 'connections.title', admin: true },
] as const

export function visibleSections(admin: boolean) {
  return settingsSections.filter((section) => admin || !section.admin)
}

export interface ProfileGroup {
  id: 'settings' | 'account'
  title: string
  pages: { to: string; label: string }[]
}

// lo que se despliega en la caja de perfil segun donde se este
export function openProfileGroup(pathname: string, admin: boolean): ProfileGroup | null {
  if (pathname === '/settings' || pathname.startsWith('/settings/')) {
    return { id: 'settings', title: 'nav.panelSettings', pages: visibleSections(admin).map(({ id, label }) => ({ to: `/settings/${id}`, label })) }
  }
  if (pathname !== '/account' && pathname !== '/users') return null
  const pages = [{ to: '/account', label: 'account.title' }]
  if (admin) pages.push({ to: '/users', label: 'nav.users' })
  return { id: 'account', title: 'nav.accounts', pages }
}
