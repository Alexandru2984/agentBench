import { CloudDownload } from 'lucide-react'
import { exportURL, isDemo } from '../lib/api'
import { useFilterQuery } from './Layout'

export function ExportLinks() {
  const query = useFilterQuery()
  if (isDemo) return null
  return (
    <>
      <a className="button button-secondary button-md" href={exportURL('usage.csv', query)}><CloudDownload size={16} />CSV</a>
      <a className="button button-secondary button-md" href={exportURL('report.json', query)}><CloudDownload size={16} />JSON</a>
    </>
  )
}
