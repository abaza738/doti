<script setup lang="ts">
import type { Commitment, LogEntry, Person } from '~/types'
import { addDays } from '~/utils/dates'
import { ApiFailure } from '~/composables/useApi'

const route = useRoute()
const id = computed(() => String(route.params.id))
const data = useData()
const me = useMe()
const actions = useActions()
const toasts = useToasts()
const people = data.list<Person>('people')
const person = computed(() => people.items.find(p => p.id === id.value))
const peopleById = computed(() => new Map(people.items.map(p => [p.id, p])))
const recent = computed(() => data.list<LogEntry>('log-entries', { person: id.value, from: addDays(me.today, -29) }))
const allCommitments = computed(() => data.list<Commitment>('commitments', { person: id.value, status: 'all' }))
const status = ref<'open' | 'closed' | 'all'>('open')
const editOpen = ref(false)
const prepOpen = ref(false)
const deleteOpen = ref(false)
const blockedOpen = ref(false)
const notes = ref('')
watch(person, p => { if (p && document.activeElement?.id !== 'person-notes') notes.value = p.notes ?? '' }, { immediate: true })

async function saveNotes() {
  if (!person.value || (person.value.notes ?? '') === notes.value.trim()) return
  if (notes.value.length > 1000) return toasts.error('Notes must be 1000 characters or fewer')
  try {
    await actions.updatePerson(person.value.id, { notes: notes.value })
  } catch { /* reverted */ }
}

function askDelete() {
  if (allCommitments.value.items.length) blockedOpen.value = true
  else deleteOpen.value = true
}

async function doDelete() {
  try {
    await actions.deletePerson(id.value)
    navigateTo('/people')
  } catch (e) {
    if (e instanceof ApiFailure && e.status === 409) blockedOpen.value = true
  }
}

async function toggleArchive() {
  if (person.value) await actions.updatePerson(person.value.id, { archived: !person.value.archived }).catch(() => {})
}
</script>

<template>
  <div>
    <NuxtLink to="/people" class="meta hover:text-ink">People</NuxtLink>
    <LoadState :state="people">
      <p v-if="!person" class="py-8 text-muted">This person was not found. They may have been deleted.</p>
      <template v-else>
        <header class="flex flex-wrap items-end justify-between gap-4 mt-1 mb-6">
          <div class="min-w-0">
            <h1 class="text-title font-semibold break-words">{{ person.name }}</h1>
            <p v-if="person.role || person.archived" class="text-muted">{{ [person.role, person.archived ? 'Archived' : ''].filter(Boolean).join(' · ') }}</p>
          </div>
          <div class="flex flex-wrap gap-2">
            <button class="btn btn-primary" @click="prepOpen = true">Prepare for 1:1</button>
            <button class="btn btn-secondary" @click="editOpen = true">Edit</button>
            <button class="btn btn-secondary" @click="toggleArchive">{{ person.archived ? 'Unarchive' : 'Archive' }}</button>
            <button class="btn btn-quiet" @click="askDelete">Delete</button>
          </div>
        </header>

        <div class="grid gap-6 lg:grid-cols-[minmax(0,1fr)_340px] items-start">
          <section class="min-w-0 flex flex-col gap-4" aria-label="Commitments">
            <div class="card p-4">
              <CommitmentForm :person-id="person.id" />
            </div>
            <div class="card p-4 sm:p-5">
              <div class="flex justify-end mb-2">
                <div class="seg" role="group" aria-label="Show">
                  <button v-for="o in [{ v: 'open', l: 'Open' }, { v: 'closed', l: 'Done' }, { v: 'all', l: 'All' }] as const" :key="o.v" type="button" :aria-pressed="status === o.v" @click="status = o.v">{{ o.l }}</button>
                </div>
              </div>
              <CommitmentSections :person="person.id" :status="status" />
            </div>
          </section>
          <div class="flex flex-col gap-4">
            <div class="card p-4">
              <label for="person-notes" class="label">Notes</label>
              <textarea id="person-notes" v-model="notes" class="field" rows="4" maxlength="1000" placeholder="Prefers Slack over email" @blur="saveNotes" />
            </div>
            <section class="card p-4" aria-labelledby="recent-h">
              <h2 id="recent-h" class="text-section font-semibold">Recent log entries</h2>
              <LoadState :state="recent" :rows="2">
                <p v-if="!recent.items.length" class="text-muted py-2">No entries with them in the last 30 days.</p>
                <ul>
                  <LogEntryRow v-for="e in recent.items" :key="data.rowKey(e.id)" :entry="e" :people="peopleById" compact />
                </ul>
              </LoadState>
            </section>
          </div>
        </div>
        <PersonDialog v-model:open="editOpen" :person="person" />
        <OneOnOnePanel v-if="prepOpen" v-model:open="prepOpen" :person-id="person.id" />
        <ConfirmDialog v-model:open="deleteOpen" :title="`Delete ${person.name}?`" description="Their log entry links are removed too. You can undo for a few seconds." confirm-label="Delete" @confirm="doDelete" />
        <AppDialog v-model:open="blockedOpen" :title="`${person.name} has commitments`" description="Archive instead, or delete their commitments first.">
          <div class="flex justify-end gap-2">
            <button class="btn btn-secondary" @click="blockedOpen = false">Close</button>
            <button class="btn btn-primary" @click="blockedOpen = false; toggleArchive()">Archive</button>
          </div>
        </AppDialog>
      </template>
    </LoadState>
  </div>
</template>
