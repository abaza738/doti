import { expect, test } from '@playwright/test'
import { API, addLogEntry, fillNow, freshUser, userFor } from './helpers'

test.use({ viewport: { width: 360, height: 780 } })

test('no horizontal scroll at 360px on any page', async ({ page, context }, info) => {
  await freshUser(context, userFor(6, info.project.name))
  await page.goto('/log')
  await addLogEntry(page, 'Fixed a bug with an unreasonably_long_identifier_that_should_wrap_somewhere_inside_the_card')
  await fillNow(context)
  const people = await (await context.request.get(`${API}/api/people`)).json()
  const paths = ['/now', '/log', '/people', '/goals', '/wins', '/settings', '/search?q=bug',
    ...[1, 2, 3, 4, 5, 6].map(s => `/review?step=${s}`)]
  if (people.items[0]) paths.push(`/people/${people.items[0].id}`)
  for (const path of paths) {
    await page.goto(path)
    await expect(page.locator('h1')).toBeVisible()
    await expect(page.locator('.skeleton')).toHaveCount(0)
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
    expect(overflow, path).toBeLessThanOrEqual(0)
  }
})
