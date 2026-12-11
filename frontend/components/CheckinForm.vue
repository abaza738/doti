<script setup lang="ts">
import type { Goal } from '~/types'
import { checkinSchema, check } from '~/utils/schemas'

const props = defineProps<{ goal: Goal; month: string }>()
const actions = useActions()
const existing = computed(() => props.goal.checkins.find(c => c.month === props.month))
const text = ref(existing.value?.text ?? '')
const error = ref('')
const uid = useId()
watch(existing, (c) => { if (c && document.activeElement?.id !== uid) text.value = c.text })

async function submit() {
  const r = check(checkinSchema, { text: text.value })
  if (!r.ok) {
    error.value = r.errors.text ?? ''
    return
  }
  error.value = ''
  try {
    await actions.checkIn(props.goal, r.data.text, props.month)
  } catch { /* reverted */ }
}
</script>

<template>
  <form class="flex gap-2" novalidate @submit.prevent="submit">
    <div class="flex-1 min-w-0">
      <label :for="uid" class="sr-only">Progress this month for {{ goal.title }}</label>
      <input :id="uid" v-model="text" class="field" placeholder="Progress this month" maxlength="1000" autocomplete="off" :aria-invalid="!!error">
      <p v-if="error" class="field-error">{{ error }}</p>
    </div>
    <button type="submit" class="btn btn-secondary">{{ existing ? 'Update' : 'Check in' }}</button>
  </form>
</template>
