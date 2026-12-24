import { describe, expect, it } from 'vitest'
import { calendarDay, formatDate, formatDuration, formatMoneyMicros, formatNumber, isRecentlyObserved, safeExternalURL, setDisplayTimezone, timezoneOptions } from './format'

describe('metric formatting', () => {
  it('keeps unknown values visibly unavailable', () => {
    expect(formatNumber(null)).toBe('—')
    expect(formatMoneyMicros(null)).toBe('—')
    expect(formatNumber(0)).toBe('0')
  })
  it('formats durations without inventing precision', () => {
    expect(formatDuration(null)).toBe('—')
    expect(formatDuration(59)).toBe('59s')
    expect(formatDuration(61)).toBe('1m 1s')
  })
  it('keeps calendar dates stable and honours any valid timezone', () => {
    setDisplayTimezone('America/New_York')
    expect(formatDate('2026-12-25')).toBe('Dec 25, 2026')
    expect(formatDate('2026-12-25T02:00:00Z', false)).toBe('Dec 24, 2026')
    expect(calendarDay(0, Date.parse('2026-12-25T02:00:00Z'))).toBe('2026-12-24')
    expect(calendarDay(24, Date.parse('2026-12-25T02:00:00Z'))).toBe('2026-11-30')
    setDisplayTimezone('Mars/Olympus')
    expect(formatDate('2026-12-25T02:00:00Z', false)).toBe('Dec 25, 2026')
    expect(timezoneOptions('Asia/Tokyo').slice(0, 2)).toEqual(['UTC', 'Asia/Tokyo'])
  })
  it('distinguishes recent and stale observations', () => {
    expect(isRecentlyObserved(new Date().toISOString())).toBe(true)
    expect(isRecentlyObserved('2020-01-01T00:00:00Z')).toBe(false)
  })
  it('allows only http and https external URLs', () => {
    expect(safeExternalURL('https://anthropic.com/pricing')).toBe('https://anthropic.com/pricing')
    expect(safeExternalURL('http://example.test/rates')).toBe('http://example.test/rates')
    expect(safeExternalURL('javascript:alert(1)')).toBeNull()
    expect(safeExternalURL('data:text/html,<script>alert(1)</script>')).toBeNull()
    expect(safeExternalURL('ftp://example.com')).toBeNull()
    expect(safeExternalURL('')).toBeNull()
  })
})
