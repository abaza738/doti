<script setup lang="ts">
import type { Goal } from '~/types'
import { goalSchema, check } from '~/utils/schemas'

const props = defineProps<{ goal: Goal }>()
const open = defineModel<boolean>('open', { required: true })
const actions = useActions()
const form = reactive({ title: '', description: '', targetDate: '' })
const errors = ref<Record<string, string>>({})
watch(open, (v) => {
  if (v) Object.assign(form, { title: props.goal.title, description: props.goal.description ?? '', targetDate: props.goal.targetDate ?? '' })
  errors.value = {}
})

async function submit() {
  const r = check(goalSchema, form)
  if (!r.ok) {
    errors.value = r.errors
    return
  }
  open.value = false
  await actions.updateGoal(props.goal.id, r.data).catch(() => {})
}
</script>

<template>
  <AppDialog v-model:open="open" title="Edit goal">
    <form class="flex flex-col gap-3" novalidate @submit.prevent="submit">
      <div>
        <label for="g-title" class="label">Title</label>
        <input id="g-title" v-model="form.title" class="field" maxlength="100" :aria-invalid="!!errors.title">
        <p v-if="errors.title" class="field-error">{{ errors.title }}</p>
      </div>
      <div>
        <label for="g-desc" class="label">Description</label>
        <textarea id="g-desc" v-model="form.description" class="field" rows="3" maxlength="1000" />
      </div>
      <div>
        <label for="g-date" class="label">Target date</label>
        <input id="g-date" v-model="form.targetDate" type="date" class="field">
      </div>
      <div class="flex justify-end gap-2">
        <button type="button" class="btn btn-secondary" @click="open = false">Cancel</button>
        <button type="submit" class="btn btn-primary">Save</button>
      </div>
    </form>
  </AppDialog>
</template>
