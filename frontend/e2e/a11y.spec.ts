import AxeBuilder from '@axe-core/playwright'
import { expect, test } from '@playwright/test'
import { API, addLogEntry, freshUser, headers, userFor } from './helpers'

// WCAG 2.1 AA on every page, light and dark.
for (const scheme of ['light', 'dark'] as const) {
  test(`axe: no WCAG AA violations (${scheme})`, async ({ page, context }, info) => {
    test.setTimeout(60_000)
    await page.emulateMedia({ colorScheme: scheme })
    await freshUser(context, userFor(scheme === 'light' ? 36 : 8, info.project.name))
    await page.goto('/log')
    await addLogEntry(page, 'Reviewed the deploy plan')
    await context.request.post(`${API}/api/tasks`, { headers, data: { title: 'Draft the release notes', start: true } })
    const people = await (await context.request.get(`${API}/api/people`)).json()
    const paths = ['/now', '/focus', '/log', '/people', '/goals', '/wins', '/review', '/settings', '/search?q=deploy']
    if (people.items[0]) paths.push(`/people/${people.items[0].id}`)
    for (const path of paths) {
      await page.goto(path)
      await expect(page.locator('h1')).toBeVisible()
      await expect(page.locator('.skeleton')).toHaveCount(0)
      const r = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']).analyze()
      const found = r.violations.map(v => `${v.id}: ${v.nodes.map(n => n.target.join(' ')).slice(0, 3).join(', ')}`)
      expect(found, path).toEqual([])
    }
  })
}
