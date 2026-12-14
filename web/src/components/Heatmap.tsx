import { useMemo, useState } from 'react'
import { formatFullNumber, formatMoneyMicros, formatNumber } from '../lib/format'

interface DailyPoint {
  day: string
  tokens: number
  harness_cost_micros: number | null
  observations: number
}

interface PunchPoint {
  dow: number
  hour: number
  tokens: number
  events: number
}

const dayLabels = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat']

export function ActivityCalendarHeatmap({ data }: { data: DailyPoint[] }) {
  const [hovered, setHovered] = useState<{ day: string; tokens: number; cost: number | null; obs: number } | null>(null)

  const { cells, maxTokens, activeDays } = useMemo(() => {
    const map = new Map<string, DailyPoint>()
    for (const item of data) map.set(item.day, item)

    const today = new Date()
    const end = new Date(Date.UTC(today.getUTCFullYear(), today.getUTCMonth(), today.getUTCDate()))
    // Align to 13 full weeks (91 days) ending on Saturday of current week or today.
    const list: { day: string; tokens: number; cost: number | null; obs: number; dow: number }[] = []
    let max = 0
    let active = 0
    for (let offset = 90; offset >= 0; offset--) {
      const d = new Date(end)
      d.setUTCDate(d.getUTCDate() - offset)
      const iso = d.toISOString().slice(0, 10)
      const point = map.get(iso)
      const tokens = point?.tokens ?? 0
      if (tokens > max) max = tokens
      if (tokens > 0) active++
      list.push({ day: iso, tokens, cost: point?.harness_cost_micros ?? null, obs: point?.observations ?? 0, dow: d.getUTCDay() })
    }
    return { cells: list, maxTokens: max, activeDays: active }
  }, [data])

  const levelFor = (tokens: number): number => {
    if (tokens <= 0 || maxTokens <= 0) return 0
    const ratio = tokens / maxTokens
    if (ratio < 0.2) return 1
    if (ratio < 0.45) return 2
    if (ratio < 0.75) return 3
    return 4
  }

  return (
    <div className="heatmap-wrap">
      <div className="heatmap-meta">
        <span>{activeDays} active days in the last 91 days</span>
        {hovered ? (
          <span className="heatmap-hover">
            <strong>{hovered.day}</strong> · {formatFullNumber(hovered.tokens)} tokens · {hovered.obs} obs
            {hovered.cost != null && hovered.cost > 0 ? ` · ${formatMoneyMicros(hovered.cost)}` : ''}
          </span>
        ) : (
          <span className="heatmap-legend" aria-hidden="true">
            Less <i className="heat-0" /><i className="heat-1" /><i className="heat-2" /><i className="heat-3" /><i className="heat-4" /> More
          </span>
        )}
      </div>
      <div className="calendar-grid-scroll">
        <div className="calendar-heatmap" role="grid" aria-label="91-day observed token activity heatmap">
          {cells.map((cell) => {
            const level = levelFor(cell.tokens)
            return (
              <button
                key={cell.day}
                type="button"
                className={`heat-cell heat-${level}`}
                aria-label={`${cell.day}: ${formatNumber(cell.tokens)} tokens, ${cell.obs} observations`}
                onMouseEnter={() => setHovered(cell)}
                onFocus={() => setHovered(cell)}
                onMouseLeave={() => setHovered(null)}
                onBlur={() => setHovered(null)}
              />
            )
          })}
        </div>
      </div>
    </div>
  )
}

export function HourlyPunchcardHeatmap({ data }: { data: PunchPoint[] }) {
  const [hovered, setHovered] = useState<{ label: string; tokens: number; events: number } | null>(null)

  const { lookup, maxEvents } = useMemo(() => {
    const map = new Map<string, PunchPoint>()
    let max = 0
    for (const p of data) {
      map.set(`${p.dow}-${p.hour}`, p)
      if (p.events > max) max = p.events
    }
    return { lookup: map, maxEvents: max }
  }, [data])

  const levelFor = (events: number): number => {
    if (events <= 0 || maxEvents <= 0) return 0
    const r = events / maxEvents
    if (r < 0.25) return 1
    if (r < 0.5) return 2
    if (r < 0.75) return 3
    return 4
  }

  return (
    <div className="heatmap-wrap">
      <div className="heatmap-meta">
        <span>Event intensity by day of week and hour</span>
        {hovered ? (
          <span className="heatmap-hover">
            <strong>{hovered.label}</strong> · {hovered.events} events · {formatNumber(hovered.tokens)} tokens
          </span>
        ) : (
          <span className="muted-text">Hover or focus any cell</span>
        )}
      </div>
      <div className="punchcard-scroll">
        <div className="punchcard-grid" role="grid" aria-label="Day and hour activity punchcard">
          <div className="punch-corner" />
          {Array.from({ length: 24 }, (_, hour) => (
            <div key={hour} className="punch-hour">{hour % 3 === 0 ? `${String(hour).padStart(2, '0')}` : ''}</div>
          ))}
          {dayLabels.map((dayName, dow) => (
            <div key={dayName} className="punch-row-contents">
              <div className="punch-day">{dayName}</div>
              {Array.from({ length: 24 }, (_, hour) => {
                const point = lookup.get(`${dow}-${hour}`)
                const events = point?.events ?? 0
                const tokens = point?.tokens ?? 0
                const label = `${dayName} ${String(hour).padStart(2, '0')}:00`
                return (
                  <button
                    key={hour}
                    type="button"
                    className={`punch-cell heat-${levelFor(events)}`}
                    aria-label={`${label}: ${events} events, ${formatNumber(tokens)} tokens`}
                    onMouseEnter={() => setHovered({ label, tokens, events })}
                    onFocus={() => setHovered({ label, tokens, events })}
                    onMouseLeave={() => setHovered(null)}
                    onBlur={() => setHovered(null)}
                  />
                )
              })}
            </div>
          ))}
        </div>
      </div>
    </div>
  )
}
