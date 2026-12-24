/// <reference types="vite/client" />
import ts from 'typescript'
import { afterAll, beforeAll, describe, expect, it } from 'vitest'
import { loadLocale, tr, trCode, trn, trServer } from '../lib/translate'
import dictionary from './ro'

const interfaceFiles = import.meta.glob<string>(['../**/*.{ts,tsx}', '!../**/*.test.*', '!../locales/**', '!../demo/**'], { query: '?raw', import: 'default', eager: true })
const serverFiles = import.meta.glob<string>(['../../../internal/api/*.go', '!**/*_test.go'], { query: '?raw', import: 'default', eager: true })

// Collects the literal text passed to tr() and trn(), and text placed in JSX without them.
function scan() {
  const text = new Set<string>(), plural = new Map<string, string>(), untranslated: string[] = []
  const literals = (node: ts.Expression): string[] => ts.isStringLiteralLike(node) ? [node.text] : ts.isConditionalExpression(node) ? [...literals(node.whenTrue), ...literals(node.whenFalse)] : []
  for (const [file, content] of Object.entries(interfaceFiles)) {
    const tree = ts.createSourceFile(file, content, ts.ScriptTarget.Latest, true)
    const visit = (node: ts.Node) => {
      if (ts.isCallExpression(node) && ts.isIdentifier(node.expression)) {
        if (node.expression.text === 'tr') literals(node.arguments[0]!).forEach((value) => text.add(value))
        if (node.expression.text === 'trn') plural.set((node.arguments[2] as ts.StringLiteral).text, (node.arguments[1] as ts.StringLiteral).text)
      }
      if (ts.isJsxText(node) && /[A-Za-z]{2}/.test(node.text)) untranslated.push(node.text.trim())
      ts.forEachChild(node, visit)
    }
    visit(tree)
  }
  return { text, plural, untranslated }
}

const placeholders = (value: string) => [...value.matchAll(/\{\w+\}/g)].map(String).sort()
// Names, code and units that read the same in both languages.
const sameInRomanian = /^(AgentBench|OpenCode|OpenCode Go|Claude Code|Gemini CLI|Codex CLI|GitHub|Discord|Slack|English|Română|USD|EUR|RON|UTC|CSV|JSON|MB)$/

describe('Romanian dictionary', () => {
  const { text, plural, untranslated } = scan()

  it('covers every interface text', () => {
    expect(text.size).toBeGreaterThan(800)
    expect([...text].filter((key) => !(key in dictionary.text))).toEqual([])
    expect([...plural.keys()].filter((key) => !(key in dictionary.plural))).toEqual([])
  })

  it('leaves no English text outside tr()', () => {
    expect(untranslated.filter((value) => !sameInRomanian.test(value))).toEqual([])
  })

  it('keeps every value', () => {
    expect(Object.entries(dictionary.text).filter(([english, romanian]) => String(placeholders(english)) !== String(placeholders(romanian)))).toEqual([])
    for (const [english, forms] of Object.entries(dictionary.plural)) expect(placeholders(forms[2]), english).toEqual(expect.arrayContaining(placeholders(english).filter((name) => name !== '{count}')))
  })

  it('covers every error message of the API', () => {
    const messages = Object.values(serverFiles)
      .flatMap((content) => [...content.matchAll(/respondError\(c, [^"\n]*"[a-z_0-9]+", "([^"]*)"\)/g)].map((match) => match[1]!))
    expect(messages.length).toBeGreaterThan(200)
    expect([...new Set(messages)].filter((message) => !(message in dictionary.text))).toEqual([])
  })
})

describe('translation', () => {
  beforeAll(() => {
    globalThis.document = { documentElement: {} } as Document
    return loadLocale('ro')
  })
  afterAll(() => loadLocale('en'))

  it('fills values and follows Romanian plural rules', () => {
    expect(tr('Delete {name}?', { name: '$& {x}' })).toBe('Ștergi $& {x}?')
    expect([1, 2, 19, 20, 101].map((count) => trn(count, '{count} day', '{count} days'))).toEqual(['1 zi', '2 zile', '19 zile', '20 de zile', '101 zile'])
    expect(trCode('harness_reported')).toBe('raportat de harness')
  })

  it('translates server messages that contain values', () => {
    expect(trServer('Test not delivered: the destination answered with status 500')).toBe('Testul nu a fost livrat: destinația a răspuns cu starea 500')
    expect(trServer('Observed daily tokens reached 900 (90.0% of threshold 1000).')).toBe('Tokenuri pe zi: 900 observate (90.0% din pragul de 1000).')
    expect(trServer('Busiest observed window: Tue 14:00 (Europe/Bucharest)')).toBe('Cel mai activ interval: marți, ora 14:00 (Europe/Bucharest)')
    expect(trServer('Something new')).toBe('Something new')
  })

  it('returns the source text in English', async () => {
    await loadLocale('en')
    expect(trServer('Session not found')).toBe('Session not found')
    expect(trn(2, '{count} day', '{count} days')).toBe('2 days')
    await loadLocale('ro')
  })
})
