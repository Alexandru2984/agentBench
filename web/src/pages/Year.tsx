import { useEffect, useRef, useState, type ReactNode } from 'react'
import { useQuery } from '@tanstack/react-query'
import { ArrowLeft, ArrowRight, Download } from 'lucide-react'
import { Link } from 'react-router-dom'
import { api } from '../lib/api'
import { calendarDay, formatDate, formatDuration, formatHour, formatNumber, percent, weekdayName } from '../lib/format'
import type { YearReview } from '../lib/types'
import { ActivityCalendar } from '../components/Heatmap'
import { cacheShare, ModelBars, plural } from '../components/Recap'
import { Button, Card, EmptyState, ErrorState, LoadingState, PageHeader } from '../components/ui'

const posterWidth = 1080
const posterHeight = 1350

function drawPoster(canvas: HTMLCanvasElement, review: YearReview) {
  const context = canvas.getContext('2d')
  if (!context) return
  const { recap } = review
  const family = getComputedStyle(document.body).fontFamily
  const text = (value: string, x: number, y: number, size: number, color: string, weight = 500) => {
    context.font = `${weight} ${size}px ${family}`
    context.fillStyle = color
    context.fillText(value, x, y, posterWidth - x - 80)
  }
  context.fillStyle = '#0c1512'
  context.fillRect(0, 0, posterWidth, posterHeight)
  text(`${review.year} with coding agents`, 80, 150, 44, '#a9bab3')
  text(formatNumber(recap.tokens.total), 80, 330, 170, '#f1f6f3', 650)
  text('tokens processed', 80, 395, 40, '#a9bab3')
  // One bar per week keeps the whole year readable at thumbnail size.
  const weeks = new Array<number>(53).fill(0)
  const start = Date.parse(`${recap.from}T00:00:00Z`)
  for (const item of recap.days) weeks[Math.min(52, Math.floor((Date.parse(`${item.day}T00:00:00Z`) - start) / 604_800_000))]! += item.tokens
  const peak = Math.max(1, ...weeks)
  const slot = (posterWidth - 160) / weeks.length
  weeks.forEach((value, index) => {
    const height = value ? Math.max(6, value / peak * 260) : 3
    context.fillStyle = value ? '#3ecfa4' : '#2a3a34'
    context.beginPath()
    context.roundRect(80 + index * slot, 760 - height, slot - 5, height, [4, 4, 0, 0])
    context.fill()
  })
  text(formatDate(recap.from), 80, 805, 26, '#a9bab3')
  const facts: [string, string][] = [
    [String(recap.active_days), 'active days'],
    [String(recap.longest_streak), 'day longest streak'],
    [formatNumber(review.sessions), 'sessions'],
    [percent(cacheShare(recap)), 'input from cache'],
  ]
  facts.forEach(([value, label], index) => {
    const x = 80 + (index % 2) * 470
    const y = 930 + Math.floor(index / 2) * 150
    text(value, x, y, 72, '#f1f6f3', 650)
    text(label, x, y + 42, 30, '#a9bab3')
  })
  const top = recap.models?.[0]
  if (top) text(`Most used model: ${top.model}`, 80, 1235, 32, '#f1f6f3')
  text('AgentBench', 80, 1290, 28, '#3ecfa4', 650)
}

function Poster({ review }: { review: YearReview }) {
  const canvas = useRef<HTMLCanvasElement>(null)
  useEffect(() => { void document.fonts.ready.then(() => { if (canvas.current) drawPoster(canvas.current, review) }) }, [review])
  const download = () => canvas.current?.toBlob((blob) => {
    if (!blob) return
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = `agentbench-${review.year}.png`
    link.click()
    URL.revokeObjectURL(url)
  }, 'image/png')
  return (
    <div className="poster">
      <canvas ref={canvas} width={posterWidth} height={posterHeight} role="img" aria-label={`${review.year} summary: ${formatNumber(review.recap.tokens.total)} tokens, ${review.recap.active_days} active days`} />
      <div>
        <h2>Keep it, or show it off.</h2>
        <p>The image is made in your browser. It has your totals and your most used model, and no project names.</p>
        <Button onClick={download}><Download size={16} />Download image</Button>
        <p>Prefer a live page? <Link to="/settings?tab=sharing" className="text-link">Create a public link</Link></p>
      </div>
    </div>
  )
}

