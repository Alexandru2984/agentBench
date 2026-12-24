import { useState, type FormEvent } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Check, Copy, Link2, Plus, Trash2 } from 'lucide-react'
import { api, deleteRequest, jsonBody } from '../lib/api'
import { formatDate } from '../lib/format'
import { useCopy } from '../lib/hooks'
import type { ShareLink } from '../lib/types'
import { Badge, Button, Card, Dialog, Field, Notice } from './ui'

interface Created { url: string; badge_url: string }

export function CopyRow({ label, text }: { label: string; text: string }) {
  const [copied, copy] = useCopy()
  return (
    <div className="copy-row">
      <span>{label}</span>
      <code>{text}</code>
      <Button size="sm" variant="secondary" aria-label={`Copy ${label.toLowerCase()}`} onClick={() => copy(text)}>{copied ? <Check size={14} /> : <Copy size={14} />}{copied ? 'Copied' : 'Copy'}</Button>
    </div>
  )
}

export function SharesCard() {
  const client = useQueryClient()
  const [open, setOpen] = useState(false)
  const { data } = useQuery({ queryKey: ['shares'], queryFn: () => api<{ items: ShareLink[]; limit: number }>('/shares') })
  const refresh = () => void client.invalidateQueries({ queryKey: ['shares'] })
  const create = useMutation({ mutationFn: (body: unknown) => api<Created>('/shares', jsonBody(body)), onSuccess: () => { setOpen(false); refresh() } })
  const remove = useMutation({ mutationFn: (id: string) => api(`/shares/${id}`, deleteRequest), onSuccess: refresh })
  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    const form = new FormData(event.currentTarget)
    create.mutate({ title: form.get('title'), range_days: Number(form.get('range_days')), expires_in_days: Number(form.get('expires_in_days')), show_models: form.has('show_models'), show_cost: form.has('show_cost') })
  }
  return (
    <Card
      title={<span><Link2 size={16} />Public links</span>}
      action={<Button size="sm" variant="secondary" disabled={!data || data.items.length >= data.limit} onClick={() => { create.reset(); setOpen(true) }}><Plus size={14} />New link</Button>}
    >
      <p className="section-description">Share totals, active days and a README badge. Your email, projects, hosts and sessions are never included.</p>
      {create.data && (
        <Notice tone="success">
          <p>Copy these now. The full address is not stored and will not be shown again.</p>
          <CopyRow label="Public page" text={create.data.url} />
          <CopyRow label="README badge" text={`[![AI tokens](${create.data.badge_url})](${create.data.url})`} />
        </Notice>
      )}
      {remove.isError && <Notice tone="warn">{remove.error.message}</Notice>}
      <ul className="webhook-list">
        {data?.items.map((item) => (
          <li key={item.id}>
            <div className="webhook-name">
              <strong>{item.title}</strong>
              <small>Last {item.range_days} days{item.show_models && ', models'}{item.show_cost && ', cost'} · {item.token_prefix}… · {item.expires_at ? `expires ${formatDate(item.expires_at, false)}` : 'no expiry'}</small>
            </div>
            <Badge tone={item.expired ? 'neutral' : 'good'}>{item.expired ? 'Expired' : 'Public'}</Badge>
            <Button size="sm" variant="ghost" aria-label={`Revoke ${item.title}`} onClick={() => { if (window.confirm(`Revoke ${item.title}? The page and badge stop working immediately.`)) remove.mutate(item.id) }}><Trash2 size={14} />Revoke</Button>
          </li>
        ))}
      </ul>
      {data && !data.items.length && <div className="empty-inline">Nothing is public.</div>}
      <Dialog open={open} onClose={() => setOpen(false)} title="New public link">
        <form className="form-grid" onSubmit={submit}>
          <Field label="Public title" hint="Anyone with the link sees this title."><input name="title" required maxLength={60} placeholder="My AI coding activity" /></Field>
          <div className="form-row">
            <Field label="Period"><select name="range_days" defaultValue="30"><option value="7">Last 7 days</option><option value="30">Last 30 days</option><option value="90">Last 90 days</option><option value="365">Last 365 days</option></select></Field>
            <Field label="Expires"><select name="expires_in_days" defaultValue="0"><option value="0">Never</option><option value="7">In 7 days</option><option value="30">In 30 days</option><option value="365">In a year</option></select></Field>
          </div>
          <label className="check-field"><input type="checkbox" name="show_models" />Include model names</label>
          <label className="check-field"><input type="checkbox" name="show_cost" />Include reported cost</label>
          {create.isError && <div className="form-error" role="alert">{create.error.message}</div>}
          <div className="dialog-actions"><Button type="button" variant="secondary" onClick={() => setOpen(false)}>Cancel</Button><Button type="submit" disabled={create.isPending}>Create link</Button></div>
        </form>
      </Dialog>
    </Card>
  )
}
