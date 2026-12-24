import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { Badge, EmptyState } from './ui'
import { I18nProvider } from '../lib/i18n'
import { seriesColor } from './Chart'

describe('accessible states', () => {
  it('uses actionable onboarding instead of demo data', () => {
    render(<I18nProvider><EmptyState action={<button>Connect source</button>} /></I18nProvider>)
    expect(screen.getByRole('heading', { name: 'No telemetry in this range' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Connect source' })).toBeInTheDocument()
    expect(screen.getByText(/Empty charts are never filled with demo statistics/)).toBeInTheDocument()
  })
  it('does not communicate status only through generated chart colors', () => {
    render(<Badge tone="good">Recently observed</Badge>)
    expect(screen.getByText('Recently observed')).toBeInTheDocument()
  })
  it('gives chart series distinct colors per position and theme', () => {
    const colors = Array.from({ length: 8 }, (_, position) => seriesColor(position, false))
    expect(new Set(colors).size).toBe(8)
    expect(seriesColor(0, true)).not.toBe(colors[0])
  })
})
