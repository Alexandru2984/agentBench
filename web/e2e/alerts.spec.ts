import { expect, test } from '@playwright/test'

// The server trusts its local proxy, so each spec signs in as a separate client
// and stays within the real per-network sign-in limit.
test.use({ extraHTTPHeaders: { 'X-Forwarded-For': '198.51.100.11' } })

test('webhooks, forecast and model comparison are usable', async ({ page }) => {
  await page.goto('/login')
  await page.getByLabel('Email address').fill('owner@example.test')
  await page.getByLabel('Password', { exact: true }).fill('synthetic-e2e-password')
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByText('Month-end forecast')).toBeVisible()
  await expect(page.getByText(/A forecast needs 7 full days/)).toBeVisible()

  await page.getByRole('link', { name: 'Settings', exact: true }).click()
  await page.getByRole('tab', { name: 'Notifications' }).click()
  await page.getByRole('button', { name: 'Add webhook' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Destination').selectOption('generic')
  await dialog.getByLabel('Name').fill('Synthetic endpoint')
  await dialog.getByLabel('Webhook URL').fill('https://169.254.169.254/latest')
  await dialog.getByRole('button', { name: 'Add webhook' }).click()
  await expect(dialog.getByRole('alert')).toContainText('not public')
  await dialog.getByLabel('Webhook URL').fill('https://hooks.invalid.example/secret-part')
  await dialog.getByRole('button', { name: 'Add webhook' }).click()
  await expect(page.getByText(/whsec_/)).toBeVisible()
  await expect(page.getByText('hooks.invalid.example/…')).toBeVisible()
  await expect(page.locator('body')).not.toContainText('secret-part')
  await page.getByRole('button', { name: 'Pause' }).click()
  await expect(page.getByText('Paused', { exact: true })).toBeVisible()
  page.on('dialog', (confirm) => void confirm.accept())
  await page.getByRole('button', { name: 'Delete Synthetic endpoint' }).click()
  await expect(page.getByText('No webhooks yet.')).toBeVisible()

  await page.getByRole('link', { name: 'Benchmarks', exact: true }).click()
  await page.getByRole('tab', { name: 'Model comparison' }).click()
  await expect(page.getByText('No finished runs yet')).toBeVisible()
})
