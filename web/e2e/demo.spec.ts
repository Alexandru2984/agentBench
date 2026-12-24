import { test, expect } from '@playwright/test'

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
