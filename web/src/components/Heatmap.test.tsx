import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { ActivityCalendarHeatmap, HourlyPunchcardHeatmap } from './Heatmap'

afterEach(cleanup)

describe('activity heatmaps', () => {
  it('renders 91 calendar cells and reports active days accurately', () => {
    const today = new Date().toISOString().slice(0, 10)
    render(<ActivityCalendarHeatmap data={[{ day: today, tokens: 4200, harness_cost_micros: null, observations: 3 }]} />)
    expect(screen.getByText('1 active days in the last 91 days')).toBeInTheDocument()
    const cells = screen.getAllByRole('button')
    expect(cells).toHaveLength(91)
  })

  it('renders a 7x24 hourly punchcard grid', () => {
    render(<HourlyPunchcardHeatmap data={[{ dow: 1, hour: 14, tokens: 1200, events: 4 }]} />)
    const cells = screen.getAllByRole('button')
    expect(cells).toHaveLength(7 * 24)
    expect(screen.getByRole('button', { name: /Mon 14:00: 4 events/ })).toBeInTheDocument()
  })
})
