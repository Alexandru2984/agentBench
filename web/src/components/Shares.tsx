import { useState, type FormEvent } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Check, Copy, Link2, Plus, Trash2 } from 'lucide-react'
import { api, deleteRequest, jsonBody } from '../lib/api'
import { formatDate } from '../lib/format'
import { useCopy } from '../lib/hooks'
import type { ShareLink } from '../lib/types'
import { Badge, Button, Card, Dialog, Field, Notice } from './ui'
import { tr, trn } from '../lib/translate'

interface Created { url: string; badge_url: string }

export function CopyRow({ label, text }: { label: string; text: string }) {
  const [copied, copy] = useCopy()
  return (
    <div className="copy-row">
      <span>{label}</span>
      <code>{text}</code>
      <Button size="sm" variant="secondary" aria-label={tr('Copy: {name}', { name: label })} onClick={() => copy(text)}>{copied ? <Check size={14} /> : <Copy size={14} />}{copied ? tr('Copied') : tr('Copy')}</Button>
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
      title={<span><Link2 size={16} />{tr('Public links')}</span>}
      action={<Button size="sm" variant="secondary" disabled={!data || data.items.length >= data.limit} onClick={() => { create.reset(); setOpen(true) }}><Plus size={14} />{tr('New link')}</Button>}
    >
      <p className="section-description">{tr('Share totals, active days and a README badge. Your email, projects, hosts and sessions are never included.')}</p>
      {create.data && (
        <Notice tone="success">
          <p>{tr('Copy these now. The full address is not stored and will not be shown again.')}</p>
          <CopyRow label={tr('Public page')} text={create.data.url} />
          <CopyRow label={tr('README badge')} text={`[![AI tokens](${create.data.badge_url})](${create.data.url})`} />
        </Notice>
      )}
      {remove.isError && <Notice tone="warn">{remove.error.message}</Notice>}
      <ul className="webhook-list">
        {data?.items.map((item) => (
          <li key={item.id}>
            <div className="webhook-name">
              <strong>{item.title}</strong>
              <small>{trn(item.range_days, 'Last {count} day', 'Last {count} days')}{item.show_models && `, ${tr('models')}`}{item.show_cost && `, ${tr('cost')}`} · {item.token_prefix}… · {item.expires_at ? tr('expires {date}', { date: formatDate(item.expires_at, false) }) : tr('no expiry')}</small>
            </div>
            <Badge tone={item.expired ? 'neutral' : 'good'}>{item.expired ? tr('Expired') : tr('Public')}</Badge>
            <Button size="sm" variant="ghost" aria-label={tr('Revoke {name}', { name: item.title })} onClick={() => { if (window.confirm(tr('Revoke {name}? The page and badge stop working immediately.', { name: item.title }))) remove.mutate(item.id) }}><Trash2 size={14} />{tr('Revoke')}</Button>
          </li>
        ))}
      </ul>
      {data && !data.items.length && <div className="empty-inline">{tr('Nothing is public.')}</div>}
      <Dialog open={open} onClose={() => setOpen(false)} title={tr('New public link')}>
        <form className="form-grid" onSubmit={submit}>
          <Field label={tr('Public title')} hint={tr('Anyone with the link sees this title.')}><input name="title" required maxLength={60} placeholder={tr('My AI coding activity')} /></Field>
          <div className="form-row">
            <Field label={tr('Period')}><select name="range_days" defaultValue="30"><option value="7">{tr('Last 7 days')}</option><option value="30">{tr('Last 30 days')}</option><option value="90">{tr('Last 90 days')}</option><option value="365">{tr('Last 365 days')}</option></select></Field>
            <Field label={tr('Expires')}><select name="expires_in_days" defaultValue="0"><option value="0">{tr('Never')}</option><option value="7">{tr('In 7 days')}</option><option value="30">{tr('In 30 days')}</option><option value="365">{tr('In a year')}</option></select></Field>
          </div>
          <label className="check-field"><input type="checkbox" name="show_models" />{tr('Include model names')}</label>
          <label className="check-field"><input type="checkbox" name="show_cost" />{tr('Include reported cost')}</label>
          {create.isError && <div className="form-error" role="alert">{create.error.message}</div>}
          <div className="dialog-actions"><Button type="button" variant="secondary" onClick={() => setOpen(false)}>{tr('Cancel')}</Button><Button type="submit" disabled={create.isPending}>{tr('Create link')}</Button></div>
        </form>
      </Dialog>
    </Card>
  )
}
