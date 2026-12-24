import { useEffect, useState, type FormEvent } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowLeft, ArrowRight, GitCompareArrows, Save, Search, Star, Tag, Wrench } from 'lucide-react'
import { Link, useParams } from 'react-router-dom'
import { api, patchBody } from '../lib/api'
import { formatDate, formatDuration, formatFullNumber, formatMoneyMicros, formatNumber, isRecentlyObserved, percent, safeText } from '../lib/format'
import { useFilterQuery } from '../components/Layout'
import { Badge, Button, Card, DataTable, Dialog, EmptyState, ErrorState, Field, LoadingState, MetricCard, Notice, PageHeader, Tabs } from '../components/ui'
import type { SessionItem } from '../lib/types'
import { tr, trCode, trn, trServer } from '../lib/translate'

function cacheHitRatio(tokens: SessionItem['tokens']): number | null {
  if (tokens.cache_read == null) return null
  const denom = (tokens.input ?? 0) + tokens.cache_read + (tokens.cache_write ?? 0)
  return denom > 0 ? tokens.cache_read / denom : null
}

export function SessionsPage() {
  const client = useQueryClient()
  const filterQuery = useFilterQuery()
  const [page, setPage] = useState(1)
  const [search, setSearch] = useState('')
  const [submitted, setSubmitted] = useState('')
  const [sort, setSort] = useState('last_event_at')
  const [starredOnly, setStarredOnly] = useState(false)
  const [tagFilter, setTagFilter] = useState('')
  const [selected, setSelected] = useState<string[]>([])
  const [compareOpen, setCompareOpen] = useState(false)

  const extra = `${starredOnly ? '&starred=true' : ''}${tagFilter ? `&tag=${encodeURIComponent(tagFilter)}` : ''}`
  const query = `${filterQuery}&page=${page}&page_size=30&q=${encodeURIComponent(submitted)}&sort=${sort}&order=desc${extra}`
  const { data, isLoading, error, refetch } = useQuery({
    queryKey: ['sessions', query],
    queryFn: () => api<{ items: SessionItem[]; total: number; page: number; state_note: string }>(`/sessions?${query}`),
    placeholderData: (previous) => previous,
  })

  const toggleStar = useMutation({
    mutationFn: (session: SessionItem) =>
      api(`/sessions/${session.id}/annotation`, patchBody({ starred: !session.starred, tags: session.tags ?? [], note: session.note ?? '' })),
    onSuccess: () => void client.invalidateQueries({ queryKey: ['sessions'] }),
  })

  const toggleSelect = (id: string) => {
    setSelected((prev) => {
      if (prev.includes(id)) return prev.filter((x) => x !== id)
      if (prev.length >= 2) return [prev[1]!, id]
      return [...prev, id]
    })
  }

  const comparedItems = (data?.items ?? []).filter((s) => selected.includes(s.id))

  return (
    <>
      <PageHeader
        title={tr('Sessions')}
        description={tr('Every recorded session with its timing, tokens and notes. Prompts and responses are never stored.')}
        actions={
          selected.length === 2 ? (
            <Button onClick={() => setCompareOpen(true)}>
              <GitCompareArrows size={15} />{tr('Compare selected (2)')}
            </Button>
          ) : undefined
        }
      />
      <Card>
        <form
          className="table-controls"
          onSubmit={(event) => {
            event.preventDefault()
            setPage(1)
            setSubmitted(search)
          }}
        >
          <div className="search-input">
            <Search size={16} />
            <input aria-label={tr('Search sessions')} placeholder={tr('Search session ID, model, provider or note…')} value={search} onChange={(e) => setSearch(e.target.value)} />
          </div>
          <Button type="submit" variant="secondary">{tr('Search')}</Button>
          <select aria-label={tr('Sort sessions')} value={sort} onChange={(event) => { setSort(event.target.value); setPage(1) }}>
            <option value="last_event_at">{tr('Most recent')}</option>
            <option value="started_at">{tr('Start time')}</option>
            <option value="tokens">{tr('Processed tokens')}</option>
            <option value="model">{tr('Model')}</option>
          </select>
          <Button type="button" variant={starredOnly ? 'primary' : 'secondary'} aria-pressed={starredOnly} onClick={() => { setStarredOnly(!starredOnly); setPage(1) }}>
            <Star size={15} />{tr('Starred')}
          </Button>
          {tagFilter && (
            <Button type="button" variant="ghost" size="sm" onClick={() => { setTagFilter(''); setPage(1) }}>
              <Tag size={13} />#{tagFilter} ×
            </Button>
          )}
          <span className="table-count">{trn(data?.total ?? 0, '{count} session', '{count} sessions', { count: formatFullNumber(data?.total) })}</span>
        </form>

        {isLoading ? (
          <LoadingState />
        ) : error ? (
          <ErrorState error={error} retry={() => void refetch()} />
        ) : !data?.items.length ? (
          <EmptyState title={tr('No matching sessions')} />
        ) : (
          <>
            <DataTable caption={tr('Agent sessions')} headers={[tr('Status'), tr('Harness / model'), tr('Project'), tr('Started'), tr('Duration'), tr('Requests'), tr('Processed tokens'), tr('Quality')]}>
              {data.items.map((session) => (
                <tr key={session.id}>
                  <td data-label={tr('Status')}>
                    <div className="row-actions">
                      <input
                        type="checkbox"
                        aria-label={tr('Select {name} for comparison', { name: session.external_id })}
                        checked={selected.includes(session.id)}
                        onChange={() => toggleSelect(session.id)}
                      />
                      <button
                        type="button"
                        className={session.starred ? 'star-btn starred' : 'star-btn'}
                        aria-label={session.starred ? tr('Unstar session') : tr('Star session')}
                        onClick={() => toggleStar.mutate(session)}
                      >
                        <Star size={14} fill={session.starred ? 'currentColor' : 'none'} />
                      </button>
                      <Badge tone={isRecentlyObserved(session.last_event_at) && session.status !== 'completed' ? 'good' : session.status === 'interrupted' ? 'bad' : 'neutral'}>
                        {isRecentlyObserved(session.last_event_at) && session.status !== 'completed' ? tr('Recent') : trCode(session.status)}
                      </Badge>
                    </div>
                  </td>
                  <td data-label={tr('Harness / model')}>
                    <Link className="table-primary" to={`/sessions/${session.id}`}>
                      {safeText(session.model)}
                      <small>{session.harness} · {safeText(session.provider)}</small>
                    </Link>
                    {!!session.tags?.length && (
                      <div className="tag-row">
                        {session.tags.map((tag) => (
                          <button key={tag} type="button" className="tag-chip" onClick={() => { setTagFilter(tag); setPage(1) }}>#{tag}</button>
                        ))}
                      </div>
                    )}
                  </td>
                  <td data-label={tr('Project')}>{safeText(session.project)}</td>
                  <td data-label={tr('Started')}>{formatDate(session.started_at)}</td>
                  <td data-label={tr('Duration')}>{formatDuration(session.duration_seconds)}</td>
                  <td data-label={tr('Requests')}>{formatNumber(session.requests)}</td>
                  <td data-label={tr('Processed tokens')} className="numeric">{formatNumber(session.tokens.total_processed)}</td>
                  <td data-label={tr('Quality')}><Badge tone="info">{trCode(session.data_quality)}</Badge></td>
                </tr>
              ))}
            </DataTable>

            <div className="pagination">
              <Button variant="secondary" size="sm" disabled={page === 1} onClick={() => setPage(page - 1)}><ArrowLeft size={14} />{tr('Previous')}</Button>
              <span>{tr('Page {page} · {total} in total', { page, total: formatFullNumber(data.total) })}</span>
              <Button variant="secondary" size="sm" disabled={page * 30 >= data.total} onClick={() => setPage(page + 1)}>{tr('Next')}<ArrowRight size={14} /></Button>
            </div>
            <p className="table-footnote">{trServer(data.state_note)}</p>
          </>
        )}
      </Card>

      <Dialog open={compareOpen && comparedItems.length === 2} onClose={() => setCompareOpen(false)} title={tr('Side-by-side session comparison')}>
        {comparedItems.length === 2 && (
          <div className="compare-table-wrap">
            <DataTable caption={tr('Session comparison')} headers={[tr('Metric'), comparedItems[0]!.model || comparedItems[0]!.external_id, comparedItems[1]!.model || comparedItems[1]!.external_id]}>
              <tr><td>{tr('Harness / Provider')}</td><td>{comparedItems[0]!.harness} · {safeText(comparedItems[0]!.provider)}</td><td>{comparedItems[1]!.harness} · {safeText(comparedItems[1]!.provider)}</td></tr>
              <tr><td>{tr('Project')}</td><td>{safeText(comparedItems[0]!.project)}</td><td>{safeText(comparedItems[1]!.project)}</td></tr>
              <tr><td>{tr('Processed tokens')}</td><td>{formatFullNumber(comparedItems[0]!.tokens.total_processed)}</td><td>{formatFullNumber(comparedItems[1]!.tokens.total_processed)}</td></tr>
              <tr><td>{tr('Input / Output')}</td><td>{formatNumber(comparedItems[0]!.tokens.input)} / {formatNumber(comparedItems[0]!.tokens.output)}</td><td>{formatNumber(comparedItems[1]!.tokens.input)} / {formatNumber(comparedItems[1]!.tokens.output)}</td></tr>
              <tr><td>{tr('Cache-hit ratio')}</td><td>{percent(cacheHitRatio(comparedItems[0]!.tokens))}</td><td>{percent(cacheHitRatio(comparedItems[1]!.tokens))}</td></tr>
              <tr><td>{tr('Duration')}</td><td>{formatDuration(comparedItems[0]!.duration_seconds)}</td><td>{formatDuration(comparedItems[1]!.duration_seconds)}</td></tr>
              <tr><td>{tr('Requests / Errors')}</td><td>{formatNumber(comparedItems[0]!.requests)} / {formatNumber(comparedItems[0]!.errors)}</td><td>{formatNumber(comparedItems[1]!.requests)} / {formatNumber(comparedItems[1]!.errors)}</td></tr>
              <tr><td>{tr('Harness cost')}</td><td>{formatMoneyMicros(comparedItems[0]!.harness_cost_micros)}</td><td>{formatMoneyMicros(comparedItems[1]!.harness_cost_micros)}</td></tr>
            </DataTable>
            <Notice>{tr('Differences reflect observed session metadata, not task complexity or output quality.')}</Notice>
          </div>
        )}
      </Dialog>
    </>
  )
}

