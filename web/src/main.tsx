import { lazy, Suspense, useEffect, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter, Navigate, Route, Routes, useLocation } from 'react-router-dom'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { api, isDemo, setCSRFToken, setTransport } from './lib/api'
import { I18nProvider, startLocale, useI18n } from './lib/i18n'
import { applyTheme, storedTheme, watchSystemTheme } from './lib/theme'
import { tr } from './lib/translate'
import type { User } from './lib/types'
import { LoadingState } from './components/ui'
import { LoginPage } from './pages/Auth'
import { LandingPage } from './pages/Landing'
import { ResetPasswordPage } from './pages/Recovery'
import { SharePage } from './pages/Share'
import './styles.css'

const Workspace = lazy(() => import('./workspace'))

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

const root = document.getElementById('root')!
// The server sends the landing page as HTML to visitors without a session.
const prerendered = root.childElementCount > 0

const routeTitles: Record<string, string> = {
  '/welcome': 'AgentBench: track what your AI coding agents use',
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

function useRouteMeta(signedIn: boolean) {
  const { pathname } = useLocation()
  const { locale } = useI18n()
  useEffect(() => {
    const title = pathname === '/' && !signedIn ? routeTitles['/welcome']! : routeTitles[pathname] ?? (pathname.startsWith('/sessions/') ? 'Session detail · AgentBench' : 'AgentBench: track what your AI coding agents use')
    const [page, name] = title.split(' · ')
    document.title = name ? `${tr(page!)} · ${name}` : tr(title)
    const robots = document.querySelector('meta[name="robots"]')
    if (robots) {
      robots.setAttribute('content', !isDemo && (pathname === '/welcome' || (pathname === '/' && !signedIn)) ? 'index, follow' : 'noindex, nofollow')
    }
  }, [pathname, signedIn, locale])
}

function Application() {
  const { pathname, search } = useLocation()
  // Text is translated while rendering. Reading the language here renders every page again when it changes.
  const { setLocale } = useI18n()
  const [user, setUser] = useState<User | null>(null)
  const [initializing, setInitializing] = useState(true)
  useRouteMeta(user !== null)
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
  // A new device follows the language saved in the account.
  useEffect(() => {
    if (user?.locale === 'ro' && !localStorage.getItem('agentbench.locale')) void setLocale('ro')
  }, [user])
  const loading = <div className="app-loading"><LoadingState /></div>
  const home = pathname === '/'
  return (
    <Routes>
      {!isDemo && <Route path="/welcome" element={<LandingPage />} />}
      {!isDemo && <Route path="/login" element={<LoginPage user={user} setUser={setUser} />} />}
      {!isDemo && <Route path="/reset-password" element={<ResetPasswordPage />} />}
      {!isDemo && <Route path="/s/:token" element={<SharePage />} />}
      <Route path="*" element={
        user ? <Suspense fallback={loading}><Workspace user={user} setUser={setUser} /></Suspense>
          : initializing && !(home && prerendered) ? loading
            : home ? <LandingPage /> : <Navigate to="/login" replace state={{ from: `${pathname}${search}` }} />
      } />
    </Routes>
  )
}

async function start() {
  applyTheme(storedTheme())
  watchSystemTheme()
  await startLocale()
  if (isDemo) setTransport((await import('./demo/server')).createDemoServer())
  createRoot(root).render(
    <QueryClientProvider client={queryClient}>
      <I18nProvider>
        <BrowserRouter basename={isDemo ? '/demo' : undefined}>
          <Application />
        </BrowserRouter>
      </I18nProvider>
    </QueryClientProvider>,
  )
}

void start()
