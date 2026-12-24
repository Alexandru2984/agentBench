import { useMemo, useState, type FormEvent } from 'react'
import { Link, Navigate, useNavigate } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { ArrowRight, BarChart3, Check, EyeOff, FlaskConical, Gauge, LockKeyhole, ShieldAlert, ShieldCheck, X } from 'lucide-react'
import { ApiError, api, jsonBody, setCSRFToken } from '../lib/api'
import { useI18n } from '../lib/i18n'
import type { User } from '../lib/types'
import { Button, Field, LoadingState, Notice } from '../components/ui'

interface AuthResponse {
  user: User
  csrf_token: string
}

export function LoginPage({ user, setUser }: { user: User | null; setUser: (user: User | null) => void }) {
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [needsCode, setNeedsCode] = useState(false)
  const [code, setCode] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [recovery, setRecovery] = useState(false)
  const [recoveryMessage, setRecoveryMessage] = useState('')
  const navigate = useNavigate()
  const { t } = useI18n()
  const { data: status, isLoading } = useQuery({ queryKey: ['auth-status'], queryFn: () => api<{ bootstrap_required: boolean }>('/auth/status') })
  if (user) return <Navigate to="/" replace />

  const submit = async (event: FormEvent) => {
    event.preventDefault()
    setBusy(true)
    setError('')
    try {
      const path = status?.bootstrap_required ? '/auth/bootstrap' : '/auth/login'
      const response = await api<AuthResponse>(path, jsonBody(needsCode ? { email, password, code } : { email, password }))
      setCSRFToken(response.csrf_token)
      setUser(response.user)
      navigate('/')
    } catch (cause) {
      if (cause instanceof ApiError && cause.code === 'two_factor_required' && !needsCode) {
        setNeedsCode(true)
        return
      }
      setCode('')
      setError(cause instanceof Error ? cause.message : 'Unable to sign in')
    } finally {
      setBusy(false)
    }
  }

  const requestRecovery = async (event: FormEvent) => {
    event.preventDefault()
    setRecoveryMessage('')
    try {
      await api('/auth/password-reset/request', jsonBody({ email }))
      setRecoveryMessage('If the account exists and recovery email is configured, reset instructions will be sent.')
    } catch (cause) {
      setRecoveryMessage(cause instanceof Error ? cause.message : 'Recovery request failed')
    }
  }

  return (
    <div className="auth-page">
      <div className="auth-brand">
        <Link to="/welcome"><div className="brand-mark"><span /><span /><span /></div>Agent<span>Bench</span></Link>
        <Link to="/welcome" className="auth-back">Product overview <ArrowRight size={14} /></Link>
      </div>
      <main className="auth-main">
        <div className="auth-panel">
          <div className="auth-icon"><LockKeyhole size={22} /></div>
          <div className="eyebrow">PRIVATE WORKSPACE</div>
          <h1>{status?.bootstrap_required ? 'Create your owner account' : 'Welcome back'}</h1>
          <p>{status?.bootstrap_required ? 'Initialize this AgentBench installation. Public registration is disabled.' : 'Sign in to your AI engineering observability workspace.'}</p>
          {isLoading ? (
            <LoadingState />
          ) : (
            <form onSubmit={submit}>
              <Field label="Email address">
                <input autoComplete="email" type="email" required autoFocus value={email} onChange={(e) => setEmail(e.target.value)} placeholder="you@example.com" />
              </Field>
              <Field label="Password" hint={status?.bootstrap_required ? 'At least 12 characters. Use a unique password.' : undefined}>
                <input autoComplete={status?.bootstrap_required ? 'new-password' : 'current-password'} minLength={status?.bootstrap_required ? 12 : undefined} type="password" required value={password} onChange={(e) => setPassword(e.target.value)} />
              </Field>
              {needsCode && (
                <Field label="Two-factor code" hint="From your authenticator app, or one of your recovery codes.">
                  <input autoComplete="one-time-code" required autoFocus value={code} onChange={(e) => setCode(e.target.value)} />
                </Field>
              )}
              {error && <div className="form-error" role="alert">{error}</div>}
              <Button className="w-full" disabled={busy} type="submit">
                {busy ? 'Please wait…' : status?.bootstrap_required ? 'Create owner account' : t('signIn')}
                <ArrowRight size={16} />
              </Button>
            </form>
          )}
          <button type="button" className="recovery-link" onClick={() => setRecovery(!recovery)}>{recovery ? 'Back to sign in' : 'Forgot password?'}</button>
          {recovery && (
            <form onSubmit={requestRecovery} className="recovery-form">
              <Field label="Recovery email"><input type="email" required value={email} onChange={(event) => setEmail(event.target.value)} /></Field>
              <Button type="submit" variant="secondary" className="w-full">Request reset link</Button>
            </form>
          )}
          {recoveryMessage && <Notice>{recoveryMessage}</Notice>}
          <div className="auth-security"><ShieldCheck size={15} />HttpOnly session · CSRF protected · no public registration</div>
        </div>
      </main>
      <footer className="auth-footer">Self-hosted. Your telemetry stays in your PostgreSQL database.</footer>
    </div>
  )
}

