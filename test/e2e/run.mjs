// SPDX-License-Identifier: AGPL-3.0-or-later
// Uses the real program in a real browser, from the first account to a saved
// jump. Needs web/dist, Go, FFmpeg and Playwright's Chromium.
// SHOTS=folder also saves pictures of every page, in two sizes and two themes.
import assert from 'node:assert/strict'
import { execFile, execFileSync, spawn } from 'node:child_process'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, statSync } from 'node:fs'
import { createRequire } from 'node:module'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const { chromium } = createRequire(import.meta.url)('playwright')
const root = join(dirname(fileURLToPath(import.meta.url)), '../..')
const work = mkdtempSync(join(tmpdir(), 'airtime-e2e-'))
const port = process.env.PORT ?? '8469'
const url = `http://127.0.0.1:${port}`
const env = { ...process.env, AIRTIME_DATA: join(work, 'data'), AIRTIME_LISTEN: `127.0.0.1:${port}` }
const shots = process.env.SHOTS
const bin = join(work, 'airtime')
const ok = (s) => console.log('ok:', s)

execFileSync('go', ['build', '-o', bin, './cmd/airtime'], { cwd: root, stdio: 'inherit' })
await Promise.all(
  ['h264', 'vp9'].map(
    (codec) => new Promise((ok, no) => execFile(join(root, 'test/e2e/clip.sh'), [join(work, `${codec}.mp4`), codec], (e) => (e ? no(e) : ok()))),
  ),
)

const server = spawn(bin, ['serve'], { env, stdio: ['ignore', 'ignore', 'pipe'] })
let log = ''
let current
let mistakes
server.stderr.on('data', (d) => (log += d))
const browser = await chromium.launch()
try {
  await run()
  ok('all done')
} catch (e) {
  console.error(e, `\n--- server log\n${log}`)
  if (current) console.error('--- mistakes', mistakes, '\n--- page\n', current.url(), await current.locator('body').innerText().catch(String))
  process.exitCode = 1
} finally {
  await browser.close()
  server.kill()
  rmSync(work, { recursive: true, force: true })
}

