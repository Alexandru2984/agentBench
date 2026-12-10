import { useState, type FormEvent } from 'react'
import { Link, Navigate, useNavigate } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { ArrowRight, BarChart3, Check, Database, EyeOff, Gauge, LockKeyhole, ShieldCheck } from 'lucide-react'
import { api, jsonBody, setCSRFToken } from '../lib/api'
import { useI18n } from '../lib/i18n'
import type { User } from '../lib/types'
import { Button, Field, LoadingState, Notice } from '../components/ui'

interface AuthResponse { user: User; csrf_token: string }
export function LoginPage({ user, setUser }: { user: User | null; setUser: (user: User | null) => void }) {
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [recovery, setRecovery] = useState(false)
  const [recoveryMessage, setRecoveryMessage] = useState('')
  const navigate = useNavigate()
  const { t } = useI18n()
  const { data: status, isLoading } = useQuery({ queryKey: ['auth-status'], queryFn: () => api<{ bootstrap_required: boolean }>('/auth/status') })
  if (user) return <Navigate to="/" replace />
  const submit = async (event: FormEvent) => {
    event.preventDefault(); setBusy(true); setError('')
    try {
      const path = status?.bootstrap_required ? '/auth/bootstrap' : '/auth/login'
      const response = await api<AuthResponse>(path, jsonBody({ email, password }))
      setCSRFToken(response.csrf_token); setUser(response.user); navigate('/')
    } catch (cause) { setError(cause instanceof Error ? cause.message : 'Unable to sign in') } finally { setBusy(false) }
  }
  const requestRecovery = async (event: FormEvent) => {
    event.preventDefault(); setRecoveryMessage('')
    try { await api('/auth/password-reset/request', jsonBody({ email })); setRecoveryMessage('If the account exists and recovery email is configured, reset instructions will be sent.') } catch (cause) { setRecoveryMessage(cause instanceof Error ? cause.message : 'Recovery request failed') }
  }
  return <div className="auth-page"><div className="auth-brand"><Link to="/welcome"><div className="brand-mark"><span /><span /><span /></div>Agent<span>Bench</span></Link><Link to="/welcome" className="auth-back">Product overview <ArrowRight size={14} /></Link></div><main className="auth-main"><div className="auth-panel"><div className="auth-icon"><LockKeyhole size={22} /></div><div className="eyebrow">PRIVATE WORKSPACE</div><h1>{status?.bootstrap_required ? 'Create your owner account' : 'Welcome back'}</h1><p>{status?.bootstrap_required ? 'Initialize this AgentBench installation. Public registration is disabled.' : 'Sign in to your AI engineering observability workspace.'}</p>{isLoading ? <LoadingState /> : <form onSubmit={submit}><Field label="Email address"><input autoComplete="email" type="email" required autoFocus value={email} onChange={(e) => setEmail(e.target.value)} placeholder="you@example.com" /></Field><Field label="Password" hint={status?.bootstrap_required ? 'At least 12 characters. Use a unique password.' : undefined}><input autoComplete={status?.bootstrap_required ? 'new-password' : 'current-password'} minLength={status?.bootstrap_required ? 12 : undefined} type="password" required value={password} onChange={(e) => setPassword(e.target.value)} /></Field>{error && <div className="form-error" role="alert">{error}</div>}<Button className="w-full" disabled={busy} type="submit">{busy ? 'Please wait…' : status?.bootstrap_required ? 'Create owner account' : t('signIn')}<ArrowRight size={16} /></Button></form>}<button type="button" className="recovery-link" onClick={() => setRecovery(!recovery)}>{recovery ? 'Back to sign in' : 'Forgot password?'}</button>{recovery && <form onSubmit={requestRecovery} className="recovery-form"><Field label="Recovery email"><input type="email" required value={email} onChange={(event) => setEmail(event.target.value)} /></Field><Button type="submit" variant="secondary" className="w-full">Request reset link</Button></form>}{recoveryMessage && <Notice>{recoveryMessage}</Notice>}<div className="auth-security"><ShieldCheck size={15} />HttpOnly session · CSRF protected · no public registration</div></div></main><footer className="auth-footer">Self-hosted. Your telemetry stays in your PostgreSQL database.</footer></div>
}

