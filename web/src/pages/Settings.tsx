import { useState, type FormEvent } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Bell, CheckCheck, KeyRound, Laptop, LogOut, Plus, Save, ShieldAlert, Trash2, UserCog } from 'lucide-react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { api, deleteRequest, jsonBody, patchBody, setCSRFToken } from '../lib/api'
import { formatDate, setDisplayTimezone, timezoneOptions } from '../lib/format'
import { useI18n } from '../lib/i18n'
import { useApp } from '../components/Layout'
import { SharesCard } from '../components/Shares'
import { SystemStatusCard } from '../components/SystemStatus'
import { TwoFactorCard } from '../components/TwoFactor'
import { WebhooksCard } from '../components/Webhooks'
import { Badge, Button, Card, DataTable, Dialog, Field, MetricCard, Notice, PageHeader, Tabs } from '../components/ui'
import type { AuthSessionInfo, User } from '../lib/types'

interface Settings {
  retention_resource_days: number
  retention_event_days: number
  retention_aggregate_days: number
  anonymize_projects: boolean
  email_enabled: boolean
  locale: 'en' | 'ro'
  timezone: string
  email_configured: boolean
  registration_enabled: boolean
}

interface Notification {
  id: string
  severity: string
  title: string
  message: string
  read_at: string | null
  created_at: string
}

function summarizeUA(ua: string): string {
  if (!ua) return 'API / CLI client'
  const browser = ua.includes('Edg/') ? 'Edge' : ua.includes('Firefox/') ? 'Firefox' : ua.includes('Chrome/') ? 'Chrome' : ua.includes('Safari/') ? 'Safari' : 'Browser'
  const os = ua.includes('Android') ? 'Android' : ua.includes('iPhone') || ua.includes('iPad') ? 'iOS' : ua.includes('Mac OS') ? 'macOS' : ua.includes('Windows') ? 'Windows' : ua.includes('Linux') ? 'Linux' : 'Unknown OS'
  return `${browser} · ${os}`
}

