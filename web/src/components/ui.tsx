import { useEffect, useRef, type ButtonHTMLAttributes, type DialogHTMLAttributes, type ReactNode } from 'react'
import { AlertCircle, CheckCircle2, DatabaseZap, Info, X } from 'lucide-react'
import { useI18n } from '../lib/i18n'
import { tr } from '../lib/translate'

export function BrandMark() { return <span className="brand-mark" aria-hidden="true"><i /><i /><i /></span> }
export function Button({ variant = 'primary', size = 'md', className = '', ...props }: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: 'primary' | 'secondary' | 'ghost' | 'danger'; size?: 'sm' | 'md' }) {
  return <button className={`button button-${variant} button-${size} ${className}`} {...props} />
}
export function Badge({ children, tone = 'neutral' }: { children: ReactNode; tone?: 'neutral' | 'good' | 'warn' | 'bad' | 'info' }) { return <span className={`badge badge-${tone}`}>{children}</span> }
export function Card({ children, className = '', title, action }: { children: ReactNode; className?: string; title?: ReactNode; action?: ReactNode }) {
  return <section className={`card ${className}`}>{(title || action) && <header className="card-header"><div className="card-title">{title}</div>{action}</header>}{children}</section>
}
export function MetricCard({ label, value, detail, tone = 'default' }: { label: string; value: ReactNode; detail?: ReactNode; tone?: 'default' | 'accent' }) {
  return <div className={`metric-card metric-${tone}`}><div className="metric-label">{label}</div><div className="metric-value">{value}</div>{detail && <div className="metric-detail">{detail}</div>}</div>
}
export function PageHeader({ title, description, actions }: { title: string; description?: string; actions?: ReactNode }) {
  return <div className="page-header"><div><h1>{title}</h1>{description && <p>{description}</p>}</div>{actions && <div className="page-actions">{actions}</div>}</div>
}
export function EmptyState({ title, body, action }: { title?: string; body?: string; action?: ReactNode }) {
  const { t } = useI18n()
  return <div className="empty-state"><div className="empty-icon"><DatabaseZap size={22} /></div><h3>{title ?? t('noData')}</h3><p>{body ?? t('noDataBody')}</p>{action}</div>
}
export function LoadingState() { const { t } = useI18n(); return <div className="loading-state" role="status"><span className="spinner" />{t('loading')}<span className="sr-only">…</span></div> }
export function ErrorState({ error, retry }: { error: unknown; retry?: () => void }) { const { t } = useI18n(); return <div className="error-state" role="alert"><AlertCircle size={20} /><div><strong>{tr('Unable to load this view')}</strong><p>{error instanceof Error ? error.message : tr('Unexpected error')}</p></div>{retry && <Button variant="secondary" size="sm" onClick={retry}>{t('retry')}</Button>}</div> }
export function Notice({ children, tone = 'info' }: { children: ReactNode; tone?: 'info' | 'success' | 'warn' }) { return <div className={`notice notice-${tone}`}>{tone === 'success' ? <CheckCircle2 size={17} /> : <Info size={17} />}<div>{children}</div></div> }
export function Field({ label, hint, children }: { label: string; hint?: string; children: ReactNode }) { return <label className="field"><span>{label}</span>{children}{hint && <small>{hint}</small>}</label> }
export function Dialog({ children, open, onClose, title, ...props }: DialogHTMLAttributes<HTMLDialogElement> & { open: boolean; onClose: () => void; title: string }) {
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => { const dialog = ref.current; if (!dialog) return; if (open && !dialog.open) dialog.showModal(); if (!open && dialog.open) dialog.close() }, [open])
  useEffect(() => { const dialog = ref.current; if (!dialog) return; const cancel = (event: Event) => { event.preventDefault(); onClose() }; dialog.addEventListener('cancel', cancel); return () => dialog.removeEventListener('cancel', cancel) }, [onClose])
  return <dialog ref={ref} className="dialog" onClose={() => { /* close() from the effect above also fires this event */ if (open) onClose() }} {...props}><div className="dialog-header"><h2>{title}</h2><Button variant="ghost" size="sm" aria-label={tr('Close dialog')} onClick={onClose}><X size={18} /></Button></div><div className="dialog-body">{children}</div></dialog>
}
export function DataTable({ headers, children, caption }: { headers: string[]; children: ReactNode; caption: string }) { return <div className="table-wrap"><table><caption className="sr-only">{caption}</caption><thead><tr>{headers.map((header) => <th scope="col" key={header}>{header}</th>)}</tr></thead><tbody>{children}</tbody></table></div> }
export function Tabs({ items, value, onChange, label }: { items: { value: string; label: string }[]; value: string; onChange: (value: string) => void; label: string }) { return <div className="tabs" role="tablist" aria-label={label}>{items.map((item) => <button key={item.value} role="tab" aria-selected={item.value === value} className={item.value === value ? 'tab active' : 'tab'} onClick={() => onChange(item.value)}>{item.label}</button>)}</div> }
