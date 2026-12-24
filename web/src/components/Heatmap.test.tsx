import { cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { ActivityCalendar, HourlyPunchcardHeatmap } from './Heatmap'

afterEach(cleanup)

describe('activity heatmaps', () => {
  it('places every day of the range under its weekday', () => {
    render(<ActivityCalendar from="2026-02-25" to="2026-03-10" days={[{ day: '2026-03-02', tokens: 4200 }]} />)
    expect(screen.getByText('1 active days out of 14')).toBeInTheDocument()
    expect(screen.getAllByRole('gridcell')).toHaveLength(14)
    const monday = screen.getAllByRole('row')[0]!
    expect(within(monday).getAllByRole('gridcell').map((cell) => cell.getAttribute('aria-label'))).toEqual(['Mar 2, 2026: 4,200 tokens', 'Mar 9, 2026: No activity'])
    expect(within(monday).getAllByRole('gridcell')[0]!.style.gridColumn).toBe('3')
  })

  it('shows a value for the cell reached with the keyboard', () => {
    render(<HourlyPunchcardHeatmap data={[{ dow: 1, hour: 1, tokens: 1200, events: 4 }]} />)
    expect(screen.getAllByRole('gridcell')).toHaveLength(7 * 24)
    const grid = screen.getByRole('grid')
    fireEvent.keyDown(grid, { key: 'ArrowRight' })
    fireEvent.keyDown(grid, { key: 'ArrowRight' })
    expect(screen.getByText('4 events, 1,200 tokens')).toBeInTheDocument()
    expect(grid.getAttribute('aria-activedescendant')).toBe(screen.getByRole('gridcell', { name: /Mon 01:00/ }).id)
  })
})
