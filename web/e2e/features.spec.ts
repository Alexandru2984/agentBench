import { test, expect } from '@playwright/test'

test('interactive landing privacy sandbox, budgets, annotations, cost simulator and mobile views', async ({ page }) => {
  // Public landing page SEO + interactive privacy boundary sandbox
  await page.goto('/welcome')
  await expect(page.getByRole('heading', { name: /Your agents are busy/ })).toBeVisible()
  await expect(page.locator('link[rel="manifest"]')).toHaveAttribute('href', '/site.webmanifest')
  await expect(page.locator('script[type="application/ld+json"]')).toHaveCount(1)
  await page.getByRole('tab', { name: /Claude Code/ }).click()
  await expect(page.getByText(/Discarded before storage:.*assistant_response/)).toBeVisible()
  await page.getByRole('tab', { name: /Codex CLI/ }).click()
  await expect(page.getByText(/Discarded before storage:.*transcript/)).toBeVisible()

  await page.setViewportSize({ width: 390, height: 844 })
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)).toBeLessThanOrEqual(1)
  await page.setViewportSize({ width: 1440, height: 960 })

  // Sign in
  await page.goto('/login')
  await page.getByLabel('Email address').fill('owner@example.test')
  await page.getByLabel('Password', { exact: true }).fill('synthetic-e2e-password')
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByRole('heading', { name: 'Overview', exact: true })).toBeVisible()

  // Overview heatmaps & JSON export
  await page.getByRole('tab', { name: '7×24 hours' }).click()
  await expect(page.getByRole('grid', { name: 'Day and hour activity punchcard' })).toBeVisible()
  const jsonDownloadPromise = page.waitForEvent('download')
  await page.getByRole('link', { name: 'JSON', exact: true }).click()
  const jsonDownload = await jsonDownloadPromise
  expect(jsonDownload.suggestedFilename()).toBe('agentbench-report.json')

  // Budgets & guardrails workflow
  await page.getByRole('link', { name: 'Budgets & alerts', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Budgets & alerts' })).toBeVisible()
  await page.getByRole('button', { name: 'New guardrail' }).click()
  await page.getByLabel('Guardrail name').fill('E2E daily token cap')
  await page.getByLabel('Threshold (tokens)').fill('500')
  await page.getByRole('button', { name: 'Save guardrail' }).click()
  await expect(page.getByText('E2E daily token cap')).toBeVisible()
  await expect(page.getByText('exceeded', { exact: true }).first()).toBeVisible()

  // Pause and clean up guardrail
  await page.getByRole('button', { name: 'Pause E2E daily token cap' }).click()
  await expect(page.getByText('paused', { exact: true }).first()).toBeVisible()
  page.once('dialog', (dialog) => dialog.accept())
  await page.getByRole('button', { name: 'Delete E2E daily token cap' }).click()
  await expect(page.getByText('E2E daily token cap')).toHaveCount(0)

  // Sessions annotations + starring
  await page.getByRole('link', { name: 'Sessions', exact: true }).click()
  await page.getByRole('link', { name: /synthetic-model/ }).first().click()
  await page.getByLabel(/Tags/).fill('e2e-tag, perf')
  await page.getByLabel(/Short operational note/).fill('Verified latency and cache metrics')
  await page.getByLabel('Star this session').check()
  await page.getByRole('button', { name: 'Save annotation' }).click()
  await expect(page.getByText('Annotation saved.')).toBeVisible()

  // Models What-If Cost Simulator
  await page.getByRole('link', { name: 'Models & harnesses', exact: true }).click()
  await expect(page.getByText('What-if API cost simulator')).toBeVisible()
  await page.getByRole('button', { name: /Fast Tier/ }).click()
  await expect(page.getByText('Simulated total')).toBeVisible()

  // Settings Active Sessions tab
  await page.getByRole('link', { name: 'Settings', exact: true }).click()
  await page.getByRole('tab', { name: /Active sessions/ }).click()
  await expect(page.getByText('Current', { exact: true })).toBeVisible()

  // Mobile responsive verification across upgraded pages (zero horizontal overflow)
  await page.setViewportSize({ width: 390, height: 844 })
  for (const route of ['/budgets', '/sessions', '/analytics/models', '/settings']) {
    await page.goto(route)
    await expect(page.locator('#main-content')).toBeVisible()
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)
    expect(overflow, `horizontal overflow on ${route}`).toBeLessThanOrEqual(1)
  }
})
