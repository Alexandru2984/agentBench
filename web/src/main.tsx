import { useEffect, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'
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
import './styles.css'

const queryClient = new QueryClient({ defaultOptions: { queries: { staleTime: 15000, retry: (count, error) => count < 2 && !(error instanceof Error && 'status' in error && [400, 401, 403, 404].includes((error as { status: number }).status)), refetchOnWindowFocus: false }, mutations: { retry: false } } })

function Application() {
  const [user, setUser] = useState<User | null>(null)
  const [initializing, setInitializing] = useState(true)
  useEffect(() => {
    const unauthorized = () => { setCSRFToken(''); setUser(null) }
    window.addEventListener('agentbench:unauthorized', unauthorized)
    void (async () => {
      try { const session = await api<{ user: User }>('/auth/session'); const csrf = await api<{ csrf_token: string }>('/auth/csrf', { method: 'POST' }); setCSRFToken(csrf.csrf_token); setUser(session.user) } catch { setUser(null) } finally { setInitializing(false) }
    })()
    return () => window.removeEventListener('agentbench:unauthorized', unauthorized)
  }, [])
  return <Routes><Route path="/welcome" element={<LandingPage />} /><Route path="/login" element={<LoginPage user={user} setUser={setUser} />} /><Route path="/reset-password" element={<ResetPasswordPage />} />{user && <Route element={<AppProviders user={user} setUser={setUser}><Layout /></AppProviders>}><Route path="/" element={<OverviewPage />} /><Route path="/live" element={<LivePage />} /><Route path="/sessions" element={<SessionsPage />} /><Route path="/sessions/:id" element={<SessionDetailPage />} /><Route path="/analytics/tokens" element={<TokenAnalyticsPage />} /><Route path="/analytics/models" element={<ModelAnalyticsPage />} /><Route path="/projects" element={<ProjectsPage />} /><Route path="/resources" element={<ResourcesPage />} /><Route path="/quality" element={<QualityPage />} /><Route path="/benchmarks" element={<BenchmarksPage />} /><Route path="/subscriptions" element={<SubscriptionsPage />} /><Route path="/budgets" element={<BudgetsPage />} /><Route path="/quotas" element={<QuotasPage />} /><Route path="/pricing" element={<PricingPage />} /><Route path="/collectors" element={<CollectorsPage />} /><Route path="/integrations" element={<IntegrationsPage />} /><Route path="/imports" element={<ImportsPage />} /><Route path="/settings" element={<SettingsPage />} /><Route path="/admin" element={['owner', 'admin'].includes(user.role) ? <AdminPage /> : <Navigate to="/" replace />} /></Route>}<Route path="*" element={initializing ? <div className="app-loading"><LoadingState /></div> : <Navigate to={user ? '/' : '/welcome'} replace />} /></Routes>
}

createRoot(document.getElementById('root')!).render(<QueryClientProvider client={queryClient}><I18nProvider><BrowserRouter><Application /></BrowserRouter></I18nProvider></QueryClientProvider>)
