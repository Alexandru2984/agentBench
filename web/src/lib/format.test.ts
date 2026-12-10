import { describe, expect, it } from 'vitest'
import { formatDuration, formatMoneyMicros, formatNumber, isRecentlyObserved } from './format'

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
})
