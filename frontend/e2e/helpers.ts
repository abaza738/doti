import { expect, type BrowserContext, type Page } from '@playwright/test'

export const API = process.env.E2E_API ?? 'http://localhost:8080'
const ORIGIN = process.env.E2E_BASE ?? 'http://localhost:3000'
export const headers = { 'Origin': ORIGIN, 'Content-Type': 'application/json' }

// Each test owns one allowlisted user (ALLOWED_EMAILS must list e2e1..e2e80@example.com).
// Browser projects share the API, so the project name keeps users apart.
export function userFor(n: number, project: string) {
  return `e2e${n + (project === 'firefox' ? 40 : 0)}@example.com`
}

export async function signIn(context: BrowserContext, email: string) {
  const r = await context.request.post(`${API}/auth/test-login`, { headers, data: { email, timeZone: 'UTC' } })
  expect(r.status(), await r.text()).toBe(204)
}

/** Sign in as a user with no data: deletes the account, then signs in again. */
export async function freshUser(context: BrowserContext, email: string) {
  await signIn(context, email)
  const r = await context.request.delete(`${API}/api/me`, { headers, data: { confirm: 'delete my data' } })
  expect(r.status(), await r.text()).toBe(204)
  await signIn(context, email)
}

export async function addLogEntry(page: Page, text: string) {
  await page.getByLabel('What did you do?').fill(text)
  await page.getByRole('button', { name: 'Add', exact: true }).click()
  await expect(page.getByText(text)).toBeVisible()
  await expect(page.locator('[id^="item-tmp-"]')).toHaveCount(0) // saved, not just shown
}

export function utcDay(offset = 0) {
  return new Date(Date.now() + offset * 86_400_000).toISOString().slice(0, 10)
}
