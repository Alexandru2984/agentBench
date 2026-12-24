export type NullableNumber = number | null

export interface Tokens {
  input: NullableNumber
  output: NullableNumber
  cache_read: NullableNumber
  cache_write: NullableNumber
  reasoning?: NullableNumber
  total_processed: NullableNumber
}

export interface User {
  id: string
  email: string
  role: string
  locale: 'en' | 'ro'
  timezone: string
}

export interface SessionItem {
  id: string
  external_id: string
  harness: string
  provider: string | null
  model: string | null
  status: string
  started_at: string | null
  ended_at: string | null
  last_event_at: string | null
  source: string
  data_quality: string
  project: string | null
  tokens: Tokens
  requests: NullableNumber
  errors: NullableNumber
  harness_cost_micros: NullableNumber
  duration_seconds: NullableNumber
  latency_ms?: Record<string, number | null>
  starred?: boolean
  tags?: string[]
  note?: string
}

export interface TokenPoint {
  bucket: string
  input: NullableNumber
  output: NullableNumber
  cache_read: NullableNumber
  cache_write: NullableNumber
  reasoning: NullableNumber
  total_processed: NullableNumber
  steps: NullableNumber
  harness_cost_micros: NullableNumber
  cache_hit_ratio: number | null
  observations: number
}

export interface Overview {
  tokens: Tokens
  steps: NullableNumber
  sessions: number
  active_sessions: number
  projects: number
  collectors_online: number
  harness_cost_micros: NullableNumber
  monthly_subscription_minor: NullableNumber
  monthly_subscription_currencies?: { currency: string; monthly_minor: number; annualized_minor: number }[]
  currency: string
  coverage: { message: string }
}

export interface DimensionItem {
  label: string
  tokens: Tokens
  steps: NullableNumber
  harness_cost_micros: NullableNumber
  sources: number
}

export interface Subscription {
  id: string
  provider: string
  plan_name: string
  account_alias: string | null
  price_minor: number
  currency: string
  billing_cycle: 'monthly' | 'yearly'
  starts_on: string
  renewal_on: string | null
  active: boolean
  notes: string
  monthly_equivalent_minor: number
  annualized_minor: number
}

export interface Project {
  id: string
  external_id: string
  alias: string
  host_id: string | null
  host_name: string | null
  collection_enabled: boolean
  created_at: string
  sessions: number
  last_git_snapshot_at: string | null
  repository_registered: boolean
}

export interface Collector {
  id: string
  name: string
  host_id: string
  host_name: string
  token_prefix: string
  version: string
  enabled: boolean
  last_heartbeat_at: string | null
  last_error: string
  created_at: string
  revoked_at: string | null
  status: string
}

export interface BenchmarkDefinition {
  id: string
  slug: string
  title: string
  category: string
  description: string
  fixture_reference: string
  initial_commit: string
  acceptance_criteria: string
  time_budget_minutes: number | null
  token_budget: NullableNumber
  version: number
  runs: number
}

export interface BenchmarkRun {
  id: string
  benchmark_id: string
  benchmark: string
  benchmark_version: number
  session_id: string | null
  harness: string
  provider: string
  model: string
  harness_version: string
  environment: Record<string, string>
  status: string
  started_at: string | null
  ended_at: string | null
  duration_seconds: NullableNumber
  acceptance_total: number | null
  acceptance_passed: number | null
  acceptance_rate: number | null
  human_interventions: number
  notes: string
  observed_tokens: NullableNumber
  observed_requests: NullableNumber
  harness_cost_micros: NullableNumber
}

export interface Integration {
  id: string
  name: string
  harness: string
  status: string
  mechanism: string
  historical: boolean
  live: boolean | string
  configuration_required: boolean
  metrics: string[]
  unavailable: string[]
}

export interface BudgetRule {
  id: string
  name: string
  metric: 'daily_tokens' | 'monthly_tokens' | 'daily_cost_micros' | 'monthly_cost_micros' | 'daily_errors'
  threshold: number
  harness: string
  provider: string
  model: string
  enabled: boolean
  created_at: string
  current_value: number
  percent_used: number
  status: 'ok' | 'warning' | 'exceeded' | 'paused'
  period_start: string
  period_end: string
}

