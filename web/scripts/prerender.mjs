// Runs after `vite build`. Writes two documents from dist/index.html:
// welcome.html, the landing page as HTML that crawlers and first-time visitors
// can read without scripts, and index.html, the application shell.
import fs from 'node:fs'
import path from 'node:path'
import { pathToFileURL } from 'node:url'
import { build } from 'vite'

const temporary = 'node_modules/.cache/agentbench-prerender'
await build({ configFile: false, logLevel: 'error', build: { ssr: 'src/prerender.tsx', outDir: temporary, emptyOutDir: true, copyPublicDir: false } })
const { landing } = await import(pathToFileURL(path.resolve(temporary, 'prerender.js')).href)

const template = fs.readFileSync('dist/index.html', 'utf8')
const block = /\s*<!--landing-->[\s\S]*?<!--\/landing-->/
const root = '<div id="root"></div>'
if (!block.test(template) || !template.includes(root)) throw new Error('index.html is missing the landing block or the root element')
const comment = /\s*<!-- scripts\/prerender[\s\S]*?-->/

fs.writeFileSync('dist/welcome.html', template.replace(comment, '').replace(/\s*<!--\/?landing-->/g, '').replace(root, () => `<div id="root">${landing()}</div>`))
fs.writeFileSync('dist/index.html', template.replace(comment, '').replace(block, '\n    <meta name="robots" content="noindex, nofollow" />'))
fs.rmSync(temporary, { recursive: true, force: true })
