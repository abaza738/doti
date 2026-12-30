import { expect, test, type BrowserContext, type Page } from '@playwright/test'
import { API, freshUser, headers, userFor, utcDay } from './helpers'

// What must hold when the network is slow or down, a session ends, the day
// changes, or the user is faster than the server.

const post = async (context: BrowserContext, path: string, data: unknown) => {
  const r = await context.request.post(API + path, { headers, data })
  expect(r.ok(), `${path}: ${await r.text()}`).toBe(true)
  return r.status() === 204 ? null : r.json()
}
const now = async (context: BrowserContext) => (await context.request.get(`${API}/api/now`)).json()
// Focus shows "1h 02m 05s"; Now shows minutes, with the exact time on hover as "1:02:05".
const seconds = async (page: Page) =>
  (await page.getByRole('timer').getAttribute('title') ?? await page.getByRole('timer').innerText()).match(/\d+/g)!.reduce((n, p) => n * 60 + Number(p), 0)
const row = (page: Page, text: string) => page.locator('[data-row]', { hasText: text })

test('the timer keeps its time going in and out of Focus', async ({ page, context }, info) => {
  await freshUser(context, userFor(16, info.project.name))
  await post(context, '/api/entries', { text: 'Deep work', status: 'active' })
  await page.goto('/now')
  await expect(page.getByRole('timer')).toHaveAttribute('title', '0:05', { timeout: 15_000 })
  const start = Date.now()
  for (let i = 0; i < 2; i++) {
    await page.getByRole('button', { name: /^Focus/ }).click()
    await expect(page).toHaveURL(/\/focus$/)
    await expect(page.getByRole('timer')).toBeVisible()
    expect(await seconds(page)).toBeGreaterThanOrEqual(5 + Math.floor((Date.now() - start) / 1000) - 1)
    await page.waitForTimeout(1500)
    await page.getByRole('button', { name: /^Exit/ }).click()
    await expect(page).toHaveURL(/\/now$/)
    await expect(page.getByRole('timer')).toBeVisible()
    expect(await seconds(page)).toBeGreaterThanOrEqual(5 + Math.floor((Date.now() - start) / 1000) - 1)
  }
  // and it agrees with the server
  const server = (await now(context)).active.todaySeconds
  expect(Math.abs(await seconds(page) - server)).toBeLessThanOrEqual(1)
})

test('leaving full screen leaves Focus', async ({ page, context }, info) => {
  await freshUser(context, userFor(17, info.project.name))
  await post(context, '/api/entries', { text: 'Deep work', status: 'active' })
  await page.goto('/now')
  await page.getByRole('button', { name: /^Focus/ }).click()
  await expect(page).toHaveURL(/\/focus$/)
  await page.waitForFunction(() => !!document.fullscreenElement)
  await page.evaluate(() => document.exitFullscreen()) // what the browser does on Esc
  await expect(page).toHaveURL(/\/now$/)
})

test('editing a second task edits that task', async ({ page, context }, info) => {
  await freshUser(context, userFor(18, info.project.name))
  await post(context, '/api/entries', { text: 'Alpha', status: 'open' })
  await post(context, '/api/entries', { text: 'Beta', status: 'open' })
  await page.goto('/now')
  const title = page.getByLabel('Text', { exact: true })
  for (const name of ['Alpha', 'Beta']) {
    await row(page, name).click()
    await page.getByRole('button', { name: 'Edit', exact: true }).click()
    await expect(title).toHaveValue(name)
    await page.getByRole('button', { name: 'Save' }).click()
    await expect(title).toHaveCount(0)
  }
  expect((await now(context)).queue.map((t: { text: string }) => t.text).sort()).toEqual(['Alpha', 'Beta'])
})

test('adding time keeps the text being edited', async ({ page, context }, info) => {
  await freshUser(context, userFor(19, info.project.name))
  await post(context, '/api/entries', { text: 'Alpha', status: 'open' })
  await page.goto('/now')
  await row(page, 'Alpha').click()
  await page.getByRole('button', { name: 'Edit', exact: true }).click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByLabel('Text', { exact: true })).toHaveValue('Alpha')
  await dialog.getByLabel('Text', { exact: true }).fill('Alpha, renamed')
  await dialog.getByLabel('Date').fill(utcDay(-1))
  await dialog.getByLabel('From').fill('09:00')
  await dialog.getByLabel('To', { exact: true }).fill('10:00')
  await dialog.getByRole('button', { name: 'Add time' }).click()
  await expect(dialog.getByRole('listitem')).toHaveCount(1)
  await expect(dialog.getByLabel('Text', { exact: true })).toHaveValue('Alpha, renamed')
})

