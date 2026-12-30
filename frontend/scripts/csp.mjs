// Writes .output/csp.caddy, which the Caddyfile imports, after `nuxi generate`.
// The CSP allows only this site, the API when it is elsewhere, avatar hosts,
// and the exact inline scripts the build emitted (by SHA-256 hash).
import { createHash } from 'node:crypto'
import { readFileSync, readdirSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'

const dir = '.output/public'
const base = process.env.NUXT_PUBLIC_API_BASE ?? 'http://localhost:8080'
const api = base && new URL(base).origin // empty: the same address as the site

const hashes = new Set()
for (const file of readdirSync(dir).filter(f => f.endsWith('.html'))) {
  const html = readFileSync(join(dir, file), 'utf8')
  for (const [, attrs, body] of html.matchAll(/<script\b([^>]*)>([\s\S]*?)<\/script>/g)) {
    if (/\bsrc=/.test(attrs) || /type="application\/json"/.test(attrs) || !body.trim()) continue
    hashes.add(`'sha256-${createHash('sha256').update(body).digest('base64')}'`)
  }
}

const csp = [
  "default-src 'self'",
  `script-src 'self' ${[...hashes].join(' ')}`.trim(),
  "style-src 'self' 'unsafe-inline'",
  "img-src 'self' data: https://lh3.googleusercontent.com https://avatars.githubusercontent.com",
  "font-src 'self'",
  `connect-src 'self' ${api}`.trim(),
  "frame-ancestors 'none'",
  "base-uri 'self'",
  "form-action 'self'",
  "object-src 'none'",
].join('; ')

writeFileSync('.output/csp.caddy', `header Content-Security-Policy "${csp}"\n`)
console.log(`csp.caddy written: ${hashes.size} inline script hash(es)`)
// one check: a build with no inline scripts at all means the theme script went missing
if (hashes.size === 0) throw new Error('no inline scripts found; is the theme pre-paint script still in nuxt.config.ts?')
