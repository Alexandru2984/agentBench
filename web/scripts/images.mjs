// Renders the landing page screenshots, the social card and the app icons from
// the built demo. Run `npm run build && npm run images`, then build again.
import fs from 'node:fs'
import { chromium } from '@playwright/test'
import { preview } from 'vite'

const out = 'public/img'
fs.mkdirSync(out, { recursive: true })
const server = await preview({ preview: { port: 18131, strictPort: true, host: '127.0.0.1' }, logLevel: 'error' })
const base = 'http://127.0.0.1:18131'
const browser = await chromium.launch({ executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE || undefined })

async function open(path, options) {
  const context = await browser.newContext({ reducedMotion: 'reduce', timezoneId: 'Europe/Bucharest', locale: 'en-US', ...options })
  const page = await context.newPage()
  // A fixed moment keeps the pictures the same between runs.
  await page.clock.setFixedTime(new Date('2026-12-16T15:20:00Z'))
  await page.goto(base + path)
  await page.locator('h1').first().waitFor()
  await page.evaluate(() => document.fonts.ready)
  return page
}

async function overview(options) {
  const page = await open('/demo', options)
  await page.locator('canvas').first().waitFor()
  await page.addStyleTag({ content: '.demo-bar { display: none !important } ::-webkit-scrollbar { display: none }' })
  await page.waitForTimeout(600)
  return page
}

async function saveWebP(page, name) {
  const png = (await page.screenshot()).toString('base64')
  const encoder = await browser.newPage()
  const data = await encoder.evaluate(async (source) => {
    const image = new Image()
    image.src = `data:image/png;base64,${source}`
    await image.decode()
    const canvas = Object.assign(document.createElement('canvas'), { width: image.width, height: image.height })
    canvas.getContext('2d').drawImage(image, 0, 0)
    return canvas.toDataURL('image/webp', 0.86).split(',')[1]
  }, png)
  fs.writeFileSync(`${out}/${name}.webp`, Buffer.from(data, 'base64'))
  await encoder.close()
}

await Promise.all(['light', 'dark'].flatMap((colorScheme) => [
  overview({ viewport: { width: 1440, height: 900 }, deviceScaleFactor: 1.5, colorScheme }).then((page) => saveWebP(page, `overview-${colorScheme}`)),
  overview({ viewport: { width: 390, height: 780 }, deviceScaleFactor: 2, colorScheme, isMobile: true, hasTouch: true }).then((page) => saveWebP(page, `phone-${colorScheme}`)),
]))

const shot = `data:image/webp;base64,${fs.readFileSync(`${out}/overview-light.webp`).toString('base64')}`
const card = await open('/welcome', { viewport: { width: 1200, height: 630 }, colorScheme: 'light' })
await card.evaluate((image) => {
  document.body.innerHTML = `<div style="position:relative;width:1200px;height:630px;overflow:hidden;background:rgb(var(--accent-soft))">
    <div style="position:absolute;left:64px;top:60px;width:500px">
      <span class="wordmark" style="font-size:30px;gap:16px"><span class="brand-mark" style="zoom:1.7"><i></i><i></i><i></i></span>AgentBench</span>
      <h1 style="margin-top:64px;font-size:66px;line-height:1.03;letter-spacing:-.045em">Your agents are busy. Know what they’re doing.</h1>
      <p style="margin-top:26px;font-size:25px;line-height:1.4;color:rgb(var(--muted))">Tokens, cost and benchmarks for AI coding agents, on your own server.</p>
    </div>
    <img alt="" src="${image}" style="position:absolute;left:624px;top:76px;width:960px;border-radius:14px;border:1px solid rgb(var(--line));box-shadow:var(--shadow)">
  </div>`
}, shot)
await card.waitForTimeout(300)
await card.screenshot({ path: `${out}/social-card.png` })

const icon = fs.readFileSync('public/favicon.svg', 'utf8')
const square = icon.replace('rx="14"', 'rx="0"')
for (const [name, size, svg] of [['icon-192', 192, icon], ['icon-512', 512, icon], ['icon-maskable-512', 512, square], ['apple-touch-icon', 180, square]]) {
  const page = await browser.newPage({ viewport: { width: size, height: size } })
  await page.setContent(`<body style="margin:0">${svg.replace('<svg ', `<svg style="display:block" width="${size}" height="${size}" `)}</body>`)
  await page.screenshot({ path: `${out}/${name}.png`, omitBackground: true })
  await page.close()
}
await browser.close()
await server.close()
for (const file of fs.readdirSync(out)) console.log(file, `${Math.round(fs.statSync(`${out}/${file}`).size / 1024)} KB`)
