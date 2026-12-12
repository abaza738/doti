<script setup lang="ts">
// One flap of the clock. When its character changes, the top half falls over
// to show the new one.
const props = defineProps<{ text: string }>()
const old = ref('')
const turn = ref(0)
const falling = ref(false)
watch(() => props.text, (_, was) => {
  old.value = was
  turn.value++
  falling.value = true
})
</script>

<template>
  <span class="flap font-display font-semibold">
    <span class="half is-top">{{ text }}</span>
    <span class="half is-bottom">{{ falling ? old : text }}</span>
    <span v-if="falling" :key="turn" class="leaf" @animationend="falling = false">
      <span class="half is-top">{{ old }}</span><span class="half is-bottom is-back">{{ text }}</span>
    </span>
  </span>
</template>

<style scoped>
.flap { position: relative; display: block; width: var(--flap-w); height: var(--flap-h); font-size: var(--flap-fs); line-height: 1; border-radius: var(--r-field); background: var(--solid); color: var(--flap-ink); perspective: 320px; }
/* the pins the flaps turn on */
.flap::before, .flap::after { content: ''; position: absolute; z-index: 1; top: calc(50% - 3px); width: 2px; height: 6px; background: var(--bg); }
.flap::before { left: 0; border-radius: 0 2px 2px 0; }
.flap::after { right: 0; border-radius: 2px 0 0 2px; }
.half { position: absolute; inset: 0; display: grid; place-items: center; border-radius: inherit; background: var(--solid); backface-visibility: hidden; }
.half.is-top { clip-path: inset(0 0 calc(50% + 1px) 0); }
.half.is-bottom { clip-path: inset(calc(50% + 1px) 0 0 0); }
.half.is-back { transform: rotateX(180deg); }
.leaf { position: absolute; inset: 0; border-radius: inherit; transform-style: preserve-3d; animation: fall var(--t-flap) cubic-bezier(0.5, 0, 0.6, 1) forwards; }
@keyframes fall { to { transform: rotateX(-180deg); } }
/* instant, but still run: its end is what settles the flap */
@media (prefers-reduced-motion: reduce) { .leaf { animation-duration: 1ms; } }
</style>
