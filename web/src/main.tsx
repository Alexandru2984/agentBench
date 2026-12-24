import { useEffect, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter, Navigate, Route, Routes, useLocation } from 'react-router-dom'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { api, setCSRFToken } from './lib/api'
import { I18nProvider } from './lib/i18n'
import type { User } from './lib/types'
import { AppProviders, Layout } from './components/Layout'
import { LoadingState } from './components/ui'
import { LandingPage, LoginPage } from './pages/Auth'
import { ResetPasswordPage } from './pages/Recovery'
import { OverviewPage } from './pages/Dashboard'
import { SessionDetailPage, SessionsPage } from './pages/Sessions'
import { ModelAnalyticsPage, TokenAnalyticsPage } from './pages/Analytics'
import { PricingPage, QuotasPage, SubscriptionsPage } from './pages/Billing'
import { ProjectsPage, QualityPage, ResourcesPage } from './pages/Projects'
import { BenchmarksPage } from './pages/Benchmarks'
import { BudgetsPage } from './pages/Budgets'
import { CollectorsPage, ImportsPage, IntegrationsPage, LivePage } from './pages/Operations'
import { AdminPage, SettingsPage } from './pages/Settings'
import { SharePage } from './pages/Share'
import { YearPage } from './pages/Year'
import './styles.css'

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 15000,
      retry: (count, error) => count < 2 && !(error instanceof Error && 'status' in error && [400, 401, 403, 404].includes((error as { status: number }).status)),
      refetchOnWindowFocus: false,
    },
    mutations: { retry: false },
  },
})

const routeTitles: Record<string, string> = {
  '/welcome': 'AgentBench — AI agent observability',
  '/login': 'Sign in · AgentBench',
  '/reset-password': 'Account recovery · AgentBench',
  '/': 'Overview · AgentBench',
  '/live': 'Live activity · AgentBench',
  '/sessions': 'Sessions · AgentBench',
  '/analytics/tokens': 'Token analytics · AgentBench',
  '/analytics/models': 'Models & harnesses · AgentBench',
  '/year': 'Year in review · AgentBench',
  '/projects': 'Projects · AgentBench',
  '/resources': 'Resources · AgentBench',
  '/quality': 'Quality reports · AgentBench',
  '/benchmarks': 'Benchmarks · AgentBench',
  '/subscriptions': 'Subscriptions · AgentBench',
  '/budgets': 'Budgets & alerts · AgentBench',
  '/quotas': 'Quota snapshots · AgentBench',
  '/pricing': 'Pricing · AgentBench',
  '/collectors': 'Collectors · AgentBench',
  '/integrations': 'Integrations · AgentBench',
  '/imports': 'Import & export · AgentBench',
  '/settings': 'Settings · AgentBench',
  '/admin': 'Administration · AgentBench',
}

function useRouteMeta() {
  const { pathname } = useLocation()
  useEffect(() => {
    const title = routeTitles[pathname] ?? (pathname.startsWith('/sessions/') ? 'Session detail · AgentBench' : 'AgentBench — AI agent observability')
    document.title = title
    const robots = document.querySelector('meta[name="robots"]')
    if (robots) {
      robots.setAttribute('content', pathname === '/welcome' ? 'index, follow' : 'noindex, nofollow')
    }
  }, [pathname])
}

function Application() {
  useRouteMeta()
  const [user, setUser] = useState<User | null>(null)
  const [initializing, setInitializing] = useState(true)
  useEffect(() => {
    const unauthorized = () => { setCSRFToken(''); setUser(null) }
    window.addEventListener('agentbench:unauthorized', unauthorized)
    void (async () => {
      try {
        const session = await api<{ user: User }>('/auth/session')
        const csrf = await api<{ csrf_token: string }>('/auth/csrf', { method: 'POST' })
        setCSRFToken(csrf.csrf_token)
        setUser(session.user)
      } catch {
        setUser(null)
      } finally {
        setInitializing(false)
      }
    })()
    return () => window.removeEventListener('agentbench:unauthorized', unauthorized)
  }, [])
  return (
    <Routes>
      <Route path="/welcome" element={<LandingPage />} />
      <Route path="/login" element={<LoginPage user={user} setUser={setUser} />} />
      <Route path="/reset-password" element={<ResetPasswordPage />} />
      <Route path="/s/:token" element={<SharePage />} />
      {user && (
        <Route element={<AppProviders user={user} setUser={setUser}><Layout /></AppProviders>}>
          <Route path="/" element={<OverviewPage />} />
          <Route path="/live" element={<LivePage />} />
          <Route path="/sessions" element={<SessionsPage />} />
          <Route path="/sessions/:id" element={<SessionDetailPage />} />
          <Route path="/analytics/tokens" element={<TokenAnalyticsPage />} />
          <Route path="/analytics/models" element={<ModelAnalyticsPage />} />
          <Route path="/year" element={<YearPage />} />
          <Route path="/projects" element={<ProjectsPage />} />
          <Route path="/resources" element={<ResourcesPage />} />
          <Route path="/quality" element={<QualityPage />} />
          <Route path="/benchmarks" element={<BenchmarksPage />} />
          <Route path="/subscriptions" element={<SubscriptionsPage />} />
          <Route path="/budgets" element={<BudgetsPage />} />
          <Route path="/quotas" element={<QuotasPage />} />
          <Route path="/pricing" element={<PricingPage />} />
          <Route path="/collectors" element={<CollectorsPage />} />
          <Route path="/integrations" element={<IntegrationsPage />} />
          <Route path="/imports" element={<ImportsPage />} />
          <Route path="/settings" element={<SettingsPage />} />
          <Route path="/admin" element={['owner', 'admin'].includes(user.role) ? <AdminPage /> : <Navigate to="/" replace />} />
        </Route>
      )}
      <Route path="*" element={initializing ? <div className="app-loading"><LoadingState /></div> : <Navigate to={user ? '/' : '/welcome'} replace />} />
    </Routes>
  )
}

createRoot(document.getElementById('root')!).render(
  <QueryClientProvider client={queryClient}>
    <I18nProvider>
      <BrowserRouter>
        <Application />
      </BrowserRouter>
    </I18nProvider>
  </QueryClientProvider>,
)
