export const settingsSections = [
  { id: 'appearance', label: 'appearance.title', admin: false },
  { id: 'notices', label: 'notices.title', admin: false },
  { id: 'account', label: 'account.title', admin: false },
  { id: 'program', label: 'program.title', admin: true },
  { id: 'integrations', label: 'integrations.title', admin: true },
  { id: 'connections', label: 'connections.title', admin: true },
] as const

export function visibleSections(admin: boolean) {
  return settingsSections.filter((section) => admin || !section.admin)
}
