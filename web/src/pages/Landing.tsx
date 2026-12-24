import { useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import { ArrowRight, Check, X } from 'lucide-react'
import { BrandMark } from '../components/ui'
import { LanguageSwitch } from '../lib/i18n'
import { tr } from '../lib/translate'

const repository = 'https://github.com/Alexandru2984/agentBench'

const features = [
  ['Tokens you can account for', 'Input, output, cache reads and cache writes by day, model, project and machine. Duplicate sources are counted once.'],
  ['A forecast before the bill', 'See where the month is heading, with a range, and get a note when a day is far from normal.'],
  ['Budgets that speak up', 'Set limits on tokens, cost or errors. Alerts arrive in the app, by email, in Discord, in Slack or at your own signed webhook.'],
  ['Session timelines', 'Follow requests, tools and errors in order, with p50 to p99 latency. Star, tag and compare sessions.'],
  ['Benchmarks with error bars', 'Run the same task on several models and compare success, time and cost. Small samples are shown as uncertain.'],
  ['Subscriptions in context', 'Put fixed plans, quota snapshots and API-equivalent cost next to each other, never mixed together.'],
  ['Every machine in one place', 'A small collector runs next to your agents. It keeps data while offline and can only send, never read.'],
  ['Pages worth sharing', 'Publish a summary or a README badge without project names, and look back on your year.'],
] as const

const sources = [
  ['OpenCode', 'Official statistics and local API', 'Automatic, with history'],
  ['Claude Code', 'OpenTelemetry, OTLP over HTTP', 'Live, after you turn it on'],
  ['Gemini CLI', 'OpenTelemetry, OTLP over HTTP', 'Live, after you turn it on'],
  ['Codex CLI', 'OpenTelemetry, or JSONL from codex exec --json', 'Live, after you turn it on'],
  ['Anything else', 'JSON, JSONL or CSV', 'Import or collector API'],
] as const

const steps = [
  ['Create a database and settings', `createdb agentbench
cp .env.example .env   # add the database URL and first account`],
  ['Build and start', `cd web && npm ci && npm run build && cd ..
go build -o bin/agentbench ./cmd/agentbench
./bin/agentbench`],
  ['Point an agent at it', `export CLAUDE_CODE_ENABLE_TELEMETRY=1
export OTEL_METRICS_EXPORTER=otlp OTEL_LOGS_EXPORTER=otlp
export OTEL_EXPORTER_OTLP_PROTOCOL=http/json
export OTEL_EXPORTER_OTLP_ENDPOINT=https://your-host/api/v1/otlp`],
] as const

const questions = [
  ['Can it read my prompts or code?', 'No. Only an allowlist of numbers and labels is accepted. Anything else is dropped before it reaches the database, even if an agent sends it.'],
  ['Does it need my provider password or API key?', 'No. It uses the telemetry and exports that agents officially provide. An optional read-only key can fetch OpenCode Go quota.'],
  ['Is the cost what I will pay?', 'Not necessarily. Reported cost comes from the agent, and API-equivalent cost is an estimate from prices you enter. Your subscription is tracked separately.'],
  ['Can a team use it?', 'Yes. The owner creates accounts, and each person sees only their own data. Two-factor sign-in is built in.'],
  ['What does it run on?', 'One Go program and PostgreSQL. The server is developed and tested on Linux. Collectors also run on macOS and Windows.'],
] as const

const sandboxSamples: Record<string, { label: string; badge: string; payload: Record<string, unknown> }> = {
  opencode: {
    label: 'OpenCode',
    badge: 'Native CLI + API',
    payload: {
      harness: 'opencode',
      provider: 'anthropic',
      model: 'claude-sonnet-4',
      input_tokens: 18420,
      output_tokens: 2140,
      cache_read_tokens: 61500,
      duration_ms: 4120,
      prompt: 'Refactor the auth middleware...',
      api_key: 'sk-ant-REDACTED',
    },
  },
  claude: {
    label: 'Claude Code',
    badge: 'OTLP HTTP/JSON',
    payload: {
      harness: 'claude-code',
      provider: 'anthropic',
      model: 'claude-opus-4',
      input_tokens: 9400,
      output_tokens: 1850,
      tool_category: 'bash',
      duration_ms: 2890,
      command: 'cat /etc/shadow',
      assistant_response: 'Here is the updated patch...',
    },
  },
  gemini: {
    label: 'Gemini CLI',
    badge: 'OTLP HTTP/JSON',
    payload: {
      harness: 'gemini-cli',
      provider: 'google',
      model: 'gemini-2.5-pro',
      input_tokens: 24100,
      output_tokens: 3420,
      reasoning_tokens: 1200,
      tool_category: 'read_file',
      source_code: 'func secretKey() string {...}',
      cookie: 'session=abc123',
    },
  },
  codex: {
    label: 'Codex CLI',
    badge: 'JSONL Import',
    payload: {
      harness: 'codex-cli',
      provider: 'openai',
      model: 'o3',
      input_tokens: 12300,
      cache_read_tokens: 8900,
      output_tokens: 1640,
      tool_category: 'command_execution',
      transcript: 'User asked to deploy...',
      file_path: '/home/dev/.ssh/id_ed25519',
    },
  },
}

const allowedBoundaryKeys = new Set([
  'harness', 'provider', 'model', 'input_tokens', 'output_tokens', 'cache_read_tokens',
  'cache_write_tokens', 'reasoning_tokens', 'duration_ms', 'tool_category', 'error_category',
])

export function inspectPrivacyBoundary(payload: Record<string, unknown>) {
  const kept: Record<string, unknown> = {}
  const dropped: string[] = []
  for (const [key, value] of Object.entries(payload)) {
    if (allowedBoundaryKeys.has(key)) kept[key] = value
    else dropped.push(key)
  }
  return { kept, dropped }
}

export function LandingPage() {
  const [sampleKey, setSampleKey] = useState('opencode')
  const sample = sandboxSamples[sampleKey] ?? sandboxSamples.opencode!
  const inspected = useMemo(() => inspectPrivacyBoundary(sample.payload), [sample])

  return (
    <div className="landing">
      <header className="landing-nav">
        <Link to="/welcome" className="wordmark"><BrandMark />AgentBench</Link>
        <nav aria-label={tr('Page sections')}><a href="#features">{tr('Features')}</a><a href="#privacy">{tr('Privacy')}</a><a href="#setup">{tr('Setup')}</a><a href={repository}>GitHub</a></nav>
        <LanguageSwitch />
        <Link to="/login" className="button button-secondary button-md">{tr('Open workspace')}</Link>
      </header>
      <main>
        <section className="hero">
          <h1>{tr('Your agents are busy. Know what they’re doing.')}</h1>
          <p>{tr('AgentBench records tokens, sessions, cost and benchmark results from your AI coding agents, on your own server. It never sees your prompts or your code.')}</p>
          <div className="hero-actions">
            <a href="/demo" className="button button-primary button-lg">{tr('Try the demo')}<ArrowRight size={18} /></a>
            <a href="#setup" className="button button-secondary button-lg">{tr('Set it up')}</a>
          </div>
          <a href="/demo" className="hero-shot" aria-label={tr('Open the demo')}>
            <picture>
              <source media="(max-width: 680px) and (prefers-color-scheme: dark)" srcSet="/img/phone-dark.webp" width={390} height={780} />
              <source media="(max-width: 680px)" srcSet="/img/phone-light.webp" width={390} height={780} />
              <source media="(prefers-color-scheme: dark)" srcSet="/img/overview-dark.webp" />
              <img src="/img/overview-light.webp" width={1440} height={900} alt={tr('AgentBench overview with token use over time, a month-end forecast and an activity calendar')} fetchPriority="high" />
            </picture>
            <picture className="phone">
              <source media="(prefers-color-scheme: dark)" srcSet="/img/phone-dark.webp" />
              <img src="/img/phone-light.webp" width={390} height={780} alt={tr('The same overview on a phone')} loading="lazy" />
            </picture>
          </a>
        </section>

        <section className="landing-section" id="features">
          <h2>{tr('What you can answer with it')}</h2>
          <dl className="feature-grid">{features.map(([title, body]) => <div key={title}><dt>{tr(title)}</dt><dd>{tr(body)}</dd></div>)}</dl>
        </section>

        <section className="landing-section" id="privacy">
          <h2>{tr('See what is kept, and what is thrown away')}</h2>
          <p className="landing-lead">{tr('Pick an agent. Each field either belongs to the allowlist or never reaches the database. This check runs in your browser, with example values.')}</p>
          <div className="sandbox">
            <div className="tabs" role="tablist" aria-label={tr('Example agent')}>
              {Object.entries(sandboxSamples).map(([key, item]) => <button key={key} type="button" role="tab" aria-selected={sampleKey === key} className={sampleKey === key ? 'tab active' : 'tab'} onClick={() => setSampleKey(key)}>{item.label}</button>)}
            </div>
            <div className="sandbox-grid">
              <ul>
                {Object.entries(sample.payload).map(([key, value]) => {
                  const kept = allowedBoundaryKeys.has(key)
                  return <li key={key} className={kept ? 'keep' : 'drop'}>{kept ? <Check size={16} aria-label={tr('Kept')} /> : <X size={16} aria-label={tr('Dropped')} />}<code>{key}</code><span>{String(value)}</span></li>
                })}
              </ul>
              <div>
                <h3>{tr('What is stored')}</h3>
                <pre>{JSON.stringify(inspected.kept, null, 2)}</pre>
                <p>{tr('Discarded before storage: {fields}', { fields: inspected.dropped.join(', ') })}</p>
              </div>
            </div>
          </div>
        </section>

        <section className="landing-section" id="sources">
          <h2>{tr('Works through official interfaces')}</h2>
          <div className="source-table">
            <table>
              <thead><tr><th scope="col">{tr('Agent')}</th><th scope="col">{tr('How data arrives')}</th><th scope="col">{tr('What to expect')}</th></tr></thead>
              <tbody>{sources.map(([name, how, note]) => <tr key={name}><td>{tr(name)}</td><td data-label={tr('How data arrives')}>{tr(how)}</td><td data-label={tr('What to expect')}>{tr(note)}</td></tr>)}</tbody>
            </table>
          </div>
        </section>

        <section className="landing-section" id="setup">
          <h2>{tr('Running in three steps')}</h2>
          <ol className="setup-steps">{steps.map(([title, code]) => <li key={title}><h3>{tr(title)}</h3><pre>{code}</pre></li>)}</ol>
          <p className="landing-lead">{tr('You need Go, Node.js and PostgreSQL 15 or newer.')} <a href={`${repository}#readme`}>{tr('Read the full guide for systemd, HTTPS and backups')}</a>.</p>
        </section>

        <section className="landing-section" id="questions">
          <h2>{tr('Questions')}</h2>
          <div className="faq">{questions.map(([question, answer]) => <details key={question}><summary>{tr(question)}</summary><p>{tr(answer)}</p></details>)}</div>
        </section>
      </main>
      <footer className="landing-footer">
        <span>AgentBench</span>
        <nav aria-label={tr('More')}><a href="/demo">{tr('Demo')}</a><a href={repository}>{tr('Source code')}</a><a href={`${repository}/blob/main/SECURITY.md`}>{tr('Security policy')}</a><a href={`${repository}/blob/main/docs/api.md`}>{tr('API')}</a></nav>
      </footer>
    </div>
  )
}
