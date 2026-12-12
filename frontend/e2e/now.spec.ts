import { expect, test } from '@playwright/test'
import { API, freshUser, headers, userFor, utcDay } from './helpers'

test('add, start, pause, finish and log', async ({ page, context }, info) => {
  await freshUser(context, userFor(11, info.project.name))
  await page.goto('/now')
  await page.getByLabel('Add for later today').fill('Write spec')
  await page.keyboard.press('Enter')
  await page.getByRole('button', { name: 'Start', exact: true }).click()
  const timer = page.getByRole('timer')
  await expect(timer).toHaveText(/^0:0[1-9]$/)

  await page.getByRole('button', { name: 'Pause', exact: true }).click()
  await expect(timer).toHaveCount(0)
  await expect(page.locator('[data-row]', { hasText: 'Write spec' })).toContainText('0m')

  await page.getByRole('button', { name: 'More ways to finish' }).click()
  await page.getByRole('menuitem', { name: 'Finish and add to the log' }).click()
  await expect(page.getByText('Done today')).toBeVisible()
  await page.goto('/log')
  await expect(page.locator('[data-row]', { hasText: 'Write spec' })).toContainText('0m')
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
  await expect(page.getByRole('timer')).toHaveText(/^0:0\d$/)
})

test('leftover from yesterday', async ({ page, context }, info) => {
  await freshUser(context, userFor(14, info.project.name))
  const r = await context.request.post(`${API}/api/tasks`, { headers, data: { title: 'Old task', plannedFor: utcDay(-1) } })
  expect(r.status(), await r.text()).toBe(201)
  await page.goto('/now')
  const tab = page.getByRole('navigation').getByRole('link', { name: /^Now/ })
  await expect(tab).toContainText('1')
  await page.getByRole('button', { name: 'Move all to today' }).click()
  await expect(page.getByRole('heading', { name: 'From earlier' })).toHaveCount(0)
  await expect(tab).not.toContainText('1')
  await expect(page.locator('[data-row]', { hasText: 'Old task' })).toBeVisible()
})

test('Enter on a focused Focus button runs that button, not the shortcut', async ({ page, context }, info) => {
  await freshUser(context, userFor(15, info.project.name))
  for (const [title, start] of [['Second task', false], ['First task', true]] as const)
    expect((await context.request.post(`${API}/api/tasks`, { headers, data: { title, start } })).status()).toBe(201)
  await page.goto('/focus')
  await page.getByRole('button', { name: /^Next/ }).focus()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('heading', { name: 'Second task' })).toBeVisible()
  const now = await (await context.request.get(`${API}/api/now`)).json()
  expect(now.doneToday).toHaveLength(0)
})
