import { test, expect } from '@playwright/test'
import romanian from '../src/locales/ro'

const pages = [
  ['/', 'Overview'], ['/live', 'Live activity'], ['/sessions', 'Sessions'], ['/resources', 'Resource monitoring'],
  ['/analytics/tokens', 'Token analytics'], ['/analytics/models', 'Models, providers & harnesses'], ['/year', 'Year in review'],
  ['/projects', 'Projects & Git activity'], ['/benchmarks', 'Benchmark suite'], ['/quality', 'Quality report imports'],
  ['/subscriptions', 'Subscriptions'], ['/budgets', 'Budgets & alerts'], ['/quotas', 'Quota snapshots'], ['/pricing', 'API-equivalent pricing'],
  ['/collectors', 'Collectors'], ['/integrations', 'Integrations'], ['/imports', 'Import & export'], ['/settings', 'Settings & privacy'], ['/admin', 'Administration'],
] as const

test('the demo covers every page without an account, a request or an error', async ({ page }) => {
  const problems: string[] = []
  page.on('pageerror', (error) => problems.push(error.message))
  page.on('console', (message) => { if (message.type() === 'error') problems.push(message.text()) })
  page.on('request', (request) => { if (request.url().includes('/api/')) problems.push(`demo called ${request.url()}`) })

  await page.goto('/demo')
  await expect(page.getByText('Demo with invented data.')).toBeVisible()
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 900 })
    for (const [path, heading] of pages) {
      await page.goto(`/demo${path === '/' ? '' : path}`)
      await expect(page.getByRole('heading', { name: heading, exact: true, level: 1 })).toBeVisible()
      await expect(page.locator('.loading-state')).toHaveCount(0)
      await expect(page.locator('.error-state')).toHaveCount(0)
      expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth), `overflow on ${path} at ${width}`).toBeLessThanOrEqual(1)
    }
  }
  expect(problems).toEqual([])
})

test('demo edits stay in the browser and other changes are refused', async ({ page }) => {
  await page.goto('/demo/sessions')
  await page.getByRole('link', { name: /atlas-/ }).first().click()
  await page.getByLabel('Star this session').check()
  await page.getByRole('button', { name: 'Save annotation' }).click()
  await expect(page.getByText('Annotation saved.')).toBeVisible()

  await page.getByRole('link', { name: 'Projects', exact: true }).click()
  await page.getByRole('button', { name: 'Register project' }).click()
  await page.getByLabel('Project alias').fill('Mine')
  await page.getByLabel('External identifier').fill('mine')
  await page.getByRole('button', { name: 'Register', exact: true }).click()
  await expect(page.getByText(/demo/i).last()).toBeVisible()
  await expect(page.getByRole('row', { name: /^Mine/ })).toHaveCount(0)
})

const words = (text: string) => text.toLowerCase().match(/\p{L}{2,}/gu) ?? []
const romanianWords = new Set([...Object.values(romanian.text), ...Object.values(romanian.plural).flat(), ...romanian.patterns.map(([, text]) => text)].flatMap(words))
// Words that occur in the English interface and never in the Romanian one.
const englishWords = new Set([...Object.keys(romanian.text), ...Object.keys(romanian.plural)].flatMap(words).filter((word) => !romanianWords.has(word)))
// Sample data, addresses, table names and time zones stay as they are.
const sampleData = /Atlas|mobile-app|build-server|my-project|collector$|-collector|example|CSV export|pagination|off-by-one|streaming|fixtures\/|Daily (tokens|errors)|Monthly spend|Team alerts|tests pass|acceptance checks|^team$|My AI coding|agent sessions|resource samples|share_links|\w+\/\w+|[A-Z]+_[A-Z]+|^\s*(log_|max_bytes|exporter|\[otel)/

for (const part of [0, 1, 2]) {
  test(`every demo page is in Romanian and fits a phone, part ${part + 1}`, async ({ page }) => {
    await page.addInitScript(() => localStorage.setItem('agentbench.locale', 'ro'))
    await page.setViewportSize({ width: 390, height: 900 })
    for (const [path] of pages.filter((_, index) => index % 3 === part)) {
      await page.goto(`/demo${path === '/' ? '' : path}`)
      await expect(page.getByText('Demo cu date inventate.')).toBeVisible()
      await expect(page.locator('.loading-state')).toHaveCount(0)
      const tabs = page.locator('main [role=tab]')
      for (let index = 0; index < Math.max(1, await tabs.count()); index++) {
        if (await tabs.count()) await tabs.nth(index).click()
        await expect(page.locator('.loading-state')).toHaveCount(0)
        const texts = await page.evaluate(() => {
          const attributes = ['aria-label', 'title', 'placeholder', 'data-label', 'alt']
          const elements = [...document.querySelectorAll('body *')]
          return [document.title, ...elements.flatMap((element) => [
            ...[...element.childNodes].filter((node) => node.nodeType === Node.TEXT_NODE).map((node) => node.textContent ?? ''),
            ...attributes.map((name) => element.getAttribute(name) ?? ''),
          ])]
        })
        const english = [...new Set(texts)].filter((text) => !sampleData.test(text) && words(text).some((word) => englishWords.has(word)))
        expect(english, `English text on ${path}`).toEqual([])
        expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth), `overflow on ${path}`).toBeLessThanOrEqual(1)
      }
    }
  })
}

test('a language change keeps the current page as it is', async ({ page }) => {
  await page.goto('/demo/sessions')
  await page.getByRole('textbox', { name: 'Search sessions' }).fill('atlas')
  await page.getByRole('button', { name: 'Account', exact: true }).click()
  await page.getByLabel('Language').selectOption('ro')
  await expect(page.getByRole('heading', { name: 'Sesiuni', level: 1 })).toBeVisible()
  await expect(page.getByRole('textbox', { name: 'Caută sesiuni' })).toHaveValue('atlas')
  await page.goto('/demo')
  await page.getByRole('button', { name: 'Cont', exact: true }).click()
  await page.getByLabel('Limbă').selectOption('en')
  await expect(page.getByRole('grid', { name: 'Daily token activity' })).toBeVisible()
  await expect(page.getByText(/active days out of/)).toBeVisible()
})

test('the language can be changed before signing in and is remembered', async ({ page }) => {
  // The wider system font is on screen until the web font arrives.
  await page.route('**/*.woff2', (route) => route.abort())
  await page.goto('/welcome')
  for (const width of [320, 371, 390]) {
    await page.setViewportSize({ width, height: 844 })
    expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth), `overflow at ${width}`).toBeLessThanOrEqual(1)
  }
  await page.getByRole('button', { name: 'Română' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Agenții tăi lucrează. Află ce fac.')
  await expect(page.locator('html')).toHaveAttribute('lang', 'ro')
  await page.goto('/login')
  await expect(page.getByRole('heading', { name: 'Bine ai revenit' })).toBeVisible()
  await page.getByRole('button', { name: 'English' }).click()
  await expect(page.getByRole('heading', { name: 'Welcome back' })).toBeVisible()
  await expect(page).toHaveTitle('Sign in · AgentBench')
})
