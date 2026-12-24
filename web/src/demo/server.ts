import type { Status as TwoFactorStatus } from '../components/TwoFactor'
import type { WebhookItem } from '../components/Webhooks'
import type { GitSnapshot, ResourceSample } from '../pages/Projects'
import type { Price, Quota } from '../pages/Billing'
import type { ImportRecord } from '../pages/Operations'
import type { TimelineEvent } from '../pages/Sessions'
import type { AdminUser, Notification, Settings } from '../pages/Settings'
import type { AuthSessionInfo, BenchmarkDefinition, BenchmarkGroup, BenchmarkRun, BudgetRule, Collector, DimensionItem, ForecastResponse, InsightsResponse, Integration, Overview, Project, QualityReportItem, Recap, SavedView, ShareLink, Spread, Subscription, SystemStatus, TokenPoint, Tokens, User, YearReview } from '../lib/types'
import { buildSessions, day, generator, models, projects, uuid, type DemoSession } from './data'

type Reply = [status: number, body: unknown]
const ok = (body: unknown): Reply => [200, body]
const fail = (status: number, code: string, message: string): Reply => [status, { error: { code, message } }]
const readOnly = fail(403, 'demo_read_only', 'This is a demo with sample data. Install AgentBench to use this action.')

const sum = <T>(items: T[], value: (item: T) => number | null | undefined) => items.reduce((total, item) => total + (value(item) ?? 0), 0)
const total = (session: DemoSession) => session.tokens.total_processed ?? 0
const pad = (value: number) => String(value).padStart(2, '0')
const localDay = (date: Date) => `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`
const change = (current: number, previous: number) => previous > 0 ? (current - previous) / previous * 100 : null
const quantile = (values: number[], q: number) => {
  const sorted = [...values].sort((a, b) => a - b)
  const position = (sorted.length - 1) * q
  const low = sorted[Math.floor(position)] ?? 0
  return low + ((sorted[Math.ceil(position)] ?? low) - low) * (position % 1)
}
const spread = (values: number[]): Spread => ({ median: quantile(values, .5), q1: quantile(values, .25), q3: quantile(values, .75), n: values.length })
const tokensOf = (items: DemoSession[]): Tokens => ({
  input: sum(items, (item) => item.tokens.input), output: sum(items, (item) => item.tokens.output), cache_read: sum(items, (item) => item.tokens.cache_read),
  cache_write: sum(items, (item) => item.tokens.cache_write), reasoning: sum(items, (item) => item.tokens.reasoning), total_processed: sum(items, total),
})
const cacheRatio = (tokens: Tokens) => {
  const input = (tokens.input ?? 0) + (tokens.cache_read ?? 0) + (tokens.cache_write ?? 0)
  return input ? (tokens.cache_read ?? 0) / input : null
}

