import { test, expect } from '@playwright/test'
import { outputDir } from './env'

test('root, assets, SPA navigation and authenticated dashboard work in a real browser', async ({ page }, testInfo) => {
  const consoleErrors: string[] = []
  const exceptions: string[] = []
  const failedRequests: string[] = []
  const downloads: string[] = []
  const badResponses: string[] = []
  page.on('console', (message) => {
    const expectedAuthChallenge = message.location().url.includes('/api/v1/auth/session') && message.text().includes('401')
    if (message.type() === 'error' && !expectedAuthChallenge) consoleErrors.push(message.text())
  })
  page.on('pageerror', (error) => exceptions.push(error.message))
  page.on('requestfailed', (request) => {
    const expectedNavigationAbort = request.method() === 'GET' && request.url().includes('/api/v1/') && request.failure()?.errorText === 'net::ERR_ABORTED'
    if (!expectedNavigationAbort) failedRequests.push(`${request.method()} ${request.url()}: ${request.failure()?.errorText}`)
  })
  page.on('download', (download) => downloads.push(download.suggestedFilename()))
  page.on('response', (response) => {
    const expectedAuthChallenge = response.url().includes('/api/v1/auth/session') && response.status() === 401
    if (response.status() >= 400 && !expectedAuthChallenge) badResponses.push(`${response.status()} ${response.url()}`)
  })

  const rootResponse = await page.goto('/')
  expect(rootResponse?.status()).toBe(200)
  expect(rootResponse?.headers()['content-type']).toContain('text/html')
  await expect(page.getByRole('heading', { name: /Your agents are busy/ })).toBeVisible()
  await expect(page.locator('script[src^="/assets/"]')).toHaveCount(1)
  await page.screenshot({ path: `${outputDir}/screenshots/public-landing.png`, fullPage: true })
  await testInfo.attach('public-landing', { path: `${outputDir}/screenshots/public-landing.png`, contentType: 'image/png' })

  await page.getByRole('link', { name: 'Open workspace' }).first().click()
  await expect(page.getByRole('heading', { name: 'Welcome back' })).toBeVisible()
  await page.getByLabel('Email address').fill('owner@example.test')
  await page.getByLabel('Password', { exact: true }).fill('synthetic-e2e-password')
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByRole('heading', { name: 'Overview', exact: true })).toBeVisible()
  await expect(page.locator('canvas').first()).toBeVisible()

  await page.reload()
  await expect(page.getByRole('heading', { name: 'Overview', exact: true })).toBeVisible()
  await page.goto('/sessions')
  await expect(page.getByRole('heading', { name: 'Sessions', exact: true })).toBeVisible()
  await expect(page.getByRole('link', { name: /synthetic-model/ }).first()).toBeVisible()
  await page.reload()
  await expect(page.getByRole('heading', { name: 'Sessions', exact: true })).toBeVisible()

  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'Overview', exact: true })).toBeVisible()
  await page.setViewportSize({ width: 390, height: 844 })
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)).toBeLessThanOrEqual(1)
  await page.screenshot({ path: `${outputDir}/screenshots/authenticated-mobile.png`, fullPage: true })
  await testInfo.attach('authenticated-mobile', { path: `${outputDir}/screenshots/authenticated-mobile.png`, contentType: 'image/png' })

  expect(downloads).toEqual([])
  expect(exceptions).toEqual([])
  expect(consoleErrors).toEqual([])
  expect(failedRequests).toEqual([])
  expect(badResponses).toEqual([])
})