export function SettingsPage() {
  const client = useQueryClient()
  const { user, setUser } = useApp()
  const { setLocale } = useI18n()
  const navigate = useNavigate()
  const [params, setParams] = useSearchParams()
  const tab = params.get('tab') ?? 'preferences'
  const setTab = (value: string) => setParams({ tab: value }, { replace: true })
  const [deleteOpen, setDeleteOpen] = useState(false)
  const [deleteScope, setDeleteScope] = useState('project')
  const [deleteError, setDeleteError] = useState('')
  const [message, setMessage] = useState('')

  const { data } = useQuery({ queryKey: ['settings'], queryFn: () => api<Settings>('/settings') })
  const { data: notifications } = useQuery({ queryKey: ['notifications'], queryFn: () => api<{ items: Notification[] }>('/notifications') })
  const { data: security } = useQuery({ queryKey: ['security-events'], queryFn: () => api<{ items: { event_type: string; detail: string; created_at: string }[] }>('/auth/security-events') })
  const { data: authSessions } = useQuery({ queryKey: ['auth-sessions'], queryFn: () => api<{ items: AuthSessionInfo[]; privacy_note: string }>('/auth/sessions') })

  const save = useMutation({
    mutationFn: (body: Partial<Settings> & Pick<Settings, 'locale' | 'timezone'>) => api('/settings', patchBody(body)),
    onSuccess: (_, body) => {
      setLocale(body.locale)
      setDisplayTimezone(body.timezone)
      setUser({ ...user, locale: body.locale, timezone: body.timezone })
      setMessage('Settings saved.')
      void client.invalidateQueries()
    },
    onError: (error) => setMessage(error.message),
  })
  const retention = useMutation({
    mutationFn: () => api<{ events_deleted: number; resource_deleted: number; aggregates_deleted: number }>('/retention/run', jsonBody({})),
    onSuccess: (result) => setMessage(`Retention completed: ${result.events_deleted} events rolled up, ${result.resource_deleted} resource samples and ${result.aggregates_deleted} daily aggregates removed.`),
    onError: (error) => setMessage(error.message),
  })
  const password = useMutation({
    mutationFn: (body: unknown) => api('/auth/password', jsonBody(body)),
    onSuccess: () => { setCSRFToken(''); setUser(null); navigate('/login') },
    onError: (error) => setMessage(error.message),
  })
  const read = useMutation({
    mutationFn: (id: string) => api(`/notifications/${id}/read`, jsonBody({})),
    onSuccess: () => void client.invalidateQueries({ queryKey: ['notifications'] }),
  })
  const readAll = useMutation({
    mutationFn: () => api('/notifications/read-all', jsonBody({})),
    onSuccess: () => void client.invalidateQueries({ queryKey: ['notifications'] }),
  })
  const revokeSession = useMutation({
    mutationFn: (id: string) => api(`/auth/sessions/${id}`, deleteRequest),
    onSuccess: () => { setMessage('Session revoked.'); void client.invalidateQueries({ queryKey: ['auth-sessions'] }); void client.invalidateQueries({ queryKey: ['security-events'] }) },
  })
  const revokeOthers = useMutation({
    mutationFn: () => api<{ revoked: number }>('/auth/sessions/revoke-others', jsonBody({})),
    onSuccess: (res) => { setMessage(`Revoked ${res.revoked} other active session(s).`); void client.invalidateQueries({ queryKey: ['auth-sessions'] }); void client.invalidateQueries({ queryKey: ['security-events'] }) },
  })
  const deletion = useMutation({
    mutationFn: (body: unknown) => api<{ account_deleted?: boolean }>('/data', { method: 'DELETE', body: JSON.stringify(body) }),
    onSuccess: (result) => {
      closeDelete()
      if (result.account_deleted) {
        setUser(null)
        navigate('/welcome')
      } else {
        setMessage('The selected data was deleted.')
        void client.invalidateQueries()
      }
    },
    onError: (error) => setDeleteError(error.message),
  })

  const submitSettings = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    const raw = Object.fromEntries(new FormData(event.currentTarget).entries())
    save.mutate({
      locale: raw.locale === 'ro' ? 'ro' : 'en',
      timezone: String(raw.timezone),
      retention_resource_days: Number(raw.retention_resource_days),
      retention_event_days: Number(raw.retention_event_days),
      retention_aggregate_days: Number(raw.retention_aggregate_days),
      anonymize_projects: raw.anonymize_projects === 'on',
      email_enabled: raw.email_enabled === 'on',
    })
  }

  const submitPassword = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    const raw = Object.fromEntries(new FormData(event.currentTarget).entries())
    if (raw.new_password !== raw.confirm_password) {
      setMessage('New passwords do not match.')
      return
    }
    password.mutate({ current_password: raw.current_password, new_password: raw.new_password })
  }

  const closeDelete = () => {
    setDeleteOpen(false)
    setDeleteError('')
    setDeleteScope('project')
  }

  const submitDelete = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    const raw = Object.fromEntries(new FormData(event.currentTarget).entries())
    deletion.mutate(raw)
  }

  const otherSessionsCount = (authSessions?.items ?? []).filter((s) => !s.current).length

  return (
    <>
      <PageHeader
        eyebrow="YOUR WORKSPACE"
        title="Settings & privacy"
        description="Control locale, retention, active sessions, security and deletion. Defaults favor privacy and bounded storage."
      />
      <Tabs
        label="Settings section"
        value={tab}
        onChange={setTab}
        items={[
          { value: 'preferences', label: 'Preferences' },
          { value: 'security', label: 'Security' },
          { value: 'sessions', label: `Active sessions (${authSessions?.items.length ?? 0})` },
          { value: 'notifications', label: 'Notifications' },
          { value: 'sharing', label: 'Sharing' },
          { value: 'privacy', label: 'Retention & deletion' },
        ]}
      />
      {message && <Notice>{message}</Notice>}

      {tab === 'preferences' && (
        <Card title="Workspace preferences">
          {data && (
            <form className="form-grid settings-form" onSubmit={submitSettings}>
              <div className="form-row">
                <Field label="Language">
                  <select name="locale" defaultValue={data.locale}>
                    <option value="en">English</option>
                    <option value="ro">Română</option>
                  </select>
                </Field>
                <Field label="Timezone">
                  <select name="timezone" defaultValue={data.timezone}>
                    {timezoneOptions(data.timezone).map((zone) => <option key={zone} value={zone}>{zone}</option>)}
                  </select>
                </Field>
              </div>
              <div className="form-row three">
                <Field label="Resource samples (days)"><input name="retention_resource_days" type="number" min="1" max="365" defaultValue={data.retention_resource_days} /></Field>
                <Field label="Detailed events (days)"><input name="retention_event_days" type="number" min="1" max="3650" defaultValue={data.retention_event_days} /></Field>
                <Field label="Daily aggregates (days)"><input name="retention_aggregate_days" type="number" min="30" max="3650" defaultValue={data.retention_aggregate_days} /></Field>
              </div>
              <label className="check-field"><input type="checkbox" name="anonymize_projects" defaultChecked={data.anonymize_projects} />Anonymize new project names by default</label>
              <label className="check-field"><input type="checkbox" name="email_enabled" defaultChecked={data.email_enabled} disabled={!data.email_configured} />Email alerts via Resend {data.email_configured ? '' : '(dedicated credential not configured)'}</label>
              <Button type="submit" disabled={save.isPending}><Save size={15} />Save preferences</Button>
            </form>
          )}
        </Card>
      )}

      {tab === 'security' && (
        <div className="dashboard-grid">
          <Card title={<span><KeyRound size={16} />Change password</span>}>
            <form className="form-grid" onSubmit={submitPassword}>
              <Field label="Current password"><input name="current_password" type="password" autoComplete="current-password" required /></Field>
              <Field label="New password" hint="At least 12 characters. All existing sessions are revoked."><input name="new_password" type="password" autoComplete="new-password" minLength={12} required /></Field>
              <Field label="Confirm new password"><input name="confirm_password" type="password" autoComplete="new-password" minLength={12} required /></Field>
              <Button type="submit">Change password & sign out</Button>
            </form>
          </Card>
          <TwoFactorCard />
          <Card className="span-2" title="Security event history">
            <DataTable caption="Security events" headers={['Event', 'Detail', 'Time']}>
              {security?.items.map((item, index) => (
                <tr key={index}>
                  <td data-label="Event">{item.event_type.replaceAll('_', ' ')}</td>
                  <td data-label="Detail">{item.detail || '—'}</td>
                  <td data-label="Time">{formatDate(item.created_at)}</td>
                </tr>
              ))}
            </DataTable>
          </Card>
        </div>
      )}

      {tab === 'sessions' && (
        <Card
          title={<span><Laptop size={16} />Active authenticated sessions</span>}
          action={
            otherSessionsCount > 0 && (
              <Button size="sm" variant="secondary" onClick={() => revokeOthers.mutate()} disabled={revokeOthers.isPending}>
                <LogOut size={14} />Sign out all other sessions ({otherSessionsCount})
              </Button>
            )
          }
        >
          <DataTable caption="Active sessions" headers={['Device / client', 'Network prefix', 'Created', 'Last active', 'Expires', 'Actions']}>
            {authSessions?.items.map((s) => (
              <tr key={s.id}>
                <td data-label="Device / client" className="table-primary">
                  {summarizeUA(s.user_agent)}
                  {s.current && <> <Badge tone="good">Current</Badge></>}
                </td>
                <td data-label="Network prefix" className="mono-cell">{s.ip_prefix || '—'}</td>
                <td data-label="Created">{formatDate(s.created_at)}</td>
                <td data-label="Last active">{formatDate(s.last_seen_at)}</td>
                <td data-label="Expires">{formatDate(s.expires_at)}</td>
                <td data-label="Actions">
                  {!s.current && (
                    <Button size="sm" variant="ghost" onClick={() => revokeSession.mutate(s.id)}>Revoke</Button>
                  )}
                </td>
              </tr>
            ))}
          </DataTable>
          {authSessions?.privacy_note && <Notice>{authSessions.privacy_note}</Notice>}
        </Card>
      )}

      {tab === 'sharing' && <SharesCard />}
      {tab === 'notifications' && <WebhooksCard />}
      {tab === 'notifications' && (
        <Card
          title={<span><Bell size={16} />Notification history</span>}
          action={
            notifications?.items.some((n) => !n.read_at) && (
              <Button size="sm" variant="secondary" onClick={() => readAll.mutate()}>
                <CheckCheck size={14} />Mark all read
              </Button>
            )
          }
        >
          {!notifications?.items.length ? (
            <div className="empty-inline">No notifications. Renewal, budget and collector alerts appear here when observed.</div>
          ) : (
            <DataTable caption="Notifications" headers={['Severity', 'Message', 'Created', 'Read', 'Actions']}>
              {notifications.items.map((item) => (
                <tr key={item.id}>
                  <td data-label="Severity"><Badge tone={item.severity === 'critical' ? 'bad' : item.severity === 'warning' ? 'warn' : 'info'}>{item.severity}</Badge></td>
                  <td data-label="Message"><strong>{item.title}</strong><small>{item.message}</small></td>
                  <td data-label="Created">{formatDate(item.created_at)}</td>
                  <td data-label="Read">{item.read_at ? formatDate(item.read_at) : 'Unread'}</td>
                  <td data-label="Actions">{!item.read_at && <Button size="sm" variant="ghost" onClick={() => read.mutate(item.id)}>Mark read</Button>}</td>
                </tr>
              ))}
            </DataTable>
          )}
        </Card>
      )}

      {tab === 'privacy' && (
        <div className="dashboard-grid">
          <Card title="Retention">
            <p className="section-description">Detailed eligible events are rolled into daily aggregates before expiration. This runs automatically every hour for whole expired days, and affects only AgentBench-owned rows.</p>
            <Button onClick={() => retention.mutate()} disabled={retention.isPending}>Run retention now</Button>
            <Notice>Original agent session files are never deleted or modified. Previously created backups retain deleted telemetry until their separate expiration.</Notice>
          </Card>
          <Card title={<span><ShieldAlert size={16} />Delete data</span>}>
            <p className="section-description">{user.role === 'owner' ? 'Delete a project, host, integration or all workspace data. The owner account itself is kept.' : 'Delete a project, host, integration or your entire account.'} This action requires explicit confirmation.</p>
            <Button variant="danger" onClick={() => setDeleteOpen(true)}><Trash2 size={15} />Delete scoped data</Button>
          </Card>
        </div>
      )}

      <Dialog open={deleteOpen} onClose={closeDelete} title="Confirm permanent deletion">
        <form className="form-grid" onSubmit={submitDelete}>
          <Field label="Scope">
            <select name="scope" value={deleteScope} onChange={(event) => { setDeleteScope(event.target.value); setDeleteError('') }}>
              <option value="project">Project and associations</option>
              <option value="host">Host and its telemetry</option>
              <option value="integration">Integration source and sessions</option>
              <option value="all">{user.role === 'owner' ? 'All workspace data (keeps the owner account)' : 'Entire account and all owned data'}</option>
            </select>
          </Field>
          {deleteScope === 'all' ? (
            <Field label="Current password">
              <input name="password" type="password" autoComplete="current-password" required />
            </Field>
          ) : (
            <Field label={deleteScope === 'integration' ? 'Integration source ID' : `${deleteScope === 'host' ? 'Host' : 'Project'} UUID`}>
              <input name="id" required />
            </Field>
          )}
          <Field label="Type DELETE to confirm">
            <input name="confirmation" required pattern="DELETE" autoComplete="off" />
          </Field>
          {deleteError && <div className="form-error" role="alert">{deleteError}</div>}
          <div className="dialog-actions">
            <Button type="button" variant="secondary" onClick={closeDelete}>Cancel</Button>
            <Button type="submit" variant="danger" disabled={deletion.isPending}>Permanently delete</Button>
          </div>
        </form>
      </Dialog>
    </>
  )
}

