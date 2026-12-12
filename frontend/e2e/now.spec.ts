import { expect, test, type Locator } from '@playwright/test'
import { API, addLogEntry, freshUser, headers, userFor, utcDay } from './helpers'

test('add, start, pause, finish, and it is in the log', async ({ page, context }, info) => {
  await freshUser(context, userFor(11, info.project.name))
  await page.goto('/now')
  await page.getByLabel('Add for later today').fill('Write spec')
  await page.keyboard.press('Enter')
  const row = page.locator('[data-row]', { hasText: 'Write spec' })
  await row.hover()
  await page.getByRole('button', { name: 'Start Write spec' }).click()
  const timer = page.getByRole('timer')
  await expect(timer).toHaveText('<1m')
  await expect(timer).toHaveAttribute('title', /^0:0[1-9]$/)

  await page.getByRole('button', { name: 'Pause', exact: true }).click()
  await expect(timer).toHaveCount(0)
  await expect(row).toContainText('<1m')

  await row.getByRole('button', { name: 'Write spec', exact: false }).first().click()
  await row.getByRole('button', { name: 'Finish' }).click()
  await expect(page.getByRole('list', { name: 'Done today' })).toContainText('Write spec')
  await page.goto('/log')
  await expect(page.locator('[data-row]', { hasText: 'Write spec' })).toContainText('<1m')
})

test('start in one tab shows in Focus in another', async ({ context }, info) => {
  await freshUser(context, userFor(12, info.project.name))
  const focus = await context.newPage()
  await focus.goto('/focus')
  await expect(focus.getByLabel('What are you working on?')).toBeVisible()
  const now = await context.newPage()
  await now.goto('/now')
  await now.getByLabel('Add for later today').fill('Cross-tab task')
  await now.keyboard.press('Shift+Enter')
  await expect(focus.getByRole('heading', { name: 'Cross-tab task' })).toBeVisible({ timeout: 5_000 })
  await expect(focus.getByRole('timer')).toBeVisible()
})

// The timer is server time minus the session start, so a device clock that is
// off (or jumped while the tab slept) does not change it.
test('timer follows the server clock, not the device clock', async ({ page, context }, info) => {
  await freshUser(context, userFor(13, info.project.name))
  await page.clock.install({ time: Date.now() + 3_600_000 })
  await page.goto('/now')
  await page.getByLabel('Add for later today').fill('Long task')
  await page.keyboard.press('Shift+Enter')
  await expect(page.getByRole('timer')).toHaveAttribute('title', /^0:0\d$/)
})

test('leftover from yesterday', async ({ page, context }, info) => {
  await freshUser(context, userFor(14, info.project.name))
  const r = await context.request.post(`${API}/api/entries`, { headers, data: { text: 'Old task', date: utcDay(-1), status: 'open' } })
  expect(r.status(), await r.text()).toBe(201)
  await page.goto('/now')
  const tab = page.getByRole('navigation').getByRole('link', { name: /^Now/ })
  await expect(tab).toContainText('1')
  const tray = page.getByRole('region', { name: 'Parked' })
  await expect(tray).toContainText('From ')
  await tray.getByRole('button', { name: 'Old task' }).click()
  const top = async (l: Locator) => Math.round((await l.boundingBox())!.y)
  expect(await top(tray.locator('[data-row]'))).toBeGreaterThanOrEqual(await top(tray)) // all of the opened card shows
  await tray.getByRole('button', { name: 'Move to today' }).click()
  await expect(page.getByRole('list', { name: 'Today', exact: true })).toContainText('Old task')
  await expect(tray).toHaveCount(0)
  await expect(tab).not.toContainText('1')
})

test('the clock says whether you are in or out', async ({ page, context }, info) => {
  await freshUser(context, userFor(41, info.project.name))
  await page.goto('/now')
  const clock = page.getByRole('region', { name: 'Time clock' })
  await expect(clock).toContainText('Clocked out')
  await clock.getByRole('button', { name: 'Clock in' }).click()
  await expect(clock).toContainText('Clocked in')
  await expect(clock).toContainText(/since \d\d:\d\d/)
  await clock.getByRole('button', { name: 'Clock out' }).click()
  await expect(clock).toContainText('Clocked out')
  await expect(clock.getByRole('button', { name: 'Clock in' })).toBeVisible()
})

