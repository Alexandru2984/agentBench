import { useState, type FormEvent } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Check, Copy, Plus, Send, Trash2, Webhook } from 'lucide-react'
import { api, deleteRequest, jsonBody, patchBody } from '../lib/api'
import { useCopy } from '../lib/hooks'
import { formatDate } from '../lib/format'
import { Badge, Button, Card, Dialog, Field, Notice } from './ui'
import { tr, trServer } from '../lib/translate'

type Severity = 'info' | 'warning' | 'critical'
type Kind = 'discord' | 'slack' | 'generic'
export interface WebhookItem { id: string; name: string; kind: Kind; url_hint: string; min_severity: Severity; enabled: boolean; consecutive_failures: number; last_error: string; last_success_at: string | null }

const severities: Record<Severity, string> = { info: 'All alerts', warning: 'Warnings and critical', critical: 'Critical only' }
const placeholders: Record<Kind, string> = { discord: 'https://discord.com/api/webhooks/…', slack: 'https://hooks.slack.com/services/…', generic: 'https://example.com/hooks/agentbench' }

export function WebhooksCard() {
  const client = useQueryClient()
  const [open, setOpen] = useState(false)
  const [kind, setKind] = useState<Kind>('discord')
  const [secret, setSecret] = useState('')
  const [copied, copy] = useCopy()
  const { data } = useQuery({ queryKey: ['webhooks'], queryFn: () => api<{ items: WebhookItem[]; available: boolean; limit: number }>('/webhooks') })
  const refresh = () => void client.invalidateQueries({ queryKey: ['webhooks'] })
  const create = useMutation({
    mutationFn: (body: unknown) => api<{ signing_secret?: string }>('/webhooks', jsonBody(body)),
    onSuccess: (result) => { setOpen(false); setSecret(result.signing_secret ?? ''); refresh() },
  })
  const update = useMutation({ mutationFn: ({ id, ...body }: { id: string; min_severity: Severity; enabled: boolean }) => api(`/webhooks/${id}`, patchBody(body)), onSuccess: refresh })
  const remove = useMutation({ mutationFn: (id: string) => api(`/webhooks/${id}`, deleteRequest), onSuccess: refresh })
  const test = useMutation({ mutationFn: (item: WebhookItem) => api(`/webhooks/${item.id}/test`, jsonBody({})), onSettled: refresh })
  const submit = (event: FormEvent<HTMLFormElement>) => { event.preventDefault(); create.mutate(Object.fromEntries(new FormData(event.currentTarget).entries())) }
  const failure = update.error ?? remove.error

  return (
    <Card
      title={<span><Webhook size={16} />{tr('Webhooks')}</span>}
      action={<Button size="sm" variant="secondary" disabled={!data?.available || data.items.length >= data.limit} onClick={() => { create.reset(); setOpen(true) }}><Plus size={14} />{tr('Add webhook')}</Button>}
    >
      <p className="section-description">{tr('Send alerts to Discord, Slack or your own HTTPS endpoint. Addresses are encrypted and never shown again.')}</p>
      {data && !data.available && <Notice>{tr('Not configured on this server. The operator must set AGENTBENCH_ENCRYPTION_KEY first.')}</Notice>}
      {secret && (
        <Notice tone="success">
          {tr('Verify deliveries with this signing secret. It is shown once.')}
          <button type="button" className="copy-code" onClick={() => copy(secret)}><code>{secret}</code>{copied ? <Check size={14} /> : <Copy size={14} />}</button>
        </Notice>
      )}
      {test.isSuccess && <Notice tone="success">{tr('Test message delivered to {name}.', { name: test.variables.name })}</Notice>}
      {test.isError && <Notice>{test.error.message}</Notice>}
      {failure && <Notice>{failure.message}</Notice>}
      <ul className="webhook-list">
        {data?.items.map((item) => (
          <li key={item.id}>
            <div className="webhook-name">
              <strong>{item.name}</strong>
              <small>{item.url_hint}{item.last_success_at ? ` · ${tr('last delivered {date}', { date: formatDate(item.last_success_at) })}` : ''}</small>
              {item.last_error && <small className="negative">{trServer(item.last_error)}</small>}
            </div>
            <Badge tone={!item.enabled ? 'neutral' : item.consecutive_failures ? 'warn' : 'good'}>{!item.enabled ? tr('Paused') : item.consecutive_failures ? tr('Failing') : tr('Active')}</Badge>
            <select aria-label={tr('Alerts for {name}', { name: item.name })} className="compact-select" value={item.min_severity} onChange={(event) => update.mutate({ id: item.id, min_severity: event.target.value as Severity, enabled: item.enabled })}>
              {Object.entries(severities).map(([value, label]) => <option key={value} value={value}>{tr(label)}</option>)}
            </select>
            <div className="row-actions">
              <Button size="sm" variant="ghost" aria-label={tr('Send test to {name}', { name: item.name })} title={tr('Send a test message')} disabled={test.isPending} onClick={() => test.mutate(item)}><Send size={14} /></Button>
              <Button size="sm" variant="ghost" onClick={() => update.mutate({ id: item.id, min_severity: item.min_severity, enabled: !item.enabled })}>{item.enabled ? tr('Pause') : tr('Resume')}</Button>
              <Button size="sm" variant="ghost" aria-label={tr('Delete {name}', { name: item.name })} title={tr('Delete')} onClick={() => { if (window.confirm(tr('Delete {name}?', { name: item.name }))) remove.mutate(item.id) }}><Trash2 size={14} /></Button>
            </div>
          </li>
        ))}
      </ul>
      {data?.available && !data.items.length && <div className="empty-inline">{tr('No webhooks yet.')}</div>}
      <Dialog open={open} onClose={() => setOpen(false)} title={tr('Add webhook')}>
        <form className="form-grid" onSubmit={submit}>
          <Field label={tr('Destination')}>
            <select name="kind" value={kind} onChange={(event) => setKind(event.target.value as Kind)}><option value="discord">Discord</option><option value="slack">Slack</option><option value="generic">{tr('Custom HTTPS endpoint')}</option></select>
          </Field>
          <Field label={tr('Name')}><input name="name" required maxLength={80} placeholder={tr('Team alerts')} /></Field>
          <Field label={tr('Webhook URL')} hint={kind === 'generic' ? tr('Requests are signed with HMAC-SHA256. Private network addresses are refused.') : undefined}><input name="url" type="url" required maxLength={1024} autoComplete="off" placeholder={placeholders[kind]} /></Field>
          <Field label={tr('Send')}><select name="min_severity" defaultValue="warning">{Object.entries(severities).map(([value, label]) => <option key={value} value={value}>{tr(label)}</option>)}</select></Field>
          {create.isError && <div className="form-error" role="alert">{create.error.message}</div>}
          <div className="dialog-actions"><Button type="button" variant="secondary" onClick={() => setOpen(false)}>{tr('Cancel')}</Button><Button type="submit" disabled={create.isPending}>{tr('Add webhook')}</Button></div>
        </form>
      </Dialog>
    </Card>
  )
}