interface AdminUser extends User {
  active: boolean
  two_factor: boolean
  created_at: string
}

export function AdminPage() {
  const client = useQueryClient()
  const { user: current } = useApp()
  const [createOpen, setCreateOpen] = useState(false)
  const [formError, setFormError] = useState('')
  const { data } = useQuery({ queryKey: ['admin-users'], queryFn: () => api<{ items: AdminUser[] }>('/admin/users') })
  const update = useMutation({
    mutationFn: ({ id, role, active }: { id: string; role: string; active: boolean }) => api(`/admin/users/${id}`, patchBody({ role, active })),
    onSuccess: () => void client.invalidateQueries({ queryKey: ['admin-users'] }),
  })
  const resetTwoFactor = useMutation({
    mutationFn: (id: string) => api(`/admin/users/${id}/reset-2fa`, jsonBody({})),
    onSuccess: () => void client.invalidateQueries({ queryKey: ['admin-users'] }),
  })
  const createUser = useMutation({
    mutationFn: (body: unknown) => api('/admin/users', jsonBody(body)),
    onSuccess: () => { setCreateOpen(false); setFormError(''); void client.invalidateQueries({ queryKey: ['admin-users'] }) },
    onError: (cause) => setFormError(cause instanceof Error ? cause.message : 'Unable to create user'),
  })

  const submitCreate = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    const raw = Object.fromEntries(new FormData(event.currentTarget).entries())
    createUser.mutate({ email: raw.email, password: raw.password, role: raw.role })
  }

  const isOwner = current.role === 'owner'

  return (
    <>
      <PageHeader
        eyebrow="RESTRICTED SYSTEM AREA"
        title="Administration"
        description="Manage account status, roles and private registration posture. No terminal, unrelated services or secret configuration is exposed."
        actions={isOwner ? <Button onClick={() => setCreateOpen(true)}><Plus size={15} />Create user</Button> : undefined}
      />
      <div className="metric-grid">
        <MetricCard label="Registered users" value={data?.items.length ?? '—'} />
        <MetricCard label="Public registration" value="Disabled" detail="Owner-provisioned only" />
        <MetricCard label="Remote execution" value="Disabled" detail="No shell endpoints" />
        <MetricCard label="Secret display" value="Redacted" detail="Only one-time enrollment tokens" />
      </div>
      <Card title={<span><UserCog size={16} />User management</span>}>
        <DataTable caption="Users" headers={['Email', 'Role', 'Status', 'Two-factor', 'Locale / timezone', 'Created', 'Actions']}>
          {data?.items.map((user) => (
            <tr key={user.id}>
              <td data-label="Email" className="table-primary">{user.email}</td>
              <td data-label="Role">
                {isOwner && user.role !== 'owner' && user.id !== current.id ? (
                  <select
                    aria-label={`Role for ${user.email}`}
                    className="compact-select"
                    value={user.role}
                    onChange={(e) => update.mutate({ id: user.id, role: e.target.value, active: user.active })}
                  >
                    <option value="member">member</option>
                    <option value="admin">admin</option>
                  </select>
                ) : (
                  <Badge tone={user.role === 'owner' ? 'info' : 'neutral'}>{user.role}</Badge>
                )}
              </td>
              <td data-label="Status">{user.active ? 'Active' : 'Disabled'}</td>
              <td data-label="Two-factor"><Badge tone={user.two_factor ? 'good' : 'neutral'}>{user.two_factor ? 'On' : 'Off'}</Badge></td>
              <td data-label="Locale / timezone">{user.locale} · {user.timezone}</td>
              <td data-label="Created">{formatDate(user.created_at)}</td>
              <td data-label="Actions">
                {user.id !== current.id && user.role !== 'owner' && (isOwner || user.role === 'member') && (
                  <Button variant="secondary" size="sm" onClick={() => update.mutate({ id: user.id, role: user.role, active: !user.active })}>
                    {user.active ? 'Disable' : 'Enable'}
                  </Button>
                )}
                {isOwner && user.id !== current.id && user.two_factor && (
                  <Button variant="ghost" size="sm" onClick={() => { if (window.confirm(`Remove two-factor authentication from ${user.email}? Confirm their identity first.`)) resetTwoFactor.mutate(user.id) }}>
                    Reset 2FA
                  </Button>
                )}
              </td>
            </tr>
          ))}
        </DataTable>
      </Card>
      <SystemStatusCard />
      <Notice>Administrative changes affect application accounts only. AgentBench never grants access to unrelated VPS services, databases or configuration.</Notice>

      <Dialog open={createOpen} onClose={() => { setCreateOpen(false); setFormError('') }} title="Provision private account">
        <form className="form-grid" onSubmit={submitCreate}>
          <Field label="Email address"><input name="email" type="email" required placeholder="teammate@example.com" /></Field>
          <Field label="Initial password" hint="At least 12 characters. Share over an encrypted channel and ask the user to change it."><input name="password" type="password" minLength={12} required autoComplete="new-password" /></Field>
          <Field label="Role">
            <select name="role" defaultValue="member">
              <option value="member">Member (own workspace telemetry)</option>
              <option value="admin">Admin (can manage member accounts)</option>
            </select>
          </Field>
          {formError && <div className="form-error" role="alert">{formError}</div>}
          <div className="dialog-actions">
            <Button type="button" variant="secondary" onClick={() => setCreateOpen(false)}>Cancel</Button>
            <Button type="submit" disabled={createUser.isPending}>Create account</Button>
          </div>
        </form>
      </Dialog>
    </>
  )
}
