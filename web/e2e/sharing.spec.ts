import { test, expect } from '@playwright/test'

// Sign-in limits are per network; every spec signs in from its own.
test.use({ extraHTTPHeaders: { 'X-Forwarded-For': '198.51.100.12' } })

test('public links, badges, the year in review and system status', async ({ page, browser }) => {
  await page.goto('/login')
  await page.getByLabel('Email address').fill('owner@example.test')
  await page.getByLabel('Password', { exact: true }).fill('synthetic-e2e-password')
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByRole('heading', { name: 'AI engineering, in focus.' })).toBeVisible()

  await page.getByRole('link', { name: 'Year in review', exact: true }).click()
  await expect(page.getByText(/your agents processed/)).toBeVisible()
  await page.keyboard.press('ArrowRight')
  await expect(page.getByText('You worked with agents on')).toBeVisible()
  await page.getByRole('button', { name: 'Summary' }).click()
  const download = page.waitForEvent('download')
  await page.getByRole('button', { name: 'Download image' }).click()
  expect((await download).suggestedFilename()).toMatch(/^agentbench-\d{4}\.png$/)

  await page.getByRole('link', { name: 'Create a public link' }).click()
  await expect(page.getByText('Nothing is public.')).toBeVisible()
  await page.getByRole('button', { name: 'New link' }).click()
  await page.getByLabel('Public title').fill('E2E public summary')
  await page.getByRole('button', { name: 'Create link' }).click()
  const address = new URL(await page.locator('.copy-row code').first().innerText())
  expect(address.pathname).toMatch(/^\/s\/[\w-]{32}$/)

  const visitor = await browser.newContext({ viewport: { width: 390, height: 844 } })
  const publicPage = await visitor.newPage()
  await publicPage.goto(address.pathname)
  await expect(publicPage.getByRole('heading', { name: 'E2E public summary' })).toBeVisible()
  await expect(publicPage.getByRole('grid', { name: 'Daily token activity' })).toBeVisible()
  await expect(publicPage.locator('body')).not.toContainText('synthetic-model')
  await expect(publicPage.locator('body')).not.toContainText('owner@example.test')
  expect(await publicPage.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)).toBeLessThanOrEqual(1)
  const badge = await visitor.request.get(address.pathname.replace('/s/', '/badge/') + '.svg')
  expect(badge.headers()['content-type']).toContain('image/svg+xml')

  page.once('dialog', (dialog) => dialog.accept())
  await page.getByRole('button', { name: 'Revoke E2E public summary' }).click()
  await expect(page.getByText('Nothing is public.')).toBeVisible()
  await publicPage.reload()
  await expect(publicPage.getByText('This link does not exist, expired or was revoked')).toBeVisible()
  await visitor.close()

  await page.getByRole('link', { name: 'Administration', exact: true }).click()
  await expect(page.getByText('System status')).toBeVisible()
  await expect(page.getByText('010_share_links')).toBeVisible()
})
