import path from 'node:path'

// A second port gives a parallel run its own server and artifacts.
export const port = Number(process.env.AGENTBENCH_E2E_PORT || 18122)
export const outputDir = port === 18122 ? 'test-results' : `test-results/${port}`
export const gitFixture = path.resolve(outputDir, 'git-fixture')
