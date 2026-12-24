import { useQuery } from '@tanstack/react-query'
import { Server } from 'lucide-react'
import { api } from '../lib/api'
import { formatBytes, formatDate, formatDuration, formatNumber } from '../lib/format'
import type { SystemStatus } from '../lib/types'
import { Badge, Card, ErrorState } from './ui'
import { tr, trn } from '../lib/translate'

export function SystemStatusCard() {
  const { data, error, refetch } = useQuery({ queryKey: ['system-status'], queryFn: () => api<SystemStatus>('/admin/system'), refetchInterval: 30000 })
  if (error) return <ErrorState error={error} retry={() => void refetch()} />
  if (!data) return null
  const busy = data.queue_depth / Math.max(1, data.queue_capacity)
  const facts: [string, string][] = [
    [tr('Running revision'), data.revision === 'unknown' ? tr('Unknown') : `${data.revision.slice(0, 12)}${data.revision_time ? `, ${formatDate(data.revision_time, false)}` : ''}`],
    [tr('Uptime'), formatDuration(data.uptime_seconds)],
    [tr('Schema'), data.schema_version],
    [tr('Runtime'), `${data.go_version}, PostgreSQL ${data.postgres_version}`],
    [tr('Memory reserved'), formatBytes(data.memory_bytes)],
    [tr('Database connections'), tr('{used} of {total}', { used: data.db_connections, total: data.db_connections_max })],
  ]
  const features: [string, boolean][] = [[tr('Email alerts'), data.features.email], [tr('Two-factor and webhooks'), data.features.encryption], [tr('OpenCode Go quota'), data.features.opencode_go_quota]]
  const largest = data.tables[0]?.bytes ?? 1
  return (
    <Card title={<span><Server size={16} />{tr('System status')}</span>} action={<Badge tone={busy > .8 ? 'warn' : 'good'}>{tr('Queue: {used} of {total}', { used: data.queue_depth, total: data.queue_capacity })}</Badge>}>
      <div className="system-grid">
        <dl className="detail-list">{facts.map(([name, value]) => <div key={name}><dt>{name}</dt><dd>{value}</dd></div>)}</dl>
        <div>
          <h3 className="system-heading">{tr('Database, {size}', { size: formatBytes(data.database_bytes) })}</h3>
          <ol className="model-bars">
            {data.tables.slice(0, 5).map((table) => <li key={table.name}><span>{table.name.replaceAll('_', ' ')}</span><strong>{formatBytes(table.bytes)}<small>{trn(table.rows_estimate, 'about {count} row', 'about {count} rows', { count: formatNumber(table.rows_estimate) })}</small></strong><i style={{ width: `${table.bytes / largest * 100}%` }} /></li>)}
          </ol>
        </div>
        <ul className="feature-list">{features.map(([name, on]) => <li key={name}>{name}<Badge tone={on ? 'good' : 'neutral'}>{on ? tr('Configured') : tr('Not configured')}</Badge></li>)}</ul>
      </div>
    </Card>
  )
}
