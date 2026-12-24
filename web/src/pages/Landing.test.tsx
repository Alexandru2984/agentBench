import { describe, expect, it } from 'vitest'
import { inspectPrivacyBoundary } from './Landing'

describe('privacy boundary inspector', () => {
  it('retains allowlisted operational keys and drops sensitive keys', () => {
    const result = inspectPrivacyBoundary({
      harness: 'claude-code',
      provider: 'anthropic',
      model: 'claude-sonnet-4',
      input_tokens: 1200,
      output_tokens: 340,
      prompt: 'do not store me',
      api_key: 'sk-secret',
      source_code: 'const secret = 1',
    })
    expect(result.kept).toEqual({
      harness: 'claude-code',
      provider: 'anthropic',
      model: 'claude-sonnet-4',
      input_tokens: 1200,
      output_tokens: 340,
    })
    expect(result.dropped).toEqual(['prompt', 'api_key', 'source_code'])
  })
})