const capabilities = [
  { icon: BarChart3, title: 'Token analytics & heatmaps', body: 'Track input, output, cache and reasoning tokens with 91-day calendars, 7×24 hourly punchcards, period-over-period deltas and source precedence.' },
  { icon: Gauge, title: 'Sessions, latency & resources', body: 'Inspect request p50/p95/p99 latency, tool & error categories, side-by-side session comparisons and Linux procfs/block I/O metrics.' },
  { icon: ShieldAlert, title: 'Budget guardrails & value', body: 'Configure daily/monthly token, cost and error thresholds with automatic alerts, fixed subscription tracking and what-if API rate simulations.' },
  { icon: FlaskConical, title: 'Reproducible benchmarks', body: 'Versioned task definitions, head-to-head model comparison matrices and bounded JUnit/LCOV/SARIF quality trends — never arbitrary shell execution.' },
]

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
  const [sampleKey, setSampleKey] = useState<string>('opencode')
  const sample = sandboxSamples[sampleKey] ?? sandboxSamples.opencode!
  const inspected = useMemo(() => inspectPrivacyBoundary(sample.payload), [sample])

  return (
    <div className="landing">
      <header className="landing-nav">
        <Link to="/welcome" className="landing-logo"><div className="brand-mark"><span /><span /><span /></div>Agent<span>Bench</span></Link>
        <nav>
          <a href="#capabilities">Capabilities</a>
          <a href="#sandbox">Privacy boundary</a>
          <a href="#integrations">Integrations</a>
          <a href="#privacy">Security</a>
        </nav>
        <Link to="/login" className="button button-primary button-md">Open workspace <ArrowRight size={15} /></Link>
      </header>
      <main>
        <section className="hero">
          <div className="hero-copy">
            <div className="hero-kicker"><span />SELF-HOSTED AI AGENT OBSERVABILITY</div>
            <h1>Your agents are busy.<br /><em>Know what they’re doing.</em></h1>
            <p>One precise view of token usage, sessions, local resources, budget guardrails, engineering outcomes and subscription value across your AI coding tools.</p>
            <div className="hero-actions">
              <Link to="/login" className="button button-primary button-md">Open your dashboard <ArrowRight size={16} /></Link>
              <a href="#sandbox" className="button button-secondary button-md">Inspect privacy boundary</a>
            </div>
            <div className="hero-proof">
              <span><Check size={14} />PostgreSQL backed</span>
              <span><Check size={14} />Privacy-first</span>
              <span><Check size={14} />No fake metrics</span>
              <span><Check size={14} />Argon2id + CSRF</span>
            </div>
          </div>
          <div className="hero-visual" aria-label="AgentBench architecture illustration">
            <div className="visual-top"><span>AGENT WORKFLOW</span><span className="visual-live"><i />OBSERVED</span></div>
            <div className="flow-node"><div><Code2Icon /><span>OpenCode · Claude · Gemini · Codex<small>Official CLI, OTLP &amp; JSONL adapters</small></span></div><b>Allowlist</b></div>
            <div className="flow-line"><i /><i /><i /></div>
            <div className="flow-node secondary"><div><Gauge size={18} /><span>AgentBench<small>Normalize · deduplicate · guardrail · analyze</small></span></div><b>PostgreSQL</b></div>
            <div className="visual-metrics">
              <div>
                <span>Tokens &amp; heatmaps</span>
                <div className="mini-bars">{[40, 64, 52, 78, 66, 90, 72].map((height, i) => <i key={i} style={{ height: `${height}%` }} />)}</div>
                <small>Input · output · cache · 7×24</small>
              </div>
              <div>
                <span>Coverage</span>
                <strong>Source aware</strong>
                <small>Measured ≠ estimated</small>
              </div>
            </div>
            <div className="visual-footer"><EyeOff size={14} />Prompts and responses never leave your agents</div>
          </div>
        </section>

        <section className="landing-section" id="capabilities">
          <div className="section-heading">
            <div className="eyebrow">ENGINEERING VISIBILITY</div>
            <h2>Built for decisions, not vanity metrics.</h2>
            <p>AgentBench connects the operational and financial sides of AI-assisted development without pretending that token volume equals productivity.</p>
          </div>
          <div className="capability-grid">
            {capabilities.map(({ icon: Icon, title, body }) => (
              <article key={title}><Icon size={21} /><h3>{title}</h3><p>{body}</p></article>
            ))}
          </div>
        </section>

        <section className="landing-section" id="sandbox">
          <div className="section-heading">
            <div className="eyebrow">INTERACTIVE PRIVACY BOUNDARY</div>
            <h2>Verify what enters PostgreSQL — and what gets dropped.</h2>
            <p>Switch between agent adapters to inspect how AgentBench enforces strict allowlists at the ingestion boundary. Runs 100% locally in your browser.</p>
          </div>
          <div className="sandbox-shell">
            <div className="sandbox-tabs" role="tablist" aria-label="Adapter boundary examples">
              {Object.entries(sandboxSamples).map(([key, item]) => (
                <button
                  key={key}
                  type="button"
                  role="tab"
                  aria-selected={sampleKey === key}
                  className={sampleKey === key ? 'sandbox-tab active' : 'sandbox-tab'}
                  onClick={() => setSampleKey(key)}
                >
                  <strong>{item.label}</strong>
                  <span>{item.badge}</span>
                </button>
              ))}
            </div>
            <div className="sandbox-grid">
              <div className="sandbox-pane">
                <div className="sandbox-pane-head"><span>Incoming raw event fields</span><small>Simulated input</small></div>
                <div className="sandbox-field-list">
                  {Object.entries(sample.payload).map(([k, v]) => {
                    const allowed = allowedBoundaryKeys.has(k)
                    return (
                      <div key={k} className={allowed ? 'sandbox-row keep' : 'sandbox-row drop'}>
                        <span className="sandbox-status">{allowed ? <Check size={12} /> : <X size={12} />}</span>
                        <code>{k}</code>
                        <span className="sandbox-val">{String(v)}</span>
                        <em>{allowed ? 'Kept' : 'Rejected'}</em>
                      </div>
                    )
                  })}
                </div>
              </div>
              <div className="sandbox-pane">
                <div className="sandbox-pane-head"><span>Persisted canonical metadata</span><small>{inspected.dropped.length} sensitive keys blocked</small></div>
                <pre>{JSON.stringify(inspected.kept, null, 2)}</pre>
                <div className="sandbox-dropped">
                  <EyeOff size={13} />
                  <span>Discarded before storage: {inspected.dropped.join(', ')}</span>
                </div>
              </div>
            </div>
          </div>
        </section>

        <section className="integration-strip" id="integrations">
          <div>
            <div className="eyebrow">SUPPORTED MECHANISMS</div>
            <h2>Official interfaces. Honest coverage.</h2>
            <p>OpenCode historical stats and session metadata today. Opt-in OpenTelemetry for Claude Code and Gemini CLI. Explicit structured imports for Codex and custom harnesses.</p>
          </div>
          <div className="integration-list">
            <span>OpenCode <b>Implemented</b></span>
            <span>Claude Code <b>OTLP · opt-in</b></span>
            <span>Gemini CLI <b>OTLP · opt-in</b></span>
            <span>Codex CLI <b>Manual import</b></span>
            <span>Host Linux procfs <b>Bounded collector</b></span>
          </div>
        </section>

        <section className="privacy-section" id="privacy">
          <ShieldCheck size={28} />
          <div>
            <h2>Your work is not our training data.</h2>
            <p>AgentBench is telemetry infrastructure, not a conversation browser and not a generative AI service. Data remains in your dedicated PostgreSQL database under your retention controls.</p>
          </div>
          <Link to="/login">Enter private workspace <ArrowRight size={15} /></Link>
        </section>
      </main>
      <footer className="landing-footer">
        <span>AgentBench</span>
        <span>Self-hosted · resource-conscious · provider-terms aware</span>
      </footer>
    </div>
  )
}

function Code2Icon() {
  return <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><path d="m8 9-4 3 4 3m8-6 4 3-4 3m-2-9-4 12" /></svg>
}

export function CollectionNotice() {
  return <Notice>Real telemetry only. Synthetic fixtures are confined to automated tests and are never inserted into production dashboards.</Notice>
}
