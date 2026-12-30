import { expect, test } from '@playwright/test'
import { addLogEntry, freshUser, signIn, userFor, utcDay } from './helpers'

test('log entry saved as a win and linked to a goal', async ({ page, context }, info) => {
  await freshUser(context, userFor(1, info.project.name))
  await page.goto('/goals')
  await page.getByLabel('Goal title').fill('Lead the sharding project')
  await page.getByRole('button', { name: 'Add goal' }).click()
  await expect(page.getByRole('heading', { name: 'Lead the sharding project' })).toBeVisible()

  await page.getByRole('link', { name: 'Daily log' }).click()
  await addLogEntry(page, 'Shipped the shard map')
  await page.getByRole('button', { name: 'Save as win' }).click()
  await expect(page.getByRole('button', { name: 'Saved as win' })).toBeDisabled()

  await page.getByRole('link', { name: 'Review evidence' }).click()
  const row = page.locator('li', { hasText: 'Shipped the shard map' })
  await row.getByLabel('Goal').selectOption({ label: 'Lead the sharding project' })
  await expect(page.getByRole('heading', { name: /Lead the sharding project/ })).toBeVisible()

  await page.getByRole('link', { name: 'Goals' }).click()
  await expect(page.getByRole('link', { name: '1 wins' })).toBeVisible()
  await page.getByRole('link', { name: 'Daily log' }).click()
  await expect(page.getByRole('button', { name: 'Saved as win' })).toBeVisible()
})

test('overdue commitment shows in the People badge until done', async ({ page, context }, info) => {
  await freshUser(context, userFor(2, info.project.name))
  await page.goto('/people')
  const people = page.getByRole('link', { name: /^People/ })
  await expect(people.locator('.badge')).toHaveCount(0)

  await page.getByLabel('Person').fill('Ann Lee')
  await page.getByRole('option', { name: "Create person 'Ann Lee'" }).click()
  await page.getByPlaceholder('What was promised').fill('Send the draft')
  await page.getByLabel('Due date').first().fill(utcDay(-3))
  await page.getByRole('button', { name: 'Add', exact: true }).click()
  await expect(page.getByText('Send the draft', { exact: true })).toBeVisible()
  await expect(people.locator('.badge')).toHaveText(/^1/)

  await page.getByLabel('Done: Send the draft').check()
  await expect(people.locator('.badge')).toHaveCount(0)
})

test('weekly review end to end', async ({ page, context }, info) => {
  await freshUser(context, userFor(3, info.project.name))
  await page.goto('/log')
  await addLogEntry(page, 'Wrote the RFC')
  await page.getByRole('link', { name: /Weekly review/ }).click()
  for (let step = 1; step < 6; step++) {
    await expect(page.getByText(`Step ${step} of 6`)).toBeVisible()
    await page.getByRole('button', { name: 'Next' }).click()
  }
  await expect(page.getByText('Step 6 of 6')).toBeVisible()
  await page.getByLabel('Reflection').fill('Good week')
  await page.getByRole('button', { name: 'Complete review' }).click()
  await expect(page.getByText(/Review complete for the week of/)).toBeVisible()
  const logStat = page.locator('dl div', { hasText: 'Log entries' })
  await expect(logStat.locator('dd')).toHaveText('1')

  await page.getByText('Past reviews').click()
  const history = page.locator('li', { hasText: 'Good week' })
  await expect(history).toContainText('1 log entries')
  await expect(history).toContainText('Completed')
})

test('delete then undo restores the item with its links', async ({ page, context }, info) => {
  await freshUser(context, userFor(4, info.project.name))
  await page.goto('/log')
  await page.getByLabel('What did you do?').fill('Paired on the flaky test')
  await page.getByLabel('People').fill('Mei Chen')
  await page.getByRole('option', { name: "Create person 'Mei Chen'" }).click()
  await page.getByRole('button', { name: 'Add', exact: true }).click()
  const row = page.locator('li', { hasText: 'Paired on the flaky test' })
  await expect(row).toContainText('Mei Chen')
  await expect(page.locator('[id^="item-tmp-"]')).toHaveCount(0) // saved, not just shown
  await expect(row).toHaveCount(1)

  await row.getByRole('button', { name: 'Delete entry' }).click()
  await expect(row).toHaveCount(0)
  await page.getByRole('button', { name: 'Undo' }).click()
  await expect(row).toContainText('Mei Chen')
  await page.reload()
  await expect(page.locator('li', { hasText: 'Paired on the flaky test' })).toContainText('Mei Chen')
})

test('a change in one tab appears in another within 5 seconds', async ({ browser }, info) => {
  const email = userFor(5, info.project.name)
  const a = await browser.newContext()
  const b = await browser.newContext()
  await freshUser(a, email)
  await signIn(b, email)
  const pa = await a.newPage()
  const pb = await b.newPage()
  await pb.goto('/log')
  await expect(pb.getByText('Nothing logged yet')).toBeVisible()
  await pa.goto('/log')
  await addLogEntry(pa, 'Seen across devices')
  await expect(pb.getByText('Seen across devices')).toBeVisible({ timeout: 5_000 })
  await a.close()
  await b.close()
})
