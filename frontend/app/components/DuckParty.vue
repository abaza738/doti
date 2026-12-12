<script setup lang="ts">
// A mallard pops up from the bottom-left corner, dances two bars, and ducks back down.
// Re-keyed on every celebrate() so back-to-back wins restart the dance.
const show = ref(false)
let timer: ReturnType<typeof setTimeout> | undefined
let audio: HTMLAudioElement | undefined
watch(duckParty, () => {
  if (celebrationSound.value) {
    audio ??= Object.assign(new Audio('/audio/party.mp3'), { volume: 0.4 })
    audio.currentTime = 0
    audio.play().catch(() => {}) // blocked autoplay or missing file: the duck still dances
  }
  if (matchMedia('(prefers-reduced-motion: reduce)').matches) return
  show.value = true
  clearTimeout(timer)
  timer = setTimeout(() => (show.value = false), 2400)
})

// Small burst of confetti from behind the duck: spread up and out, then fall.
const colors = ['#f2c230', '#3d63d1', '#e0558a', '#1d7a4c', '#f08a24']
const confetti = Array.from({ length: 18 }, (_, i) => ({
  '--x': `${Math.round(Math.cos(Math.PI * (0.1 + 0.8 * i / 17)) * (70 + (i % 3) * 30))}px`,
  '--y': `${-90 - (i % 4) * 25}px`,
  '--r': `${(i % 2 ? 1 : -1) * (180 + i * 40)}deg`,
  'background': colors[i % colors.length],
  'animation-delay': `${0.2 + (i % 5) * 0.04}s`,
}))
</script>

<template>
  <div v-if="show" :key="duckParty" class="duck" aria-hidden="true">
    <i v-for="(c, i) in confetti" :key="i" class="confetti" :style="c" />
    <svg width="168" height="160" viewBox="0 -18 124 118">
      <ellipse class="duck-shadow" cx="60" cy="95" rx="30" ry="4" fill="rgb(0 0 0 / 0.14)" />
      <path class="duck-note" d="M70 -2v12a4 4 0 1 1-2-3.4V2l8-2v3z" fill="#3d63d1" />
      <path class="duck-note duck-note-2" d="M56 6v11a3.5 3.5 0 1 1-2-3v-8h7v3z" fill="#e0558a" />
      <g class="duck-hop">
      <!-- legs start under the body so the sway never shows a gap -->
      <g fill="#f08a24" stroke="#f08a24" stroke-width="3" stroke-linecap="round" stroke-linejoin="round">
        <path class="duck-foot" d="M50 74v14M43 92l7-4 7 4z" />
        <path class="duck-foot duck-foot-2" d="M66 74v14M59 92l7-4 7 4z" />
      </g>
      <g class="duck-body">
        <!-- neck and head, drawn under the body so the neck base never shows -->
        <g class="duck-head">
          <path d="M76 68c2-14 4-26 6-35h12c0 11 1 24-2 35z" fill="#1d7a4c" />
          <path d="M79 48c5 2 12 2 17 0" stroke="#fff" stroke-width="3" fill="none" stroke-linecap="round" />
          <circle cx="88" cy="25" r="13" fill="#1d7a4c" />
          <path d="M78 20c3-7 12-9 18-5" stroke="#3fae73" stroke-width="3" fill="none" stroke-linecap="round" />
          <path d="M98 22c7-1 13 0 16 3 1 3-5 6-16 6z" fill="#f2c230" />
          <path d="M99 27c5 0 9 0 13-1" stroke="#c79a17" stroke-width="1.2" fill="none" stroke-linecap="round" />
          <circle cx="92" cy="21" r="2.6" fill="#111" />
          <circle cx="93" cy="20" r="0.9" fill="#fff" />
        </g>
        <clipPath id="duck-clip">
          <path d="M12 40c8 6 18 12 30 12 18-2 34-4 46 2 10 8 8 26-10 28-16 2-34 2-44-2-10-4-16-16-12-24-3-4-7-10-10-16z" />
        </clipPath>
        <g clip-path="url(#duck-clip)">
          <rect x="0" y="30" width="120" height="60" fill="#d4d6db" />
          <ellipse cx="94" cy="68" rx="18" ry="24" fill="#8c4a2f" />
          <ellipse cx="22" cy="54" rx="9" ry="10" fill="#26282c" />
          <path d="M30 80c16 4 36 4 52 0" stroke="#bfc2c8" stroke-width="6" fill="none" />
        </g>
        <path d="M22 48c-5-3-5-10 1-10" stroke="#26282c" stroke-width="2.5" fill="none" stroke-linecap="round" />
        <!-- wing hinges at the shoulder, by the chest -->
        <g class="duck-wing">
          <path d="M38 58c12-8 32-7 44 2-8 11-28 13-42 8-6-2-7-7-2-10z" fill="#9b8f83" />
          <path d="M48 66c9 3 18 3 26-1" stroke="#fff" stroke-width="6" fill="none" stroke-linecap="round" />
          <path d="M48 66c9 3 18 3 26-1" stroke="#3d63d1" stroke-width="3" fill="none" stroke-linecap="round" />
        </g>
      </g>
      </g>
    </svg>
  </div>