export interface SavedView {
  id: string
  name: string
  route: string
  filters: Record<string, string>
  created_at: string
}

export interface AuthSessionInfo {
  id: string
  user_agent: string
  ip_prefix: string
  created_at: string
  last_seen_at: string
  expires_at: string
  current: boolean
}

export interface QualityReportItem {
  id: string
  project_id: string | null
  project: string | null
  benchmark_run_id: string | null
  session_id: string | null
  report_type: 'junit' | 'lcov' | 'sarif'
  observed_at: string
  tests_total: number | null
  tests_passed: number | null
  tests_failed: number | null
  tests_skipped: number | null
  pass_rate: number | null
  coverage_basis_points: number | null
  findings: number | null
  source: string
  created_at: string
}

export interface InsightsResponse {
  timezone: string
  period_comparison: {
    current: {
      total_tokens: NullableNumber
      cache_hit_ratio: NullableNumber
      steps: NullableNumber
      sessions: number
      harness_cost_micros: NullableNumber
      errors: number
    }
    previous: {
      total_tokens: NullableNumber
      cache_hit_ratio: NullableNumber
      steps: NullableNumber
      sessions: number
      harness_cost_micros: NullableNumber
      errors: number
    }
    deltas: {
      total_tokens_pct: NullableNumber
      cache_hit_pp: NullableNumber
      sessions_pct: NullableNumber
      steps_pct: NullableNumber
      harness_cost_pct: NullableNumber
      errors_pct: NullableNumber
    }
  }
  daily_heatmap: { day: string; tokens: number; harness_cost_micros: NullableNumber; observations: number }[]
  hourly_punchcard: { dow: number; hour: number; tokens: number; events: number }[]
  tools: { category: string; calls: number; errors: number; avg_duration_ms: NullableNumber }[]
  errors: { category: string; count: number }[]
  highlights: { id: string; tone: 'good' | 'warn' | 'info'; title: string; body: string }[]
  methodology: string
}

export interface ForecastResponse {
  month: string
  month_end: string
  month_to_date: { tokens: number; cost_micros: number }
  tokens: { projected: number; low: number; high: number } | null
  cost_micros: { projected: number; low: number; high: number } | null
  history_days: number
  minimum_history_days: number
  anomalies: { date: string; tokens: number; median: number; ratio: number; score: number }[]
  method: string
}

export interface Recap {
  from: string
  to: string
  tokens: { total: number; input: number; output: number; cache_read: number; cache_write: number; harness_cost_micros: number | null; models_used: number; harnesses_used: number }
  days: { day: string; tokens: number }[]
  active_days: number
  longest_streak: number
  current_streak: number
  busiest_day: { day: string; tokens: number } | null
  models: { model: string; tokens: number }[] | null
}

export interface YearReview {
  year: number
  complete: boolean
  recap: Recap
  sessions: number
  longest_session_seconds: number | null
  peak_hour: number | null
  peak_weekday: number | null
}

export interface ShareLink {
  id: string
  title: string
  token_prefix: string
  range_days: number
  show_models: boolean
  show_cost: boolean
  expires_at: string | null
  created_at: string
  expired: boolean
}

export interface SystemStatus {
  revision: string
  revision_time: string
  go_version: string
  postgres_version: string
  schema_version: string
  uptime_seconds: number
  memory_bytes: number
  goroutines: number
  queue_depth: number
  queue_capacity: number
  db_connections: number
  db_connections_max: number
  database_bytes: number
  tables: { name: string; bytes: number; rows_estimate: number }[]
  features: { email: boolean; encryption: boolean; opencode_go_quota: boolean }
}

export interface Spread { median: number; q1: number; q3: number; n: number }

export interface BenchmarkGroup {
  benchmark_id: string
  benchmark: string
  benchmark_version: number
  harness: string
  provider: string
  model: string
  runs: number
  successes: number
  success_rate: number
  success_low: number
  success_high: number
  duration_seconds: Spread | null
  tokens: Spread | null
  cost_micros: Spread | null
  interventions: Spread | null
  pareto: boolean
}
