export type Locale = 'en' | 'ro'
type Values = Record<string, string | number>
export interface Dictionary {
  text: Record<string, string>
  // Keyed by the English plural; the forms follow Intl.PluralRules: one, few, other.
  plural: Record<string, readonly [string, string, string]>
  // Server messages that contain names or numbers.
  patterns: readonly (readonly [RegExp, string])[]
}

// English is the source text, so it needs no dictionary.
let dictionary: Dictionary | null = null
const romanianPlural = new Intl.PluralRules('ro')

export async function loadLocale(locale: Locale): Promise<void> {
  dictionary = locale === 'ro' ? (await import('../locales/ro')).default : null
  document.documentElement.lang = locale
}

const fill = (text: string, values?: Values) => values ? text.replace(/\{(\w+)\}/g, (match, name: string) => name in values ? String(values[name]) : match) : text

/** Translates interface text. The English text is the key, and {name} marks a value. */
export const tr = (text: string, values?: Values): string => fill(dictionary?.text[text] ?? text, values)

/** Translates a value from the API, such as "harness_reported". */
export const trCode = (value: string): string => tr(value.replaceAll('_', ' '))

/** Translates text that depends on a count, which is available as {count}. */
export function trn(count: number, one: string, other: string, values?: Values): string {
  const forms = dictionary?.plural[other]
  const text = forms ? forms[{ one: 0, few: 1 }[romanianPlural.select(count) as string] ?? 2]! : count === 1 ? one : other
  return fill(text, { count, ...values })
}

/** Translates text written by the server. Unknown text is returned unchanged. */
export function trServer(text: string): string {
  if (!dictionary) return text
  const exact = dictionary.text[text]
  if (exact) return exact
  for (const [pattern, replacement] of dictionary.patterns) {
    const match = pattern.exec(text)
    if (match) return replacement.replace(/\$(\d)/g, (_, group: string) => trServer(match[Number(group)]!))
  }
  return text
}
