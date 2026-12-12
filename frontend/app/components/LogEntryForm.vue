<script setup lang="ts">
import { logEntrySchema, check } from '~/utils/schemas'

const me = useMe()
const actions = useActions()
const text = ref('')
const date = ref(me.today)
watch(() => me.today, (d, before) => { if (date.value === before) date.value = d }) // left open overnight
const personIds = ref<string[]>([])
const creatingPerson = ref(false)
const tags = ref<string[]>([])
const errors = ref<Record<string, string>>({})
const input = ref<HTMLInputElement>()
const tagInput = ref<{ commit: () => void }>()
defineProps<{ autofocus?: boolean; bare?: boolean }>()
const emit = defineEmits<{ added: [] }>()

async function submit() {
  if (creatingPerson.value) return
  tagInput.value?.commit()
  const r = check(logEntrySchema, { text: text.value, date: date.value, personIds: personIds.value, tags: tags.value })
  if (!r.ok) {
    errors.value = r.errors
    return
  }
  errors.value = {}
  text.value = ''
  personIds.value = []
  tags.value = []
  input.value?.focus()
  emit('added')
  try {
    await actions.createLogEntry(r.data)
  } catch { /* reverted, toast shown */ }
}
</script>

<template>
  <form class="flex flex-col gap-2" :class="!bare && 'card p-3'" novalidate @submit.prevent="submit">
    <div>
      <label for="log-text" class="sr-only">What did you do?</label>
      <input
        id="log-text" ref="input" v-model="text" class="field" data-shortcut="new" maxlength="1000"
        placeholder="Reviewed Sam's PR, unblocked the deploy" :autofocus="autofocus" autocomplete="off"
        :aria-invalid="!!errors.text" aria-describedby="log-text-error"
      >
      <p v-if="errors.text" id="log-text-error" class="field-error">{{ errors.text }}</p>
    </div>
    <div class="grid gap-2" :class="bare ? 'sm:grid-cols-2' : 'sm:grid-cols-[150px_1fr_1fr_auto]'">
      <div>
        <label for="log-date" class="sr-only">Date</label>
        <input id="log-date" v-model="date" type="date" class="field" :aria-invalid="!!errors.date">
        <p v-if="errors.date" class="field-error">{{ errors.date }}</p>
      </div>
      <PersonPicker v-model="personIds" v-model:creating="creatingPerson" placeholder="People" />
      <div>
        <TagInput ref="tagInput" v-model="tags" />
        <p v-if="errors.tags" class="field-error">{{ errors.tags }}</p>
      </div>
      <button type="submit" class="btn btn-primary" :class="bare && 'justify-self-end'" :disabled="creatingPerson">Add</button>
    </div>
  </form>
</template>
