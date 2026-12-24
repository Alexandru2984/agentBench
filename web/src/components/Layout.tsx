import { createContext, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom'
import {
  Activity, ArrowDownToLine, Bell, Bookmark, Cable, ChartNoAxesCombined, CheckCheck, ChevronLeft,
  CloudDownload, Code2, CreditCard, Database, Download, FlaskConical, Gauge, HardDrive, Menu,
  Moon, PanelsTopLeft, Search, Settings, ShieldAlert, ShieldCheck, Sun, SunMoon, Trash2, X,
  type LucideIcon,
} from 'lucide-react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, deleteRequest, jsonBody } from '../lib/api'
import { formatDate } from '../lib/format'
import { useI18n, setDisplayTimezone, type MessageKey } from '../lib/i18n'
import type { Project, SavedView, User } from '../lib/types'
import { Badge, Button, Dialog } from './ui'

export interface Filters {
  from: string
  to: string
  provider: string
  model: string
  harness: string
  project: string
  host: string
}

const daysAgoISO = (days: number) => {
  const date = new Date()
  date.setDate(date.getDate() - days)
  return date.toISOString().slice(0, 10)
}

const todayISO = () => new Date().toISOString().slice(0, 10)

const ytdStartISO = () => `${new Date().getUTCFullYear()}-01-01`

const defaultFilters = (): Filters => ({
  from: daysAgoISO(30),
  to: todayISO(),
  provider: '',
  model: '',
  harness: '',
  project: '',
  host: '',
})

interface AppContextValue {
  user: User
  setUser: (user: User | null) => void
  filters: Filters
  setFilters: (filters: Filters) => void
  query: string
}

const AppContext = createContext<AppContextValue | null>(null)
export const useApp = () => {
  const value = useContext(AppContext)
  if (!value) throw new Error('App context missing')
  return value
}
export const useFilterQuery = () => useApp().query
export const useIsAdmin = () => ['owner', 'admin'].includes(useApp().user.role)

type Theme = 'dark' | 'light' | 'system'
function applyTheme(theme: Theme) {
  const dark = theme === 'dark' || (theme === 'system' && window.matchMedia('(prefers-color-scheme: dark)').matches)
  document.documentElement.classList.toggle('dark', dark)
  document.documentElement.style.colorScheme = dark ? 'dark' : 'light'
}

const navGroups: { label: string; items: { path: string; key: MessageKey; icon: LucideIcon }[] }[] = [
  {
    label: 'Observe',
    items: [
      { path: '/', key: 'overview', icon: Gauge },
      { path: '/live', key: 'live', icon: Activity },
      { path: '/sessions', key: 'sessions', icon: PanelsTopLeft },
      { path: '/resources', key: 'resources', icon: HardDrive },
    ],
  },
  {
    label: 'Analyze',
    items: [
      { path: '/analytics/tokens', key: 'tokens', icon: ChartNoAxesCombined },
      { path: '/analytics/models', key: 'models', icon: Code2 },
      { path: '/projects', key: 'projects', icon: Database },
      { path: '/benchmarks', key: 'benchmarks', icon: FlaskConical },
      { path: '/quality', key: 'quality', icon: ShieldCheck },
    ],
  },
  {
    label: 'Value',
    items: [
      { path: '/subscriptions', key: 'subscriptions', icon: CreditCard },
      { path: '/budgets', key: 'budgets', icon: ShieldAlert },
      { path: '/quotas', key: 'quotas', icon: Activity },
      { path: '/pricing', key: 'pricing', icon: CreditCard },
    ],
  },
  {
    label: 'Operate',
    items: [
      { path: '/collectors', key: 'collectors', icon: CloudDownload },
      { path: '/integrations', key: 'integrations', icon: Cable },
      { path: '/imports', key: 'imports', icon: ArrowDownToLine },
      { path: '/settings', key: 'settings', icon: Settings },
    ],
  },
]

interface NotificationItem {
  id: string
  severity: string
  title: string
  message: string
  read_at: string | null
  created_at: string
}

export function AppProviders({ user, setUser, children }: { user: User; setUser: (user: User | null) => void; children: ReactNode }) {
  const [filters, setFilters] = useState<Filters>(defaultFilters)
  const query = useMemo(() => {
    const params = new URLSearchParams()
    Object.entries(filters).forEach(([key, value]) => {
      if (value) params.set(key, value)
    })
    return params.toString()
  }, [filters])
  useEffect(() => {
    setDisplayTimezone(user.timezone)
  }, [user.timezone])
  return <AppContext.Provider value={{ user, setUser, filters, setFilters, query }}>{children}</AppContext.Provider>
}

export function Layout() {
  const { user, setUser, filters, setFilters, query } = useApp()
  const { t, locale, setLocale } = useI18n()
  const [collapsed, setCollapsed] = useState(() => localStorage.getItem('agentbench.sidebar') === 'collapsed')
  const [mobile, setMobile] = useState(false)
  const [filterOpen, setFilterOpen] = useState(false)
  const [notifOpen, setNotifOpen] = useState(false)
  const [commands, setCommands] = useState(false)
  const [commandQuery, setCommandQuery] = useState('')
  const [selectedCmd, setSelectedCmd] = useState(0)
  const [saveViewName, setSaveViewName] = useState('')
  const [sseState, setSseState] = useState<'live' | 'reconnecting' | 'polling'>('live')
  const [theme, setTheme] = useState<Theme>(() => (localStorage.getItem('agentbench.theme') as Theme) || 'dark')
  const navigate = useNavigate()
  const location = useLocation()
  const queryClient = useQueryClient()
  const commandInput = useRef<HTMLInputElement>(null)

  const { data: projects } = useQuery({ queryKey: ['projects'], queryFn: () => api<{ items: Project[] }>('/projects') })
  const { data: notifications } = useQuery({
    queryKey: ['notifications'],
    queryFn: () => api<{ items: NotificationItem[] }>('/notifications'),
    refetchInterval: 60000,
  })
  const { data: savedViews } = useQuery({
    queryKey: ['saved-views'],
    queryFn: () => api<{ items: SavedView[] }>('/saved-views'),
  })

  const markRead = useMutation({
    mutationFn: (id: string) => api(`/notifications/${id}/read`, jsonBody({})),
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: ['notifications'] }),
  })
  const markAllRead = useMutation({
    mutationFn: () => api('/notifications/read-all', jsonBody({})),
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: ['notifications'] }),
  })
  const saveView = useMutation({
    mutationFn: (name: string) => api('/saved-views', jsonBody({ name, route: location.pathname.startsWith('/sessions/') ? '/sessions' : location.pathname, filters })),
    onSuccess: () => {
      setSaveViewName('')
      void queryClient.invalidateQueries({ queryKey: ['saved-views'] })
    },
  })
  const removeView = useMutation({
    mutationFn: (id: string) => api(`/saved-views/${id}`, deleteRequest),
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: ['saved-views'] }),
  })

  useEffect(() => {
    localStorage.setItem('agentbench.theme', theme)
    applyTheme(theme)
  }, [theme])

  useEffect(() => {
    const media = window.matchMedia('(prefers-color-scheme: dark)')
    const listener = () => theme === 'system' && applyTheme(theme)
    media.addEventListener('change', listener)
    return () => media.removeEventListener('change', listener)
  }, [theme])

  useEffect(() => {
    setMobile(false)
    setNotifOpen(false)
    window.scrollTo(0, 0)
  }, [location.pathname])

  useEffect(() => {
    const listener = (event: KeyboardEvent) => {
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'k') {
        event.preventDefault()
        setCommands(true)
        setSelectedCmd(0)
        setTimeout(() => commandInput.current?.focus(), 50)
      }
      if (event.key === 'Escape') {
        setFilterOpen(false)
        setCommands(false)
        setMobile(false)
        setNotifOpen(false)
      }
    }
    window.addEventListener('keydown', listener)
    return () => window.removeEventListener('keydown', listener)
  }, [])

  useEffect(() => {
    if (typeof EventSource === 'undefined') {
      setSseState('polling')
      return
    }
    const events = new EventSource('/api/v1/live')
    let last = 0
    events.onopen = () => setSseState('live')
    events.onerror = () => setSseState(events.readyState === EventSource.CLOSED ? 'polling' : 'reconnecting')
    events.addEventListener('update', () => {
      setSseState('live')
      const now = Date.now()
      if (now - last > 2000) {
        last = now
        void queryClient.invalidateQueries({ queryKey: ['overview'] })
        void queryClient.invalidateQueries({ queryKey: ['insights'] })
        void queryClient.invalidateQueries({ queryKey: ['live-sessions'] })
        void queryClient.invalidateQueries({ queryKey: ['budgets'] })
      }
    })
    return () => events.close()
  }, [queryClient])

  const logout = async () => {
    try {
      await api('/auth/logout', { method: 'POST' })
    } finally {
      setUser(null)
      window.location.replace('/login')
    }
  }

  const toggleCollapsed = () => {
    const next = !collapsed
    setCollapsed(next)
    localStorage.setItem('agentbench.sidebar', next ? 'collapsed' : 'expanded')
  }

  const applySavedView = (view: SavedView) => {
    setFilters({ ...defaultFilters(), ...view.filters })
    navigate(view.route || '/')
    setFilterOpen(false)
  }

  const allNav = navGroups.flatMap((group) => group.items)
  const commandItems = useMemo(() => {
    const q = commandQuery.trim().toLowerCase()
    const navEntries = allNav.map((item) => ({
      id: `nav:${item.path}`,
      label: t(item.key),
      group: 'Page',
      icon: item.icon,
      run: () => navigate(item.path),
    }))
    const viewEntries = (savedViews?.items ?? []).map((view) => ({
      id: `view:${view.id}`,
      label: `View: ${view.name}`,
      group: 'Saved view',
      icon: Bookmark,
      run: () => applySavedView(view),
    }))
    const quickActions = [
      { id: 'act:theme', label: `Switch theme (current: ${theme})`, group: 'Action', icon: SunMoon, run: () => setTheme(theme === 'dark' ? 'light' : 'dark') },
      { id: 'act:lang', label: `Switch language (${locale === 'en' ? 'Română' : 'English'})`, group: 'Action', icon: Code2, run: () => setLocale(locale === 'en' ? 'ro' : 'en') },
      { id: 'act:filters', label: filterOpen ? 'Close filter bar' : 'Open filter bar', group: 'Action', icon: ChartNoAxesCombined, run: () => setFilterOpen(!filterOpen) },
      { id: 'act:csv', label: 'Export filtered usage CSV', group: 'Export', icon: Download, run: () => { window.location.assign(`/api/v1/export/usage.csv?${query}`) } },
      { id: 'act:json', label: 'Export filtered JSON report', group: 'Export', icon: Download, run: () => { window.location.assign(`/api/v1/export/report.json?${query}`) } },
    ]
    return [...navEntries, ...viewEntries, ...quickActions].filter((item) => !q || item.label.toLowerCase().includes(q) || item.group.toLowerCase().includes(q))
  }, [allNav, commandQuery, filterOpen, locale, navigate, query, savedViews, setLocale, t, theme])

  const unreadCount = useMemo(() => (notifications?.items ?? []).filter((n) => !n.read_at).length, [notifications])
  const hasActiveFilters = Object.entries(filters).some(([k, v]) => k !== 'from' && k !== 'to' && Boolean(v))

  const datePresets = [
    { label: 'Today', from: todayISO(), to: todayISO() },
    { label: '7D', from: daysAgoISO(7), to: todayISO() },
    { label: '14D', from: daysAgoISO(14), to: todayISO() },
    { label: '30D', from: daysAgoISO(30), to: todayISO() },
    { label: '90D', from: daysAgoISO(90), to: todayISO() },
    { label: 'YTD', from: ytdStartISO(), to: todayISO() },
  ]

  return (
    <div className={collapsed ? 'app-shell sidebar-collapsed' : 'app-shell'}>
      <a className="skip-link" href="#main-content">Skip to content</a>
      {mobile && <button className="mobile-scrim" aria-label="Close navigation" onClick={() => setMobile(false)} />}
      <aside className={mobile ? 'sidebar mobile-open' : 'sidebar'} aria-label={t('navigation')}>
        <div className="brand">
          <div className="brand-mark"><span /><span /><span /></div>
          <div className="brand-name">Agent<span>Bench</span></div>
          <Button variant="ghost" size="sm" className="mobile-close" onClick={() => setMobile(false)} aria-label="Close navigation"><X size={18} /></Button>
        </div>
        <nav className="nav-scroll">
          {navGroups.map((group) => (
            <div className="nav-group" key={group.label}>
              <div className="nav-label">{group.label}</div>
              {group.items.map((item) => {
                const Icon = item.icon
                return (
                  <NavLink end={item.path === '/'} to={item.path} key={item.path} className={({ isActive }) => (isActive ? 'nav-item active' : 'nav-item')} title={collapsed ? t(item.key) : undefined}>
                    <Icon size={17} strokeWidth={1.8} />
                    <span>{t(item.key)}</span>
                  </NavLink>
                )
              })}
            </div>
          ))}
          {['owner', 'admin'].includes(user.role) && (
            <div className="nav-group">
              <div className="nav-label">System</div>
              <NavLink to="/admin" className={({ isActive }) => (isActive ? 'nav-item active' : 'nav-item')}>
                <ShieldCheck size={17} />
                <span>{t('admin')}</span>
              </NavLink>
            </div>
          )}
        </nav>
        <div className="sidebar-footer">
          <NavLink to="/welcome" className="nav-item"><ShieldCheck size={17} /><span>{t('welcome')}</span></NavLink>
          <button className="collapse-button" onClick={toggleCollapsed} aria-label={collapsed ? 'Expand sidebar' : 'Collapse sidebar'}>
            <ChevronLeft size={16} /><span>Collapse</span>
          </button>
        </div>
      </aside>

      <div className="main-shell">
        <header className="topbar">
          <div className="topbar-left">
            <Button variant="ghost" size="sm" className="mobile-menu" onClick={() => setMobile(true)} aria-label="Open navigation"><Menu size={20} /></Button>
            <button className="command-trigger" onClick={() => { setCommands(true); setSelectedCmd(0) }}>
              <Search size={15} /><span>Jump to…</span><kbd>⌘ K</kbd>
            </button>
          </div>
          <div className="topbar-right">
            <div className={`live-indicator sse-${sseState}`} title="Real-time SSE stream with 30-second polling fallback">
              <span />{sseState === 'live' ? 'Live SSE' : sseState === 'reconnecting' ? 'Reconnecting…' : 'Polling'}
            </div>
            <Button variant={hasActiveFilters ? 'primary' : 'secondary'} size="sm" onClick={() => setFilterOpen(!filterOpen)} aria-expanded={filterOpen}>
              <ChartNoAxesCombined size={15} />Filters
            </Button>
            <div className="notif-anchor">
              <Button variant="ghost" size="sm" aria-label={t('notifications')} aria-expanded={notifOpen} onClick={() => setNotifOpen(!notifOpen)} className="notif-btn">
                <Bell size={16} />
                {unreadCount > 0 && <span className="notif-badge">{unreadCount > 9 ? '9+' : unreadCount}</span>}
              </Button>
              {notifOpen && (
                <div className="notif-popover" role="region" aria-label={t('notifications')}>
                  <div className="notif-popover-head">
                    <strong>{t('notifications')}</strong>
                    {unreadCount > 0 && (
                      <Button variant="ghost" size="sm" onClick={() => markAllRead.mutate()}>
                        <CheckCheck size={14} />{t('markAllRead')}
                      </Button>
                    )}
                  </div>
                  <div className="notif-popover-list">
                    {!notifications?.items.length ? (
                      <p className="muted-text notif-empty">No alerts yet. Collector, renewal and budget alerts appear here.</p>
                    ) : (
                      notifications.items.slice(0, 8).map((item) => (
                        <div key={item.id} className={item.read_at ? 'notif-item' : 'notif-item unread'}>
                          <div className="notif-item-top">
                            <Badge tone={item.severity === 'critical' ? 'bad' : item.severity === 'warning' ? 'warn' : 'info'}>{item.severity}</Badge>
                            <small>{formatDate(item.created_at)}</small>
                          </div>
                          <strong>{item.title}</strong>
                          <p>{item.message}</p>
                          {!item.read_at && <Button variant="ghost" size="sm" onClick={() => markRead.mutate(item.id)}>Mark read</Button>}
                        </div>
                      ))
                    )}
                  </div>
                  <div className="notif-popover-foot">
                    <button type="button" className="text-link" onClick={() => { setNotifOpen(false); navigate('/settings') }}>View all in Settings →</button>
                  </div>
                </div>
              )}
            </div>
            <select className="compact-select" aria-label={t('theme')} value={theme} onChange={(event) => setTheme(event.target.value as Theme)}>
              <option value="dark">Dark</option>
              <option value="light">Light</option>
              <option value="system">System</option>
            </select>
            <Button variant="ghost" size="sm" aria-label={t('language')} onClick={() => setLocale(locale === 'en' ? 'ro' : 'en')}>{locale.toUpperCase()}</Button>
            <div className="user-menu">
              <span className="avatar">{user.email.slice(0, 1).toUpperCase()}</span>
              <button onClick={logout} title={t('signOut')}><span className="user-email">{user.email}</span></button>
            </div>
          </div>
        </header>

        {filterOpen && (
          <div className="filter-panel">
            <div className="filter-presets">
              <span className="filter-preset-label">Range</span>
              {datePresets.map((preset) => {
                const active = filters.from === preset.from && filters.to === preset.to
                return (
                  <button
                    key={preset.label}
                    type="button"
                    className={active ? 'preset-pill active' : 'preset-pill'}
                    onClick={() => setFilters({ ...filters, from: preset.from, to: preset.to })}
                  >
                    {preset.label}
                  </button>
                )
              })}
              <div className="saved-views-inline">
                {savedViews?.items.map((view) => (
                  <span key={view.id} className="saved-view-chip">
                    <button type="button" onClick={() => applySavedView(view)}><Bookmark size={11} />{view.name}</button>
                    <button type="button" aria-label={`Delete view ${view.name}`} onClick={() => removeView.mutate(view.id)}><Trash2 size={11} /></button>
                  </span>
                ))}
                <form
                  className="save-view-form"
                  onSubmit={(e) => {
                    e.preventDefault()
                    if (saveViewName.trim()) saveView.mutate(saveViewName.trim())
                  }}
                >
                  <input
                    value={saveViewName}
                    onChange={(e) => setSaveViewName(e.target.value)}
                    placeholder="Save view as…"
                    maxLength={80}
                    aria-label="Save current view name"
                  />
                  <Button type="submit" size="sm" variant="secondary" disabled={!saveViewName.trim() || saveView.isPending}>Save</Button>
                </form>
              </div>
            </div>
            <div className="filter-grid">
              <label>From<input type="date" value={filters.from} onChange={(e) => setFilters({ ...filters, from: e.target.value })} /></label>
              <label>To<input type="date" value={filters.to} onChange={(e) => setFilters({ ...filters, to: e.target.value })} /></label>
              <label>Provider<input value={filters.provider} placeholder="All providers" onChange={(e) => setFilters({ ...filters, provider: e.target.value })} /></label>
              <label>Model<input value={filters.model} placeholder="All models" onChange={(e) => setFilters({ ...filters, model: e.target.value })} /></label>
              <label>
                Harness
                <select value={filters.harness} onChange={(e) => setFilters({ ...filters, harness: e.target.value })}>
                  <option value="">All harnesses</option>
                  <option value="opencode">OpenCode</option>
                  <option value="claude-code">Claude Code</option>
                  <option value="gemini-cli">Gemini CLI</option>
                  <option value="codex-cli">Codex CLI</option>
                </select>
              </label>
              <label>
                Project
                <select value={filters.project} onChange={(e) => setFilters({ ...filters, project: e.target.value })}>
                  <option value="">All projects</option>
                  {projects?.items.map((project) => <option key={project.id} value={project.id}>{project.alias}</option>)}
                </select>
              </label>
              <Button variant="ghost" onClick={() => setFilters(defaultFilters())}>Reset filters</Button>
            </div>
          </div>
        )}

        <main id="main-content" className="main-content" tabIndex={-1}><Outlet /></main>
        <footer className="app-footer">
          <span>AgentBench · self-hosted observability</span>
          <span>{t('notProductivity')}</span>
        </footer>
      </div>

      <nav className="mobile-bottom-nav" aria-label="Quick mobile navigation">
        {[
          { path: '/', label: t('overview'), icon: Gauge },
          { path: '/live', label: t('live'), icon: Activity },
          { path: '/sessions', label: t('sessions'), icon: PanelsTopLeft },
          { path: '/analytics/tokens', label: t('tokens'), icon: ChartNoAxesCombined },
        ].map((item) => {
          const Icon = item.icon
          const active = item.path === '/' ? location.pathname === '/' : location.pathname.startsWith(item.path)
          return (
            <button key={item.path} type="button" className={active ? 'mobile-tab active' : 'mobile-tab'} aria-current={active ? 'page' : undefined} onClick={() => navigate(item.path)}>
              <Icon size={18} />
              <span>{item.label}</span>
            </button>
          )
        })}
        <button type="button" className={mobile ? 'mobile-tab active' : 'mobile-tab'} onClick={() => setMobile(true)}>
          <Menu size={18} />
          <span>More</span>
        </button>
      </nav>

      <Dialog open={commands} onClose={() => setCommands(false)} title="Navigate AgentBench">
        <input
          ref={commandInput}
          className="command-input"
          value={commandQuery}
          onChange={(e) => { setCommandQuery(e.target.value); setSelectedCmd(0) }}
          onKeyDown={(e) => {
            if (e.key === 'ArrowDown') { e.preventDefault(); setSelectedCmd((i) => Math.min(commandItems.length - 1, i + 1)) }
            else if (e.key === 'ArrowUp') { e.preventDefault(); setSelectedCmd((i) => Math.max(0, i - 1)) }
            else if (e.key === 'Enter' && commandItems[selectedCmd]) {
              e.preventDefault()
              commandItems[selectedCmd].run()
              setCommands(false)
              setCommandQuery('')
            }
          }}
          placeholder="Type a page, saved view or action…"
        />
        <div className="command-results">
          {commandItems.map((item, idx) => {
            const Icon = item.icon
            return (
              <button
                key={item.id}
                type="button"
                className={idx === selectedCmd ? 'command-active' : undefined}
                onMouseEnter={() => setSelectedCmd(idx)}
                onClick={() => { item.run(); setCommands(false); setCommandQuery('') }}
              >
                <Icon size={16} />
                <strong>{item.label}</strong>
                <small>{item.group}</small>
                <span>↵</span>
              </button>
            )
          })}
          {!commandItems.length && <p className="muted-text notif-empty">No matching destinations or actions.</p>}
        </div>
      </Dialog>
    </div>
  )
}

export function ThemeIcon({ theme }: { theme: Theme }) {
  return theme === 'dark' ? <Moon /> : theme === 'light' ? <Sun /> : <SunMoon />
}
