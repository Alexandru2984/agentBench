import { createContext, useContext, useDeferredValue, useEffect, useMemo, useRef, useState, type MouseEvent, type ReactNode } from 'react'
import { Link, NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom'
import {
  Activity, ArrowDownToLine, Bell, Bookmark, Cable, CalendarHeart, ChartNoAxesCombined, CheckCheck, ChevronLeft,
  CloudDownload, Code2, CreditCard, Database, Download, FlaskConical, Gauge, HardDrive, Info, LogOut, Menu,
  PanelsTopLeft, Search, Settings, ShieldAlert, ShieldCheck, SlidersHorizontal, SunMoon, Tags, Trash2, X,
  type LucideIcon,
} from 'lucide-react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, deleteRequest, exportURL, isDemo, jsonBody } from '../lib/api'
import { calendarDay, formatDate } from '../lib/format'
import { useI18n, setDisplayTimezone, type Locale, type MessageKey } from '../lib/i18n'
import { applyTheme, storedTheme, type Theme } from '../lib/theme'
import type { Project, SavedView, SessionItem, User } from '../lib/types'
import { Badge, BrandMark, Button, Dialog } from './ui'
import { tr, trn, trServer } from '../lib/translate'

export interface Filters {
  from: string
  to: string
  provider: string
  model: string
  harness: string
  project: string
  host: string
}

const defaultFilters = (): Filters => ({
  from: calendarDay(30),
  to: calendarDay(),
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

// Pages whose numbers follow the global date range and filters.
const filteredRoutes = new Set(['/', '/sessions', '/resources', '/analytics/tokens', '/analytics/models', '/projects', '/subscriptions', '/imports'])
const closePopover = (event: MouseEvent<HTMLElement>) => event.currentTarget.closest<HTMLElement>('[popover]')?.hidePopover()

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
      { path: '/year', key: 'year', icon: CalendarHeart },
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
      { path: '/quotas', key: 'quotas', icon: Gauge },
      { path: '/pricing', key: 'pricing', icon: Tags },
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
  const [filters, setFilters] = useState<Filters>(() => {
    setDisplayTimezone(user.timezone)
    return defaultFilters()
  })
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
  const [commands, setCommands] = useState(false)
  const [commandQuery, setCommandQuery] = useState('')
  const [selectedCmd, setSelectedCmd] = useState(0)
  const [saveViewName, setSaveViewName] = useState('')
  const [sseState, setSseState] = useState<'live' | 'reconnecting' | 'polling'>('live')
  const [theme, setTheme] = useState<Theme>(storedTheme)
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
    setMobile(false)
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
          }
    }
    window.addEventListener('keydown', listener)
    return () => window.removeEventListener('keydown', listener)
  }, [])

  useEffect(() => {
    if (isDemo) return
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
    if (isDemo) return window.location.assign('/welcome')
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
  const sessionSearch = useDeferredValue(commandQuery.trim())
  const { data: foundSessions } = useQuery({
    queryKey: ['command-sessions', sessionSearch],
    queryFn: () => api<{ items: SessionItem[] }>(`/sessions?page_size=5&sort=last_event_at&q=${encodeURIComponent(sessionSearch)}`),
    enabled: commands && sessionSearch.length > 1,
  })
  const commandItems = useMemo(() => {
    const q = commandQuery.trim().toLowerCase()
    const navEntries = allNav.map((item) => ({
      id: `nav:${item.path}`,
      label: t(item.key),
      group: tr('Page'),
      icon: item.icon,
      run: () => navigate(item.path),
    }))
    const viewEntries = (savedViews?.items ?? []).map((view) => ({
      id: `view:${view.id}`,
      label: tr('View: {name}', { name: view.name }),
      group: tr('Saved view'),
      icon: Bookmark,
      run: () => applySavedView(view),
    }))
    const sessionEntries = (sessionSearch.length > 1 ? foundSessions?.items ?? [] : []).map((session) => ({
      id: `session:${session.id}`,
      label: `${session.model || session.external_id}, ${formatDate(session.last_event_at)}`,
      group: tr('Session'),
      icon: PanelsTopLeft,
      run: () => navigate(`/sessions/${session.id}`),
    }))
    const quickActions = [
      { id: 'act:theme', label: tr('Switch theme (current: {theme})', { theme: tr(theme) }), group: tr('Action'), icon: SunMoon, run: () => setTheme(theme === 'dark' ? 'light' : 'dark') },
      { id: 'act:lang', label: tr('Switch language ({language})', { language: locale === 'en' ? 'Română' : 'English' }), group: tr('Action'), icon: Code2, run: () => setLocale(locale === 'en' ? 'ro' : 'en') },
      { id: 'act:filters', label: filterOpen ? tr('Close filter bar') : tr('Open filter bar'), group: tr('Action'), icon: ChartNoAxesCombined, run: () => setFilterOpen(!filterOpen) },
      ...(isDemo ? [] : [
        { id: 'act:csv', label: tr('Export filtered usage CSV'), group: tr('Export'), icon: Download, run: () => { window.location.assign(exportURL('usage.csv', query)) } },
        { id: 'act:json', label: tr('Export filtered JSON report'), group: tr('Export'), icon: Download, run: () => { window.location.assign(exportURL('report.json', query)) } },
      ]),
    ]
    const matching = [...navEntries, ...viewEntries, ...quickActions].filter((item) => !q || item.label.toLowerCase().includes(q) || item.group.toLowerCase().includes(q))
    return [...matching, ...sessionEntries]
  }, [allNav, commandQuery, foundSessions, sessionSearch, filterOpen, locale, navigate, query, savedViews, setLocale, t, theme])

  const unreadCount = useMemo(() => (notifications?.items ?? []).filter((n) => !n.read_at).length, [notifications])
  const activeFilters = Object.entries(filters).filter(([key, value]) => key !== 'from' && key !== 'to' && value).length
  const usesFilters = filteredRoutes.has(location.pathname)

  const datePresets = ([0, 7, 14, 30, 90, 365]).map((days) => ({ label: days ? trn(days, '{count} day', '{count} days') : tr('Today'), from: calendarDay(days), to: calendarDay() }))
  const activePreset = datePresets.find((preset) => preset.from === filters.from && preset.to === filters.to)

  return (
    <div className={collapsed ? 'app-shell sidebar-collapsed' : 'app-shell'}>
      <a className="skip-link" href="#main-content">{tr('Skip to content')}</a>
      {mobile && <button className="mobile-scrim" aria-label={tr('Close navigation')} onClick={() => setMobile(false)} />}
      <aside className={mobile ? 'sidebar mobile-open' : 'sidebar'} aria-label={t('navigation')}>
        <div className="brand">
          <BrandMark />
          <span className="brand-name">AgentBench</span>
          <Button variant="ghost" size="sm" className="mobile-close" onClick={() => setMobile(false)} aria-label={tr('Close navigation')}><X size={18} /></Button>
        </div>
        <nav className="nav-scroll">
          {navGroups.map((group) => (
            <div className="nav-group" key={group.label}>
              <div className="nav-label">{tr(group.label)}</div>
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
              <div className="nav-label">{tr('System')}</div>
              <NavLink to="/admin" className={({ isActive }) => (isActive ? 'nav-item active' : 'nav-item')}>
                <ShieldCheck size={17} />
                <span>{t('admin')}</span>
              </NavLink>
            </div>
          )}
        </nav>
        <div className="sidebar-footer">
          <button className="collapse-button" onClick={toggleCollapsed} aria-label={collapsed ? tr('Expand sidebar') : tr('Collapse sidebar')}>
            <ChevronLeft size={16} /><span>{tr('Collapse')}</span>
          </button>
        </div>
      </aside>

      <div className="main-shell">
        {isDemo && <div className="demo-bar"><span>{tr('Demo with invented data.')} <span className="demo-hint">{tr('Changes last until you reload.')}</span></span><a href="/welcome#setup">{tr('Set up your own')}</a></div>}
        <header className="topbar">
          <Button variant="ghost" size="sm" className="mobile-menu" onClick={() => setMobile(true)} aria-label={tr('Open navigation')}><Menu size={20} /></Button>
          <button type="button" className="command-trigger" aria-label={tr('Search or jump to')} onClick={() => { setCommands(true); setSelectedCmd(0) }}>
            <Search size={16} /><span>{tr('Search or jump to…')}</span><kbd>{/Mac|iPhone|iPad/.test(navigator.userAgent) ? '⌘ K' : 'Ctrl K'}</kbd>
          </button>
          <div className="topbar-right">
            {!isDemo && <span className={`live-indicator sse-${sseState}`} title={tr('New data appears as it is recorded. If the live stream drops, pages refresh every 30 seconds.')}>{sseState === 'live' ? tr('Live') : sseState === 'reconnecting' ? tr('Reconnecting') : tr('Polling')}</span>}
            {usesFilters && (
              <>
                <select className="compact-select" aria-label={tr('Date range')} value={activePreset?.label ?? 'custom'} onChange={(event) => { const preset = datePresets.find((item) => item.label === event.target.value); if (preset) setFilters({ ...filters, from: preset.from, to: preset.to }); else setFilterOpen(true) }}>
                  {datePresets.map((preset) => <option key={preset.label} value={preset.label}>{preset.label}</option>)}
                  <option value="custom">{tr('Custom…')}</option>
                </select>
                <Button variant="secondary" size="sm" className="filter-button" onClick={() => setFilterOpen(!filterOpen)} aria-label={tr('Filters')} aria-expanded={filterOpen}>
                  <SlidersHorizontal size={16} /><span>{tr('Filters')}</span>{activeFilters > 0 && <b>{activeFilters}</b>}
                </Button>
              </>
            )}
            <button type="button" className="icon-button" popoverTarget="notifications-popover" aria-label={t('notifications')}>
              <Bell size={18} />{unreadCount > 0 && <span className="notif-badge">{unreadCount > 9 ? '9+' : unreadCount}</span>}
            </button>
            <button type="button" className="avatar" popoverTarget="account-popover" aria-label={tr('Account')}>{user.email.slice(0, 1).toUpperCase()}</button>
          </div>
        </header>

        <div id="notifications-popover" popover="auto" className="popover" aria-label={t('notifications')}>
          <div className="popover-head">
            <strong>{t('notifications')}</strong>
            {unreadCount > 0 && <Button variant="ghost" size="sm" onClick={() => markAllRead.mutate()}><CheckCheck size={14} />{t('markAllRead')}</Button>}
          </div>
          <div className="notif-list">
            {!notifications?.items.length && <p className="empty-inline">{tr('No alerts yet. Budget, renewal and collector alerts appear here.')}</p>}
            {notifications?.items.slice(0, 8).map((item) => (
              <div key={item.id} className={item.read_at ? 'notif-item' : 'notif-item unread'}>
                <div><Badge tone={item.severity === 'critical' ? 'bad' : item.severity === 'warning' ? 'warn' : 'info'}>{tr(item.severity)}</Badge><small>{formatDate(item.created_at)}</small></div>
                <strong>{trServer(item.title)}</strong>
                <p>{trServer(item.message)}</p>
                {!item.read_at && <Button variant="ghost" size="sm" onClick={() => markRead.mutate(item.id)}>{tr('Mark read')}</Button>}
              </div>
            ))}
          </div>
          <Link to="/settings?tab=notifications" className="popover-foot" onClick={closePopover}>{tr('All notifications')}</Link>
        </div>

        <div id="account-popover" popover="auto" className="popover account" aria-label={tr('Account')}>
          <div className="popover-head"><strong>{user.email}</strong></div>
          <label><span>{t('theme')}</span>
            <select value={theme} onChange={(event) => setTheme(event.target.value as Theme)}><option value="system">{tr('System')}</option><option value="light">{tr('Light')}</option><option value="dark">{tr('Dark')}</option></select>
          </label>
          <label><span>{t('language')}</span>
            <select value={locale} onChange={(event) => void setLocale(event.target.value as Locale)}><option value="en">English</option><option value="ro">Română</option></select>
          </label>
          <Link to="/settings?tab=security" onClick={closePopover}><ShieldCheck size={16} />{tr('Security')}</Link>
          <a href="/welcome"><Info size={16} />{t('welcome')}</a>
          <button type="button" onClick={logout}><LogOut size={16} />{isDemo ? tr('Leave the demo') : t('signOut')}</button>
        </div>

        {filterOpen && usesFilters && (
          <div className="filter-panel">
            <div className="filter-views">
              <div className="saved-views-inline">
                {savedViews?.items.map((view) => (
                  <span key={view.id} className="saved-view-chip">
                    <button type="button" onClick={() => applySavedView(view)}><Bookmark size={11} />{view.name}</button>
                    <button type="button" aria-label={tr('Delete view {name}', { name: view.name })} onClick={() => removeView.mutate(view.id)}><Trash2 size={11} /></button>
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
                    placeholder={tr('Save view as…')}
                    maxLength={80}
                    aria-label={tr('Save current view name')}
                  />
                  <Button type="submit" size="sm" variant="secondary" disabled={!saveViewName.trim() || saveView.isPending}>{tr('Save')}</Button>
                </form>
              </div>
            </div>
            <div className="filter-grid">
              <label>{tr('From')}<input type="date" value={filters.from} onChange={(e) => setFilters({ ...filters, from: e.target.value })} /></label>
              <label>{tr('To')}<input type="date" value={filters.to} onChange={(e) => setFilters({ ...filters, to: e.target.value })} /></label>
              <label>{tr('Provider')}<input value={filters.provider} placeholder={tr('All providers')} onChange={(e) => setFilters({ ...filters, provider: e.target.value })} /></label>
              <label>{tr('Model')}<input value={filters.model} placeholder={tr('All models')} onChange={(e) => setFilters({ ...filters, model: e.target.value })} /></label>
              <label>
                {tr('Harness')}
                <select value={filters.harness} onChange={(e) => setFilters({ ...filters, harness: e.target.value })}>
                  <option value="">{tr('All harnesses')}</option>
                  <option value="opencode">OpenCode</option>
                  <option value="claude-code">Claude Code</option>
                  <option value="gemini-cli">Gemini CLI</option>
                  <option value="codex-cli">Codex CLI</option>
                </select>
              </label>
              <label>
                {tr('Project')}
                <select value={filters.project} onChange={(e) => setFilters({ ...filters, project: e.target.value })}>
                  <option value="">{tr('All projects')}</option>
                  {projects?.items.map((project) => <option key={project.id} value={project.id}>{project.alias}</option>)}
                </select>
              </label>
              <Button variant="ghost" onClick={() => setFilters(defaultFilters())}>{tr('Reset filters')}</Button>
            </div>
          </div>
        )}

        <main id="main-content" className="main-content" tabIndex={-1}><Outlet /></main>
        <footer className="app-footer">
          <span>{t('notProductivity')}</span>
        </footer>
      </div>

      <nav className="mobile-bottom-nav" aria-label={tr('Quick mobile navigation')}>
        {[
          { path: '/', label: t('overviewShort'), icon: Gauge },
          { path: '/live', label: t('liveShort'), icon: Activity },
          { path: '/sessions', label: t('sessions'), icon: PanelsTopLeft },
          { path: '/analytics/tokens', label: t('tokensShort'), icon: ChartNoAxesCombined },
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
          <span>{t('more')}</span>
        </button>
      </nav>

      <Dialog open={commands} onClose={() => setCommands(false)} title={tr('Search')}>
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
          placeholder={tr('Page, session, saved view or action')}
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
          {!commandItems.length && <p className="muted-text notif-empty">{tr('No matching destinations or actions.')}</p>}
        </div>
      </Dialog>
    </div>
  )
}
