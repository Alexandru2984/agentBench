import { createContext, useContext, useState, type ReactNode } from 'react'
import { setDisplayLocale, setDisplayTimezone } from './format'
import { loadLocale, type Locale } from './translate'

export const messages = {
  en: {
    overview: 'Overview',
    overviewShort: 'Overview',
    liveShort: 'Live',
    tokensShort: 'Tokens',
    more: 'More',
    live: 'Live activity',
    sessions: 'Sessions',
    tokens: 'Token analytics',
    models: 'Models & harnesses',
    year: 'Year in review',
    projects: 'Projects',
    resources: 'Resources',
    benchmarks: 'Benchmarks',
    subscriptions: 'Subscriptions',
    budgets: 'Budgets & alerts',
    quotas: 'Quota snapshots',
    pricing: 'Pricing',
    collectors: 'Collectors',
    integrations: 'Integrations',
    imports: 'Import & export',
    settings: 'Settings',
    admin: 'Administration',
    quality: 'Quality reports',
    signIn: 'Sign in',
    signOut: 'Sign out',
    search: 'Search',
    loading: 'Loading',
    noData: 'No telemetry in this range',
    noDataBody: 'Connect OpenCode, import an official export, or enroll a collector. Empty charts are never filled with demo statistics.',
    collectOpenCode: 'Collect OpenCode',
    last30Days: 'Last 30 days',
    from: 'From',
    to: 'To',
    apply: 'Apply',
    exportCSV: 'Export CSV',
    exportJSON: 'Export JSON',
    dataQuality: 'Data quality',
    observedUsage: 'Observed usage',
    notProductivity: 'Token volume, commits and tool calls describe activity — not productivity or code quality.',
    theme: 'Theme',
    language: 'Language',
    navigation: 'Navigation',
    close: 'Close',
    save: 'Save',
    cancel: 'Cancel',
    delete: 'Delete',
    retry: 'Retry',
    welcome: 'Public overview',
    dashboard: 'Dashboard',
    unknown: 'Unavailable',
    active: 'Recently observed',
    totalTokens: 'Processed tokens',
    cacheRead: 'Cache read',
    output: 'Output',
    input: 'Input',
    reasoning: 'Reasoning',
    sessionsObserved: 'Sessions observed',
    requestActivity: 'Request / step activity',
    apiCost: 'Harness-reported cost',
    monthlySpend: 'Monthly subscriptions',
    noRankings: 'Compare measurements without misleading rankings.',
    notifications: 'Notifications',
    markAllRead: 'Mark all read',
    savedViews: 'Saved views',
    English: 'English',
    Romanian: 'Romanian',
  },
  ro: {
    overview: 'Prezentare generală',
    overviewShort: 'General',
    liveShort: 'Live',
    tokensShort: 'Tokenuri',
    more: 'Mai mult',
    live: 'Activitate live',
    sessions: 'Sesiuni',
    tokens: 'Analiza tokenurilor',
    models: 'Modele și harness-uri',
    year: 'Anul în sinteză',
    projects: 'Proiecte',
    resources: 'Resurse',
    benchmarks: 'Benchmark-uri',
    subscriptions: 'Abonamente',
    budgets: 'Bugete și alerte',
    quotas: 'Cote',
    pricing: 'Prețuri',
    collectors: 'Colectoare',
    integrations: 'Integrări',
    imports: 'Import și export',
    settings: 'Setări',
    admin: 'Administrare',
    quality: 'Rapoarte de calitate',
    signIn: 'Autentificare',
    signOut: 'Deconectare',
    search: 'Căutare',
    loading: 'Se încarcă',
    noData: 'Nicio telemetrie în interval',
    noDataBody: 'Conectează OpenCode, importă un export oficial sau înregistrează un colector. Graficele goale nu sunt completate cu date inventate.',
    collectOpenCode: 'Colectare OpenCode',
    last30Days: 'Ultimele 30 de zile',
    from: 'De la',
    to: 'Până la',
    apply: 'Aplică',
    exportCSV: 'Export CSV',
    exportJSON: 'Export JSON',
    dataQuality: 'Calitatea datelor',
    observedUsage: 'Utilizare observată',
    notProductivity: 'Volumul de tokenuri, commituri și apeluri de unelte descrie activitatea, nu productivitatea sau calitatea codului.',
    theme: 'Temă',
    language: 'Limbă',
    navigation: 'Navigare',
    close: 'Închide',
    save: 'Salvează',
    cancel: 'Anulează',
    delete: 'Șterge',
    retry: 'Reîncearcă',
    welcome: 'Prezentare publică',
    dashboard: 'Panou',
    unknown: 'Indisponibil',
    active: 'Observat recent',
    totalTokens: 'Tokenuri procesate',
    cacheRead: 'Cache citit',
    output: 'Ieșire',
    input: 'Intrare',
    reasoning: 'Raționament',
    sessionsObserved: 'Sesiuni observate',
    requestActivity: 'Cereri și pași',
    apiCost: 'Cost raportat de harness',
    monthlySpend: 'Abonamente lunare',
    noRankings: 'Compară măsurători fără clasamente înșelătoare.',
    notifications: 'Notificări',
    markAllRead: 'Marchează tot citit',
    savedViews: 'Vederi salvate',
    English: 'Engleză',
    Romanian: 'Română',
  },
} as const

export type MessageKey = keyof typeof messages.en

/** The language chosen on this device, otherwise the language of the browser. */
export const preferredLocale = (): Locale => {
  const stored = localStorage.getItem('agentbench.locale')
  return (stored ?? navigator.language).startsWith('ro') ? 'ro' : 'en'
}

export async function startLocale(): Promise<void> {
  const locale = preferredLocale()
  // Without its dictionary the interface still works, in English.
  await loadLocale(locale).catch(() => undefined)
  setDisplayLocale(locale)
}

const I18nContext = createContext<{ locale: Locale; setLocale: (locale: Locale) => Promise<void>; t: (key: MessageKey) => string }>({
  locale: 'en',
  setLocale: async () => undefined,
  t: (key) => messages.en[key],
})

export function I18nProvider({ children }: { children: ReactNode }) {
  const [locale, setLocaleState] = useState<Locale>(preferredLocale)
  const setLocale = async (next: Locale) => {
    await loadLocale(next)
    localStorage.setItem('agentbench.locale', next)
    setDisplayLocale(next)
    setLocaleState(next)
  }
  return <I18nContext.Provider value={{ locale, setLocale, t: (key) => messages[locale][key] }}>{children}</I18nContext.Provider>
}

export const useI18n = () => useContext(I18nContext)
export { setDisplayTimezone }
export type { Locale }

/** For pages without the account menu. */
export function LanguageSwitch() {
  const { locale, setLocale } = useI18n()
  const next = locale === 'en' ? 'ro' : 'en'
  return <button type="button" className="language-switch" lang={next} onClick={() => void setLocale(next)}>{next === 'ro' ? 'Română' : 'English'}</button>
}