const capabilities = [
  { icon: BarChart3, title: 'Token analytics with context', body: 'Understand input, output, cache and reasoning usage by model, harness, project and host — with source precedence that prevents double counting.' },
  { icon: Gauge, title: 'Sessions, timing and resources', body: 'Explore session metadata, observed request latency, tool activity and conservative host-level resource measurements.' },
  { icon: Database, title: 'Subscriptions and real value', body: 'Track fixed plans and manual quota snapshots. Apply effective-dated API prices to observed usage without calling estimates actual spend.' },
  { icon: ShieldCheck, title: 'Privacy at the boundary', body: 'Allowlisted metadata only. No prompts, responses, source code, reasoning text, command arguments or provider credentials.' },
]
export function LandingPage() {
  return <div className="landing"><header className="landing-nav"><Link to="/welcome" className="landing-logo"><div className="brand-mark"><span /><span /><span /></div>Agent<span>Bench</span></Link><nav><a href="#capabilities">Capabilities</a><a href="#integrations">Integrations</a><a href="#privacy">Privacy</a></nav><Link to="/login" className="button button-primary button-md">Open workspace <ArrowRight size={15} /></Link></header><main><section className="hero"><div className="hero-copy"><div className="hero-kicker"><span />SELF-HOSTED AI AGENT OBSERVABILITY</div><h1>Your agents are busy.<br /><em>Know what they’re doing.</em></h1><p>One precise view of token usage, sessions, local resources, engineering outcomes and subscription value across your AI coding tools.</p><div className="hero-actions"><Link to="/login" className="button button-primary button-md">Open your dashboard <ArrowRight size={16} /></Link><a href="#capabilities" className="button button-secondary button-md">Explore capabilities</a></div><div className="hero-proof"><span><Check size={14} />PostgreSQL backed</span><span><Check size={14} />Privacy-first</span><span><Check size={14} />No fake metrics</span></div></div><div className="hero-visual" aria-label="AgentBench architecture illustration"><div className="visual-top"><span>AGENT WORKFLOW</span><span className="visual-live"><i />OBSERVED</span></div><div className="flow-node"><div><Code2Icon /><span>OpenCode<small>Harness</small></span></div><b>Metadata</b></div><div className="flow-line"><i /><i /><i /></div><div className="flow-node secondary"><div><Gauge size={18} /><span>AgentBench<small>Normalize · deduplicate · analyze</small></span></div><b>PostgreSQL</b></div><div className="visual-metrics"><div><span>Tokens</span><div className="mini-bars">{[40, 64, 52, 78, 66, 90, 72].map((height, i) => <i key={i} style={{ height: `${height}%` }} />)}</div><small>Input · output · cache</small></div><div><span>Coverage</span><strong>Source aware</strong><small>Measured ≠ estimated</small></div></div><div className="visual-footer"><EyeOff size={14} />Prompts and responses never leave your agents</div></div></section><section className="landing-section" id="capabilities"><div className="section-heading"><div className="eyebrow">ENGINEERING VISIBILITY</div><h2>Built for decisions, not vanity metrics.</h2><p>AgentBench connects the operational and financial sides of AI-assisted development without pretending that token volume equals productivity.</p></div><div className="capability-grid">{capabilities.map(({ icon: Icon, title, body }) => <article key={title}><Icon size={21} /><h3>{title}</h3><p>{body}</p></article>)}</div></section><section className="integration-strip" id="integrations"><div><div className="eyebrow">SUPPORTED MECHANISMS</div><h2>Official interfaces. Honest coverage.</h2><p>OpenCode historical stats and session metadata today. Opt-in OpenTelemetry for Claude Code and Gemini CLI. Explicit structured imports for other tools.</p></div><div className="integration-list"><span>OpenCode <b>Implemented</b></span><span>Claude Code <b>OTLP · opt-in</b></span><span>Gemini CLI <b>OTLP · opt-in</b></span><span>Codex CLI <b>Manual import</b></span></div></section><section className="privacy-section" id="privacy"><ShieldCheck size={28} /><div><h2>Your work is not our training data.</h2><p>AgentBench is telemetry infrastructure, not a conversation browser and not a generative AI service. Data remains in your dedicated PostgreSQL database under your retention controls.</p></div><Link to="/login">Enter private workspace <ArrowRight size={15} /></Link></section></main><footer className="landing-footer"><span>AgentBench</span><span>Self-hosted · resource-conscious · provider-terms aware</span></footer></div>
}
function Code2Icon() { return <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><path d="m8 9-4 3 4 3m8-6 4 3-4 3m-2-9-4 12" /></svg> }

export function CollectionNotice() { return <Notice>Real telemetry only. Synthetic fixtures are confined to automated tests and are never inserted into production dashboards.</Notice> }