function slidesFor(review: YearReview): { id: string; content: ReactNode }[] {
  const { recap } = review
  const cached = cacheShare(recap)
  const slides = [
    { id: 'Total', content: <><p className="story-kicker">{review.complete ? `In ${review.year}` : `So far in ${review.year}`}, your agents processed</p><p className="story-number">{formatNumber(recap.tokens.total)}</p><p className="story-text">tokens. {formatNumber(recap.tokens.output)} of them were written by {recap.tokens.models_used === 1 ? 'one model' : `${recap.tokens.models_used} models`}{cached != null && `, and ${percent(cached)} of the input came from cache`}.</p></> },
    { id: 'Calendar', content: <><p className="story-kicker">You worked with agents on</p><p className="story-number">{plural(recap.active_days, 'day')}</p><ActivityCalendar days={recap.days} from={recap.from} to={recap.to} label={`${review.year} activity`} />{recap.busiest_day && <p className="story-text">The busiest was {formatDate(recap.busiest_day.day)}, with {formatNumber(recap.busiest_day.tokens)} tokens.</p>}</> },
    { id: 'Streak', content: <><p className="story-kicker">Your longest streak was</p><p className="story-number">{plural(recap.longest_streak, 'day')}</p><p className="story-text">{recap.current_streak > 1 && !review.complete ? `You are on a ${recap.current_streak} day streak right now.` : 'Days off count too.'}</p></> },
  ]
  if (recap.models?.length) slides.push({ id: 'Models', content: <><p className="story-kicker">The model you used most was</p><p className="story-name">{recap.models[0]!.model}</p><ModelBars models={recap.models} total={recap.tokens.total} /></> })
  if (review.peak_hour != null && review.peak_weekday != null) slides.push({ id: 'Rhythm', content: <><p className="story-kicker">Most events happened around</p><p className="story-number">{formatHour(review.peak_hour)}</p><p className="story-text">Your most active weekday was {weekdayName(review.peak_weekday, 'long')}.{review.sessions > 0 && ` You ran ${plural(review.sessions, 'session')}`}{review.longest_session_seconds ? `, the longest lasting ${formatDuration(review.longest_session_seconds)}.` : review.sessions > 0 && '.'}</p></> })
  slides.push({ id: 'Summary', content: <Poster review={review} /> })
  return slides
}

function Story({ review }: { review: YearReview }) {
  const [index, setIndex] = useState(0)
  const slides = slidesFor(review)
  const go = (next: number) => setIndex(Math.min(slides.length - 1, Math.max(0, next)))
  useEffect(() => {
    const listener = (event: KeyboardEvent) => {
      if (event.target instanceof Element && event.target.closest('input, select, textarea, [role=grid], dialog')) return
      if (event.key === 'ArrowRight') setIndex((current) => Math.min(slides.length - 1, current + 1))
      if (event.key === 'ArrowLeft') setIndex((current) => Math.max(0, current - 1))
    }
    window.addEventListener('keydown', listener)
    return () => window.removeEventListener('keydown', listener)
  }, [slides.length])
  return (
    <section className="story" aria-roledescription="carousel" aria-label={`${review.year} in review`}>
      <div className="story-progress">{slides.map((slide, position) => <button key={slide.id} type="button" className={position <= index ? 'done' : ''} aria-label={slide.id} aria-current={position === index ? 'step' : undefined} onClick={() => go(position)} />)}</div>
      <div className="story-slide" key={slides[index]!.id} aria-live="polite">{slides[index]!.content}</div>
      <div className="story-controls">
        <Button variant="ghost" disabled={index === 0} onClick={() => go(index - 1)}><ArrowLeft size={16} />Back</Button>
        <Button disabled={index === slides.length - 1} onClick={() => go(index + 1)}>Next<ArrowRight size={16} /></Button>
      </div>
    </section>
  )
}

export function YearPage() {
  const current = Number(calendarDay().slice(0, 4))
  const [year, setYear] = useState(current)
  const { data, error, isLoading, refetch } = useQuery({ queryKey: ['year', year], queryFn: () => api<YearReview>(`/analytics/year?year=${year}`) })
  return (
    <>
      <PageHeader
        title="Year in review"
        description="Your year with coding agents. Only you can see this page."
        actions={<select className="compact-select" aria-label="Year" value={year} onChange={(event) => setYear(Number(event.target.value))}>{[0, 1, 2].map((offset) => <option key={offset} value={current - offset}>{current - offset}</option>)}</select>}
      />
      {isLoading ? <LoadingState /> : error ? <ErrorState error={error} retry={() => void refetch()} /> : data && (data.recap.tokens.total > 0 ? <Story key={data.year} review={data} /> : <Card><EmptyState title={`Nothing recorded in ${data.year}`} body="Collected or imported usage from that year will appear here." /></Card>)}
    </>
  )
}
