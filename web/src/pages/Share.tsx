import { useEffect } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Link, useParams } from 'react-router-dom'
import { api } from '../lib/api'
import type { Recap } from '../lib/types'
import { RecapView } from '../components/Recap'
import { BrandMark, ErrorState, LoadingState } from '../components/ui'
import { LanguageSwitch } from '../lib/i18n'
import { tr, trn } from '../lib/translate'

export function SharePage() {
  const { token = '' } = useParams()
  const { data, error } = useQuery({ queryKey: ['public-share', token], queryFn: () => api<{ title: string; range_days: number; recap: Recap }>(`/public/shares/${encodeURIComponent(token)}`) })
  useEffect(() => { if (data) document.title = `${data.title} · AgentBench` }, [data])
  return (
    <div className="share-page">
      <header className="share-top"><Link to="/welcome" className="wordmark"><BrandMark />AgentBench</Link><LanguageSwitch /></header>
      <main>
        {error ? <ErrorState error={error} /> : !data ? <LoadingState /> : (
          <>
            <h1>{data.title}</h1>
            <p className="muted-text">{trn(data.range_days, 'AI coding agent activity over the last {count} day', 'AI coding agent activity over the last {count} days')}</p>
            <RecapView recap={data.recap} />
          </>
        )}
      </main>
      <footer>
        <p>{tr('Measured with AgentBench, a self-hosted dashboard for AI coding agents. Token volume describes activity, not productivity.')}</p>
        <Link to="/welcome" className="button button-secondary button-md">{tr('See how it works')}</Link>
      </footer>
    </div>
  )
}
