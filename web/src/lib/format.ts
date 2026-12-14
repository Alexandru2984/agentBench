let displayLocale = 'en'
let displayTimezone = 'UTC'
export const setDisplayLocale = (locale: string) => { displayLocale = locale === 'ro' ? 'ro-RO' : 'en' }
export const setDisplayTimezone = (timezone: string) => { displayTimezone = timezone === 'Europe/Bucharest' ? timezone : 'UTC' }
export const formatNumber = (value: number | null | undefined, maximumFractionDigits = 1): string => value == null ? '—' : new Intl.NumberFormat(displayLocale, { notation: Math.abs(value) >= 100000 ? 'compact' : 'standard', maximumFractionDigits }).format(value)
export const formatFullNumber = (value: number | null | undefined): string => value == null ? '—' : new Intl.NumberFormat(displayLocale).format(value)
export const formatMoneyMicros = (value: number | null | undefined, currency = 'USD'): string => value == null ? '—' : new Intl.NumberFormat(displayLocale, { style: 'currency', currency, minimumFractionDigits: 2, maximumFractionDigits: 2 }).format(value / 1_000_000)
export const formatMoneyMinor = (value: number | null | undefined, currency = 'USD'): string => value == null ? '—' : new Intl.NumberFormat(displayLocale, { style: 'currency', currency }).format(value / 100)
export const formatDate = (value: string | null | undefined, includeTime = true): string => value == null ? '—' : new Intl.DateTimeFormat(displayLocale, { dateStyle: 'medium', timeZone: displayTimezone, ...(includeTime ? { timeStyle: 'short' } : {}) }).format(new Date(value))
export const formatDuration = (seconds: number | null | undefined): string => {
  if (seconds == null) return '—'
  if (seconds < 60) return `${Math.round(seconds)}s`
  if (seconds < 3600) return `${Math.floor(seconds / 60)}m ${Math.round(seconds % 60)}s`
  return `${Math.floor(seconds / 3600)}h ${Math.floor((seconds % 3600) / 60)}m`
}
export const percent = (value: number | null | undefined): string => value == null ? '—' : `${(value * 100).toFixed(1)}%`
export const isRecentlyObserved = (value: string | null): boolean => value != null && Date.now() - new Date(value).getTime() < 15 * 60 * 1000
export const safeText = (value: string | null | undefined): string => value || 'Unavailable'
export const safeExternalURL = (value: string | null | undefined): string | null => {
  if (!value) return null
  try {
    const parsed = new URL(value)
    return parsed.protocol === 'https:' || parsed.protocol === 'http:' ? parsed.toString() : null
  } catch {
    return null
  }
}
