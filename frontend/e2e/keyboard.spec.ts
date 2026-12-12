import { expect, test } from '@playwright/test'
import { addLogEntry, freshUser, userFor } from './helpers'

test('keyboard: rows, row actions, tabs, quick log and palette', async ({ page, context }, info) => {
  await freshUser(context, userFor(7, info.project.name))
  await page.goto('/log')
  await addLogEntry(page, 'First entry')
  await addLogEntry(page, 'Second entry')
  await page.locator('body').click({ position: { x: 5, y: 5 } })

  // j selects the newest row, j again the next; w saves it as a win, x deletes it
  await page.keyboard.press('j')
  await expect(page.locator('[data-row]:focus')).toContainText('Second entry')
  await page.keyboard.press('j')
  await expect(page.locator('[data-row]:focus')).toContainText('First entry')
  await page.keyboard.press('w')
  await expect(page.locator('[data-row]:focus').getByRole('button', { name: 'Saved as win' })).toBeVisible()
  await page.keyboard.press('k')
  await page.keyboard.press('x')
  await expect(page.getByText('Second entry')).toHaveCount(0)
  await expect(page.locator('[data-row]:focus')).toContainText('First entry') // focus stays in the list

  // Ctrl+Z undoes the delete
  await page.keyboard.press('Control+z')
  await expect(page.getByText('Second entry')).toBeVisible()

  // e opens the editor, Esc returns to the row
  await page.locator('[data-row]', { hasText: 'First entry' }).focus()
  await page.keyboard.press('e')
  await expect(page.getByLabel('Text', { exact: true })).toBeFocused()
  await page.keyboard.press('Escape')
  await expect(page.locator('[data-row]:focus')).toContainText('First entry')

  // number keys switch tabs; c logs from anywhere
  await page.keyboard.press('4')
  await expect(page).toHaveURL(/\/goals$/)
  await page.locator('body').click({ position: { x: 5, y: 5 } })
  await page.keyboard.press('c')
  const dialog = page.getByRole('dialog', { name: 'Log entry' })
  await expect(dialog).toBeVisible()
  await page.keyboard.type('Logged from goals')
  await page.keyboard.press('Enter')
  await expect(dialog).toHaveCount(0)

  // Ctrl+K palette runs a command
  await page.keyboard.press('Control+k')
  await page.keyboard.type('daily log')
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(/\/log$/)
  await expect(page.getByText('Logged from goals')).toBeVisible()
})
