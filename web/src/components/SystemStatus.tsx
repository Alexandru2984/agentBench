import { useQuery } from '@tanstack/react-query'
import { Server } from 'lucide-react'
import { api } from '../lib/api'
import { formatBytes, formatDate, formatDuration, formatNumber } from '../lib/format'
import type { SystemStatus } from '../lib/types'
import { Badge, Card, ErrorState } from './ui'

export function SystemStatusCard() {
  const { data, error, refetch } = useQuery({ queryKey: ['system-status'], queryFn: () => api<SystemStatus>('/admin/system'), refetchInterval: 30000 })
  if (error) return <ErrorState error={error} retry={() => void refetch()} />
  if (!data) return null
  const busy = data.queue_depth / Math.max(1, data.queue_capacity)
  const facts: [string, string][] = [
    ['Running revision', data.revision === 'unknown' ? 'Unknown' : `${data.revision.slice(0, 12)}${data.revision_time ? `, ${formatDate(data.revision_time, false)}` : ''}`],
    ['Uptime', formatDuration(data.uptime_seconds)],
    ['Schema', data.schema_version],
    ['Runtime', `${data.go_version}, PostgreSQL ${data.postgres_version}`],
    ['Memory reserved', formatBytes(data.memory_bytes)],
    ['Database connections', `${data.db_connections} of ${data.db_connections_max}`],
  ]
  const features: [string, boolean][] = [['Email alerts', data.features.email], ['Two-factor and webhooks', data.features.encryption], ['OpenCode Go quota', data.features.opencode_go_quota]]
  const largest = data.tables[0]?.bytes ?? 1
  return (
    <Card title={<span><Server size={16} />System status</span>} action={<Badge tone={busy > .8 ? 'warn' : 'good'}>Queue {data.queue_depth} of {data.queue_capacity}</Badge>}>
      <div className="system-grid">
        <dl className="detail-list">{facts.map(([name, value]) => <div key={name}><dt>{name}</dt><dd>{value}</dd></div>)}</dl>
        <div>
          <h3 className="system-heading">Database, {formatBytes(data.database_bytes)}</h3>
          <ol className="model-bars">
            {data.tables.slice(0, 5).map((table) => <li key={table.name}><span>{table.name.replaceAll('_', ' ')}</span><strong>{formatBytes(table.bytes)}<small>about {formatNumber(table.rows_estimate)} rows</small></strong><i style={{ width: `${table.bytes / largest * 100}%` }} /></li>)}
          </ol>
        </div>
        <ul className="feature-list">{features.map(([name, on]) => <li key={name}>{name}<Badge tone={on ? 'good' : 'neutral'}>{on ? 'Configured' : 'Not configured'}</Badge></li>)}</ul>
      </div>
    </Card>
  )
}
