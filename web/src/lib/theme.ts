export type Theme = 'system' | 'light' | 'dark'

const systemDark = window.matchMedia?.('(prefers-color-scheme: dark)')
export const storedTheme = (): Theme => {
  const value = localStorage.getItem('agentbench.theme')
  return value === 'light' || value === 'dark' ? value : 'system'
}

// Stylesheets follow the system until one of these classes overrides it.
export function applyTheme(theme: Theme) {
  const dark = theme === 'dark' || (theme === 'system' && Boolean(systemDark?.matches))
  document.documentElement.classList.toggle('dark', dark)
  document.documentElement.classList.toggle('light', !dark)
}

export function watchSystemTheme() {
  systemDark?.addEventListener('change', () => applyTheme(storedTheme()))
}