test('typing notes then pressing Pause does both', async ({ page, context }, info) => {
  await freshUser(context, userFor(20, info.project.name))
  await post(context, '/api/entries', { text: 'Deep work', status: 'active' })
  await page.route('**/api/entries/*', async (r) => { await new Promise(f => setTimeout(f, 600)); await r.continue() }) // a slow save
  await page.goto('/now')
  await page.getByLabel('Notes').fill('Half way through')
  await page.getByRole('button', { name: 'Pause', exact: true }).click()
  await expect(page.getByRole('timer')).toHaveCount(0)
  await expect.poll(async () => (await now(context)).queue[0]).toMatchObject({ notes: 'Half way through', status: 'open' })
})

test('notes are saved when the page is left from the keyboard', async ({ page, context }, info) => {
  await freshUser(context, userFor(21, info.project.name))
  await post(context, '/api/entries', { text: 'Deep work', status: 'open' })
  await page.goto('/now')
  await row(page, 'Deep work').click()
  await page.getByLabel('Notes').fill('Do not lose this')
  await page.keyboard.press('Control+k')
  await page.keyboard.type('go to goals')
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(/\/goals$/)
  await expect.poll(async () => (await now(context)).queue[0].notes).toBe('Do not lose this')
})

test('notes are saved when the page is closed right after typing', async ({ page, context }, info) => {
  await freshUser(context, userFor(33, info.project.name))
  await post(context, '/api/entries', { text: 'Deep work', status: 'open' })
  await page.goto('/now')
  await row(page, 'Deep work').click()
  await page.getByLabel('Notes').fill('Last words')
  await page.goto('about:blank')
  await expect.poll(async () => (await now(context)).queue[0].notes).toBe('Last words')
})

test('notes written in another tab are not overwritten by looking at them', async ({ page, context }, info) => {
  await freshUser(context, userFor(22, info.project.name))
  const t = await post(context, '/api/entries', { text: 'Deep work', notes: 'old', status: 'open' })
  await page.goto('/now')
  await row(page, 'Deep work').click()
  await expect(page.getByLabel('Notes')).toHaveValue('old')
  expect((await context.request.patch(`${API}/api/entries/${t.id}`, { headers, data: { notes: 'new' } })).ok()).toBe(true)
  await expect(page.getByLabel('Notes')).toHaveValue('new')
  await page.getByLabel('Notes').focus()
  await page.getByLabel('Add for later today').focus()
  await page.waitForTimeout(500)
  expect((await now(context)).queue[0].notes).toBe('new')
})

test('tasks typed faster than the server answers are all kept', async ({ page, context }, info) => {
  await freshUser(context, userFor(23, info.project.name))
  await page.route('**/api/entries', async (r) => { await new Promise(f => setTimeout(f, 500)); await r.continue() })
  await page.goto('/now')
  const input = page.getByLabel('Add for later today')
  for (const t of ['One', 'Two', 'Three']) {
    await input.fill(t)
    await input.press('Enter')
  }
  for (const t of ['One', 'Two', 'Three']) await expect(row(page, t)).toBeVisible({ timeout: 10_000 })
})

test('moving a task several places quickly lands where it was put', async ({ page, context }, info) => {
  await freshUser(context, userFor(24, info.project.name))
  for (const t of ['A1', 'B2', 'C3', 'D4']) await post(context, '/api/entries', { text: t, status: 'open' })
  await page.route('**/api/entries/reorder', async (r) => { await new Promise(f => setTimeout(f, 400)); await r.continue() })
  await page.goto('/now')
  await row(page, 'A1').focus()
  for (let i = 0; i < 3; i++) {
    await page.keyboard.press('Shift+ArrowDown')
    await page.waitForTimeout(60)
  }
  await expect.poll(async () => (await now(context)).queue.map((t: { text: string }) => t.text), { timeout: 10_000 }).toEqual(['B2', 'C3', 'D4', 'A1'])
})

