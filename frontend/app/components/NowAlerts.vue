<script setup lang="ts">
// Strips that appear only while a forgotten timer needs an answer.
import { atOnOrAfter, clockTime, formatDuration } from '~/utils/time'
import { formatDay } from '~/utils/dates'

const { state, active, longRun, sessionSeconds, confirmLongRun } = useNow()
const actions = useActions()
const me = useMe()

const clock = computed(() => state.data?.clock ?? null)
const stale = computed(() => !!state.data?.staleClock && !!clock.value)
const sinceLabel = computed(() => {
  if (!clock.value) return ''
  const d = new Date(clock.value.since)
  const day = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
  return `${formatDay(day, me.today).split(',')[0]} ${clockTime(clock.value.since)}`
})

const clockOutAt = ref('18:00')
const clockError = ref('')
async function clockOut() {
  clockError.value = ''
  const at = clock.value && atOnOrAfter(clock.value.since, clockOutAt.value)
  if (!at) return void (clockError.value = 'Use a time like 18:00')
  await actions.clockOut(at).catch(() => {})
}

const stopping = ref(false)
const stopAt = ref('')
async function stopped() {
  const a = active.value
  const at = a?.runningSince && atOnOrAfter(a.runningSince, stopAt.value)
  if (!a || !at) return
  await actions.transitionTask(a.id, 'open', { at }).catch(() => {})
  stopping.value = false
}
function openStop() {
  stopping.value = true
  stopAt.value = active.value?.runningSince ? clockTime(Date.parse(active.value.runningSince) + 3600_000) : ''
}
</script>

<template>
  <div v-if="stale || longRun" class="flex flex-col gap-2">
    <form v-if="stale" role="alert" class="card card-notice p-3 flex flex-wrap items-center gap-2" @submit.prevent="clockOut">
      <p class="flex-1 min-w-[200px] font-medium">You're still clocked in since {{ sinceLabel }}.</p>
      <span class="flex gap-2">
        <label class="sr-only" for="stale-clock-at">Stopped at</label>
        <input id="stale-clock-at" v-model="clockOutAt" type="time" class="field w-[120px]" required :aria-invalid="!!clockError">
        <button type="submit" class="btn btn-primary">Clock out</button>
      </span>
      <p v-if="clockError" class="field-error w-full">{{ clockError }}</p>
    </form>
    <div v-if="longRun && active" role="alert" class="card card-notice p-3 flex flex-wrap items-center gap-2">
      <p class="flex-1 min-w-[200px] font-medium">Still on "{{ active.title }}"? Running {{ formatDuration(sessionSeconds) }}.</p>
      <form v-if="stopping" class="flex gap-2" @submit.prevent="stopped">
        <label class="sr-only" for="long-run-at">Stopped at</label>
        <input id="long-run-at" v-model="stopAt" type="time" class="field w-[120px]" required>
        <button type="submit" class="btn btn-primary">Pause there</button>
      </form>
      <span v-else class="flex gap-2">
        <button type="button" class="btn btn-secondary" @click="confirmLongRun">Still on it</button>
        <button type="button" class="btn btn-secondary" @click="openStop">Stopped at…</button>
      </span>
    </div>
  </div>
</template>
