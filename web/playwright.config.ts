import { defineConfig } from '@playwright/test'
import { outputDir, port } from './e2e/env'

export default defineConfig({
  testDir: './e2e',
  outputDir,
  globalSetup: './e2e/global-setup.ts',
  timeout: 240000,
  expect: { timeout: 10000 },
  fullyParallel: false,
  workers: 1,
  reporter: 'list',
  use: {
    baseURL: `http://127.0.0.1:${port}`,
    headless: true,
    actionTimeout: 15000,
    executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE || undefined,
    viewport: { width: 1440, height: 1000 },
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
    reducedMotion: 'reduce',
  },
  webServer: {
    command: process.env.AGENTBENCH_E2E_BINARY || '../bin/agentbench',
    url: `http://127.0.0.1:${port}/readyz`,
    reuseExistingServer: false,
    timeout: 30000,
    env: {
      AGENTBENCH_ENV: 'development',
      AGENTBENCH_LISTEN: `127.0.0.1:${port}`,
      AGENTBENCH_DATABASE_URL: process.env.AGENTBENCH_E2E_DATABASE_URL || 'postgres://agentbench:synthetic-e2e-password@127.0.0.1:5432/agentbench_e2e?sslmode=disable',
      AGENTBENCH_COOKIE_SECURE: 'false',
      AGENTBENCH_TRUSTED_PROXIES: '127.0.0.1',
      AGENTBENCH_PUBLIC_URL: `http://127.0.0.1:${port}`,
      AGENTBENCH_BOOTSTRAP_EMAIL: 'owner@example.test',
      AGENTBENCH_BOOTSTRAP_PASSWORD: 'synthetic-e2e-password',
      // Synthetic key for the ephemeral test database only.
      AGENTBENCH_ENCRYPTION_KEY: Buffer.from('synthetic-e2e-encryption-key-32b').toString('base64'),
      AGENTBENCH_RETENTION_RESOURCE_DAYS: '7',
      AGENTBENCH_RETENTION_EVENT_DAYS: '90',
      AGENTBENCH_RETENTION_AGGREGATE_DAYS: '400',
    },
  },
})
