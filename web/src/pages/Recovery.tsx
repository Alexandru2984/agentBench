import { useEffect, useState, type FormEvent } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import { api, jsonBody } from '../lib/api'
import { Button, Field, Notice } from '../components/ui'

export function ResetPasswordPage() {
  const [params] = useSearchParams()
  const navigate = useNavigate()
  // The token travels in the fragment, which browsers never send to servers or logs.
  const [token] = useState(() => new URLSearchParams(window.location.hash.slice(1)).get('token') ?? params.get('token') ?? '')
  const [message, setMessage] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    if (params.get('token') || window.location.hash) {
      window.history.replaceState({}, '', '/reset-password')
    }
  }, [params])

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    const form = new FormData(event.currentTarget)
    if (form.get('new_password') !== form.get('confirm_password')) {
      setMessage('Passwords do not match.')
      return
    }
    setBusy(true)
    setMessage('')
    try {
      await api('/auth/password-reset/confirm', jsonBody({ token, new_password: form.get('new_password') }))
      navigate('/login')
    } catch (cause) {
      setMessage(cause instanceof Error ? cause.message : 'Reset failed')
      setBusy(false)
    }
  }

  return (
    <div className="auth-page">
      <main className="auth-main">
        <div className="auth-panel">
          <div className="eyebrow">ACCOUNT RECOVERY</div>
          <h1>Choose a new password</h1>
          <p>The one-time reset token is valid for 30 minutes. All existing sessions will be revoked.</p>
          {!token ? (
            <Notice>The reset token is missing. Request a new link from the sign-in page.</Notice>
          ) : (
            <form className="form-grid" onSubmit={submit}>
              <Field label="New password">
                <input name="new_password" type="password" minLength={12} required autoComplete="new-password" />
              </Field>
              <Field label="Confirm new password">
                <input name="confirm_password" type="password" minLength={12} required autoComplete="new-password" />
              </Field>
              {message && <div className="form-error" role="alert">{message}</div>}
              <Button type="submit" disabled={busy}>{busy ? 'Resetting…' : 'Reset password'}</Button>
            </form>
          )}
          <Link to="/login" className="text-link">Back to sign in</Link>
        </div>
      </main>
    </div>
  )
}