test('a failed save can be tried again and nothing typed is lost', async ({ page, context }, info) => {
  await freshUser(context, userFor(25, info.project.name))
  await page.goto('/log')
  await expect(page.getByText('Nothing logged yet')).toBeVisible()
  await page.route('**/api/entries', r => (r.request().method() === 'POST' ? r.abort() : r.continue()))
  await page.getByLabel('What did you do?').fill('Wrote a long entry')
  await page.getByRole('button', { name: 'Add', exact: true }).click()
  const again = page.getByRole('button', { name: 'Try again' })
  await expect(again).toBeVisible()
  await page.waitForTimeout(6500) // it outlives an ordinary toast
  await page.unroute('**/api/entries')
  await again.click()
  await expect(row(page, 'Wrote a long entry')).toBeVisible()
  await page.reload()
  await expect(row(page, 'Wrote a long entry')).toBeVisible()
})

test('Focus says so when an action fails', async ({ page, context }, info) => {
  await freshUser(context, userFor(26, info.project.name))
  await post(context, '/api/entries', { text: 'Deep work', status: 'active' })
  await page.goto('/focus')
  await page.route('**/transition', r => r.fulfill({ status: 500, headers: { 'Access-Control-Allow-Origin': new URL(page.url()).origin, 'Access-Control-Allow-Credentials': 'true' }, json: { error: { code: 'internal', message: 'Something went wrong. Try again.' } } }))
  await page.getByRole('button', { name: /^Pause/ }).click()
  await expect(page.getByRole('alert')).toContainText('Something went wrong')
})

test('changes made while live updates were down show once they are back', async ({ page, context }, info) => {
  await freshUser(context, userFor(27, info.project.name))
  await page.route('**/api/events', r => r.abort())
  await page.goto('/log')
  await expect(page.getByText('Nothing logged yet')).toBeVisible()
  await page.waitForTimeout(500)
  await post(context, '/api/entries', { text: 'Added elsewhere', date: utcDay() })
  await page.unroute('**/api/events')
  await expect(page.getByText('Added elsewhere')).toBeVisible({ timeout: 10_000 })
})

test('a slow old answer does not replace a newer one', async ({ page, context }, info) => {
  await freshUser(context, userFor(28, info.project.name))
  await page.goto('/now')
  await expect(page.getByLabel('What are you working on?')).toBeVisible()
  let first = true
  await page.route('**/api/now', async (r) => {
    const slow = first
    first = false
    const res = await r.fetch()
    if (slow) await new Promise(f => setTimeout(f, 2500))
    await r.fulfill({ response: res })
  })
  await post(context, '/api/entries', { text: 'First', status: 'open' })
  await page.waitForTimeout(700)
  await post(context, '/api/entries', { text: 'Second', status: 'open' })
  await expect(row(page, 'Second')).toBeVisible()
  await page.waitForTimeout(2500)
  await expect(row(page, 'Second')).toBeVisible()
})

test('an ended session goes to sign-in', async ({ page, context }, info) => {
  await freshUser(context, userFor(29, info.project.name))
  await page.goto('/now')
  await expect(page.getByLabel('What are you working on?')).toBeVisible()
  await post(context, '/auth/logout-all', {}) // from another device; nothing is clicked here
  await expect(page).toHaveURL(/\/sign-in$/)
  await page.waitForTimeout(1000)
  await expect(page).toHaveURL(/\/sign-in$/)
})

test('an unreachable server is not mistaken for being signed out', async ({ page, context }, info) => {
  await freshUser(context, userFor(30, info.project.name))
  const api = /\/(api|auth|healthz)(\/|$)/ // the site may be on the same address
  await page.route(api, r => r.abort())
  await page.goto('/now')
  await expect(page.getByText("Can't reach the server.").first()).toBeVisible()
  await expect(page).toHaveURL(/\/now$/)
  await page.unroute(api)
  await expect(page.getByLabel('What are you working on?')).toBeVisible({ timeout: 15_000 })
})

