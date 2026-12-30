import { expect, test } from '@playwright/test'
import { API, addLogEntry, freshUser, userFor } from './helpers'

test('no console errors in normal use', async ({ page, context }, info) => {
  const errors: string[] = []
  page.on('console', m => { if (m.type() === 'error') errors.push(m.text()) })
  page.on('pageerror', e => errors.push(String(e)))

  // signed out: the home page says what doti is, without a sign-in
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'Your Google account' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Privacy policy' })).toHaveAttribute('href', '/privacy')
  // the app itself goes to /sign-in without a failing request
  await page.goto('/log')
  await expect(page).toHaveURL(/\/sign-in$/)
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible()

  await freshUser(context, userFor(9, info.project.name))
  await page.goto('/log')
  await addLogEntry(page, 'Checked the console')
  const people = await (await context.request.get(`${API}/api/people`)).json()
  const paths = ['/people', '/goals', '/wins', '/review', '/review?step=3', '/review?step=6', '/settings', '/search?q=console']
  if (people.items[0]) paths.push(`/people/${people.items[0].id}`)
  for (const path of paths) {
    await page.goto(path)
    await expect(page.locator('h1')).toBeVisible()
    await expect(page.locator('.skeleton')).toHaveCount(0)
  }

  // moving between tabs, the second time with the data already there
  for (let i = 0; i < 2; i++) {
    for (const name of ['Now', 'Daily log', 'People', 'Goals', 'Review evidence', 'Weekly review']) {
      const link = page.getByRole('link', { name: new RegExp(`^${name}`) }).first()
      await link.click()
      await expect(link).toHaveAttribute('aria-current', 'page')
      await expect(page.locator('.skeleton')).toHaveCount(0)
    }
  }
  expect(errors).toEqual([])
})