test('the running task stays put as the day fills, level with the clock', async ({ page, context }, info) => {
  await freshUser(context, userFor(48, info.project.name))
  const add = async (text: string, status: string) => {
    const r = await context.request.post(`${API}/api/entries`, { headers, data: { text, status } })
    expect(r.status()).toBe(201)
    return (await r.json()).id as string
  }
  await page.goto('/now')
  const top = async (l: Locator) => Math.round((await l.boundingBox())!.y)
  const idle = await top(page.locator('.slab'))
  await add('In hand', 'active')
  const running = page.locator('.slab', { hasText: 'In hand' })
  await expect(running).toBeVisible()
  expect(await top(running)).toBe(idle)
  for (let i = 1; i <= 20; i++) await add(`Later ${i}`, 'open')
  await expect(page.getByRole('list', { name: 'Today', exact: true })).toContainText('Later 20')
  expect(await top(running)).toBe(idle)
  const done = await add('Earlier', 'open')
  expect((await context.request.post(`${API}/api/entries/${done}/transition`, { headers, data: { to: 'done' } })).status()).toBe(200)
  await expect(page.getByRole('list', { name: 'Done today' })).toContainText('Earlier')
  expect(await top(running)).toBe(idle)
  expect(await top(page.getByRole('region', { name: 'Time clock' }))).toBe(idle)
})

test('the clock shows the time worked today, not the time of day', async ({ page, context }, info) => {
  await freshUser(context, userFor(47, info.project.name))
  await page.clock.install()
  await page.goto('/now')
  const clock = page.getByRole('region', { name: 'Time clock' })
  await expect(clock.getByRole('img', { name: '0m today' })).toBeVisible()
  await clock.getByRole('button', { name: 'Clock in' }).click()
  await expect(clock).toContainText(/since \d\d:\d\d/)
  await page.waitForLoadState('networkidle')
  await page.route('**/api/now', r => r.abort()) // the server's day has not moved on with the page's
  await page.clock.fastForward('01:05:00')
  await expect(clock.getByRole('img', { name: '1h 05m today' })).toBeVisible()
})

test('drag between today and the parked tray', async ({ page, context }, info) => {
  await freshUser(context, userFor(42, info.project.name))
  for (const data of [{ text: 'Alpha', status: 'open' }, { text: 'Beta', status: 'open' }, { text: 'Old task', date: utcDay(-1), status: 'open' }])
    expect((await context.request.post(`${API}/api/entries`, { headers, data })).status()).toBe(201)
  await page.goto('/now')
  const row = (text: string) => page.locator('[data-row]', { hasText: text })
  const tray = page.getByRole('region', { name: 'Parked' })
  const queue = async () => (await (await context.request.get(`${API}/api/now`)).json()).queue.map((t: { text: string }) => t.text)
  await row('Old task').dragTo(row('Beta')) // lands where it was dropped
  await expect.poll(queue).toEqual(['Alpha', 'Old task', 'Beta'])
  await expect(tray).toHaveCount(0)
  await row('Beta').dragTo(row('Alpha'))
  await expect.poll(queue).toEqual(['Beta', 'Alpha', 'Old task'])
  await page.getByRole('button', { name: 'Alpha', exact: true }).click()
  await row('Alpha').getByRole('button', { name: 'Park' }).click()
  await page.getByRole('menuitem', { name: 'Until next week' }).click()
  await expect(tray).toContainText(/Back .*Alpha/s)
  await row('Beta').dragTo(tray)
  await expect(tray).toContainText(/Parked today.*Beta/s)
  await row('Alpha').dragTo(tray) // already there: keeps its date
  await page.waitForTimeout(500)
  await expect(tray).toContainText(/Back .*Alpha/s)
})

test('a parked task that is back today can be finished', async ({ page, context }, info) => {
  await freshUser(context, userFor(43, info.project.name))
  const t = await (await context.request.post(`${API}/api/entries`, { headers, data: { text: 'Back again', status: 'open' } })).json()
  expect((await context.request.post(`${API}/api/entries/${t.id}/transition`, { headers, data: { to: 'parked', parkUntil: utcDay() } })).status()).toBe(200)
  await page.goto('/now')
  const row = page.locator('[data-row]', { hasText: 'Back again' })
  await expect(row).toContainText('Back from parked')
  await row.focus()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('list', { name: 'Done today' })).toContainText('Back again')
})

test('Enter on a focused Focus button runs that button, not the shortcut', async ({ page, context }, info) => {
  await freshUser(context, userFor(15, info.project.name))
  for (const [text, status] of [['Second task', 'open'], ['First task', 'active']])
    expect((await context.request.post(`${API}/api/entries`, { headers, data: { text, status } })).status()).toBe(201)
  await page.goto('/focus')
  await page.getByRole('button', { name: /^Next/ }).focus()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('heading', { name: 'Second task' })).toBeVisible()
  const now = await (await context.request.get(`${API}/api/now`)).json()
  expect(now.doneToday).toHaveLength(0)
})