test('a page left open overnight logs to the new day', async ({ page, context }, info) => {
  await freshUser(context, userFor(31, info.project.name))
  const midnight = Date.parse(utcDay(1) + 'T00:00:00Z')
  await page.clock.install({ time: midnight - 120_000 })
  await page.goto('/log')
  await expect(page.getByLabel('Date').first()).toHaveValue(utcDay())
  await page.clock.runFor(4 * 60_000)
  await expect(page.getByLabel('Date').first()).toHaveValue(utcDay(1))
})

test('a reflection stays with its own week', async ({ page, context }, info) => {
  await freshUser(context, userFor(32, info.project.name))
  await page.goto('/review?step=6')
  await page.getByLabel('Reflection').fill('About this week')
  const d = new Date(utcDay())
  const lastWeek = utcDay(-((d.getUTCDay() + 6) % 7) - 7)
  await page.evaluate((w) => { history.pushState({}, '', `/review?step=6&week=${w}`); dispatchEvent(new PopStateEvent('popstate', { state: {} })) }, lastWeek)
  await expect(page.getByText(', last week')).toBeVisible()
  await expect(page.getByLabel('Reflection')).toHaveValue('')
  await page.getByLabel('Reflection').fill('About last week')
  await page.getByRole('button', { name: 'Complete review' }).click()
  await expect(page.getByText(/Review complete/)).toBeVisible()
  await page.getByRole('link', { name: 'Back to this week' }).click()
  for (let i = 0; i < 5; i++) await page.getByRole('button', { name: 'Next' }).click()
  await expect(page.getByLabel('Reflection')).toHaveValue('About this week') // the draft was kept
  await expect(page.getByRole('button', { name: 'Complete review' })).toBeVisible()
})

test('after the computer sleeps, live updates come back by themselves', async ({ page, context }, info) => {
  await freshUser(context, userFor(34, info.project.name))
  await page.clock.install()
  const streams: string[] = []
  page.on('request', (r) => { if (r.url().endsWith('/api/events')) streams.push(r.url()) })
  await page.goto('/log')
  await expect(page.getByText('Nothing logged yet')).toBeVisible()
  await expect.poll(() => streams.length).toBe(1)
  await page.clock.fastForward('03:00:00')
  await page.clock.runFor(11_000)
  await expect.poll(() => streams.length).toBe(2)
})

test('a long stretch away from the page does not change the time', async ({ page, context }, info) => {
  await freshUser(context, userFor(35, info.project.name))
  await post(context, '/api/entries', { text: 'Deep work', status: 'active' })
  await page.clock.install()
  await page.goto('/now')
  await expect(page.getByRole('timer')).toBeVisible()
  await page.getByRole('link', { name: 'Goals' }).click()
  await page.route('**/api/now', r => r.abort()) // only the cached answer is left
  await page.clock.fastForward('00:50:00')
  await page.getByRole('link', { name: /^Now/ }).click()
  await expect(page.getByRole('timer')).toHaveText(/^5\dm$/)
  await page.getByRole('button', { name: /^Focus/ }).click()
  await expect(page).toHaveURL(/\/focus$/)
  await expect(page.getByRole('timer')).toHaveText(/^5\dm \d\ds$/)
})

test('signing out without a connection says so and stays signed in', async ({ page, context }, info) => {
  await freshUser(context, userFor(37, info.project.name))
  await page.goto('/now')
  await expect(page.getByLabel('What are you working on?')).toBeVisible()
  await page.route('**/auth/logout', r => r.abort())
  await page.getByRole('button', { name: /account/i }).click()
  await page.getByRole('menuitem', { name: 'Sign out' }).click()
  await expect(page.getByText("Can't reach the server.").first()).toBeVisible()
  await page.waitForTimeout(500)
  await expect(page).toHaveURL(/\/now$/)
})

test('one failing request does not set off endless refetching', async ({ page, context }, info) => {
  await freshUser(context, userFor(38, info.project.name))
  await page.goto('/now')
  await expect(page.getByLabel('What are you working on?')).toBeVisible()
  let requests = 0
  await page.route('**/api/now', r => r.abort())
  page.on('request', (r) => { if (r.url().includes('/api/')) requests++ })
  await post(context, '/api/entries', { text: 'From elsewhere', status: 'open' })
  await page.waitForTimeout(3000)
  expect(requests).toBeGreaterThan(0)
  expect(requests).toBeLessThan(20)
})

