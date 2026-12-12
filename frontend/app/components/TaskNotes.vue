<script setup lang="ts">
// A task's notes, written straight onto the page. They save themselves.
import type { Entry } from '~/types'

const props = defineProps<{ task: Entry }>()
const actions = useActions()
const { text, field } = useAutosave(
  () => props.task.id, () => props.task.notes ?? '',
  (id, text) => actions.updateEntry(id, { notes: text || null }).catch(() => {}),
)
</script>

<template>
  <textarea v-model="text" rows="2" class="notes" aria-label="Notes" placeholder="Notes" maxlength="5000" v-bind="field" />
</template>

<style scoped>
.notes { display: block; width: 100%; min-height: 2lh; max-height: 12lh; padding: 4px 0; background: none; border: 0; border-radius: 2px; outline-offset: 4px; resize: none; field-sizing: content; }
.notes::placeholder { color: var(--muted); opacity: 1; }
/* where it can't grow with the text, it can be pulled open */
@supports not (field-sizing: content) { .notes { resize: vertical; } }
</style>
