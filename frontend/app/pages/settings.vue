<script setup lang="ts">
import type { ImportResult, MeUpdate, Session } from '~/types'
import { ApiFailure } from '~/composables/useApi'
import { deviceLabel } from '~/utils/device'
import { formatDateTime } from '~/utils/dates'

const store = useMe()
const api = useApi()
const toasts = useToasts()
const route = useRoute()
const me = computed(() => store.me!)
const days = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday']
const zones = import.meta.client ? Intl.supportedValuesOf('timeZone') : []
const errors = ref<Record<string, string>>({})

async function save(change: MeUpdate) {
  errors.value = {}
  try {
    await store.update(change)
  } catch (e) {
    if (e instanceof ApiFailure) {
      errors.value = e.fields
      toasts.error(e.message)
    }
  }
}

const name = ref(me.value.displayName ?? '')
const tz = ref(me.value.timeZone)
function saveName() {
  if (name.value.trim() !== (me.value.displayName ?? '')) save({ displayName: name.value.trim() || null })
}
function saveTz() {
  if (!zones.includes(tz.value)) {
    errors.value = { timeZone: 'Pick a time zone from the list' }
    return
  }
  if (tz.value !== me.value.timeZone) save({ timeZone: tz.value })
}

const themes = [{ v: 'system', l: 'System' }, { v: 'light', l: 'Light' }, { v: 'dark', l: 'Dark' }] as const
const providers = { google: 'Google', github: 'GitHub' } as const
const sound = celebrationSound // local binding so v-model writes the ref

// sessions
const sessions = ref<Session[]>([])
async function loadSessions() {
  try {
    sessions.value = (await api.get<{ items: Session[] }>('/api/sessions')).items
  } catch { /* shown by toast or banner */ }
}
onMounted(loadSessions)
async function signOutSession(id: string) {
  const before = sessions.value
  sessions.value = sessions.value.filter(s => s.id !== id)
  try {
    await api.del(`/api/sessions/${id}`)
  } catch (e) {
    sessions.value = before
    toasts.error(e instanceof ApiFailure ? e.message : 'Could not sign out that session.')
  }
}
async function signOutEverywhere() {
  try {
    await api.post('/auth/logout-all')
    location.assign('/sign-in')
  } catch (e) {
    toasts.error(e instanceof ApiFailure ? e.message : 'Could not sign out.')
  }
}

async function testEmail() {
  try {
    await api.post('/api/me/test-email')
    toasts.info(`Test email sent to ${me.value.email}.`)
  } catch (e) {
    toasts.error(e instanceof ApiFailure ? e.message : 'Could not send the email.')
  }
}

// import
const importFile = ref<unknown>(null)
const preview = ref<ImportResult['counts'] | null>(null)
const importing = ref(false)
const fileInput = ref<HTMLInputElement>()
async function pickFile(e: Event) {
  const file = (e.target as HTMLInputElement).files?.[0]
  preview.value = null
  if (!file) return
  try {
    importFile.value = JSON.parse(await file.text())
    preview.value = (await api.post<ImportResult>('/api/import', importFile.value, { dry_run: 'true' })).counts
  } catch (err) {
    toasts.error(err instanceof ApiFailure ? err.message : 'This file is not a Work Ledger export.')
    if (fileInput.value) fileInput.value.value = ''
  }
}
async function runImport() {
  importing.value = true
  try {
    const r = await api.post<ImportResult>('/api/import', importFile.value)
    toasts.info(`Imported ${r.counts.log_entries} log entries, ${r.counts.commitments} commitments and ${r.counts.wins} wins.`)
    preview.value = null
    if (fileInput.value) fileInput.value.value = ''
    useData().refetchAll()
  } catch (e) {
    toasts.error(e instanceof ApiFailure ? e.message : 'Import failed.')
  } finally {
    importing.value = false
  }
}
const previewRows = computed(() => preview.value ? [
  ['People', preview.value.people], ['People merged by name', preview.value.peopleMerged], ['Log entries', preview.value.log_entries],
  ['Commitments', preview.value.commitments], ['Goals', preview.value.goals], ['Check-ins', preview.value.goal_checkins],
  ['Wins', preview.value.wins], ['Weekly reviews', preview.value.weekly_reviews], ['Tasks', preview.value.tasks],
] as const : [])

const deleteOpen = ref(false)
async function deleteAccount() {
  try {
    await api.del('/api/me', { confirm: 'delete my data' })
    location.assign('/sign-in')
  } catch (e) {
    toasts.error(e instanceof ApiFailure ? e.message : 'Could not delete the account.')
  }
}