test('an entry added while the list is still loading shows, even without live updates', async ({ page, context }, info) => {
  await freshUser(context, userFor(39, info.project.name))
  await page.route('**/api/events', r => r.abort())
  let first = true
  await page.route('**/api/entries?*', async (r) => {
    if (!first) return r.continue()
    first = false
    const old = await r.fetch() // the empty list, answered late
    await new Promise(done => setTimeout(done, 1500))
    await r.fulfill({ response: old })
  })
  await page.goto('/log')
  await page.getByLabel('What did you do?').fill('Typed early')
  await page.getByRole('button', { name: 'Add', exact: true }).click()
  await page.waitForTimeout(2500)
  await expect(page.getByText('Typed early')).toBeVisible()
})

test('undo works before the server has confirmed the delete', async ({ page, context }, info) => {
  await freshUser(context, userFor(40, info.project.name))
  await post(context, '/api/entries', { text: 'Keep me', date: new Date().toISOString().slice(0, 10) })
  await page.route('**/api/entries/*', async (r) => { // the delete, not the restore
    await new Promise(done => setTimeout(done, 1500))
    await r.continue()
  })
  await page.goto('/log')
  await page.getByRole('button', { name: 'Delete entry' }).click()
  await expect(page.getByText('Keep me')).toHaveCount(0)
  await page.keyboard.press('Control+z')
  await page.waitForTimeout(2500)
  await expect(page.getByText('Keep me')).toBeVisible()
})

test('undo works before the server has confirmed "Marked done"', async ({ page, context }, info) => {
  await freshUser(context, userFor(49, info.project.name))
  const person = await post(context, '/api/people', { name: 'Kim' })
  const c = await post(context, '/api/commitments', { personId: person.id, text: 'Send the notes' })
  let slow = true
  await page.route('**/api/commitments/*', async (r) => {
    if (slow) await new Promise(done => setTimeout(done, 1500))
    slow = false
    await r.continue()
  })
  await page.goto(`/people/${person.id}`)
  await page.getByLabel('Done: Send the notes').click()
  await page.getByRole('button', { name: 'Undo' }).click({ timeout: 1000 })
  await page.waitForTimeout(2500) // the save, then the undo
  await expect(page.getByLabel('Done: Send the notes')).not.toBeChecked()
  const list = await (await context.request.get(`${API}/api/commitments`)).json()
  expect(list.items.find((x: { id: string }) => x.id === c.id).status).toBe('open')
})

test('a double click on Clock out does not clock back in', async ({ page, context }, info) => {
  await freshUser(context, userFor(36, info.project.name))
  await post(context, '/api/clock/in', {})
  await page.goto('/now')
  await page.getByRole('button', { name: 'Clock out' }).dblclick({ delay: 60 })
  await page.waitForTimeout(1000)
  expect((await now(context)).clock).toBeNull()
  await expect(page.getByText('Clocked out')).toBeVisible()
  await page.getByRole('button', { name: 'Clock in' }).click() // one press still works
  await expect(page.getByText('Clocked in')).toBeVisible()
})

test.describe('on a device in another time zone', () => {
  test.use({ timezoneId: 'Asia/Tokyo' })
  test('times follow the zone in Settings', async ({ page, context }, info) => {
    await freshUser(context, userFor(50, info.project.name)) // the account is in UTC
    const e = await post(context, '/api/entries', { text: 'Zoned', date: utcDay() })
    await post(context, `/api/entries/${e.id}/sessions`, { startedAt: `${utcDay(-1)}T09:00:00Z`, endedAt: `${utcDay(-1)}T10:30:00Z` })
    await page.goto('/log')
    await page.getByRole('button', { name: 'Edit entry' }).click()
    const dialog = page.getByRole('dialog')
    await expect(dialog.getByLabel('From').first()).toHaveValue('09:00')
    await expect(dialog.getByLabel('To', { exact: true }).first()).toHaveValue('10:30')
    await dialog.getByLabel('To', { exact: true }).first().fill('11:00')
    await dialog.getByLabel('To', { exact: true }).first().blur()
    await expect.poll(async () => (await (await context.request.get(`${API}/api/entries/${e.id}/sessions`)).json()).items[0].endedAt)
      .toContain('T11:00:00')
  })
})
