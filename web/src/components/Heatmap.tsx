import { useId, useMemo, useState, type KeyboardEvent, type PointerEvent } from 'react'
import { calendarDay, formatDate, formatMoneyMicros, formatNumber, monthName, weekdayName } from '../lib/format'
import { useI18n } from '../lib/i18n'
import { tr, trn } from '../lib/translate'

interface Cell { column: number; level: number; label: string; detail: string }
interface Row { name: string; cells: Cell[] }

const weekdays = [1, 2, 3, 4, 5, 6, 0]
const levelFor = (value: number, maximum: number, steps: [number, number, number]) => {
  if (value <= 0 || maximum <= 0) return 0
  const ratio = value / maximum
  return 1 + steps.filter((step) => ratio >= step).length
}

// HeatGrid is one tab stop: arrow keys move between cells, and pointing at or
// tapping a cell shows its value.
function HeatGrid({ label, summary, kind, rows, header }: { label: string; summary: string; kind: 'calendar' | 'punchcard'; rows: Row[]; header: { column: number; text: string }[] }) {
  const id = useId()
  const [active, setActive] = useState<[number, number] | null>(null)
  const cell = active && rows[active[0]]?.cells[active[1]]

  const point = (event: PointerEvent) => {
    const position = (event.target as HTMLElement).dataset.cell?.split('-').map(Number)
    if (position) setActive([position[0]!, position[1]!])
  }
  const move = (event: KeyboardEvent) => {
    const step = { ArrowLeft: [0, -1], ArrowRight: [0, 1], ArrowUp: [-1, 0], ArrowDown: [1, 0] }[event.key]
    if (!step) return
    event.preventDefault()
    const row = Math.min(rows.length - 1, Math.max(0, (active?.[0] ?? 0) + step[0]!))
    const cells = rows[row]!.cells
    const column = (cell?.column ?? 0) + (active ? step[1]! : 0)
    let nearest = 0
    cells.forEach((item, index) => { if (Math.abs(item.column - column) < Math.abs(cells[nearest]!.column - column)) nearest = index })
    setActive([row, nearest])
  }

  return (
    <div className="heatmap">
      <div className="heatmap-meta">
        <span>{summary}</span>
        {cell
          ? <span className="heatmap-value"><strong>{cell.label}</strong> {cell.detail}</span>
          : <span className="heatmap-legend" aria-hidden="true">{tr('Less')} <i className="heat-0" /><i className="heat-1" /><i className="heat-2" /><i className="heat-3" /><i className="heat-4" /> {tr('More')}</span>}
      </div>
      <div className="heatmap-scroll" ref={(element) => { if (element && kind === 'calendar') element.scrollLeft = element.scrollWidth }}>
        <div
          className={`heatmap-grid ${kind}`} role="grid" aria-label={label} tabIndex={0}
          aria-activedescendant={active ? `${id}-${active[0]}-${active[1]}` : undefined}
          onKeyDown={move} onPointerOver={point} onPointerDown={point} onPointerLeave={() => setActive(null)} onBlur={() => setActive(null)}
        >
          {header.map((item) => <span key={item.column} className="heat-head" style={{ gridColumn: item.column + 1 }} aria-hidden="true">{item.text}</span>)}
          {rows.map((row, r) => (
            <div key={row.name} role="row" className="heat-row">
              <span className="heat-name" role="rowheader" style={{ gridRow: r + 2 }}>{row.name}</span>
              {row.cells.map((item, c) => (
                <i
                  key={item.column} id={`${id}-${r}-${c}`} role="gridcell" data-cell={`${r}-${c}`} aria-label={`${item.label}: ${item.detail}`}
                  className={`heat-cell heat-${item.level}${active?.[0] === r && active[1] === c ? ' current' : ''}`} style={{ gridRow: r + 2, gridColumn: item.column + 1 }}
                />
              ))}
            </div>
          ))}
        </div>
      </div>
    </div>
  )
}

interface CalendarDay { day: string; tokens: number; harness_cost_micros?: number | null; observations?: number }

export function ActivityCalendar({ days, from = calendarDay(90), to = calendarDay(), label = tr('Daily token activity') }: { days: CalendarDay[]; from?: string; to?: string; label?: string }) {
  const { locale } = useI18n()
  const { rows, header, active, total } = useMemo(() => {
    const byDay = new Map(days.map((item) => [item.day, item]))
    const maximum = Math.max(0, ...days.map((item) => item.tokens))
    const rows: Row[] = weekdays.map((weekday) => ({ name: weekdayName(weekday), cells: [] }))
    const header: { column: number; text: string }[] = []
    let column = 1, active = 0, total = 0
    for (let date = new Date(`${from}T00:00:00Z`); date <= new Date(`${to}T00:00:00Z`); date.setUTCDate(date.getUTCDate() + 1)) {
      const day = date.toISOString().slice(0, 10)
      const row = (date.getUTCDay() + 6) % 7
      if (row === 0 && total > 0) column++
      if (date.getUTCDate() === 1) header.push({ column, text: monthName(date) })
      const item = byDay.get(day)
      const tokens = item?.tokens ?? 0
      if (tokens > 0) active++
      total++
      const cost = item?.harness_cost_micros ? `, ${formatMoneyMicros(item.harness_cost_micros)}` : ''
      rows[row]!.cells.push({ column, level: levelFor(tokens, maximum, [.2, .45, .75]), label: formatDate(day), detail: tokens > 0 ? trn(tokens, '{count} token', '{count} tokens', { count: formatNumber(tokens) }) + cost : tr('No activity') })
    }
    return { rows, header, active, total }
  }, [days, from, to, locale])
  return <HeatGrid kind="calendar" label={label} summary={tr('{active} active days out of {total}', { active, total })} rows={rows} header={header} />
}

interface PunchPoint { dow: number; hour: number; tokens: number; events: number }

export function HourlyPunchcardHeatmap({ data }: { data: PunchPoint[] }) {
  const { locale } = useI18n()
  const rows = useMemo(() => {
    const lookup = new Map(data.map((item) => [`${item.dow}-${item.hour}`, item]))
    const maximum = Math.max(0, ...data.map((item) => item.events))
    return weekdays.map((dow) => ({
      name: weekdayName(dow),
      cells: Array.from({ length: 24 }, (_, hour) => {
        const point = lookup.get(`${dow}-${hour}`)
        return { column: hour + 1, level: levelFor(point?.events ?? 0, maximum, [.25, .5, .75]), label: `${weekdayName(dow)} ${String(hour).padStart(2, '0')}:00`, detail: `${trn(point?.events ?? 0, '{count} event', '{count} events')}, ${trn(point?.tokens ?? 0, '{count} token', '{count} tokens', { count: formatNumber(point?.tokens ?? 0) })}` }
      }),
    }))
  }, [data, locale])
  const header = Array.from({ length: 8 }, (_, index) => ({ column: index * 3 + 1, text: String(index * 3).padStart(2, '0') }))
  return <HeatGrid kind="punchcard" label={tr('Day and hour activity punchcard')} summary={tr('Events by weekday and hour')} rows={rows} header={header} />
}
