<script setup lang="ts">
// Chips with comma or Enter to add. Suggestions come from the native
// datalist, filled with tags already in use.
const props = withDefaults(defineProps<{ id?: string; placeholder?: string }>(), { id: undefined, placeholder: 'Tags' })
const model = defineModel<string[]>({ required: true })
const term = ref('')
const listId = useId()
const suggestions = useData().query<{ items: string[] }>('/api/tags', {}, ['log-entries', 'wins'])

function add() {
  const parts = term.value.split(',').map(t => t.trim()).filter(Boolean)
  const next = [...model.value]
  for (const t of parts) if (!next.some(x => x.toLowerCase() === t.toLowerCase())) next.push(t.slice(0, 30))
  model.value = next.slice(0, 10)
  term.value = ''
}

function onKey(e: KeyboardEvent) {
  if ((e.key === 'Enter' || e.key === ',') && term.value.trim()) {
    e.preventDefault()
    add()
  } else if (e.key === 'Backspace' && !term.value && model.value.length) {
    model.value = model.value.slice(0, -1)
  }
}

function onInput(e: Event) {
  // a typed comma ends a tag; picking a datalist option arrives without a typing inputType
  const kind = (e as InputEvent).inputType
  if (term.value.includes(',') || !kind || kind === 'insertReplacementText') add()
}

/** Commit what was typed before the parent form reads the value. */
defineExpose({ commit: () => term.value.trim() && add() })
</script>

<template>
  <div class="field field-wrap">
    <span v-for="t in model" :key="t" class="chip text-ink pr-1">
      {{ t }}
      <button type="button" class="w-5 h-5 grid place-items-center rounded-full hover:bg-[var(--hover)]" :aria-label="`Remove tag ${t}`" @click="model = model.filter(x => x !== t)">
        <svg width="10" height="10" viewBox="0 0 10 10" aria-hidden="true"><path d="M2 2l6 6M8 2l-6 6" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" /></svg>
      </button>
    </span>
    <input
      :id="props.id" v-model="term" :list="listId" :placeholder="model.length ? '' : placeholder" :aria-label="placeholder"
      autocomplete="off" maxlength="60" @keydown="onKey" @input="onInput" @blur="add"
    >
    <datalist :id="listId">
      <option v-for="s in suggestions.data?.items.filter(s => !model.includes(s)) ?? []" :key="s" :value="s" />
    </datalist>
  </div>
</template>
