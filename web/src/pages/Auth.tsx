import { useState, type FormEvent } from 'react'
import { Link, Navigate, useLocation, useNavigate } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { ArrowRight } from 'lucide-react'
import { ApiError, api, jsonBody, setCSRFToken } from '../lib/api'
import { useI18n } from '../lib/i18n'
import type { User } from '../lib/types'
import { BrandMark, Button, Field, LoadingState, Notice } from '../components/ui'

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
  const from = (useLocation().state as { from?: string } | null)?.from ?? '/'
  const { t } = useI18n()
  const { data: status, isLoading } = useQuery({ queryKey: ['auth-status'], queryFn: () => api<{ bootstrap_required: boolean }>('/auth/status') })
  if (user) return <Navigate to={from} replace />

  const submit = async (event: FormEvent) => {
    event.preventDefault()
    setBusy(true)
    setError('')
    try {
      const path = status?.bootstrap_required ? '/auth/bootstrap' : '/auth/login'
      const response = await api<AuthResponse>(path, jsonBody(needsCode ? { email, password, code } : { email, password }))
      setCSRFToken(response.csrf_token)
      setUser(response.user)
      navigate(from, { replace: true })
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
      <Link to="/welcome" className="wordmark"><BrandMark />AgentBench</Link>
      <main className="auth-panel">
          <h1>{status?.bootstrap_required ? 'Create your owner account' : 'Welcome back'}</h1>
          <p>{status?.bootstrap_required ? 'This is a new installation. The first account owns it.' : 'Sign in to your workspace.'}</p>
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
      </main>
      <p className="auth-note">No account? <a href="/demo">Try the demo</a> with sample data.</p>
    </div>
  )
}
