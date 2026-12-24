import { expect, test } from '@playwright/test'
import { createHmac } from 'node:crypto'

const password = 'synthetic-e2e-password'

function totp(secret: string, step: number): string {
  const bits = [...secret].map((char) => 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'.indexOf(char).toString(2).padStart(5, '0')).join('')
  const key = Buffer.from(bits.match(/.{8}/g)!.map((byte) => parseInt(byte, 2)))
  const counter = Buffer.alloc(8)
  counter.writeBigUInt64BE(BigInt(step))
  const digest = createHmac('sha1', key).update(counter).digest()
  return String((digest.readUInt32BE(digest[19] & 15) & 0x7fffffff) % 1_000_000).padStart(6, '0')
}

// The server trusts its local proxy, so each spec signs in as a separate client
// and stays within the real per-network sign-in limit.
test.use({ extraHTTPHeaders: { 'X-Forwarded-For': '198.51.100.10' } })

test('two-factor authentication and collector rotation work end to end', async ({ page }) => {
  const signIn = async () => {
    await page.goto('/login')
    await page.getByLabel('Email address').fill('owner@example.test')
    await page.getByLabel('Password', { exact: true }).fill(password)
    await page.getByRole('button', { name: 'Sign in' }).click()
  }
  await signIn()
  await page.getByRole('link', { name: 'Settings', exact: true }).click()
  await page.getByRole('tab', { name: 'Security' }).click()
  await page.getByRole('button', { name: 'Turn on' }).click()
  await page.getByRole('dialog').getByLabel('Current password').fill(password)
  await page.getByRole('button', { name: 'Continue' }).click()
  await expect(page.getByRole('img', { name: 'Authenticator QR code' })).toBeVisible()
  const secret = (await page.locator('.copy-code code').innerText()).replaceAll(' ', '')
  const step = Math.floor(Date.now() / 30000)
  await page.getByLabel('6-digit code').fill(totp(secret, step - 1))
  await page.getByRole('button', { name: 'Verify & turn on' }).click()
  await expect(page.locator('.recovery-codes li')).toHaveCount(10)
  const recoveryCode = await page.locator('.recovery-codes li').first().innerText()
  await page.getByRole('button', { name: 'I saved them' }).click()
  await expect(page.getByRole('button', { name: 'Turn off' })).toBeVisible()

  await page.context().clearCookies()
  await signIn()
  await page.getByLabel('Two-factor code').fill('000000')
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByRole('alert')).toContainText('incorrect')
  await page.getByLabel('Two-factor code').fill(totp(secret, step))
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByRole('heading', { name: 'AI engineering, in focus.' })).toBeVisible()

  await page.getByRole('link', { name: 'Settings', exact: true }).click()
  await page.getByRole('tab', { name: 'Security' }).click()
  await page.getByRole('button', { name: 'Turn off' }).click()
  await page.getByRole('dialog').getByLabel('Current password').fill(password)
  await page.getByRole('dialog').getByLabel('Authenticator or recovery code').fill(recoveryCode)
  await page.getByRole('dialog').getByRole('button', { name: 'Turn off' }).click()
  await expect(page.getByRole('button', { name: 'Turn on' })).toBeVisible()

  page.on('dialog', (dialog) => void dialog.accept())
  await page.getByRole('link', { name: 'Collectors', exact: true }).click()
  const prefix = page.locator('td[data-label="Credential prefix"]').first()
  const before = await prefix.innerText()
  await page.getByRole('button', { name: /Rotate credential/ }).first().click()
  await expect(page.getByText('Save this credential now')).toBeVisible()
  await expect(prefix).not.toHaveText(before)
})