test('Focus keeps a paused task in hand, and Space works after a click', async ({ page, context }, info) => {
  await freshUser(context, userFor(46, info.project.name))
  for (const [text, status] of [['First in line', 'open'], ['In hand', 'active']])
    expect((await context.request.post(`${API}/api/entries`, { headers, data: { text, status } })).status()).toBe(201)
  await page.goto('/focus')
  const title = page.getByRole('heading', { level: 2 })
  await expect(page.getByRole('timer')).toHaveText(/^0m 0[1-9]s$/)
  await page.getByRole('button', { name: /^Pause/ }).click()
  await expect(page.getByRole('button', { name: /^Start/ })).toBeVisible()
  await expect(title).toHaveText('In hand') // though another is first in the queue
  await page.keyboard.press('Space')
  await expect(page.getByRole('timer')).toBeVisible()
  await expect(title).toHaveText('In hand')
  await page.getByRole('button', { name: /^Next/ }).click()
  await expect(title).toHaveText('First in line')
  await page.keyboard.press('Space') // pauses; does not press Next again
  await expect(page.getByRole('button', { name: /^Start/ })).toBeVisible()
  await expect(title).toHaveText('First in line')
})

test('a log entry and a task are the same thing', async ({ page, context }, info) => {
  await freshUser(context, userFor(44, info.project.name))
  const sam = await (await context.request.post(`${API}/api/people`, { headers, data: { name: 'Sam Rivera' } })).json()
  const old = utcDay(-3)
  expect((await context.request.post(`${API}/api/entries`, { headers, data: { text: 'Fixed the importer', date: old, personIds: [sam.id] } })).status()).toBe(201)
  await page.goto('/log')
  const entry = page.locator('[data-row]', { hasText: 'Fixed the importer' })

  // reopened by mistake: undo puts it back on its own day
  const saved = async () => (await (await context.request.get(`${API}/api/entries`)).json()).items[0]
  await entry.getByRole('button', { name: 'Reopen entry' }).click()
  await expect(entry).toHaveCount(0)
  await page.getByRole('button', { name: 'Undo' }).click()
  await expect(entry).toBeVisible()
  expect(await saved()).toMatchObject({ status: 'done', date: old })

  // reopened for real: on today, with its person, and no longer in the log
  await entry.getByRole('button', { name: 'Reopen entry' }).click()
  await expect(entry).toHaveCount(0)
  await page.getByRole('link', { name: /^Now/ }).click()
  await expect(page.getByRole('list', { name: 'Today', exact: true })).toContainText('Sam Rivera')
  await entry.getByRole('button', { name: /^Fixed the importer/ }).click()
  await entry.getByRole('button', { name: 'Finish' }).click()
  await expect(page.getByRole('list', { name: 'Done today' })).toContainText('Fixed the importer')
  expect(await saved()).toMatchObject({ status: 'done', date: utcDay() })

  // written straight into the log: also done today
  await page.getByRole('link', { name: 'Daily log' }).click()
  await addLogEntry(page, 'Helped Alex')
  await page.getByRole('link', { name: /^Now/ }).click()
  await expect(page.getByRole('list', { name: 'Done today' })).toContainText('Helped Alex')
})

test('people can be added to a task, and search opens it on Now', async ({ page, context }, info) => {
  await freshUser(context, userFor(45, info.project.name))
  expect((await context.request.post(`${API}/api/entries`, { headers, data: { text: 'Plan the offsite', status: 'open' } })).status()).toBe(201)
  await page.goto('/log')
  await page.getByLabel('Search everything').fill('offsite')
  await page.getByRole('option', { name: /Plan the offsite/ }).click()
  await expect(page).toHaveURL(/\/now/)
  const task = page.locator('[data-row]', { hasText: 'Plan the offsite' })
  await expect(task).toBeFocused()

  await page.keyboard.press('e')
  const dialog = page.getByRole('dialog', { name: 'Edit task' })
  await expect(dialog.getByLabel('Text', { exact: true })).toBeFocused()
  await dialog.getByLabel('People').fill('Mei Chen')
  await page.getByRole('option', { name: "Create person 'Mei Chen'" }).click()
  await expect(dialog.getByRole('button', { name: 'Remove Mei Chen' })).toBeVisible()
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog).toHaveCount(0)
  await expect(task).toContainText('Mei Chen')
})
