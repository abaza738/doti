// Fails the build if the JavaScript the first page load pulls in (entry plus
// modulepreloads in index.html) is over 200 KB gzipped.
import { readFileSync } from 'node:fs'
import { gzipSync } from 'node:zlib'

const html = readFileSync('.output/public/index.html', 'utf8')
const files = new Set([...html.matchAll(/\/_nuxt\/[\w.-]+\.js/g)].map(m => m[0]))
const bytes = [...files].reduce((n, f) => n + gzipSync(readFileSync(`.output/public${f}`)).length, 0)
console.log(`first-load JS: ${(bytes / 1024).toFixed(1)} KB gzipped in ${files.size} files`)
if (bytes > 200 * 1024) throw new Error('first-load JS is over 200 KB gzipped')
