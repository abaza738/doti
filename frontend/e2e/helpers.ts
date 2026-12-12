import { expect, type BrowserContext, type Page } from '@playwright/test'

export const API = process.env.E2E_API ?? 'http://localhost:8080'
const ORIGIN = process.env.E2E_BASE ?? 'http://localhost:3000'
export const headers = { 'Origin': ORIGIN, 'Content-Type': 'application/json' }

// Each test owns one allowlisted user (ALLOWED_EMAILS must list e2e1..e2e100@example.com).
// Browser projects share the API, so the project name keeps users apart.
export function userFor(n: number, project: string) {
  return `e2e${n + (project === 'firefox' ? 50 : 0)}@example.com`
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

/** Something of every kind on the Now page: done, running, queued, left over, parked. */
export async function fillNow(context: BrowserContext) {
  const add = async (data: object) => {
    const r = await context.request.post(`${API}/api/entries`, { headers, data })
    expect(r.status(), await r.text()).toBe(201)
    return (await r.json()).id as string
  }
  const to = async (id: string, data: object) =>
    expect((await context.request.post(`${API}/api/entries/${id}/transition`, { headers, data })).status()).toBe(200)
  for (let i = 1; i <= 6; i++) await to(await add({ text: `Finished task number ${i}`, status: 'open' }), { to: 'done' })
  await add({ text: 'Draft the release_notes_for_an_unreasonably_long_identifier_that_should_wrap', status: 'active', estimateMin: 60 })
  await add({ text: 'Review the pull request that changes how pages are counted', estimateMin: 45, status: 'open' })
  await add({ text: 'Reply to the questionnaire', date: utcDay(-1), status: 'open' })
  for (let i = 1; i <= 8; i++) await to(await add({ text: `Parked task number ${i}`, status: 'open' }), { to: 'parked' })
}