onMounted(() => {
  if (route.query.linked) toasts.info(`${providers[route.query.linked as keyof typeof providers] ?? 'Account'} linked.`)
  if (route.query.unsubscribed) toasts.info('Reminder turned off.')
})
</script>

<template>
  <div class="max-w-[720px] flex flex-col gap-8">
    <h1 class="text-title font-semibold">Settings</h1>

    <section aria-labelledby="s-profile">
      <h2 id="s-profile" class="text-section font-semibold mb-2">Profile</h2>
      <div class="card divide-y divide-line">
        <div class="flex items-center gap-3 p-4">
          <img v-if="me.avatarUrl" :src="me.avatarUrl" alt="" class="w-10 h-10 rounded-full" referrerpolicy="no-referrer">
          <div class="min-w-0">
            <div class="font-medium truncate">{{ me.displayName || me.email }}</div>
            <div class="meta truncate">{{ me.email }}</div>
          </div>
        </div>
        <div class="grid gap-1 sm:grid-cols-[200px_1fr] sm:items-center p-4">
          <label for="s-name" class="font-medium">Display name</label>
          <input id="s-name" v-model="name" class="field" maxlength="100" autocomplete="name" @blur="saveName" @keydown.enter="saveName">
        </div>
        <div class="grid gap-1 sm:grid-cols-[200px_1fr] sm:items-center p-4">
          <label for="s-tz" class="font-medium">Time zone</label>
          <div>
            <input id="s-tz" v-model="tz" class="field" list="tz-list" autocomplete="off" :aria-invalid="!!errors.timeZone" @change="saveTz">
            <datalist id="tz-list"><option v-for="z in zones" :key="z" :value="z" /></datalist>
            <p v-if="errors.timeZone" class="field-error">{{ errors.timeZone }}</p>
          </div>
        </div>
        <div class="grid gap-1 sm:grid-cols-[200px_1fr] sm:items-center p-4">
          <label for="s-ws" class="font-medium">Week starts on</label>
          <select id="s-ws" class="field" :value="me.weekStart" @change="save({ weekStart: Number(($event.target as HTMLSelectElement).value) })">
            <option :value="1">Monday</option>
            <option :value="0">Sunday</option>
          </select>
        </div>
        <div class="grid gap-1 sm:grid-cols-[200px_1fr] sm:items-center p-4">
          <label for="s-rd" class="font-medium">Review day</label>
          <select id="s-rd" class="field" :value="me.reviewDay" @change="save({ reviewDay: Number(($event.target as HTMLSelectElement).value) })">
            <option v-for="(d, i) in days" :key="d" :value="i">{{ d }}</option>
          </select>
        </div>
      </div>
    </section>

    <section aria-labelledby="s-rem">
      <h2 id="s-rem" class="text-section font-semibold mb-2">Reminders</h2>
      <div class="card divide-y divide-line">
        <p v-if="!me.emailEnabled" class="p-4 text-muted">Reminder emails are off: the server has no email settings.</p>
        <template v-else>
          <div class="flex items-center gap-3 p-4">
            <div class="flex-1 min-w-0">
              <div class="font-medium">Weekly review reminder</div>
              <div class="meta">On {{ days[me.reviewDay] }}, if the review is not done</div>
            </div>
            <input v-if="me.reviewReminderEnabled" type="time" class="field !w-[120px]" :value="me.reviewReminderTime" aria-label="Review reminder time" @change="save({ reviewReminderTime: ($event.target as HTMLInputElement).value })">
            <SwitchToggle :model-value="me.reviewReminderEnabled" label="Weekly review reminder" @update:model-value="save({ reviewReminderEnabled: $event })" />
          </div>
          <div class="flex items-center gap-3 p-4">
            <div class="flex-1 min-w-0">
              <div class="font-medium">Daily digest</div>
              <div class="meta">Workdays, when something is due or overdue</div>
            </div>
            <input v-if="me.digestEnabled" type="time" class="field !w-[120px]" :value="me.digestTime" aria-label="Digest time" @change="save({ digestTime: ($event.target as HTMLInputElement).value })">
            <SwitchToggle :model-value="me.digestEnabled" label="Daily digest" @update:model-value="save({ digestEnabled: $event })" />
          </div>
          <div class="p-4">
            <button class="btn btn-secondary" @click="testEmail">Send test email</button>
          </div>
        </template>
      </div>
    </section>

    <section aria-labelledby="s-theme">
      <h2 id="s-theme" class="text-section font-semibold mb-2">Theme</h2>
      <div class="seg" role="radiogroup" aria-labelledby="s-theme">
        <button v-for="t in themes" :key="t.v" type="button" role="radio" :aria-checked="me.theme === t.v" @click="save({ theme: t.v })">{{ t.l }}</button>
      </div>
    </section>

    <section aria-labelledby="s-sound">
      <h2 id="s-sound" class="text-section font-semibold mb-2">Sound</h2>
      <div class="card">
        <div class="flex items-center gap-3 p-4">
          <div class="flex-1 min-w-0 font-medium">Celebration sound</div>
          <SwitchToggle v-model="sound" label="Celebration sound" />
        </div>
      </div>
    </section>

    <section v-if="me.providers.length" aria-labelledby="s-acc">
      <h2 id="s-acc" class="text-section font-semibold mb-2">Linked accounts</h2>
      <div class="card divide-y divide-line">
        <div v-for="p in me.providers" :key="p" class="flex items-center justify-between gap-3 p-4 min-h-[72px]">
          <div class="min-w-0">
            <div class="font-medium">{{ providers[p] }}</div>
            <div class="meta truncate">{{ me.identities.find(i => i.provider === p)?.email ?? 'Not linked' }}</div>
          </div>
          <a v-if="!me.identities.some(i => i.provider === p)" :href="`${api.base}/auth/${p}/start?link=1`" class="btn btn-secondary">Link</a>
        </div>
      </div>
    </section>

    <section aria-labelledby="s-sess">
      <h2 id="s-sess" class="text-section font-semibold mb-2">Sessions</h2>
      <div class="card divide-y divide-line">
        <div v-for="s in sessions" :key="s.id" class="flex items-center justify-between gap-3 p-4">
          <div class="min-w-0">
            <div class="font-medium">{{ deviceLabel(s.userAgent) }}<span v-if="s.current" class="meta font-normal"> · this device</span></div>
            <div class="meta">Last seen {{ formatDateTime(s.lastSeenAt) }}<span v-if="s.ip"> · {{ s.ip }}</span></div>
          </div>
          <button v-if="!s.current" class="btn btn-secondary" @click="signOutSession(s.id)">Sign out</button>
        </div>
        <div class="p-4">
          <button class="btn btn-secondary" @click="signOutEverywhere">Sign out everywhere</button>
        </div>
      </div>
    </section>

    <section aria-labelledby="s-data">
      <h2 id="s-data" class="text-section font-semibold mb-2">Your data</h2>
      <div class="card divide-y divide-line">
        <div class="flex flex-wrap items-center justify-between gap-3 p-4">
          <span class="font-medium">Export</span>
          <div class="flex flex-wrap gap-2">
            <a :href="`${api.base}/api/export.json`" class="btn btn-secondary">Download JSON</a>
            <a :href="`${api.base}/api/export.zip`" class="btn btn-secondary">Download CSV (ZIP)</a>
          </div>
        </div>
        <div class="p-4">
          <label for="s-import" class="font-medium block mb-2">Import a JSON export</label>
          <input id="s-import" ref="fileInput" type="file" accept="application/json,.json" class="block max-w-full text-meta file-btn" @change="pickFile">
          <div v-if="preview" class="mt-4">
            <p class="font-medium mb-2">This will add:</p>
            <dl class="grid grid-cols-2 gap-x-4 gap-y-1 max-w-[360px]">
              <template v-for="[label, n] in previewRows" :key="label">
                <dt class="text-muted">{{ label }}</dt><dd class="text-right">{{ n }}</dd>
              </template>
            </dl>
            <button class="btn btn-primary mt-4" :disabled="importing" @click="runImport">Import</button>
          </div>
        </div>
        <div class="flex flex-wrap items-center justify-between gap-3 p-4">
          <div>
            <div class="font-medium">Delete account</div>
            <div class="meta">Deletes all your data, sessions and linked accounts.</div>
          </div>
          <button class="btn btn-secondary" @click="deleteOpen = true">Delete account</button>
        </div>
      </div>
    </section>

    <ConfirmDialog
      v-model:open="deleteOpen" title="Delete your account?" description="Everything is deleted for good. This cannot be undone."
      confirm-label="Delete everything" require-text="delete my data" @confirm="deleteAccount"
    />
  </div>
</template>
