import { request, type FullConfig } from '@playwright/test'
import { execFileSync } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'

export default async function globalSetup(_config: FullConfig) {
  const repository = path.resolve('test-results/git-fixture')
  fs.rmSync(repository, { recursive: true, force: true })
  fs.mkdirSync(repository, { recursive: true })
  execFileSync('git', ['init', '-q', repository])
  fs.writeFileSync(path.join(repository, 'fixture.txt'), 'synthetic fixture\n', { mode: 0o600 })
  execFileSync('git', ['-C', repository, 'add', 'fixture.txt'])
  execFileSync('git', ['-C', repository, '-c', 'user.name=Fixture', '-c', 'user.email=fixture@example.test', 'commit', '-q', '-m', 'Add synthetic fixture'])

  const base = 'http://127.0.0.1:18122'
  // Wait for the server managed by Playwright, then bootstrap through the public API.
  const api = await request.newContext({ baseURL: base })
  let response = await api.post('/api/v1/auth/bootstrap', { data: { email: 'owner@example.test', password: 'synthetic-e2e-password' } })
  if (response.status() !== 201 && response.status() !== 409) throw new Error(`Bootstrap failed: ${response.status()} ${await response.text()}`)
  if (response.status() === 409) {
    response = await api.post('/api/v1/auth/login', { data: { email: 'owner@example.test', password: 'synthetic-e2e-password' } })
  }
  const auth = await response.json() as { csrf_token: string }
  const hostResponse = await api.post('/api/v1/hosts', { headers: { 'X-CSRF-Token': auth.csrf_token }, data: { name: 'E2E synthetic host' } })
  const host = await hostResponse.json() as { id: string }
  const collectorResponse = await api.post('/api/v1/collectors', { headers: { 'X-CSRF-Token': auth.csrf_token }, data: { host_id: host.id, name: 'E2E synthetic collector' } })
  const collector = await collectorResponse.json() as { credential: string }
  const ingestion = await api.post('/api/v1/ingest/events', { headers: { Authorization: `Bearer ${collector.credential}` }, data: { events: [{ observed_at: new Date().toISOString(), source: 'synthetic', source_version: '1', collection_method: 'e2e', external_event_id: 'event-1', external_session_id: 'session-1', project_external_id: 'project-1', harness: 'synthetic-harness', provider: 'synthetic-provider', model: 'synthetic-model', input_tokens: 1000, output_tokens: 200, cache_read_tokens: 300, cache_write_tokens: 50, request_count: 1, duration_ms: 250, data_quality: 'measured' }] } })
  if (ingestion.status() !== 202) throw new Error(`Synthetic ingestion failed: ${ingestion.status()} ${await ingestion.text()}`)
  await api.dispose()
}
