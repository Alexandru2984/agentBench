import { Navigate, Route, Routes } from 'react-router-dom'
import type { User } from './lib/types'
import { AppProviders, Layout } from './components/Layout'
import { ModelAnalyticsPage, TokenAnalyticsPage } from './pages/Analytics'
import { BenchmarksPage } from './pages/Benchmarks'
import { PricingPage, QuotasPage, SubscriptionsPage } from './pages/Billing'
import { BudgetsPage } from './pages/Budgets'
import { OverviewPage } from './pages/Dashboard'
import { CollectorsPage, ImportsPage, IntegrationsPage, LivePage } from './pages/Operations'
import { ProjectsPage, QualityPage, ResourcesPage } from './pages/Projects'
import { SessionDetailPage, SessionsPage } from './pages/Sessions'
import { AdminPage, SettingsPage } from './pages/Settings'
import { YearPage } from './pages/Year'

// Loaded only after sign-in, so public pages stay small.
export default function Workspace({ user, setUser }: { user: User; setUser: (user: User | null) => void }) {
  return (
    <AppProviders user={user} setUser={setUser}>
      <Routes>
        <Route element={<Layout />}>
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
          {['owner', 'admin'].includes(user.role) && <Route path="/admin" element={<AdminPage />} />}
          <Route path="*" element={<Navigate to="/" replace />} />
        </Route>
      </Routes>
    </AppProviders>
  )
}
