import { describe, expect, it } from 'vitest'
import { formatDuration, formatMoneyMicros, formatNumber, isRecentlyObserved, safeExternalURL } from './format'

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