export interface TimelineEvent {
  id: number
  observed_at: string
  collection_method: string
  provider: string | null
  model: string | null
  input_tokens: number | null
  output_tokens: number | null
  cache_read_tokens: number | null
  cache_write_tokens: number | null
  reasoning_tokens: number | null
  requests: number | null
  duration_ms: number | null
  time_to_first_token_ms: number | null
  tool_duration_ms: number | null
  tool_category: string | null
  error_category: string | null
  retry_count: number | null
  data_quality: string
}

export function SessionDetailPage() {
  const { id = '' } = useParams()
  const client = useQueryClient()
  const [timelineFilter, setTimelineFilter] = useState<'all' | 'tools' | 'errors'>('all')
  const [starred, setStarred] = useState(false)
  const [tagsText, setTagsText] = useState('')
  const [note, setNote] = useState('')
  const [savedMsg, setSavedMsg] = useState('')

  const { data: session, isLoading, error } = useQuery({ queryKey: ['session', id], queryFn: () => api<SessionItem>(`/sessions/${id}`) })
  const { data: timeline } = useQuery({ queryKey: ['timeline', id], queryFn: () => api<{ items: TimelineEvent[]; timing_note: string }>(`/sessions/${id}/timeline`) })

  useEffect(() => {
    if (session) {
      setStarred(Boolean(session.starred))
      setTagsText((session.tags ?? []).join(', '))
      setNote(session.note ?? '')
    }
  }, [session])

  const saveAnnotation = useMutation({
    mutationFn: () => {
      const tags = tagsText.split(',').map((t) => t.trim()).filter(Boolean)
      return api(`/sessions/${id}/annotation`, patchBody({ starred, tags, note }))
    },
    onSuccess: () => {
      setSavedMsg(tr('Annotation saved.'))
      void client.invalidateQueries({ queryKey: ['session', id] })
      void client.invalidateQueries({ queryKey: ['sessions'] })
    },
    onError: (cause) => setSavedMsg(cause instanceof Error ? cause.message : tr('Unable to save annotation')),
  })

  if (isLoading) return <LoadingState />
  if (error || !session) return <ErrorState error={error} />

  const filteredEvents = (timeline?.items ?? []).filter((ev) => {
    if (timelineFilter === 'tools') return Boolean(ev.tool_category)
    if (timelineFilter === 'errors') return Boolean(ev.error_category)
    return true
  })
  const maxDuration = Math.max(1, ...(filteredEvents.map((item) => item.duration_ms ?? item.tool_duration_ms ?? 0)))
  const totalTok = session.tokens.total_processed ?? 0
  const segments = totalTok > 0 ? [
    { name: tr('Input'), val: session.tokens.input ?? 0, cls: 'seg-input' },
    { name: tr('Output'), val: session.tokens.output ?? 0, cls: 'seg-output' },
    { name: tr('Cache read'), val: session.tokens.cache_read ?? 0, cls: 'seg-cache-read' },
    { name: tr('Cache write'), val: session.tokens.cache_write ?? 0, cls: 'seg-cache-write' },
  ].filter((s) => s.val > 0) : []

  const submitAnnotation = (e: FormEvent) => {
    e.preventDefault()
    setSavedMsg('')
    saveAnnotation.mutate()
  }

  return (
    <>
      <Link to="/sessions" className="back-link"><ArrowLeft size={14} />{tr('All sessions')}</Link>
      <PageHeader
        title={safeText(session.model)}
        description={`${safeText(session.provider)}, ${safeText(session.project)}, ${session.external_id}`}
        actions={
          <Badge tone={isRecentlyObserved(session.last_event_at) ? 'good' : 'neutral'}>
            {isRecentlyObserved(session.last_event_at) ? tr('Recently observed') : trCode(session.status)}
          </Badge>
        }
      />
      <div className="metric-grid five">
        <MetricCard label={tr('Processed tokens')} value={formatNumber(session.tokens.total_processed)} tone="accent" />
        <MetricCard label={tr('Input / output')} value={`${formatNumber(session.tokens.input)} / ${formatNumber(session.tokens.output)}`} />
        <MetricCard label={tr('Cache read / write')} value={`${formatNumber(session.tokens.cache_read)} / ${formatNumber(session.tokens.cache_write)}`} detail={tr('Hit ratio: {value}', { value: percent(cacheHitRatio(session.tokens)) })} />
        <MetricCard label={tr('Wall-clock duration')} value={formatDuration(session.duration_seconds)} detail={formatDate(session.started_at)} />
        <MetricCard label={tr('Harness cost')} value={formatMoneyMicros(session.harness_cost_micros)} detail={trCode(session.data_quality)} />
      </div>

      {segments.length > 0 && (
        <Card title={tr('Token category composition')}>
          <div className="token-mix-bar" role="img" aria-label={tr('Token category mix')}>
            {segments.map((s) => (
              <span key={s.name} className={s.cls} style={{ width: `${Math.max(1, (s.val / totalTok) * 100)}%` }} title={`${s.name}: ${formatFullNumber(s.val)} (${percent(s.val / totalTok)})`} />
            ))}
          </div>
          <div className="token-mix-legend">
            {segments.map((s) => (
              <span key={s.name}><i className={s.cls} />{s.name}: <strong>{formatNumber(s.val)}</strong> ({percent(s.val / totalTok)})</span>
            ))}
          </div>
        </Card>
      )}

      <div className="dashboard-grid">
        <Card title={tr('Request latency')} className="span-2">
          {session.latency_ms ? (
            <>
              <div className="latency-grid">
                {['p50', 'p90', 'p95', 'p99'].map((key) => (
                  <div key={key}>
                    <span>{key.toUpperCase()}</span>
                    <strong>{session.latency_ms?.[key] == null ? '—' : `${formatNumber(session.latency_ms[key] as number)} ms`}</strong>
                  </div>
                ))}
              </div>
              <Notice>{tr('Client-observed request timing includes network, provider queueing, inference and streaming overhead. P99 is shown only with at least 100 samples.')}</Notice>
            </>
          ) : (
            <EmptyState title={tr('Request timing unavailable')} body={tr('This integration provides cumulative session usage, not per-request timing.')} />
          )}
        </Card>

        <Card title={tr('Session facts')}>
          <dl className="detail-list">
            <div><dt>{tr('Harness')}</dt><dd>{session.harness}</dd></div>
            <div><dt>{tr('Source')}</dt><dd>{session.source}</dd></div>
            <div><dt>{tr('Started')}</dt><dd>{formatDate(session.started_at)}</dd></div>
            <div><dt>{tr('Last observed')}</dt><dd>{formatDate(session.last_event_at)}</dd></div>
            <div><dt>{tr('Ended')}</dt><dd>{formatDate(session.ended_at)}</dd></div>
            <div><dt>{tr('Requests')}</dt><dd>{formatFullNumber(session.requests)}</dd></div>
            <div><dt>{tr('Errors')}</dt><dd>{formatFullNumber(session.errors)}</dd></div>
            <div><dt>{tr('Reasoning tokens')}</dt><dd>{formatFullNumber(session.tokens.reasoning)}</dd></div>
          </dl>
        </Card>
      </div>

      <Card title={<span><Tag size={15} />{tr('Session annotations')}</span>}>
        <form className="form-grid" onSubmit={submitAnnotation}>
          <div className="form-row">
            <Field label={tr('Tags (comma-separated, ASCII letters/digits/dashes)')} hint={tr('Up to 10 tags, e.g. refactor, perf, release-v2')}>
              <input value={tagsText} onChange={(e) => setTagsText(e.target.value)} placeholder={tr('perf, bugfix')} />
            </Field>
            <Field label={tr('Bookmark')}>
              <label className="check-field annotation-star-toggle">
                <input type="checkbox" checked={starred} onChange={(e) => setStarred(e.target.checked)} />
                <Star size={14} /> {tr('Star this session')}
              </label>
            </Field>
          </div>
          <Field label={tr('Short operational note (max 500 chars)')} hint={tr('Never paste prompts, secrets or source code.')}>
            <textarea value={note} maxLength={500} onChange={(e) => setNote(e.target.value)} placeholder={tr('High cache hit rate on multi-file refactor…')} />
          </Field>
          <div className="button-row">
            <Button type="submit" disabled={saveAnnotation.isPending}><Save size={14} />{tr('Save annotation')}</Button>
            {savedMsg && <span className="muted-text">{savedMsg}</span>}
          </div>
        </form>
      </Card>

      <Card
        title={<span><Wrench size={16} />{tr('Observed timeline')}</span>}
        action={
          <div className="card-header-actions">
            <Tabs
              label={tr('Timeline filter')}
              value={timelineFilter}
              onChange={(v) => setTimelineFilter(v as 'all' | 'tools' | 'errors')}
              items={[
                { value: 'all', label: tr('All ({count})', { count: timeline?.items.length ?? 0 }) },
                { value: 'tools', label: tr('Tools') },
                { value: 'errors', label: tr('Errors') },
              ]}
            />
          </div>
        }
      >
        <p className="section-description">{tr('Widths show relative observed durations; cumulative snapshots are not drawn as fake requests.')}</p>
        {filteredEvents.length ? (
          <div className="timeline-list">
            {filteredEvents.map((event) => (
              <div className="timeline-event" key={event.id}>
                <div className="timeline-time">{formatDate(event.observed_at)}<small>{trCode(event.collection_method)}</small></div>
                <div className="timeline-track">
                  <span
                    className={event.error_category ? 'timeline-bar error' : event.tool_category ? 'timeline-bar tool' : 'timeline-bar'}
                    style={{ width: `${Math.max(3, ((event.duration_ms ?? event.tool_duration_ms ?? 0) / maxDuration) * 100)}%` }}
                  />
                </div>
                <div className="timeline-meta">
                  <strong>{event.error_category || event.tool_category ? trCode(event.error_category ?? event.tool_category!) : tr('Usage observation')}</strong>
                  <span>{event.duration_ms != null ? `${formatNumber(event.duration_ms)} ms` : formatNumber((event.input_tokens ?? 0) + (event.output_tokens ?? 0))}</span>
                  <small>{(event.input_tokens ?? event.output_tokens) != null && `${tr('{input} in · {output} out', { input: formatNumber(event.input_tokens), output: formatNumber(event.output_tokens) })} · `}{trCode(event.data_quality)}</small>
                </div>
              </div>
            ))}
          </div>
        ) : (
          <EmptyState title={tr('No matching timeline events')} body={tr('Session snapshots remain available above; adjust the timeline filter or check source granularity.')} />
        )}
      </Card>
      <Notice>{trServer(timeline?.timing_note ?? '')} {tr('Token generation speed is never inferred by dividing session tokens by total session duration.')}</Notice>
    </>
  )
}