async function run() {
  for (let i = 0; ; i++) {
    if (await fetch(`${url}/api/status`).then((r) => r.ok, () => false)) break
    assert(i < 50, 'the server did not start')
    await new Promise((r) => setTimeout(r, 100))
  }
  const context = await browser.newContext({ viewport: { width: 390, height: 844 }, deviceScaleFactor: shots ? 2 : 1, hasTouch: true, colorScheme: 'light', locale: 'en-GB', acceptDownloads: true })
  const page = await context.newPage()
  page.setDefaultTimeout(10000)
  current = page
  mistakes = []
  page.on('pageerror', (e) => mistakes.push(String(e)))
  page.on('console', (m) => m.type() === 'error' && !/Failed to load resource/.test(m.text()) && mistakes.push(m.text()))
  const button = (name) => page.getByRole('button', { name, exact: true })
  const link = (name) => page.getByRole('link', { name, exact: true })

  const shoot = async (name) => {
    if (!shots) return
    mkdirSync(shots, { recursive: true })
    for (const [size, width, height] of [['phone', 390, 844], ['desk', 1280, 800]])
      for (const colorScheme of ['light', 'dark']) {
        await page.setViewportSize({ width, height })
        await page.emulateMedia({ colorScheme, reducedMotion: 'reduce' })
        await page.waitForTimeout(150)
        const wide = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)
        assert(wide <= 0, `${name} is ${wide}px too wide on ${size}`)
        await page.screenshot({ path: join(shots, `${name}-${size}-${colorScheme}.png`), fullPage: !/today|signin/.test(name) || size === 'phone' })
      }
    await page.setViewportSize({ width: 390, height: 844 })
    await page.emulateMedia({ colorScheme: 'light', reducedMotion: null })
  }

  // First account
  await page.goto(`${url}/progress`)
  await page.getByLabel('Setup code').fill('wrong-code')
  await page.getByLabel('Name', { exact: true }).fill('tester')
  await page.getByLabel(/^Password/).fill('three random words')
  await button('Create account').click()
  await page.getByText('That is not the setup code.').waitFor()
  await shoot('signin-setup')
  await page.getByLabel('Setup code').fill(execFileSync(bin, ['setup-code'], { env }).toString().trim())
  await button('Create account').click()
  await page.getByRole('heading', { name: 'Progress' }).waitFor()
  ok('first account, and the asked page opens after it')
  await shoot('progress-empty')
  await link('Today').click()
  await page.getByRole('heading', { name: 'Film your first jump' }).waitFor()
  await shoot('today-empty')

  // Not a video
  await link('Measure').click()
  await shoot('measure-empty')
  await page.locator('input[type=file]').setInputFiles({ name: 'photo.jpg', mimeType: 'image/jpeg', buffer: Buffer.from('not a video at all') })
  await page.getByText('This file is not a video').waitFor()
  ok('a wrong file is explained')

  const send = async (codec) => {
    await page.goto(`${url}/measure`)
    await page.locator('input[type=file]').setInputFiles(join(work, `${codec}.mp4`))
    await page.getByRole('heading', { name: 'Find the jump' }).waitFor({ timeout: 60000 })
  }
  const slide = async (name, value) => {
    await page.getByRole('slider', { name }).evaluate((el, v) => {
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(el, String(v))
      el.dispatchEvent(new Event('input', { bubbles: true }))
      el.dispatchEvent(new PointerEvent('pointerup', { bubbles: true }))
    }, value)
  }
  const cut = async (name, at, exact) => {
    await slide(name, at)
    await button('Show the frames here').click()
    await page.getByRole('slider', { name: 'Position in the cut-out part' }).waitFor({ timeout: 30000 })
    await slide('Position in the cut-out part', exact)
    const src = await page.locator('.frame img').getAttribute('src')
    assert(src.endsWith(`/frames/${exact}`), src)
    await page.waitForFunction(() => document.querySelector('.frame img')?.naturalWidth > 0)
    // The feet are at the bottom of the picture: nothing may be cut off.
    const fits = await page.evaluate(() => {
      const [a, b] = [document.querySelector('.frame'), document.querySelector('.frame img')].map((e) => e.getBoundingClientRect())
      return b.height <= a.height + 1 && b.width <= a.width + 1 && getComputedStyle(document.querySelector('.frame img')).objectFit === 'contain'
    })
    assert(fits, 'the frame picture is cut off')
  }

  // A clip whose speed is unknown shows no height.
  await send('h264')
  await page.getByText('First, how fast is this clip?').waitFor()
  await shoot('clip-find')
  await cut(/Slide to the moment/, 550, 482)
  await page.keyboard.press('ArrowLeft')
  await page.keyboard.press('ArrowLeft')
  await button('Feet just left the floor').click()
  await slide('Position in the cut-out part', 614)
  await page.keyboard.press('Shift+ArrowRight')
  await button('Feet just touched down').click()
  await page.getByText('so it shows no height').waitFor()
  ok('no height before the speed is known')

  // Speed check
  await link('Check the speed with this clip').click()
  await cut(/Slide to a moment/, 200, 120)
  await page.getByLabel(/What does the stopwatch show/).fill('soon')
  await button('Use this reading').click()
  await page.getByText('This is not a stopwatch time.').waitFor()
  await page.getByLabel(/What does the stopwatch show/).fill('0:00.50')
  await shoot('speed')
  await button('Use this reading').click()
  await cut(/Slide to a moment/, 1100, 1200)
  await page.getByLabel(/What does the stopwatch show/).fill('5,00')
  await button('Use this reading').click()
  await button('Work out the speed').click()
  await page.getByText('This clip plays 8 times slower than real life').waitFor()
  ok('the stopwatch check finds eight times slower')

  // Mark and save
  await link('Mark a jump in this clip').click()
  await cut(/Slide to the moment/, 550, 480)
  await button('Feet just left the floor').click()
  await slide('Position in the cut-out part', 624)
  await button('Feet just touched down').click()
  await page.getByText('If both marks are right').waitFor()
  const range = await page.getByText('If both marks are right').textContent()
  const [low, high] = range.match(/[\d.]+/g).map(Number)
  assert(low <= 44.1 && high >= 44.1 && high - low < 2, range)
  await shoot('clip-mark')
  await button('Arm swing').click()
  await button('Save this jump').click()
  await page.getByText("One test day so far.").waitFor()
  ok(`a 44.1 cm jump measures as ${low} to ${high} cm`)
  await shoot('progress-one')

  // Reach test and Today
  await link('Enter a reach test').click()
  await button('Approach jump').click()
  await page.getByText('Never run and jump at a wall.').waitFor()
  await shoot('reach')
  await button('Arm swing').click()
  await page.getByLabel(/Standing reach in cm/).fill('221,5')
  await page.getByLabel(/Highest touch in cm/).fill('264')
  await button('Save this test').click()
  await page.getByText('standing reach 221.5 cm').waitFor()
  await link('Today').click()
  await page.getByRole('heading', { name: 'No test needed today' }).waitFor()
  await shoot('today')
  ok('reach test and Today')

  // More history, through the same API that the pages use
  const more = await page.evaluate(async () => {
    const { csrf } = await (await fetch('/api/status')).json()
    const now = Date.now() / 1000
    const add = (days, landing, bentKnees = false) =>
      fetch('/api/jumps', { method: 'POST', headers: { 'X-CSRF-Token': csrf }, body: JSON.stringify({ videoId: 1, type: 'hips', takeoff: 480, landing, bentKnees, jumpedAt: Math.floor(now - days * 86400) }) }).then((r) => r.status)
    return Promise.all([add(70, 602), add(70, 598), add(56, 604), add(42, 608), add(28, 607), add(28, 622, true), add(14, 613), add(0.1, 616), add(0.1, 611)])
  })
  assert(more.every((s) => s === 200), String(more))
  await page.goto(`${url}/progress/hips`)
  await page.getByText("so it's real").waitFor()
  await page.locator('.chart svg').hover({ position: { x: 60, y: 150 } })
  await page.locator('.tip').waitFor()
  await shoot('progress')
  ok('progress says when a gain is real')

  // Deleting asks for the name
  await page.getByRole('listitem').filter({ hasText: 'does not count' }).getByRole('button', { name: 'Delete' }).click()
  const dialog = page.getByRole('dialog')
  const forever = dialog.getByRole('button', { name: 'Delete forever' })
  assert(await forever.isDisabled())
  await shoot('delete')
  const name = (await dialog.getByText(/^Type/).textContent()).match(/Type (.+) to delete/)[1]
  await dialog.getByRole('textbox').fill(name)
  await forever.click()
  await dialog.waitFor({ state: 'detached' })
  await page.getByText('does not count').first().waitFor({ state: 'detached' })
  ok('deleting asks for the name first')

  // A clip that this browser can play
  await send('vp9')
  if (await page.locator('.frame video').count()) {
    await page.waitForFunction(() => document.querySelector('.frame video')?.readyState >= 1)
    await slide(/Slide to the moment/, 550)
    await page.waitForFunction(() => Math.abs(document.querySelector('.frame video').currentTime - 550 / 30) < 0.1)
    ok('the video follows the slider')
  } else console.log('note: this browser cannot play the clip; the pictures were used')
  await cut(/Slide to the moment/, 550, 550)
  await page.getByRole('button', { name: 'Zoom 1×' }).click()
  await page.getByRole('button', { name: '1 frame forward', exact: true }).click()
  await page.getByText('Frame 552').waitFor()

  // Search, by keyboard only
  await page.keyboard.press('Control+k')
  await page.keyboard.type('two-step')
  await shoot('search')
  await page.keyboard.press('Enter')
  await page.getByRole('heading', { name: 'Two-step login' }).waitFor()
  await page.getByLabel('Current password').first().fill('three random words')
  await button('Turn on two-step login').click()
  await page.getByRole('img', { name: /Code to scan/ }).waitFor()
  await shoot('settings-twostep')
  for (const tab of ['Account', 'This device', 'Storage and export', 'Activity', 'About and updates']) {
    await link(tab).click()
    await page.locator('section h2').first().waitFor()
    if (tab === 'This device') {
      await button('Check connection').click()
      await page.getByText('You opened Airtime on the server itself.').waitFor()
    }
    if (tab === 'About and updates') {
      await page.getByText('More update settings').click()
      await page.getByLabel(/Offer test versions/).click()
      await page.getByRole('checkbox', { name: /Offer test versions/, checked: true }).waitFor()
    }
    if (tab === 'Storage and export') {
      const [file] = await Promise.all([page.waitForEvent('download'), link('Download my results').click()])
      assert(readFileSync(await file.path()).subarray(0, 2).toString() === 'PK')
    }
    await shoot(`settings-${tab.split(' ')[0].toLowerCase()}`)
  }
  await link('Activity').click()
  await button('Undo').click()
  await page.getByText('from on to off').waitFor()
  ok('settings, connection check, export and undo')

  await page.goto(`${url}/nothing/here`)
  await page.getByRole('heading', { name: 'Out of bounds' }).waitFor()
  await shoot('notfound')

  // The clip can go; the results stay. No location is left in any file.
  assert.equal(execFileSync('sh', ['-c', `grep -rl '48.8584' '${env.AIRTIME_DATA}' || true`]).toString(), '')
  assert(statSync(join(env.AIRTIME_DATA, 'videos/1/clip.mp4')).size > 0)

  // Sign out, and in again
  await page.goto(`${url}/settings/account`)
  await button('Sign out on this device').click()
  await page.getByLabel('Name', { exact: true }).fill('tester')
  await page.getByLabel('Password', { exact: true }).fill('three random wordz')
  await button('Sign in').click()
  await page.getByText('The name or password is wrong.').waitFor()
  await page.getByLabel('Password', { exact: true }).fill('three random words')
  await button('Sign in').click()
  await page.getByRole('heading', { name: 'Settings' }).waitFor()
  ok('sign out and in')

  // The server goes away
  server.kill()
  await new Promise((r) => server.once('exit', r))
  await link('Measure').click()
  await page.getByText('Airtime cannot be reached.').first().waitFor()
  ok('says so when the server is away')
  assert.deepEqual(mistakes, [])
}
