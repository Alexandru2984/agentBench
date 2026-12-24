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
import { Badge, Button, Card, DataTable, Dialog, Field, Notice, PageHeader, Tabs } from '../components/ui'
import type { AuthSessionInfo, User } from '../lib/types'
import { tr, trCode, trn, trServer } from '../lib/translate'

export interface Settings {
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

export interface Notification {
  id: string
  severity: string
  title: string
  message: string
  read_at: string | null
  created_at: string
}

function summarizeUA(ua: string): string {
  if (!ua) return tr('API / CLI client')
  const browser = ua.includes('Edg/') ? 'Edge' : ua.includes('Firefox/') ? 'Firefox' : ua.includes('Chrome/') ? 'Chrome' : ua.includes('Safari/') ? 'Safari' : tr('Browser')
  const os = ua.includes('Android') ? 'Android' : ua.includes('iPhone') || ua.includes('iPad') ? 'iOS' : ua.includes('Mac OS') ? 'macOS' : ua.includes('Windows') ? 'Windows' : ua.includes('Linux') ? 'Linux' : tr('Unknown OS')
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
    onSuccess: async (_, body) => {
      await setLocale(body.locale)
      setDisplayTimezone(body.timezone)
      setUser({ ...user, locale: body.locale, timezone: body.timezone })
      setMessage(tr('Settings saved.'))
      void client.invalidateQueries()
    },
    onError: (error) => setMessage(error.message),
  })
  const retention = useMutation({
    mutationFn: () => api<{ events_deleted: number; resource_deleted: number; aggregates_deleted: number }>('/retention/run', jsonBody({})),
    onSuccess: (result) => setMessage(tr('Retention completed. Events rolled up: {events}. Removed resource samples: {samples}. Removed daily aggregates: {aggregates}.', { events: result.events_deleted, samples: result.resource_deleted, aggregates: result.aggregates_deleted })),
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
    onSuccess: () => { setMessage(tr('Session revoked.')); void client.invalidateQueries({ queryKey: ['auth-sessions'] }); void client.invalidateQueries({ queryKey: ['security-events'] }) },
  })
  const revokeOthers = useMutation({
    mutationFn: () => api<{ revoked: number }>('/auth/sessions/revoke-others', jsonBody({})),
    onSuccess: (res) => { setMessage(trn(res.revoked, 'Revoked {count} other session.', 'Revoked {count} other sessions.')); void client.invalidateQueries({ queryKey: ['auth-sessions'] }); void client.invalidateQueries({ queryKey: ['security-events'] }) },
  })
  const deletion = useMutation({
    mutationFn: (body: unknown) => api<{ account_deleted?: boolean }>('/data', { method: 'DELETE', body: JSON.stringify(body) }),
    onSuccess: (result) => {
      closeDelete()
      if (result.account_deleted) {
        setUser(null)
        navigate('/welcome')
      } else {
        setMessage(tr('The selected data was deleted.'))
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
      setMessage(tr('New passwords do not match.'))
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
        title={tr('Settings & privacy')}
        description={tr('Language, security, notifications, sharing, retention and deletion.')}
      />
      <Tabs
        label={tr('Settings section')}
        value={tab}
        onChange={setTab}
        items={[
          { value: 'preferences', label: tr('Preferences') },
          { value: 'security', label: tr('Security') },
          { value: 'sessions', label: tr('Active sessions ({count})', { count: authSessions?.items.length ?? 0 }) },
          { value: 'notifications', label: tr('Notifications') },
          { value: 'sharing', label: tr('Sharing') },
          { value: 'privacy', label: tr('Retention & deletion') },
        ]}
      />
      {message && <Notice>{message}</Notice>}

      {tab === 'preferences' && (
        <Card title={tr('Workspace preferences')}>
          {data && (
            <form className="form-grid settings-form" onSubmit={submitSettings}>
              <div className="form-row">
                <Field label={tr('Language')}>
                  <select name="locale" defaultValue={data.locale}>
                    <option value="en">English</option>
                    <option value="ro">Română</option>
                  </select>
                </Field>
                <Field label={tr('Timezone')}>
                  <select name="timezone" defaultValue={data.timezone}>
                    {timezoneOptions(data.timezone).map((zone) => <option key={zone} value={zone}>{zone}</option>)}
                  </select>
                </Field>
              </div>
              <div className="form-row three">
                <Field label={tr('Resource samples (days)')}><input name="retention_resource_days" type="number" min="1" max="365" defaultValue={data.retention_resource_days} /></Field>
                <Field label={tr('Detailed events (days)')}><input name="retention_event_days" type="number" min="1" max="3650" defaultValue={data.retention_event_days} /></Field>
                <Field label={tr('Daily aggregates (days)')}><input name="retention_aggregate_days" type="number" min="30" max="3650" defaultValue={data.retention_aggregate_days} /></Field>
              </div>
              <label className="check-field"><input type="checkbox" name="anonymize_projects" defaultChecked={data.anonymize_projects} />{tr('Anonymize new project names by default')}</label>
              <label className="check-field"><input type="checkbox" name="email_enabled" defaultChecked={data.email_enabled} disabled={!data.email_configured} />{data.email_configured ? tr('Email alerts via Resend') : tr('Email alerts via Resend (dedicated credential not configured)')}</label>
              <Button type="submit" disabled={save.isPending}><Save size={15} />{tr('Save preferences')}</Button>
            </form>
          )}
        </Card>
      )}

      {tab === 'security' && (
        <div className="dashboard-grid">
          <Card title={<span><KeyRound size={16} />{tr('Change password')}</span>}>
            <form className="form-grid" onSubmit={submitPassword}>
              <Field label={tr('Current password')}><input name="current_password" type="password" autoComplete="current-password" required /></Field>
              <Field label={tr('New password')} hint={tr('At least 12 characters. All existing sessions are revoked.')}><input name="new_password" type="password" autoComplete="new-password" minLength={12} required /></Field>
              <Field label={tr('Confirm new password')}><input name="confirm_password" type="password" autoComplete="new-password" minLength={12} required /></Field>
              <Button type="submit">{tr('Change password & sign out')}</Button>
            </form>
          </Card>
          <TwoFactorCard />
          <Card className="span-2" title={tr('Security event history')}>
            <DataTable caption={tr('Security events')} headers={[tr('Event'), tr('Detail'), tr('Time')]}>
              {security?.items.map((item, index) => (
                <tr key={index}>
                  <td data-label={tr('Event')}>{trCode(item.event_type)}</td>
                  <td data-label={tr('Detail')}>{trServer(item.detail) || '—'}</td>
                  <td data-label={tr('Time')}>{formatDate(item.created_at)}</td>
                </tr>
              ))}
            </DataTable>
          </Card>
        </div>
      )}

      {tab === 'sessions' && (
        <Card
          title={<span><Laptop size={16} />{tr('Active authenticated sessions')}</span>}
          action={
            otherSessionsCount > 0 && (
              <Button size="sm" variant="secondary" onClick={() => revokeOthers.mutate()} disabled={revokeOthers.isPending}>
                <LogOut size={14} />{tr('Sign out all other sessions ({count})', { count: otherSessionsCount })}
              </Button>
            )
          }
        >
          <DataTable caption={tr('Active sessions')} headers={[tr('Device / client'), tr('Network prefix'), tr('Created'), tr('Last active'), tr('Expires'), tr('Actions')]}>
            {authSessions?.items.map((s) => (
              <tr key={s.id}>
                <td data-label={tr('Device / client')} className="table-primary">
                  {summarizeUA(s.user_agent)}
                  {s.current && <> <Badge tone="good">{tr('Current')}</Badge></>}
                </td>
                <td data-label={tr('Network prefix')} className="mono-cell">{s.ip_prefix || '—'}</td>
                <td data-label={tr('Created')}>{formatDate(s.created_at)}</td>
                <td data-label={tr('Last active')}>{formatDate(s.last_seen_at)}</td>
                <td data-label={tr('Expires')}>{formatDate(s.expires_at)}</td>
                <td data-label={tr('Actions')}>
                  {!s.current && (
                    <Button size="sm" variant="ghost" onClick={() => revokeSession.mutate(s.id)}>{tr('Revoke')}</Button>
                  )}
                </td>
              </tr>
            ))}
          </DataTable>
          {authSessions?.privacy_note && <Notice>{trServer(authSessions.privacy_note)}</Notice>}
        </Card>
      )}

      {tab === 'sharing' && <SharesCard />}
      {tab === 'notifications' && <WebhooksCard />}
      {tab === 'notifications' && (
        <Card
          title={<span><Bell size={16} />{tr('Notification history')}</span>}
          action={
            notifications?.items.some((n) => !n.read_at) && (
              <Button size="sm" variant="secondary" onClick={() => readAll.mutate()}>
                <CheckCheck size={14} />{tr('Mark all read')}
              </Button>
            )
          }
        >
          {!notifications?.items.length ? (
            <div className="empty-inline">{tr('No notifications. Renewal, budget and collector alerts appear here when observed.')}</div>
          ) : (
            <DataTable caption={tr('Notifications')} headers={[tr('Severity'), tr('Message'), tr('Created'), tr('Read'), tr('Actions')]}>
              {notifications.items.map((item) => (
                <tr key={item.id}>
                  <td data-label={tr('Severity')}><Badge tone={item.severity === 'critical' ? 'bad' : item.severity === 'warning' ? 'warn' : 'info'}>{trCode(item.severity)}</Badge></td>
                  <td data-label={tr('Message')}><strong>{trServer(item.title)}</strong><small>{trServer(item.message)}</small></td>
                  <td data-label={tr('Created')}>{formatDate(item.created_at)}</td>
                  <td data-label={tr('Read')}>{item.read_at ? formatDate(item.read_at) : tr('Unread')}</td>
                  <td data-label={tr('Actions')}>{!item.read_at && <Button size="sm" variant="ghost" onClick={() => read.mutate(item.id)}>{tr('Mark read')}</Button>}</td>
                </tr>
              ))}
            </DataTable>
          )}
        </Card>
      )}

      {tab === 'privacy' && (
        <div className="dashboard-grid">
          <Card title={tr('Retention')}>
            <p className="section-description">{tr('Detailed eligible events are rolled into daily aggregates before expiration. This runs automatically every hour for whole expired days, and affects only AgentBench-owned rows.')}</p>
            <Button onClick={() => retention.mutate()} disabled={retention.isPending}>{tr('Run retention now')}</Button>
            <Notice>{tr('Original agent session files are never deleted or modified. Previously created backups retain deleted telemetry until their separate expiration.')}</Notice>
          </Card>
          <Card title={<span><ShieldAlert size={16} />{tr('Delete data')}</span>}>
            <p className="section-description">{user.role === 'owner' ? tr('Delete a project, host, integration or all workspace data. The owner account itself is kept.') : tr('Delete a project, host, integration or your entire account.')} {tr('This action requires explicit confirmation.')}</p>
            <Button variant="danger" onClick={() => setDeleteOpen(true)}><Trash2 size={15} />{tr('Delete scoped data')}</Button>
          </Card>
        </div>
      )}

      <Dialog open={deleteOpen} onClose={closeDelete} title={tr('Confirm permanent deletion')}>
        <form className="form-grid" onSubmit={submitDelete}>
          <Field label={tr('Scope')}>
            <select name="scope" value={deleteScope} onChange={(event) => { setDeleteScope(event.target.value); setDeleteError('') }}>
              <option value="project">{tr('Project and associations')}</option>
              <option value="host">{tr('Host and its telemetry')}</option>
              <option value="integration">{tr('Integration source and sessions')}</option>
              <option value="all">{user.role === 'owner' ? tr('All workspace data (keeps the owner account)') : tr('Entire account and all owned data')}</option>
            </select>
          </Field>
          {deleteScope === 'all' ? (
            <Field label={tr('Current password')}>
              <input name="password" type="password" autoComplete="current-password" required />
            </Field>
          ) : (
            <Field label={deleteScope === 'integration' ? tr('Integration source ID') : `${deleteScope === 'host' ? tr('Host') : tr('Project')} UUID`}>
              <input name="id" required />
            </Field>
          )}
          <Field label={tr('Type DELETE to confirm')}>
            <input name="confirmation" required pattern="DELETE" autoComplete="off" />
          </Field>
          {deleteError && <div className="form-error" role="alert">{deleteError}</div>}
          <div className="dialog-actions">
            <Button type="button" variant="secondary" onClick={closeDelete}>{tr('Cancel')}</Button>
            <Button type="submit" variant="danger" disabled={deletion.isPending}>{tr('Permanently delete')}</Button>
          </div>
        </form>
      </Dialog>
    </>
  )
}

export interface AdminUser extends User {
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
    onError: (cause) => setFormError(cause instanceof Error ? cause.message : tr('Unable to create user')),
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
        title={tr('Administration')}
        description={tr('Accounts, roles and the state of this installation.')}
        actions={isOwner ? <Button onClick={() => setCreateOpen(true)}><Plus size={15} />{tr('Create user')}</Button> : undefined}
      />
      <Card title={<span><UserCog size={16} />{tr('User management')}</span>}>
        <DataTable caption={tr('Users')} headers={[tr('Email'), tr('Role'), tr('Status'), tr('Two-factor'), tr('Locale / timezone'), tr('Created'), tr('Actions')]}>
          {data?.items.map((user) => (
            <tr key={user.id}>
              <td data-label={tr('Email')} className="table-primary">{user.email}</td>
              <td data-label={tr('Role')}>
                {isOwner && user.role !== 'owner' && user.id !== current.id ? (
                  <select
                    aria-label={tr('Role for {name}', { name: user.email })}
                    className="compact-select"
                    value={user.role}
                    onChange={(e) => update.mutate({ id: user.id, role: e.target.value, active: user.active })}
                  >
                    <option value="member">{tr('member')}</option>
                    <option value="admin">{tr('admin')}</option>
                  </select>
                ) : (
                  <Badge tone={user.role === 'owner' ? 'info' : 'neutral'}>{tr(user.role)}</Badge>
                )}
              </td>
              <td data-label={tr('Status')}>{user.active ? tr('Active') : tr('Disabled')}</td>
              <td data-label={tr('Two-factor')}><Badge tone={user.two_factor ? 'good' : 'neutral'}>{user.two_factor ? tr('On') : tr('Off')}</Badge></td>
              <td data-label={tr('Locale / timezone')}>{user.locale} · {user.timezone}</td>
              <td data-label={tr('Created')}>{formatDate(user.created_at)}</td>
              <td data-label={tr('Actions')}>
                {user.id !== current.id && user.role !== 'owner' && (isOwner || user.role === 'member') && (
                  <Button variant="secondary" size="sm" onClick={() => update.mutate({ id: user.id, role: user.role, active: !user.active })}>
                    {user.active ? tr('Disable') : tr('Enable')}
                  </Button>
                )}
                {isOwner && user.id !== current.id && user.two_factor && (
                  <Button variant="ghost" size="sm" onClick={() => { if (window.confirm(tr('Remove two-factor authentication from {name}? Confirm their identity first.', { name: user.email }))) resetTwoFactor.mutate(user.id) }}>
                    {tr('Reset 2FA')}
                  </Button>
                )}
              </td>
            </tr>
          ))}
        </DataTable>
      </Card>
      <SystemStatusCard />

      <Dialog open={createOpen} onClose={() => { setCreateOpen(false); setFormError('') }} title={tr('Provision private account')}>
        <form className="form-grid" onSubmit={submitCreate}>
          <Field label={tr('Email address')}><input name="email" type="email" required placeholder="teammate@example.com" /></Field>
          <Field label={tr('Initial password')} hint={tr('At least 12 characters. Share over an encrypted channel and ask the user to change it.')}><input name="password" type="password" minLength={12} required autoComplete="new-password" /></Field>
          <Field label={tr('Role')}>
            <select name="role" defaultValue="member">
              <option value="member">{tr('Member (own workspace telemetry)')}</option>
              <option value="admin">{tr('Admin (can manage member accounts)')}</option>
            </select>
          </Field>
          {formError && <div className="form-error" role="alert">{formError}</div>}
          <div className="dialog-actions">
            <Button type="button" variant="secondary" onClick={() => setCreateOpen(false)}>{tr('Cancel')}</Button>
            <Button type="submit" disabled={createUser.isPending}>{tr('Create account')}</Button>
          </div>
        </form>
      </Dialog>
    </>
  )
}
