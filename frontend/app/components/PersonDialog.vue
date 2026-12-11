<script setup lang="ts">
import type { Person } from '~/types'
import { personSchema, check } from '~/utils/schemas'
import { ApiFailure } from '~/composables/useApi'

const props = defineProps<{ person?: Person }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ saved: [Person] }>()
const actions = useActions()
const form = reactive({ name: '', role: '', notes: '' })
const errors = ref<Record<string, string>>({})
const busy = ref(false)

watch(open, (v) => {
  if (!v) return
  Object.assign(form, { name: props.person?.name ?? '', role: props.person?.role ?? '', notes: props.person?.notes ?? '' })
  errors.value = {}
})

async function submit() {
  const r = check(personSchema, form)
  if (!r.ok) {
    errors.value = r.errors
    return
  }
  busy.value = true
  try {
    const p = props.person ? await actions.updatePerson(props.person.id, r.data) : await actions.createPerson(r.data)
    open.value = false
    emit('saved', p)
  } catch (e) {
    if (e instanceof ApiFailure) errors.value = e.fields
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <AppDialog v-model:open="open" :title="person ? 'Edit person' : 'Add person'">
    <form class="flex flex-col gap-3" novalidate @submit.prevent="submit">
      <div>
        <label for="p-name" class="label">Name</label>
        <input id="p-name" v-model="form.name" class="field" maxlength="100" :aria-invalid="!!errors.name" autocomplete="off">
        <p v-if="errors.name" class="field-error">{{ errors.name }}</p>
      </div>
      <div>
        <label for="p-role" class="label">Role</label>
        <input id="p-role" v-model="form.role" class="field" maxlength="100" autocomplete="off">
        <p v-if="errors.role" class="field-error">{{ errors.role }}</p>
      </div>
      <div>
        <label for="p-notes" class="label">Notes</label>
        <textarea id="p-notes" v-model="form.notes" class="field" rows="3" maxlength="1000" />
        <p v-if="errors.notes" class="field-error">{{ errors.notes }}</p>
      </div>
      <div class="flex justify-end gap-2 mt-1">
        <button type="button" class="btn btn-secondary" @click="open = false">Cancel</button>
        <button type="submit" class="btn btn-primary" :disabled="busy">{{ person ? 'Save' : 'Add person' }}</button>
      </div>
    </form>
  </AppDialog>
</template>
