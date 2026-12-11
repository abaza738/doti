<script setup lang="ts">
import type { Person } from '~/types'
import { commitmentSchema, check, sources } from '~/utils/schemas'

const props = defineProps<{ personId?: string; compact?: boolean }>()
const actions = useActions()
const people = useData().list<Person>('people')
const personIds = ref<string[]>(props.personId ? [props.personId] : [])
const text = ref('')
const direction = ref<'i_owe' | 'they_owe'>('i_owe')
const dueDate = ref('')
const source = ref('')
const errors = ref<Record<string, string>>({})
const textInput = ref<HTMLInputElement>()
const uid = useId()
const creatingPerson = ref(false)

async function submit() {
  if (creatingPerson.value) return
  const r = check(commitmentSchema, {
    personId: personIds.value[0] ?? '', text: text.value, direction: direction.value, dueDate: dueDate.value, source: source.value,
  })
  if (!r.ok) {
    errors.value = r.errors
    return
  }
  errors.value = {}
  const name = people.items.find(p => p.id === r.data.personId)?.name ?? ''
  text.value = ''
  dueDate.value = ''
  textInput.value?.focus()
  try {
    await actions.createCommitment(r.data, name)
  } catch { /* reverted */ }
}
</script>

<template>
  <form class="flex flex-col gap-2" novalidate @submit.prevent="submit">
    <div class="grid gap-2" :class="personId ? '' : 'sm:grid-cols-[minmax(0,2fr)_minmax(0,3fr)]'">
      <div v-if="!personId">
        <PersonPicker :id="`${uid}-person`" v-model="personIds" v-model:creating="creatingPerson" :multiple="false" placeholder="Person" :invalid="!!errors.personId" />
        <p v-if="errors.personId" class="field-error">Choose a person</p>
      </div>
      <div>
        <label :for="`${uid}-text`" class="sr-only">Commitment</label>
        <input
          :id="`${uid}-text`" ref="textInput" v-model="text" class="field" maxlength="1000" autocomplete="off"
          placeholder="What was promised" :data-shortcut="compact ? undefined : 'new'" :aria-invalid="!!errors.text"
        >
        <p v-if="errors.text" class="field-error">{{ errors.text }}</p>
      </div>
    </div>
    <div class="grid gap-2 grid-cols-2 sm:grid-cols-[1fr_170px_1fr_auto]">
      <select v-model="direction" class="field" aria-label="Direction">
        <option value="i_owe">I owe them</option>
        <option value="they_owe">They owe me</option>
      </select>
      <input v-model="dueDate" type="date" class="field" aria-label="Due date">
      <select v-model="source" class="field" aria-label="Source">
        <option value="">No source</option>
        <option v-for="s in sources" :key="s" :value="s">{{ s }}</option>
      </select>
      <button type="submit" class="btn btn-primary" :disabled="creatingPerson">Add</button>
    </div>
  </form>
</template>
