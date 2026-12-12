<script setup lang="ts">
// A time clock. The words say whether you are clocked in, the button says what
// pressing it does, and the clock dims while you are out.
import { clockTime, formatDuration } from '~/utils/time'

const { state, now, clockedSeconds } = useNow()
const actions = useActions()
const clock = computed(() => state.data?.clock ?? null)
const time = computed(() => clockTime(now.value))
const press = () => (clock.value ? actions.clockOut() : actions.clockIn()).catch(() => {})
</script>

<template>
  <section class="clock" :class="clock ? 'is-in' : 'is-out'" aria-label="Time clock">
    <div class="flaps" role="img" :aria-label="time">
      <template v-for="(c, i) in time" :key="i">
        <span v-if="c === ':'" class="colon" /><SplitFlap v-else :text="c" />
      </template>
    </div>
    <div class="flex items-center justify-between gap-3 min-w-0">
      <div class="min-w-0">
        <p class="font-semibold">{{ clock ? 'Clocked in' : 'Clocked out' }}</p>
        <p v-if="clock" class="meta">since {{ clockTime(clock.since) }}</p>
        <p v-if="clockedSeconds" class="meta">{{ formatDuration(clockedSeconds) }} today</p>
      </div>
      <button type="button" class="push" @click="press"><span>Clock {{ clock ? 'out' : 'in' }}</span></button>
    </div>
  </section>
</template>

<style scoped>
.clock { display: grid; gap: 14px; --flap-w: 47px; --flap-h: 68px; --flap-fs: 50px; --flap-ink: var(--solid-ink); }
.clock.is-out { --flap-ink: color-mix(in srgb, var(--solid-ink) 45%, var(--solid)); }
.flaps { display: flex; justify-content: space-between; align-items: center; }
.colon { width: 5px; height: 23px; background: linear-gradient(var(--ink) 5px, transparent 5px 18px, var(--ink) 18px); }
/* a round cap standing in a ring: its edge shows until it is pressed */
.push { flex: none; width: 70px; height: 70px; padding: 6px 6px 10px; border-radius: 50%; background: var(--wash); color: var(--solid-ink); touch-action: manipulation; --face: var(--push); --face-edge: var(--push-edge); }
.push > span { display: grid; place-content: center; width: 100%; height: 100%; padding: 0 10px; border-radius: 50%; background: var(--face); box-shadow: 0 5px 0 var(--face-edge); font-size: 12px; line-height: 13px; font-weight: 600; text-align: center; transition: transform 70ms, box-shadow 70ms, background-color var(--t-fast); }
.push:active > span { transform: translateY(4px); box-shadow: 0 1px 0 var(--face-edge); }
.is-in .push { --face: var(--accent); --face-edge: var(--accent-edge); color: var(--accent-ink); }
@media (hover: hover) and (pointer: fine) {
  .push:hover > span { background: color-mix(in srgb, var(--face) 88%, var(--solid-ink)); }
}
@media (max-width: 999px) {
  .clock { grid-template-columns: auto minmax(0, 260px); justify-content: start; align-items: center; gap: 16px; --flap-w: 32px; --flap-h: 48px; --flap-fs: 35px; }
  .flaps { gap: 4px; }
}
</style>
