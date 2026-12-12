// Prints the four squircle corner masks for main.css (--sq-tl, --sq-tr, --sq-bl, --sq-br).
// Each is a superellipse quarter (|x|^n + |y|^n = 1) in a unit box, filled toward the
// shape's inside. Run `node scripts/squircle.mjs` and paste the output over the tokens.
const n = 4.5
const steps = 24
const pts = Array.from({ length: steps + 1 }, (_, i) => {
  const t = (i / steps) * Math.PI / 2
  return [1 - Math.cos(t) ** (2 / n), 1 - Math.sin(t) ** (2 / n)]
})
const corners = { tl: [false, false], tr: [true, false], bl: [false, true], br: [true, true] }
for (const [name, [fx, fy]] of Object.entries(corners)) {
  const p = pts.map(([x, y]) => [fx ? 1 - x : x, fy ? 1 - y : y].map(v => +v.toFixed(3)).join(' '))
  const inner = `${fx ? 0 : 1} ${fy ? 0 : 1}`
  const svg = `<svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 1 1' preserveAspectRatio='none'><path d='M${inner}L${p.join('L')}Z'/></svg>`
  console.log(`  --sq-${name}: url("data:image/svg+xml,${encodeURIComponent(svg).replace(/%20/g, ' ').replace(/%2F/g, '/').replace(/%3D/g, '=').replace(/%3A/g, ':')}");`)
}
