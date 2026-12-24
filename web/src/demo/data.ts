import type { SessionItem } from '../lib/types'

// Everything here is invented. Providers and models are fictional on purpose, so
// no number can be mistaken for a measurement of a real product.

export interface DemoSession extends SessionItem {
  host: string
  project_id: string
  start: Date
  end: Date
  toolCalls: Record<string, number>
}

export const day = 86_400_000
export const uuid = (kind: number, index: number) => `${String(kind).padStart(8, '0')}-0000-4000-8000-${String(index).padStart(12, '0')}`

export const models = [
  { model: 'atlas-large', provider: 'northwind', harness: 'claude-code', weight: 38, rates: [4, 20, .4, 5], speed: 1.1 },
  { model: 'atlas-mini', provider: 'northwind', harness: 'claude-code', weight: 16, rates: [.8, 4, .08, 1], speed: .5 },
  { model: 'orca-code', provider: 'fabrikam', harness: 'opencode', weight: 24, rates: [1.5, 9, .15, 1.5], speed: .8 },
  { model: 'lumen-pro', provider: 'contoso', harness: 'gemini-cli', weight: 13, rates: [1.2, 8, .3, 1.2], speed: .9 },
  { model: 'kestrel-2', provider: 'tailspin', harness: 'codex-cli', weight: 9, rates: [2, 10, .5, 2], speed: 1.3 },
] as const

export const projects = [
  { id: uuid(1, 1), name: 'storefront', host: 'workstation', weight: 34 },
  { id: uuid(1, 2), name: 'payments-api', host: 'workstation', weight: 27 },
  { id: uuid(1, 3), name: 'mobile-app', host: 'laptop', weight: 18 },
  { id: uuid(1, 4), name: 'infra', host: 'build-server', weight: 12 },
  { id: uuid(1, 5), name: 'docs-site', host: 'laptop', weight: 9 },
]

const tools = ['file_read', 'command', 'file_edit', 'search', 'web'] as const
const tags = [['refactor'], ['bugfix', 'urgent'], ['tests'], ['migration'], ['spike']]

// mulberry32: small, seeded and good enough for sample data.
export function generator(seed: number) {
  return () => {
    seed = (seed + 0x6d2b79f5) | 0
    let value = Math.imul(seed ^ (seed >>> 15), 1 | seed)
    value = (value + Math.imul(value ^ (value >>> 7), 61 | value)) ^ value
    return ((value ^ (value >>> 14)) >>> 0) / 4_294_967_296
  }
}

export function buildSessions(now: Date): DemoSession[] {
  const random = generator(20_260_101)
  const between = (low: number, high: number) => low + random() * (high - low)
  const pick = <T extends { weight: number }>(items: readonly T[]): T => {
    let remaining = random() * items.reduce((sum, item) => sum + item.weight, 0)
    return items.find((item) => (remaining -= item.weight) < 0) ?? items[0]!
  }
  const sessions: DemoSession[] = []
  const add = (start: Date, minutes: number, status: string) => {
    const { model, provider, harness, rates, speed } = pick(models)
    const project = pick(projects)
    const requests = Math.max(3, Math.round(minutes * between(.7, 1.6)))
    const input = Math.round(requests * between(900, 2600))
    const output = Math.round(requests * between(350, 1100))
    const cacheRead = Math.round(requests * between(14_000, 42_000))
    const cacheWrite = Math.round(requests * between(1200, 3800))
    const errors = random() < .18 ? Math.ceil(random() * 4) : 0
    const end = new Date(Math.min(now.getTime() - 60_000, start.getTime() + minutes * 60_000))
    const index = sessions.length + 1
    const median = 2400 * speed * between(.8, 1.3)
    const note = random() < .07
    sessions.push({
      id: uuid(2, index), external_id: `demo-${index.toString(16).padStart(5, '0')}`, harness, provider, model, status,
      started_at: start.toISOString(), ended_at: status === 'completed' ? end.toISOString() : null, last_event_at: end.toISOString(),
      source: harness === 'codex-cli' ? 'codex-jsonl' : harness === 'opencode' ? 'opencode-api' : 'otlp', data_quality: 'measured', project: project.name,
      tokens: { input, output, cache_read: cacheRead, cache_write: cacheWrite, reasoning: Math.round(output * .3), total_processed: input + output + cacheRead + cacheWrite },
      requests, errors, harness_cost_micros: Math.round(input * rates[0] + output * rates[1] + cacheRead * rates[2] + cacheWrite * rates[3]),
      duration_seconds: Math.round((end.getTime() - start.getTime()) / 1000),
      latency_ms: { p50: Math.round(median), p90: Math.round(median * 2.1), p95: Math.round(median * 2.8), p99: requests >= 100 ? Math.round(median * 4.6) : null },
      starred: note, tags: note ? tags[index % tags.length]! : [], note: '',
      host: project.host, project_id: project.id, start, end,
      toolCalls: Object.fromEntries(tools.map((tool, position) => [tool, Math.round(requests * [1.1, .7, .55, .4, .08][position]! * between(.6, 1.4))])),
    })
  }
  for (let age = 400; age >= 0; age--) {
    const date = new Date(now.getFullYear(), now.getMonth(), now.getDate() - age)
    const weekend = date.getDay() % 6 === 0
    const vacation = age % 170 > 158
    let count = vacation ? 0 : weekend ? (random() < .4 ? 1 : 0) : Math.round(between(1, 3 + (400 - age) / 110))
    if (age === 6) count += 7
    for (let n = 0; n < count; n++) {
      const hour = random() < .85 ? between(9, 18.5) : between(20, 23)
      const start = new Date(date.getTime() + hour * 3_600_000)
      const minutes = Math.min(190, 8 + -Math.log(1 - random()) * 34)
      if (start.getTime() + minutes * 60_000 < now.getTime() - 20 * 60_000) add(start, minutes, random() < .94 ? 'completed' : 'interrupted')
    }
  }
  add(new Date(now.getTime() - 47 * 60_000), 46, 'running')
  add(new Date(now.getTime() - 12 * 60_000), 11, 'running')
  return sessions
}