// createDemoServer answers the same API as the real server from sample data that
// lives only in this tab. A few edits work until the page is reloaded.
export function createDemoServer(now = new Date()) {
  const sessions = buildSessions(now)
  const timezone = Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC'
  const ago = (days: number, hours = 0) => new Date(now.getTime() - days * day - hours * 3_600_000).toISOString()
  const calendar = (offset: number) => localDay(new Date(now.getFullYear(), now.getMonth(), now.getDate() + offset))
  const user: User = { id: uuid(9, 1), email: 'demo@example.com', role: 'owner', locale: 'en', timezone }

  const matching = (query: URLSearchParams) => {
    const is = (name: string, value: string | null) => !query.get(name) || query.get(name) === value
    return sessions.filter((item) => is('provider', item.provider) && is('model', item.model) && is('harness', item.harness) && is('project', item.project_id) && is('host', item.host))
  }
  const range = (query: URLSearchParams) => {
    const from = new Date(`${query.get('from') || calendar(-30)}T00:00:00`)
    const until = new Date(`${query.get('to') || calendar(0)}T00:00:00`)
    until.setDate(until.getDate() + 1)
    return { from, until }
  }
  const within = (items: DemoSession[], from: Date, until: Date) => items.filter((item) => item.start >= from && item.start < until)
  const filtered = (query: URLSearchParams) => { const { from, until } = range(query); return within(matching(query), from, until) }
  const byDay = (items: DemoSession[]) => {
    const days = new Map<string, DemoSession[]>()
    for (const item of items) { const key = localDay(item.start); days.set(key, [...(days.get(key) ?? []), item]) }
    return days
  }

  const subscriptions: Subscription[] = [
    { id: uuid(3, 1), provider: 'northwind', plan_name: 'Atlas Max', account_alias: 'team', price_minor: 10000, currency: 'USD', billing_cycle: 'monthly', starts_on: calendar(-300), renewal_on: calendar(9), active: true, notes: '', monthly_equivalent_minor: 10000, annualized_minor: 120000 },
    { id: uuid(3, 2), provider: 'fabrikam', plan_name: 'Orca Go', account_alias: null, price_minor: 12000, currency: 'USD', billing_cycle: 'yearly', starts_on: calendar(-120), renewal_on: calendar(245), active: true, notes: '', monthly_equivalent_minor: 1000, annualized_minor: 12000 },
  ]
  const monthly = sum(subscriptions, (item) => item.monthly_equivalent_minor)
  const monthStart = new Date(now.getFullYear(), now.getMonth(), 1)
  const rule = (index: number, name: string, metric: BudgetRule['metric'], threshold: number, harness = ''): BudgetRule => ({ id: uuid(4, index), name, metric, threshold, harness, provider: '', model: '', enabled: true, created_at: ago(60), current_value: 0, percent_used: 0, status: 'ok', period_start: '', period_end: '' })
  let budgets = [rule(1, 'Monthly spend', 'monthly_cost_micros', 420_000_000), rule(2, 'Daily tokens', 'daily_tokens', 9_000_000), rule(3, 'Daily errors', 'daily_errors', 12)]
  const measured = (item: BudgetRule): BudgetRule => {
    const start = item.metric.startsWith('daily') ? new Date(`${calendar(0)}T00:00:00`) : monthStart
    const scope = sessions.filter((session) => session.start >= start && (!item.harness || session.harness === item.harness) && (!item.provider || session.provider === item.provider) && (!item.model || session.model === item.model))
    const value = sum(scope, item.metric.endsWith('tokens') ? total : item.metric.endsWith('errors') ? (session) => session.errors : (session) => session.harness_cost_micros)
    const percent = value / item.threshold * 100
    return { ...item, current_value: value, percent_used: percent, status: !item.enabled ? 'paused' : percent >= 100 ? 'exceeded' : percent >= 80 ? 'warning' : 'ok', period_start: start.toISOString(), period_end: now.toISOString() }
  }
  let savedViews: SavedView[] = [{ id: uuid(5, 1), name: 'Payments, 90 days', route: '/', filters: { from: calendar(-90), to: calendar(0), project: projects[1]!.id }, created_at: ago(20) }]
  let notifications: Notification[] = [
    { id: uuid(6, 1), severity: 'warning', title: 'Unusual token use', message: 'Usage was well above a typical day.', read_at: null, created_at: ago(5) },
    { id: uuid(6, 2), severity: 'info', title: 'Subscription renews soon', message: 'northwind Atlas Max renews in 9 days.', read_at: null, created_at: ago(1, 3) },
    { id: uuid(6, 3), severity: 'warning', title: 'Collector offline', message: 'build-server has not reported for 15 minutes.', read_at: ago(12), created_at: ago(13) },
  ]
  const collector = (index: number, host: string, status: string, minutes: number): Collector => ({ id: uuid(7, index), name: `${host}-collector`, host_id: uuid(8, index), host_name: host, token_prefix: `abc_demo${index}`, version: '1.0.0', enabled: true, last_heartbeat_at: new Date(now.getTime() - minutes * 60_000).toISOString(), last_error: '', created_at: ago(200), revoked_at: null, status })
  const collectors = [collector(1, 'workstation', 'online', 1), collector(2, 'laptop', 'online', 2), collector(3, 'build-server', 'offline', 190)]

  const recap = (from: Date, until: Date): Recap => {
    const items = within(sessions, from, until)
    const days = [...byDay(items)].map(([key, list]) => ({ day: key, tokens: sum(list, total) })).sort((a, b) => a.day.localeCompare(b.day))
    const active = new Set(days.map((item) => item.day))
    let longest = 0, streak = 0
    for (const date = new Date(from); date < until; date.setDate(date.getDate() + 1)) {
      if (active.has(localDay(date))) longest = Math.max(longest, ++streak)
      else if (localDay(date) !== calendar(0)) streak = 0
    }
    const tokens = tokensOf(items)
    const byModel = models.map(({ model }) => ({ model, tokens: sum(items.filter((item) => item.model === model), total) })).filter((item) => item.tokens).sort((a, b) => b.tokens - a.tokens)
    return {
      from: localDay(from), to: localDay(new Date(until.getTime() - 1)), days, active_days: days.length, longest_streak: longest, current_streak: streak,
      busiest_day: days.reduce<Recap['busiest_day']>((best, item) => !best || item.tokens > best.tokens ? item : best, null), models: byModel,
      tokens: { total: tokens.total_processed ?? 0, input: tokens.input ?? 0, output: tokens.output ?? 0, cache_read: tokens.cache_read ?? 0, cache_write: tokens.cache_write ?? 0, harness_cost_micros: sum(items, (item) => item.harness_cost_micros), models_used: byModel.length, harnesses_used: new Set(items.map((item) => item.harness)).size },
    }
  }

  const benchmarks: BenchmarkDefinition[] = [
    { id: uuid(10, 1), slug: 'fix-pagination', title: 'Fix a pagination bug', category: 'bugfix', description: 'An off-by-one error hides the last page of results. A failing test shows the expected behavior.', fixture_reference: 'fixtures/pagination', initial_commit: 'a1b2c3d', acceptance_criteria: 'All 24 tests pass and no public function changes its signature.', time_budget_minutes: 20, token_budget: 1_500_000, version: 2, runs: 0 },
    { id: uuid(10, 2), slug: 'add-export', title: 'Add a CSV export', category: 'feature', description: 'Extend a small web service with a streaming CSV export, with tests and documentation.', fixture_reference: 'fixtures/export', initial_commit: 'd4e5f6a', acceptance_criteria: '10 acceptance checks, including formula escaping.', time_budget_minutes: 45, token_budget: 4_000_000, version: 1, runs: 0 },
  ]
  const random = generator(77)
  const runs: BenchmarkRun[] = benchmarks.flatMap((benchmark, b) => models.slice(0, 4).flatMap((entry, m) => Array.from({ length: 6 }, (_, n) => {
    const success = random() < [.9, .62, .78, .7][m]! - b * .08
    const checks = b ? 10 : 24
    const minutes = (b ? 26 : 9) * entry.speed * (.75 + random() * .6)
    const tokens = Math.round((b ? 2_900_000 : 900_000) * (.7 + random() * .7))
    return {
      id: uuid(11, b * 100 + m * 10 + n), benchmark_id: benchmark.id, benchmark: benchmark.title, benchmark_version: benchmark.version, session_id: null, harness: entry.harness, provider: entry.provider, model: entry.model, harness_version: '1.0', environment: {}, status: success ? 'completed' : 'failed',
      started_at: ago(4 + n * 5, m), ended_at: ago(4 + n * 5, m - minutes / 60), duration_seconds: Math.round(minutes * 60), acceptance_total: checks, acceptance_passed: success ? checks : Math.floor(checks * (.4 + random() * .5)), acceptance_rate: 0,
      human_interventions: success ? Math.floor(random() * 2) : 2, notes: '', observed_tokens: tokens, observed_requests: Math.round(minutes * 1.2), harness_cost_micros: Math.round(tokens * entry.rates[2] * 1.9),
    }
  })))
  for (const run of runs) run.acceptance_rate = (run.acceptance_passed ?? 0) / (run.acceptance_total ?? 1)
  for (const benchmark of benchmarks) benchmark.runs = runs.filter((run) => run.benchmark_id === benchmark.id).length
  const groups: BenchmarkGroup[] = benchmarks.flatMap((benchmark) => {
    const items = models.slice(0, 4).map((entry): BenchmarkGroup => {
      const list = runs.filter((run) => run.benchmark_id === benchmark.id && run.model === entry.model)
      const successes = list.filter((run) => run.acceptance_passed === run.acceptance_total).length
      const n = list.length, rate = successes / n, z = 1.96
      const center = (rate + z * z / (2 * n)) / (1 + z * z / n)
      const margin = z * Math.sqrt(rate * (1 - rate) / n + z * z / (4 * n * n)) / (1 + z * z / n)
      return { benchmark_id: benchmark.id, benchmark: benchmark.title, benchmark_version: benchmark.version, harness: entry.harness, provider: entry.provider, model: entry.model, runs: n, successes, success_rate: rate, success_low: Math.max(0, center - margin), success_high: Math.min(1, center + margin), duration_seconds: spread(list.map((run) => run.duration_seconds!)), tokens: spread(list.map((run) => run.observed_tokens!)), cost_micros: spread(list.map((run) => run.harness_cost_micros!)), interventions: spread(list.map((run) => run.human_interventions)), pareto: false }
    })
    for (const item of items) item.pareto = !items.some((other) => other !== item && other.success_rate >= item.success_rate && other.cost_micros!.median <= item.cost_micros!.median && (other.success_rate > item.success_rate || other.cost_micros!.median < item.cost_micros!.median))
    return items
  })

  const read: Record<string, (query: URLSearchParams) => unknown> = {
    '/auth/session': () => ({ user }),
    '/auth/status': () => ({ bootstrap_required: false }),
    '/overview': (query): Overview => {
      const items = filtered(query)
      return { tokens: tokensOf(items), steps: sum(items, (item) => item.requests), sessions: items.length, active_sessions: items.filter((item) => now.getTime() - item.end.getTime() < 15 * 60_000).length, projects: projects.length, collectors_online: 2, harness_cost_micros: sum(items, (item) => item.harness_cost_micros), monthly_subscription_minor: monthly, monthly_subscription_currencies: [{ currency: 'USD', monthly_minor: monthly, annualized_minor: monthly * 12 }], currency: 'USD', coverage: { message: 'Sample data for this demo. In your own workspace this explains which sources were observed.' } }
    },
    '/analytics/tokens': (query) => {
      const bucket = query.get('bucket') ?? 'day'
      const groups = new Map<string, DemoSession[]>()
      for (const item of filtered(query)) {
        const date = new Date(item.start)
        if (bucket === 'week') date.setDate(date.getDate() - (date.getDay() + 6) % 7)
        if (bucket === 'month') date.setDate(1)
        const key = `${localDay(date)}T${bucket === 'hour' ? pad(date.getHours()) : '00'}:00:00Z`
        groups.set(key, [...(groups.get(key) ?? []), item])
      }
      const series = [...groups].sort(([a], [b]) => a.localeCompare(b)).map(([key, items]): TokenPoint => { const tokens = tokensOf(items); return { bucket: key, input: tokens.input, output: tokens.output, cache_read: tokens.cache_read, cache_write: tokens.cache_write, reasoning: tokens.reasoning ?? null, total_processed: tokens.total_processed, steps: sum(items, (item) => item.requests), harness_cost_micros: sum(items, (item) => item.harness_cost_micros), cache_hit_ratio: cacheRatio(tokens), observations: items.length } })
      return { series, definitions: { total_processed: 'Input, output, cache read and cache write. Reasoning is part of output.', cache_hit_ratio: 'Cache read divided by all input, including cached input.' } }
    },
    '/analytics/dimensions': (query) => {
      const dimension = query.get('dimension') ?? 'model'
      const groups = new Map<string, DemoSession[]>()
      for (const item of filtered(query)) {
        const label = (dimension === 'provider' ? item.provider : dimension === 'harness' ? item.harness : dimension === 'project' ? item.project : dimension === 'host' ? item.host : item.model) ?? ''
        groups.set(label, [...(groups.get(label) ?? []), item])
      }
      const items = [...groups].map(([label, list]): DimensionItem => ({ label, tokens: tokensOf(list), steps: sum(list, (item) => item.requests), harness_cost_micros: sum(list, (item) => item.harness_cost_micros), sources: 1 })).sort((a, b) => (b.tokens.total_processed ?? 0) - (a.tokens.total_processed ?? 0))
      return { items, caveat: 'Token volume and tool counts are not measures of code quality or productivity.' }
    },
    '/analytics/insights': (query): InsightsResponse => {
      const { from, until } = range(query)
      const scope = matching(query)
      const facts = (items: DemoSession[]) => { const tokens = tokensOf(items); return { total_tokens: tokens.total_processed, cache_hit_ratio: cacheRatio(tokens), steps: sum(items, (item) => item.requests), sessions: items.length, harness_cost_micros: sum(items, (item) => item.harness_cost_micros), errors: sum(items, (item) => item.errors) } }
      const items = within(scope, from, until)
      const current = facts(items)
      const previous = facts(within(scope, new Date(2 * from.getTime() - until.getTime()), from))
      const punch = new Map<string, { dow: number; hour: number; tokens: number; events: number }>()
      for (const item of items) for (let hour = 0; hour <= (item.duration_seconds ?? 0) / 3600; hour++) {
        const date = new Date(item.start.getTime() + hour * 3_600_000)
        const key = `${date.getDay()}-${date.getHours()}`
        const cell = punch.get(key) ?? { dow: date.getDay(), hour: date.getHours(), tokens: 0, events: 0 }
        cell.tokens += Math.round(total(item) / 2); cell.events += Math.round((item.requests ?? 0) / 2); punch.set(key, cell)
      }
      const categories = Object.keys(sessions[0]!.toolCalls)
      return {
        timezone, period_comparison: { current, previous, deltas: { total_tokens_pct: change(current.total_tokens ?? 0, previous.total_tokens ?? 0), cache_hit_pp: current.cache_hit_ratio != null && previous.cache_hit_ratio != null ? (current.cache_hit_ratio - previous.cache_hit_ratio) * 100 : null, sessions_pct: change(current.sessions, previous.sessions), steps_pct: change(current.steps, previous.steps), harness_cost_pct: change(current.harness_cost_micros, previous.harness_cost_micros), errors_pct: change(current.errors, previous.errors) } },
        daily_heatmap: [...byDay(scope.filter((item) => item.start >= new Date(now.getTime() - 182 * day)))].map(([key, list]) => ({ day: key, tokens: sum(list, total), harness_cost_micros: sum(list, (item) => item.harness_cost_micros), observations: list.length })),
        hourly_punchcard: [...punch.values()],
        tools: categories.map((category) => ({ category, calls: sum(items, (item) => item.toolCalls[category]), errors: category === 'shell' ? Math.round(current.errors * .6) : 0, avg_duration_ms: ({ shell: 4200, web: 1900, search: 310 } as Record<string, number>)[category] ?? 45 })).filter((item) => item.calls),
        errors: current.errors ? [{ category: 'tool_error', count: Math.ceil(current.errors * .7) }, { category: 'rate_limited', count: Math.floor(current.errors * .3) }].filter((item) => item.count) : [],
        highlights: items.length ? [
          { id: 'cache', tone: 'good', title: 'Most input came from cache', body: `${((current.cache_hit_ratio ?? 0) * 100).toFixed(0)}% of input tokens were cache reads, which providers usually bill at a lower rate.` },
          ...(current.errors ? [{ id: 'errors', tone: 'warn' as const, title: `${current.errors} errors observed`, body: 'Open a session and filter its timeline by errors to see when they happened.' }] : []),
        ] : [],
        methodology: '',
      }
    },
    '/analytics/forecast': (query): ForecastResponse => {
      const items = matching(query)
      const end = new Date(now.getFullYear(), now.getMonth() + 1, 0)
      const remaining = end.getDate() - now.getDate()
      const history = [...byDay(items.filter((item) => item.start >= new Date(now.getTime() - 28 * day) && localDay(item.start) !== calendar(0)))].map(([date, list]) => ({ date, tokens: sum(list, total), cost: sum(list, (item) => item.harness_cost_micros) }))
      const daily = Array.from({ length: 28 }, (_, index) => history.find((item) => item.date === calendar(-1 - index))?.tokens ?? 0)
      const month = items.filter((item) => item.start >= monthStart)
      const project = (observed: number, values: number[]) => { const center = sum(values, (value) => value) / values.length; const deviation = Math.sqrt(sum(values, (value) => (value - center) ** 2) / values.length); const margin = 1.28 * deviation * Math.sqrt(remaining); return { projected: Math.round(observed + center * remaining), low: Math.round(Math.max(observed, observed + center * remaining - margin)), high: Math.round(observed + center * remaining + margin) } }
      const median = quantile(daily.filter(Boolean), .5)
      const used = sum(month, total), cost = sum(month, (item) => item.harness_cost_micros)
      return { month: calendar(0).slice(0, 7), month_end: localDay(end), month_to_date: { tokens: used, cost_micros: cost }, tokens: project(used, daily), cost_micros: project(cost, daily.map((_, index) => history.find((item) => item.date === calendar(-1 - index))?.cost ?? 0)), history_days: 28, minimum_history_days: 7, anomalies: history.filter((item) => median && item.tokens > median * 2.4).map((item) => ({ date: item.date, tokens: item.tokens, median, ratio: item.tokens / median, score: 4 })).sort((a, b) => a.date.localeCompare(b.date)), method: 'Each remaining day is projected from the last 28 days. The range covers about 80% of outcomes if usage stays similar.' }
    },
    '/analytics/year': (query): YearReview | null => {
      const year = Number(query.get('year')) || now.getFullYear()
      const from = new Date(year, 0, 1)
      const until = new Date(Math.min(new Date(year + 1, 0, 1).getTime(), new Date(`${calendar(1)}T00:00:00`).getTime()))
      const items = within(sessions, from, until)
      const hours = new Map<number, number>(), weekdays = new Map<number, number>()
      for (const item of items) { hours.set(item.start.getHours(), (hours.get(item.start.getHours()) ?? 0) + 1); weekdays.set(item.start.getDay(), (weekdays.get(item.start.getDay()) ?? 0) + 1) }
      const top = (counts: Map<number, number>) => [...counts].sort((a, b) => b[1] - a[1])[0]?.[0] ?? null
      return { year, complete: year < now.getFullYear(), recap: recap(from, until), sessions: items.length, longest_session_seconds: Math.max(0, ...items.map((item) => item.duration_seconds ?? 0)), peak_hour: top(hours), peak_weekday: top(weekdays) }
    },
    '/analytics/subscriptions': (query) => { const items = filtered(query); return { items: subscriptions.map((item) => ({ id: item.id, provider: item.provider, plan_name: item.plan_name, monthly_minor: item.monthly_equivalent_minor, currency: item.currency, cost_per_observed_session_minor: items.length ? Math.floor(item.monthly_equivalent_minor / items.length) : null, cost_per_million_observed_tokens_minor: items.length ? Math.floor(item.monthly_equivalent_minor * 1e6 / sum(items, total)) : null, coverage: 'Observed usage across all providers' })), api_equivalent_cost_micros: sum(items, (item) => item.harness_cost_micros), priced_observations: items.length, unpriced_observations: 0, observed_tokens: sum(items, total), observed_sessions: items.length } },
    '/sessions': (query) => {
      const search = (query.get('q') ?? '').toLowerCase()
      const sort = query.get('sort') ?? 'last_event_at'
      const items = (query.has('from') ? filtered(query) : sessions).filter((item) => (!search || [item.external_id, item.model, item.provider, item.note].some((value) => value?.toLowerCase().includes(search))) && (query.get('starred') !== 'true' || item.starred) && (!query.get('tag') || item.tags?.includes(query.get('tag')!)))
      items.sort((a, b) => sort === 'tokens' ? total(b) - total(a) : sort === 'model' ? (b.model ?? '').localeCompare(a.model ?? '') : sort === 'started_at' ? b.start.getTime() - a.start.getTime() : b.end.getTime() - a.end.getTime())
      const size = Number(query.get('page_size')) || 30, page = Number(query.get('page')) || 1
      return { items: items.slice((page - 1) * size, page * size), total: items.length, page, state_note: 'Active means recently observed. Inactivity alone never marks a session completed.' }
    },
    '/projects': () => ({ items: projects.map((item): Project => ({ id: item.id, external_id: item.name, alias: item.name, host_id: null, host_name: item.host, collection_enabled: true, created_at: ago(380), sessions: sessions.filter((session) => session.project_id === item.id).length, last_git_snapshot_at: ago(1), repository_registered: true })), attribution_note: 'Repository activity during a session is not proof that an agent wrote it. Commit messages and diffs are not collected.' }),
    '/git-snapshots': () => ({ items: Array.from({ length: 12 }, (_, index): GitSnapshot => ({ id: index + 1, project_id: projects[index % 3]!.id, project: projects[index % 3]!.name, observed_at: ago(index * 2 + 1), from: ago(index * 2 + 3), to: ago(index * 2 + 1), commits: 3 + (index * 7) % 11, files_changed: 9 + (index * 13) % 31, lines_added: 240 + (index * 173) % 900, lines_removed: 80 + (index * 97) % 420, attribution: 'observed_repository_activity' })), quality_note: 'Lines, files and commits describe activity, not productivity or correctness.' }),
    '/resources': () => {
      const noise = generator(5)
      return { items: Array.from({ length: 144 }, (_, index): ResourceSample => { const load = .5 + .5 * Math.sin(index / 11) ** 2; const agent = noise() * 30 * load; const writes = Math.round(noise() * 9e6 * load); return { observed_at: new Date(now.getTime() - index * 10 * 60_000).toISOString(), host_id: uuid(8, 1), cpu_percent: 12 + 45 * load * noise() + agent, memory_used_bytes: (11 + 6 * load) * 1e9, memory_total_bytes: 34e9, load_1: 1 + 4 * load * noise(), disk_available_bytes: 412e9, process_count: 310, agent_cpu_percent: agent, agent_rss_bytes: (.7 + load) * 1e9, agent_io_read_bytes: 9e9, agent_io_write_bytes: 4e9, agent_io_read_ops: 0, agent_io_write_ops: 0, host_io_read_bytes: 9e10, host_io_write_bytes: 7e10, agent_io_read_delta_bytes: writes * 2, agent_io_write_delta_bytes: writes, host_io_read_delta_bytes: writes * 4, host_io_write_delta_bytes: writes * 3, attribution: 'Shared by all sessions of a harness' } }), attribution_note: '', io_note: '' }
    },
    '/quality-reports': () => ({ items: Array.from({ length: 14 }, (_, index): QualityReportItem => { const coverage = index % 2 === 1, tests = 412 - index * 5, failed = index % 5 === 0 ? 3 : 0; return { id: uuid(12, index), project_id: projects[1]!.id, project: projects[1]!.name, benchmark_run_id: null, session_id: null, report_type: coverage ? 'lcov' : 'junit', observed_at: ago(index * 3 + 1), tests_total: coverage ? null : tests, tests_passed: coverage ? null : tests - failed, tests_failed: coverage ? null : failed, tests_skipped: coverage ? null : 0, pass_rate: coverage ? null : (tests - failed) / tests, coverage_basis_points: coverage ? 8420 - index * 60 : null, findings: null, source: 'manual', created_at: ago(index * 3 + 1) } }) }),
    '/benchmarks': () => ({ items: benchmarks, methodology: 'Runs are started by you in isolated fixtures.' }),
    '/benchmark-runs': () => ({ items: runs, comparison_note: 'A single run does not establish a winner. Compare acceptance, time and cost together.' }),
    '/benchmarks/summary': () => ({ items: groups, method: 'Success is shown with a 95% Wilson interval. Time, cost and tokens are medians with the middle half of runs.' }),
    '/subscriptions': () => ({ items: subscriptions, billing_note: 'Fixed charges are separate from API-equivalent estimates.' }),
    '/budgets': () => ({ items: budgets.map(measured), note: '' }),
    '/quotas': () => ({ items: [['five_hour', 41, 2], ['weekly', 63, 70], ['monthly', 28, 400]].map(([window, percent, hours], index): Quota => ({ id: uuid(13, index), subscription_id: subscriptions[0]!.id, provider: 'northwind', plan_name: 'Atlas Max', window_type: String(window), percent_used: Number(percent), percent_remaining: 100 - Number(percent), reset_at: new Date(now.getTime() + Number(hours) * 3_600_000).toISOString(), observed_at: ago(0, 1), notes: '', data_quality: 'manual' })), projection_note: 'Rounded percentages cannot reveal token allowances.' }),
    '/pricing': () => ({ items: models.map((entry, index): Price => ({ id: uuid(14, index), provider: entry.provider, model: entry.model, effective_from: calendar(-365), input_micros_per_million: entry.rates[0] * 1e6, output_micros_per_million: entry.rates[1] * 1e6, cache_read_micros_per_million: entry.rates[2] * 1e6, cache_write_micros_per_million: entry.rates[3] * 1e6, reasoning_micros_per_million: null, currency: 'USD', source_url: '' })), missing_price_behavior: 'Unavailable, never zero' }),
    '/collectors': () => ({ items: collectors }),
    '/hosts': () => ({ items: collectors.map((item) => ({ id: item.host_id, name: item.host_name })) }),
    '/integrations': () => ({ items: [
      ['opencode', 'OpenCode', 'implemented', 'Official statistics and the read-only local API', true, 'Passive snapshots', false],
      ['claude-code', 'Claude Code', 'requires_user_configuration', 'Official OpenTelemetry over OTLP HTTP/JSON', false, true, true],
      ['gemini-cli', 'Gemini CLI', 'requires_user_configuration', 'Official OpenTelemetry over OTLP HTTP/JSON', false, true, true],
      ['codex-cli', 'Codex CLI', 'requires_user_configuration', 'Official OpenTelemetry logs over OTLP HTTP/JSON, or an imported JSONL file', true, true, true],
    ].map(([id, name, status, mechanism, historical, live, configuration]) => ({ id, name, harness: name, status, mechanism, historical, live, configuration_required: configuration, metrics: ['tokens', 'cache', 'sessions', 'tools'], unavailable: ['prompts and responses, by design'] }) as Integration), verified_at: '2026-12-10', privacy: 'Prompts, responses, source code and credentials are never stored.', opencode_go_quota_configured: false }),
    '/imports': () => ({ items: [{ id: uuid(15, 1), source: 'codex-jsonl', status: 'completed', rows_accepted: 84, rows_rejected: 0, error_summary: '', created_at: ago(3), completed_at: ago(3) } satisfies ImportRecord] }),
    '/settings': (): Settings => ({ retention_resource_days: 7, retention_event_days: 90, retention_aggregate_days: 400, anonymize_projects: false, email_enabled: false, locale: 'en', timezone, email_configured: false, registration_enabled: false }),
    '/auth/sessions': () => ({ items: [{ id: uuid(16, 1), user_agent: navigator.userAgent, ip_prefix: '192.0.2.0/24', created_at: ago(2), last_seen_at: now.toISOString(), expires_at: new Date(now.getTime() + 5 * day).toISOString(), current: true } satisfies AuthSessionInfo], privacy_note: 'IP addresses are stored truncated.' }),
    '/auth/security-events': () => ({ items: [{ event_type: 'login_success', detail: '', created_at: ago(2) }, { event_type: 'two_factor_enabled', detail: '', created_at: ago(40) }] }),
    '/auth/2fa': (): TwoFactorStatus => ({ available: true, enabled: true, enabled_at: ago(40), recovery_codes_remaining: 9 }),
    '/notifications': () => ({ items: notifications }),
    '/saved-views': () => ({ items: savedViews }),
    '/webhooks': () => ({ items: [{ id: uuid(17, 1), name: 'Team alerts', kind: 'discord', url_hint: 'discord.com/…', min_severity: 'warning', enabled: true, consecutive_failures: 0, last_error: '', last_success_at: ago(5) } satisfies WebhookItem], available: true, limit: 5 }),
    '/shares': () => ({ items: [{ id: uuid(18, 1), title: 'My AI coding activity', token_prefix: 'demo12', range_days: 90, show_models: true, show_cost: false, expires_at: null, created_at: ago(30), expired: false } satisfies ShareLink], limit: 10 }),
    '/admin/users': () => ({ items: [{ ...user, active: true, two_factor: true, created_at: ago(390) }, { ...user, id: uuid(9, 2), email: 'teammate@example.com', role: 'member', active: true, two_factor: false, created_at: ago(120) }] satisfies AdminUser[] }),
    '/admin/system': (): SystemStatus => ({ revision: 'demo', revision_time: '', go_version: 'go1.26', postgres_version: '18', schema_version: '010_share_links', uptime_seconds: 86_400 * 12, memory_bytes: 48e6, goroutines: 21, queue_depth: 0, queue_capacity: 1000, db_connections: 4, db_connections_max: 10, database_bytes: 214e6, tables: [{ name: 'usage_events', bytes: 121e6, rows_estimate: 402_000 }, { name: 'resource_samples', bytes: 38e6, rows_estimate: 88_000 }, { name: 'agent_sessions', bytes: 9e6, rows_estimate: sessions.length }], features: { email: false, encryption: true, opencode_go_quota: false } }),
  }

  const timeline = (session: DemoSession) => {
    const noise = generator(Number(session.id.slice(-6)))
    const count = Math.min(40, (session.requests ?? 0) + (session.errors ?? 0))
    const step = (session.end.getTime() - session.start.getTime()) / count
    return Array.from({ length: count }, (_, index): TimelineEvent => {
      const tool = noise() < .45 ? Object.keys(session.toolCalls)[Math.floor(noise() * 5)]! : null
      const error = index < (session.errors ?? 0)
      return { id: index + 1, observed_at: new Date(session.end.getTime() - index * step).toISOString(), collection_method: 'otlp_log', provider: session.provider, model: session.model, input_tokens: tool ? null : Math.round((session.tokens.input ?? 0) / count * (.6 + noise() * .8)), output_tokens: tool ? null : Math.round((session.tokens.output ?? 0) / count * (.6 + noise() * .8)), cache_read_tokens: null, cache_write_tokens: null, reasoning_tokens: null, requests: tool ? null : 1, duration_ms: Math.round((session.latency_ms?.p50 ?? 1000) * (.3 + noise() * 2)), time_to_first_token_ms: null, tool_duration_ms: null, tool_category: tool, error_category: error ? 'tool_error' : null, retry_count: null, data_quality: 'measured' }
    })
  }

  const handle = (method: string, url: URL, body: Record<string, unknown>): Reply => {
    const path = url.pathname.replace('/api/v1', '')
    const [, section = '', id = '', action = ''] = path.split('/')
    if (method === 'GET') {
      const route = read[path]
      if (route) return ok(route(url.searchParams))
      const session = section === 'sessions' && sessions.find((item) => item.id === id)
      if (session) return ok(action === 'timeline' ? { items: timeline(session), timing_note: 'Parallel requests are not added up as elapsed time.' } : session)
      return fail(404, 'not_found', 'Not part of the demo')
    }
    if (path === '/auth/csrf') return ok({ csrf_token: '' })
    if (section === 'sessions' && action === 'annotation') { const session = sessions.find((item) => item.id === id); if (session) Object.assign(session, { starred: Boolean(body.starred), tags: body.tags, note: body.note }); return ok({}) }
    if (section === 'notifications') { notifications = notifications.map((item) => id === 'read-all' || item.id === id ? { ...item, read_at: now.toISOString() } : item); return ok({}) }
    if (section === 'budgets' && method === 'POST') { const item = { ...rule(100 + budgets.length, '', 'daily_tokens', 1), ...body } as BudgetRule; budgets = [...budgets, item]; return ok(item) }
    if (section === 'budgets' && method === 'PATCH') { budgets = budgets.map((item) => item.id === id ? { ...item, ...body } as BudgetRule : item); return ok({}) }
    if (section === 'budgets' && method === 'DELETE') { budgets = budgets.filter((item) => item.id !== id); return ok({}) }
    if (section === 'saved-views' && method === 'POST') { savedViews = [...savedViews, { id: uuid(5, 100 + savedViews.length), created_at: now.toISOString(), ...body } as SavedView]; return ok({}) }
    if (section === 'saved-views' && method === 'DELETE') { savedViews = savedViews.filter((item) => item.id !== id); return ok({}) }
    return readOnly
  }

  return (path: string, options: RequestInit = {}): Promise<Response> => {
    const body: unknown = typeof options.body === 'string' ? JSON.parse(options.body) : {}
    const [status, payload] = handle((options.method ?? 'GET').toUpperCase(), new URL(path, 'https://demo.invalid'), body as Record<string, unknown>)
    return Promise.resolve(new Response(JSON.stringify(payload), { status, headers: { 'Content-Type': 'application/json' } }))
  }
}
