import { createContext, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom'
import { Activity, ChartNoAxesCombined, Cable, FlaskConical, ChevronLeft, CloudDownload, Code2, CreditCard, Database, Gauge, HardDrive, ArrowDownToLine, Menu, Moon, PanelsTopLeft, Search, Settings, ShieldCheck, Sun, SunMoon, X, type LucideIcon } from 'lucide-react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '../lib/api'
import { useI18n, setDisplayTimezone, type MessageKey } from '../lib/i18n'
import type { Project, User } from '../lib/types'
import { Button, Dialog } from './ui'

export interface Filters { from: string; to: string; provider: string; model: string; harness: string; project: string; host: string }
const defaultFilters = (): Filters => { const to = new Date(); const from = new Date(); from.setDate(from.getDate() - 30); return { from: from.toISOString().slice(0, 10), to: to.toISOString().slice(0, 10), provider: '', model: '', harness: '', project: '', host: '' } }
interface AppContextValue { user: User; setUser: (user: User | null) => void; filters: Filters; setFilters: (filters: Filters) => void; query: string }
const AppContext = createContext<AppContextValue | null>(null)
export const useApp = () => { const value = useContext(AppContext); if (!value) throw new Error('App context missing'); return value }
export const useFilterQuery = () => useApp().query

type Theme = 'dark' | 'light' | 'system'
function applyTheme(theme: Theme) { const dark = theme === 'dark' || theme === 'system' && window.matchMedia('(prefers-color-scheme: dark)').matches; document.documentElement.classList.toggle('dark', dark); document.documentElement.style.colorScheme = dark ? 'dark' : 'light' }

const navGroups: { label: string; items: { path: string; key: MessageKey; icon: LucideIcon }[] }[] = [
  { label: 'Observe', items: [{ path: '/', key: 'overview', icon: Gauge }, { path: '/live', key: 'live', icon: Activity }, { path: '/sessions', key: 'sessions', icon: PanelsTopLeft }, { path: '/resources', key: 'resources', icon: HardDrive }] },
  { label: 'Analyze', items: [{ path: '/analytics/tokens', key: 'tokens', icon: ChartNoAxesCombined }, { path: '/analytics/models', key: 'models', icon: Code2 }, { path: '/projects', key: 'projects', icon: Database }, { path: '/benchmarks', key: 'benchmarks', icon: FlaskConical }, { path: '/quality', key: 'quality', icon: ShieldCheck }] },
  { label: 'Value', items: [{ path: '/subscriptions', key: 'subscriptions', icon: CreditCard }, { path: '/quotas', key: 'quotas', icon: Activity }, { path: '/pricing', key: 'pricing', icon: CreditCard }] },
  { label: 'Operate', items: [{ path: '/collectors', key: 'collectors', icon: CloudDownload }, { path: '/integrations', key: 'integrations', icon: Cable }, { path: '/imports', key: 'imports', icon: ArrowDownToLine }, { path: '/settings', key: 'settings', icon: Settings }] },
]

export function AppProviders({ user, setUser, children }: { user: User; setUser: (user: User | null) => void; children: ReactNode }) {
  const [filters, setFilters] = useState<Filters>(defaultFilters)
  const query = useMemo(() => { const params = new URLSearchParams(); Object.entries(filters).forEach(([key, value]) => { if (value) params.set(key, value) }); return params.toString() }, [filters])
  useEffect(() => { setDisplayTimezone(user.timezone) }, [user.timezone])
  return <AppContext.Provider value={{ user, setUser, filters, setFilters, query }}>{children}</AppContext.Provider>
}

export function Layout() {
  const { user, setUser, filters, setFilters } = useApp()
  const { t, locale, setLocale } = useI18n()
  const [collapsed, setCollapsed] = useState(() => localStorage.getItem('agentbench.sidebar') === 'collapsed')
  const [mobile, setMobile] = useState(false)
  const [filterOpen, setFilterOpen] = useState(false)
  const [commands, setCommands] = useState(false)
  const [commandQuery, setCommandQuery] = useState('')
  const [theme, setTheme] = useState<Theme>(() => (localStorage.getItem('agentbench.theme') as Theme) || 'dark')
  const navigate = useNavigate()
  const location = useLocation()
  const queryClient = useQueryClient()
  const commandInput = useRef<HTMLInputElement>(null)
  const { data: projects } = useQuery({ queryKey: ['projects'], queryFn: () => api<{ items: Project[] }>('/projects') })
  useEffect(() => { localStorage.setItem('agentbench.theme', theme); applyTheme(theme) }, [theme])
  useEffect(() => { const media = window.matchMedia('(prefers-color-scheme: dark)'); const listener = () => theme === 'system' && applyTheme(theme); media.addEventListener('change', listener); return () => media.removeEventListener('change', listener) }, [theme])
  useEffect(() => { setMobile(false); window.scrollTo(0, 0) }, [location.pathname])
  useEffect(() => {
    const listener = (event: KeyboardEvent) => { if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'k') { event.preventDefault(); setCommands(true); setTimeout(() => commandInput.current?.focus(), 50) } if (event.key === 'Escape') { setFilterOpen(false); setCommands(false); setMobile(false) } }
    window.addEventListener('keydown', listener); return () => window.removeEventListener('keydown', listener)
  }, [])
  useEffect(() => {
    const events = new EventSource('/api/v1/live')
    let last = 0
    events.addEventListener('update', () => { const now = Date.now(); if (now - last > 2000) { last = now; void queryClient.invalidateQueries({ queryKey: ['overview'] }); void queryClient.invalidateQueries({ queryKey: ['live-sessions'] }) } })
    return () => events.close()
  }, [queryClient])
  const logout = async () => { try { await api('/auth/logout', { method: 'POST' }) } finally { setUser(null); window.location.replace('/login') } }
  const toggleCollapsed = () => { const next = !collapsed; setCollapsed(next); localStorage.setItem('agentbench.sidebar', next ? 'collapsed' : 'expanded') }
  const allNav = navGroups.flatMap((group) => group.items)
  const filteredCommands = allNav.filter((item) => t(item.key).toLowerCase().includes(commandQuery.toLowerCase()))
  return <div className={collapsed ? 'app-shell sidebar-collapsed' : 'app-shell'}>
    <a className="skip-link" href="#main-content">Skip to content</a>
    {mobile && <button className="mobile-scrim" aria-label="Close navigation" onClick={() => setMobile(false)} />}
    <aside className={mobile ? 'sidebar mobile-open' : 'sidebar'} aria-label={t('navigation')}>
      <div className="brand"><div className="brand-mark"><span /><span /><span /></div><div className="brand-name">Agent<span>Bench</span></div><Button variant="ghost" size="sm" className="mobile-close" onClick={() => setMobile(false)} aria-label="Close navigation"><X size={18} /></Button></div>
      <nav className="nav-scroll">{navGroups.map((group) => <div className="nav-group" key={group.label}><div className="nav-label">{group.label}</div>{group.items.map((item) => { const Icon = item.icon; return <NavLink end={item.path === '/'} to={item.path} key={item.path} className={({ isActive }) => isActive ? 'nav-item active' : 'nav-item'} title={collapsed ? t(item.key) : undefined}><Icon size={17} strokeWidth={1.8} /><span>{t(item.key)}</span></NavLink> })}</div>)}{['owner', 'admin'].includes(user.role) && <div className="nav-group"><div className="nav-label">System</div><NavLink to="/admin" className={({ isActive }) => isActive ? 'nav-item active' : 'nav-item'}><ShieldCheck size={17} /><span>{t('admin')}</span></NavLink></div>}</nav>
      <div className="sidebar-footer"><NavLink to="/welcome" className="nav-item"><ShieldCheck size={17} /><span>{t('welcome')}</span></NavLink><button className="collapse-button" onClick={toggleCollapsed} aria-label={collapsed ? 'Expand sidebar' : 'Collapse sidebar'}><ChevronLeft size={16} /><span>Collapse</span></button></div>
    </aside>
    <div className="main-shell">
      <header className="topbar"><div className="topbar-left"><Button variant="ghost" size="sm" className="mobile-menu" onClick={() => setMobile(true)} aria-label="Open navigation"><Menu size={20} /></Button><button className="command-trigger" onClick={() => setCommands(true)}><Search size={15} /><span>Jump to…</span><kbd>⌘ K</kbd></button></div><div className="topbar-right"><div className="live-indicator"><span />System operational</div><Button variant={Object.values(filters).some((value, index) => index > 1 && value) ? 'primary' : 'secondary'} size="sm" onClick={() => setFilterOpen(!filterOpen)} aria-expanded={filterOpen}><ChartNoAxesCombined size={15} />Filters</Button><select className="compact-select" aria-label={t('theme')} value={theme} onChange={(event) => setTheme(event.target.value as Theme)}><option value="dark">Dark</option><option value="light">Light</option><option value="system">System</option></select><Button variant="ghost" size="sm" aria-label={t('language')} onClick={() => setLocale(locale === 'en' ? 'ro' : 'en')}>{locale.toUpperCase()}</Button><div className="user-menu"><span className="avatar">{user.email.slice(0, 1).toUpperCase()}</span><button onClick={logout} title={t('signOut')}><span className="user-email">{user.email}</span></button></div></div></header>
      {filterOpen && <div className="filter-panel"><div className="filter-grid"><label>From<input type="date" value={filters.from} onChange={(e) => setFilters({ ...filters, from: e.target.value })} /></label><label>To<input type="date" value={filters.to} onChange={(e) => setFilters({ ...filters, to: e.target.value })} /></label><label>Provider<input value={filters.provider} placeholder="All providers" onChange={(e) => setFilters({ ...filters, provider: e.target.value })} /></label><label>Model<input value={filters.model} placeholder="All models" onChange={(e) => setFilters({ ...filters, model: e.target.value })} /></label><label>Harness<select value={filters.harness} onChange={(e) => setFilters({ ...filters, harness: e.target.value })}><option value="">All harnesses</option><option value="opencode">OpenCode</option><option value="claude-code">Claude Code</option><option value="gemini-cli">Gemini CLI</option><option value="codex-cli">Codex CLI</option></select></label><label>Project<select value={filters.project} onChange={(e) => setFilters({ ...filters, project: e.target.value })}><option value="">All projects</option>{projects?.items.map((project) => <option key={project.id} value={project.id}>{project.alias}</option>)}</select></label><Button variant="ghost" onClick={() => setFilters(defaultFilters())}>Reset filters</Button></div></div>}
      <main id="main-content" className="main-content" tabIndex={-1}><Outlet /></main>
      <footer className="app-footer"><span>AgentBench · self-hosted observability</span><span>{t('notProductivity')}</span></footer>
    </div>
    <Dialog open={commands} onClose={() => setCommands(false)} title="Navigate AgentBench"><input ref={commandInput} className="command-input" value={commandQuery} onChange={(e) => setCommandQuery(e.target.value)} placeholder="Type a destination…" /> <div className="command-results">{filteredCommands.map((item) => { const Icon = item.icon; return <button key={item.path} onClick={() => { navigate(item.path); setCommands(false); setCommandQuery('') }}><Icon size={17} />{t(item.key)}<span>↵</span></button> })}</div></Dialog>
  </div>
}

export function ThemeIcon({ theme }: { theme: Theme }) { return theme === 'dark' ? <Moon /> : theme === 'light' ? <Sun /> : <SunMoon /> }
