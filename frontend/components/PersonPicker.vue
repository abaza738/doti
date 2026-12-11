<script setup lang="ts">
// Type-ahead over the user's people, with "Create person 'Name'" when the
// typed name is new. multiple=false keeps at most one person.
import { ComboboxAnchor, ComboboxContent, ComboboxInput, ComboboxItem, ComboboxPortal, ComboboxRoot, ComboboxViewport } from 'reka-ui'
import type { Person } from '~/types'
import { isTemp } from '~/composables/useActions'

const props = withDefaults(defineProps<{ multiple?: boolean; placeholder?: string; id?: string; invalid?: boolean }>(), {
  multiple: true, placeholder: 'People', id: undefined,
})
const model = defineModel<string[]>({ required: true })
const people = useData().list<Person>('people')
const actions = useActions()
const term = ref('')
const open = ref(false)
// true while a new person is being saved; forms hold their submit until it settles
const creating = defineModel<boolean>('creating', { default: false })

const byId = computed(() => new Map(people.items.map(p => [p.id, p])))
const matches = computed(() => {
  const q = term.value.trim().toLowerCase()
  return people.items
    .filter(p => !p.archived && !isTemp(p.id) && (!q || p.name.toLowerCase().includes(q)))
    .slice(0, 8)
})
const canCreate = computed(() => {
  const q = term.value.trim()
  return q.length > 0 && q.length <= 100 && !people.items.some(p => p.name.toLowerCase() === q.toLowerCase())
})

function set(v: unknown) {
  const ids = (v as string[]).filter(id => id !== '__create__')
  model.value = props.multiple ? ids : ids.slice(-1)
  term.value = ''
  if (!props.multiple) open.value = false
}

function removeId(id: string) {
  model.value = model.value.filter(x => x !== id)
}

async function create(e: Event) {
  e.preventDefault()
  if (creating.value) return
  creating.value = true
  const name = term.value.trim()
  try {
    const p = await actions.createPerson({ name })
    set([...model.value, p.id])
  } catch { /* toast shown */ } finally {
    creating.value = false
  }
}

function onBackspace() {
  if (!term.value && model.value.length) model.value = model.value.slice(0, -1)
}
</script>

<template>
  <ComboboxRoot v-model:open="open" :model-value="model" multiple ignore-filter :reset-search-term-on-blur="false" @update:model-value="set">
    <ComboboxAnchor class="field field-wrap" :aria-invalid="invalid || undefined">
      <span v-for="pid in model" :key="pid" class="chip text-ink pr-1">
        {{ byId.get(pid)?.name ?? 'Unknown' }}
        <button type="button" class="w-5 h-5 grid place-items-center rounded-full hover:bg-[var(--hover)]" :aria-label="`Remove ${byId.get(pid)?.name ?? 'person'}`" @click="removeId(pid)">
          <svg width="10" height="10" viewBox="0 0 10 10" aria-hidden="true"><path d="M2 2l6 6M8 2l-6 6" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" /></svg>
        </button>
      </span>
      <ComboboxInput
        :id="id" v-model="term" :placeholder="model.length && !multiple ? '' : placeholder" autocomplete="off"
        :aria-label="placeholder" @keydown.backspace="onBackspace" @focus="open = true"
      />
    </ComboboxAnchor>
    <ComboboxPortal>
      <ComboboxContent position="popper" :side-offset="6" align="start" class="menu w-[var(--reka-combobox-trigger-width)] min-w-[220px]">
        <ComboboxViewport>
          <ComboboxItem v-for="p in matches" :key="p.id" :value="p.id" class="menu-item justify-between">
            <span class="truncate">{{ p.name }}</span>
            <span v-if="model.includes(p.id)" class="meta">Added</span>
            <span v-else-if="p.role" class="meta truncate">{{ p.role }}</span>
          </ComboboxItem>
          <ComboboxItem v-if="canCreate" value="__create__" class="menu-item font-medium" @select="create">
            Create person '{{ term.trim() }}'
          </ComboboxItem>
          <div v-if="!matches.length && !canCreate" class="px-3 py-2 meta">No people yet. Type a name to add one.</div>
        </ComboboxViewport>
      </ComboboxContent>
    </ComboboxPortal>
  </ComboboxRoot>
</template>
