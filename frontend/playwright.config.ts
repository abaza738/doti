import { defineConfig, devices } from '@playwright/test'

// Runs against a running stack: the API with APP_ENV=test (for /auth/test-login)
// and the frontend. Locally that is `make run` + `pnpm dev`; in CI it is
// deploy/docker-compose.e2e.yml plus the generated site served on :3000.
export default defineConfig({
  testDir: 'e2e',
  timeout: 30_000,
  expect: { timeout: 7_000 },
  fullyParallel: true,
  retries: process.env.CI ? 1 : 0,
  reporter: process.env.CI ? [['list'], ['html', { open: 'never' }]] : 'list',
  use: {
    baseURL: process.env.E2E_BASE ?? 'http://localhost:3000',
    trace: 'retain-on-failure',
  },
  projects: [
    { name: 'chromium', use: { ...devices['Desktop Chrome'] } },
    { name: 'firefox', use: { ...devices['Desktop Firefox'] } },
  ],
})
