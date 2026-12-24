import { tr } from './translate'

let displayLocale = 'en'
let displayTimezone = 'UTC'
export const setDisplayLocale = (locale: string) => { displayLocale = locale === 'ro' ? 'ro-RO' : 'en' }
export const setDisplayTimezone = (timezone: string) => {
  try {
    new Intl.DateTimeFormat('en', { timeZone: timezone })
    displayTimezone = timezone
  } catch {
    displayTimezone = 'UTC'
  }
}
// calendarDay returns YYYY-MM-DD in the viewer's timezone, as the API expects.
export const calendarDay = (daysAgo = 0, now = Date.now()): string => {
  const parts = new Intl.DateTimeFormat('en-US', { timeZone: displayTimezone, year: 'numeric', month: '2-digit', day: '2-digit' }).formatToParts(now)
  const part = (type: string) => Number(parts.find((item) => item.type === type)?.value)
  return new Date(Date.UTC(part('year'), part('month') - 1, part('day') - daysAgo)).toISOString().slice(0, 10)
}
export const timezoneOptions = (current: string): string[] => {
  const supported = typeof Intl.supportedValuesOf === 'function' ? Intl.supportedValuesOf('timeZone') : []
  return [...new Set(['UTC', current, ...supported])]
}
export const formatNumber = (value: number | null | undefined, maximumFractionDigits = 1): string => value == null ? '—' : new Intl.NumberFormat(displayLocale, { notation: Math.abs(value) >= 100000 ? 'compact' : 'standard', maximumFractionDigits }).format(value)
export const formatFullNumber = (value: number | null | undefined): string => value == null ? '—' : new Intl.NumberFormat(displayLocale).format(value)
export const formatMoneyMicros = (value: number | null | undefined, currency = 'USD'): string => value == null ? '—' : new Intl.NumberFormat(displayLocale, { style: 'currency', currency, minimumFractionDigits: 2, maximumFractionDigits: 2 }).format(value / 1_000_000)
export const formatMoneyMinor = (value: number | null | undefined, currency = 'USD'): string => value == null ? '—' : new Intl.NumberFormat(displayLocale, { style: 'currency', currency }).format(value / 100)
// Calendar dates such as renewals have no time of day and must not shift by timezone.
const calendarDate = /^\d{4}-\d{2}-\d{2}$/
export const formatDate = (value: string | null | undefined, includeTime = true): string => value == null ? '—' : new Intl.DateTimeFormat(displayLocale, { dateStyle: 'medium', timeZone: calendarDate.test(value) ? 'UTC' : displayTimezone, ...(includeTime && !calendarDate.test(value) ? { timeStyle: 'short' } : {}) }).format(new Date(value))
export const formatDay = (value: string): string => new Intl.DateTimeFormat(displayLocale, { month: 'short', day: 'numeric', timeZone: calendarDate.test(value) ? 'UTC' : displayTimezone }).format(new Date(value))
export const formatTime = (value: string): string => new Intl.DateTimeFormat(displayLocale, { hour: 'numeric', minute: '2-digit', timeZone: displayTimezone }).format(new Date(value))
// Time buckets are wall-clock values in the account's timezone that the API marks
// as UTC, so they are printed as they are, without a second conversion.
export const formatBucket = (value: string, bucket = 'day'): string => {
  const style: Intl.DateTimeFormatOptions = bucket === 'month' ? { year: 'numeric', month: 'short' } : bucket === 'hour' ? { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' } : { month: 'short', day: 'numeric' }
  return new Intl.DateTimeFormat(displayLocale, { ...style, timeZone: 'UTC' }).format(new Date(value))
}
// weekdayName takes 0 for Sunday, as PostgreSQL and JavaScript do. 2023-01-01 was a Sunday.
export const weekdayName = (weekday: number, style: 'short' | 'long' = 'short'): string => new Intl.DateTimeFormat(displayLocale, { weekday: style, timeZone: 'UTC' }).format(Date.UTC(2023, 0, 1 + weekday))
export const monthName = (date: Date): string => new Intl.DateTimeFormat(displayLocale, { month: 'short', timeZone: 'UTC' }).format(date)
export const formatHour = (hour: number): string => new Intl.DateTimeFormat(displayLocale, { hour: 'numeric', minute: '2-digit', timeZone: 'UTC' }).format(Date.UTC(2023, 0, 1, hour))
export const formatBytes = (bytes: number): string => {
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB']
  let unit = 0
  while (bytes >= 1024 && unit < units.length - 1) { bytes /= 1024; unit++ }
  return `${new Intl.NumberFormat(displayLocale, { maximumFractionDigits: 1 }).format(bytes)} ${units[unit]}`
}
export const formatDuration = (seconds: number | null | undefined): string => {
  if (seconds == null) return '—'
  if (seconds < 60) return `${Math.round(seconds)}s`
  if (seconds < 3600) return `${Math.floor(seconds / 60)}m ${Math.round(seconds % 60)}s`
  return `${Math.floor(seconds / 3600)}h ${Math.floor((seconds % 3600) / 60)}m`
}
export const decimal = (value: number, digits = 1): string => new Intl.NumberFormat(displayLocale, { minimumFractionDigits: digits, maximumFractionDigits: digits }).format(value)
export const percent = (value: number | null | undefined): string => value == null ? '—' : new Intl.NumberFormat(displayLocale, { style: 'percent', minimumFractionDigits: 1, maximumFractionDigits: 1 }).format(value)
export const isRecentlyObserved = (value: string | null): boolean => value != null && Date.now() - new Date(value).getTime() < 15 * 60 * 1000
export const safeText = (value: string | null | undefined): string => value || tr('Unavailable')
export const safeExternalURL = (value: string | null | undefined): string | null => {
  if (!value) return null
  try {
    const parsed = new URL(value)
    return parsed.protocol === 'https:' || parsed.protocol === 'http:' ? parsed.toString() : null
  } catch {
    return null
  }
}
