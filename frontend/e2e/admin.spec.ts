import AxeBuilder from '@axe-core/playwright'
import { expect, test } from '@playwright/test'
import { API, signIn } from './helpers'

test('admin: other users get no link, no page and no numbers', async ({ page, context }, info) => {
  await signIn(context, `e2e-admin-${info.project.name}@example.com`)
  expect((await context.request.get(`${API}/api/admin/stats`)).status()).toBe(404)
  await page.goto('/now')
  await page.getByRole('button', { name: 'Account menu' }).click()
  await expect(page.getByRole('menuitem', { name: 'Settings' })).toBeVisible()
  await expect(page.getByRole('menuitem', { name: 'Admin' })).toHaveCount(0)
  await page.goto('/admin')
  await expect(page.getByText('404')).toBeVisible()
})

// A test login never makes an admin, so the answers are stood in for here.
test('admin: the page reads well on every screen', async ({ page, context }, info) => {
  await signIn(context, `e2e-admin-${info.project.name}@example.com`)
  await page.route('**/api/me', async (route) => {
    const response = await route.fetch()
    await route.fulfill({ response, json: { ...(await response.json()), isAdmin: true } })
  })
  const day = (ago: number) => new Date(Date.now() - ago * 86_400_000).toISOString().slice(0, 10)
  const feature = (key: string, tried: number, still: number, last7: number | null, before7: number | null) =>
    ({ key, tried, still, window: key === 'goals' ? 31 : 7, last7, before7 })
  await page.route('**/api/admin/stats', route => route.fulfill({ json: {
    daily: false,
    periods: Array.from({ length: 12 }, (_, i) => ({ from: day((11 - i) * 7 + 6), to: day((11 - i) * 7), active: 6 + i, daysUsed: 3.6, new: 2, total: 8 + i * 2 })),
    people: { total: 30, new: 2, newBefore: 2, active: 17, activeBefore: 16, daysUsed: 3.6, daysUsedBefore: 3.4 },
    started: { signedUp: 30, finishedTask: 27, week2: { count: 20, of: 26 }, week4: { count: 12, of: 20 }, quiet: { count: 9, of: 27 } },
    features: [
      feature('tasks', 27, 17, 1180, 1163), feature('log', 25, 16, 32, 27), feature('time', 19, 12, 130, 108), feature('clock', 20, 14, 49, 49),
      feature('commitments', 14, 8, 12, 14), feature('goals', 15, 10, 7, 5), feature('wins', 14, 4, 5, null), feature('reviews', 6, 2, null, null),
    ],
    followThrough: { tasks: 86, commitments: 77 },
    health: { errors: 3, stuckClocks: 2, lastBackupAt: new Date(Date.now() - 13 * 3_600_000).toISOString(), databaseBytes: 13_841_203, openNow: 5 },
  } }))
  for (const scheme of ['light', 'dark'] as const) {
    await page.emulateMedia({ colorScheme: scheme })
    for (const width of [1280, 768, 390]) {
      await page.setViewportSize({ width, height: 900 })
      await page.goto('/admin')
      await expect(page.getByText('Still active after 4 weeks')).toBeVisible()
      await expect(page.getByText('13h ago')).toBeVisible()
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      await page.screenshot({ path: info.outputPath(`admin-${scheme}-${width}.png`), fullPage: true })
    }
    const r = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']).analyze()
    expect(r.violations.map(v => `${v.id}: ${v.nodes.map(n => n.target.join(' ')).slice(0, 3).join(', ')}`)).toEqual([])
  }
  await page.getByRole('button', { name: /^Users/ }).click()
  await expect(page.getByRole('img', { name: /^Users per week: 8, 10/ })).toBeVisible()
})
