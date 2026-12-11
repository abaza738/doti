import { expect, test } from '@playwright/test'
import { API, freshUser, headers, userFor } from './helpers'

// Needs the Mailpit service from deploy/docker-compose.e2e.yml.
const MAIL = process.env.E2E_MAIL ?? 'http://localhost:8025'

async function inbox(request: import('@playwright/test').APIRequestContext, to: string, subject: RegExp) {
  const r = await request.get(`${MAIL}/api/v1/search?query=${encodeURIComponent(`to:"${to}"`)}`)
  const body = await r.json() as { messages: { Subject: string }[] }
  return body.messages.filter(m => subject.test(m.Subject))
}

test('test email and the review reminder arrive over SMTP', async ({ page, context, request }, info) => {
  test.setTimeout(120_000)
  const email = userFor(10, info.project.name)
  await freshUser(context, email)
  await request.delete(`${MAIL}/api/v1/search?query=${encodeURIComponent(`to:"${email}"`)}`)

  await page.goto('/settings')
  await page.getByRole('button', { name: 'Send test email' }).click()
  await expect(page.getByText(`Test email sent to ${email}.`)).toBeVisible()
  await expect.poll(async () => (await inbox(request, email, /./)).length, { timeout: 10_000 }).toBeGreaterThan(0)

  // Reminder due now (UTC user, review day = today): the minute scheduler sends it once.
  const now = new Date()
  const hhmm = `${String(now.getUTCHours()).padStart(2, '0')}:${String(now.getUTCMinutes()).padStart(2, '0')}`
  const r = await context.request.patch(`${API}/api/me`, {
    headers, data: { reviewDay: now.getUTCDay(), reviewReminderEnabled: true, reviewReminderTime: hhmm },
  })
  expect(r.status(), await r.text()).toBe(200)
  await expect.poll(async () => (await inbox(request, email, /review/i)).length, { timeout: 80_000, intervals: [2_000] }).toBe(1)
})