</template>

<style scoped>
/* Timeline (2.4s): rise 0–0.3s, two bars of dance 0.3–1.9s (0.4s a beat), hold, sink 2.1–2.4s. */
.duck {
  position: fixed; left: 24px; bottom: 0; z-index: 40; pointer-events: none;
  animation: duck-rise 2.4s var(--ease-out) both;
}
.duck-hop { animation: duck-hop 0.4s ease-in-out 0.3s 4; }
.duck-body { transform-origin: 60px 84px; animation: duck-sway 0.8s ease-in-out 0.3s 2; }
.duck-head { transform-origin: 86px 62px; animation: duck-nod 0.4s ease-in-out 0.3s 4; }
.duck-wing { transform-origin: 78px 60px; animation: duck-flap 0.4s ease-in-out 0.3s 4; }
.duck-foot { transform-box: fill-box; transform-origin: 50% 0; animation: duck-kick 0.8s ease-in-out 0.3s 2; }
.duck-foot-2 { animation-delay: 0.7s; }
.duck-shadow { transform-origin: 60px 95px; animation: duck-shadow 0.4s ease-in-out 0.3s 4; }
.duck-note { opacity: 0; animation: duck-note 0.8s ease-out 0.5s 2; }
.duck-note-2 { animation-delay: 0.9s; }
.confetti {
  position: absolute; left: 76px; top: 70px; width: 7px; height: 11px; border-radius: 1px;
  opacity: 0; animation: confetti 1.5s cubic-bezier(0.2, 0.6, 0.4, 1) both;
}
.confetti:nth-child(3n) { width: 8px; height: 8px; border-radius: 50%; }

@keyframes duck-rise {
  0% { transform: translateY(110%); }
  12% { transform: translateY(0); }
  88% { transform: translateY(0); animation-timing-function: cubic-bezier(0.5, 0, 0.75, 0); }
  100% { transform: translateY(110%); }
}
/* One hop a beat with a squash on landing; the body leans left, then right; one foot kicks out each hop. */
@keyframes duck-hop {
  0%, 100% { transform: none; }
  15%, 85% { transform: translateY(1px) scale(1.03, 0.97); }
  50% { transform: translateY(-8px); }
}
@keyframes duck-sway {
  0%, 100% { transform: none; }
  25% { transform: rotate(-6deg); }
  75% { transform: rotate(6deg); }
}
@keyframes duck-nod { 50% { transform: rotate(8deg) translateX(2px); } }
@keyframes duck-flap { 50% { transform: rotate(16deg); } }
@keyframes duck-kick { 25% { transform: rotate(-18deg); } 50% { transform: none; } }
@keyframes duck-shadow { 50% { transform: scaleX(0.8); opacity: 0.55; } }
@keyframes confetti {
  0% { opacity: 0; transform: translate(0, 0) rotate(0); }
  6% { opacity: 1; }
  45% { opacity: 1; transform: translate(var(--x), var(--y)) rotate(calc(var(--r) / 2)); }
  100% { opacity: 0; transform: translate(calc(var(--x) * 1.3), calc(var(--y) + 120px)) rotate(var(--r)); }
}
@keyframes duck-note {
  0% { opacity: 0; transform: translate(0, 6px); }
  30% { opacity: 1; }
  100% { opacity: 0; transform: translate(-6px, -12px); }
}
</style>
