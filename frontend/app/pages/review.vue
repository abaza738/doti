<script setup lang="ts">
import type { Commitment, Goal, Entry, Person, ReviewData, WeeklyReview } from '~/types'
import { formatDateTime, weekLabel, monthKey } from '~/utils/dates'
import { nudgeText } from '~/utils/copy'

const route = useRoute()
const router = useRouter()
const data = useData()
const me = useMe()
const actions = useActions()

const week = computed(() => (typeof route.query.week === 'string' ? route.query.week : undefined))
const step = computed(() => Math.min(6, Math.max(1, Number(route.query.step) || 1)))
const go = (n: number) => router.push({ query: { ...route.query, step: String(n) } })

const deps = ['commitments', 'entries', 'wins', 'goals', 'weekly-reviews'] as const
const review = computed(() => week.value
  ? data.query<ReviewData>('/api/review/week', { start: week.value }, [...deps])
  : data.query<ReviewData>('/api/review/current', {}, [...deps]))
const r = computed(() => review.value.data)

const people = data.list<Person>('people')
const peopleById = computed(() => new Map(people.items.map(p => [p.id, p])))
const goals = data.list<Goal>('goals')
const activeGoals = computed(() => goals.items.filter(g => g.status === 'active'))
const iOwe = data.list<Commitment>('commitments', { status: 'open', direction: 'i_owe' })
const theyOwe = data.list<Commitment>('commitments', { status: 'open', direction: 'they_owe' })
const entries = computed(() => r.value ? data.list<Entry>('entries', { status: 'done', from: r.value.weekStart, to: r.value.weekEnd }) : null)
const created = computed(() => r.value
  ? data.list<Commitment>('commitments', { status: 'all', createdFrom: r.value.weekStart, createdTo: r.value.weekEnd })
  : null)
const history = data.list<WeeklyReview>('weekly-reviews', {}, { all: false })

// Step 5 keeps the goals that were missing a check-in when the step opened,
// so a goal stays on screen (now saying "Update") after checking in.
const month = computed(() => monthKey(me.today))
const missingIds = ref<string[]>([])
watch([step, () => goals.status], ([s]) => {
  if (s === 5 && goals.status === 'ready') {
    missingIds.value = activeGoals.value.filter(g => !g.checkins.some(c => c.month === month.value)).map(g => g.id)
  }
}, { immediate: true })
const missing = computed(() => activeGoals.value.filter(g => missingIds.value.includes(g.id)))

const steps = [
  { title: 'What you owe people', text: 'Tick what is done. For anything overdue: do it, renegotiate the date, or drop it and tell the person.' },
  { title: 'What others owe you', text: 'Tick what arrived. Nudge anyone who is late.' },
  { title: "This week's work", text: 'Turn anything you are proud of into review evidence.' },
  { title: 'Inbox check', text: 'Anything people asked you for this week that is not tracked yet?' },
  { title: 'Goals', text: "One line of progress per goal, even if it is 'nothing this month'." },
  { title: 'Done', text: 'Your week at a glance.' },
]

const completing = ref(false)
const completed = ref<WeeklyReview | null>(null)
// Each week has its own reflection, kept on this device until the review is completed.
const notes = ref('')
const draftKey = (week: string) => `doti-review-draft:${week}`
watch(() => r.value?.weekStart, (w) => {
  completed.value = null
  notes.value = w ? localStorage.getItem(draftKey(w)) ?? r.value?.review?.notes ?? '' : ''
}, { immediate: true })
const keepDraft = () => r.value && localStorage.setItem(draftKey(r.value.weekStart), notes.value)
async function complete() {
  if (!r.value) return
  completing.value = true
  try {
    const done = await actions.completeReview(r.value.weekStart, notes.value.trim() || null)
    localStorage.removeItem(draftKey(done.weekStart))
    completed.value = done
  } catch { /* toast shown */ } finally {
    completing.value = false
  }
}

const heading = ref<HTMLHeadingElement>()
watch(step, () => nextTick(() => heading.value?.focus()))
const reviewLastWeek = () => router.push({ query: { week: r.value!.previousWeekStart, step: '1' } })

const statRows = (s: ReviewData['stats']) => [
  ['Log entries', s.logEntries],
  ['Commitments completed', s.commitmentsCompleted],
  ['Still open, owed by you', s.openIOwe],
  ['Still open, owed to you', s.openTheyOwe],
  ['Wins added', s.winsAdded],
  ['Goals checked in', s.goalsCheckedIn],
] as const
</script>

<template>
  <div class="max-w-[800px]">
    <h1 class="text-title font-semibold mb-1">Weekly review</h1>
    <LoadState :state="review" :rows="3">
      <template v-if="r">
        <p class="text-muted mb-4">
          {{ weekLabel(r.weekStart, me.today) }}<template v-if="week">, last week</template>
          <NuxtLink v-if="week" to="/review" class="ml-2 text-ink underline underline-offset-4">Back to this week</NuxtLink>
        </p>
        <div v-if="r.previousWeekSkipped && !week" role="status" class="card p-3 mb-4 flex items-center justify-between gap-3 flex-wrap card-notice">
          <span class="font-medium">Last week's review was skipped</span>
          <button class="btn btn-secondary" @click="reviewLastWeek">Review last week instead</button>
        </div>

        <section class="card p-3 sm:p-4" aria-labelledby="step-title">
          <div class="grid grid-cols-6 gap-1" role="progressbar" aria-label="Review progress" aria-valuemin="1" aria-valuemax="6" :aria-valuenow="step" :aria-valuetext="`Step ${step} of 6`">
            <span v-for="i in 6" :key="i" class="h-1 rounded-full" :class="i <= step ? 'bg-accent' : 'bg-[var(--heat-0)]'" />
          </div>
          <p class="meta mt-3">Step {{ step }} of 6</p>
          <h2 id="step-title" ref="heading" tabindex="-1" class="text-section font-semibold outline-none">{{ steps[step - 1]!.title }}</h2>
          <p class="text-muted mb-4">{{ steps[step - 1]!.text }}</p>

          <!-- 1. What you owe -->
          <div v-if="step === 1">
            <LoadState :state="iOwe">
              <p v-if="!iOwe.items.length" class="py-4 font-medium">All clear</p>
              <ul>
                <CommitmentRow v-for="c in iOwe.items" :key="c.id" :c="c" :menu="false">
                  <template #actions>
                    <div class="flex items-center gap-2 shrink-0">
                      <input
                        type="date" class="field !w-[170px] text-meta" :value="c.dueDate ?? ''" :aria-label="`Due date for ${c.text}`"
                        @change="actions.updateCommitment(c.id, { dueDate: ($event.target as HTMLInputElement).value || null }).catch(() => {})"
                      >
                      <button class="btn btn-quiet" @click="actions.setCommitmentStatus(c, 'dropped').catch(() => {})">Drop</button>
                    </div>
                  </template>
                </CommitmentRow>
              </ul>
            </LoadState>
          </div>

          <!-- 2. What others owe you -->
          <div v-else-if="step === 2">
            <LoadState :state="theyOwe">
              <p v-if="!theyOwe.items.length" class="py-4 font-medium">All clear</p>
              <ul>
                <CommitmentRow v-for="c in theyOwe.items" :key="c.id" :c="c" :menu="false">
                  <template #actions>
                    <CopyButton :text="() => nudgeText(c.personName, c.text)" label="Copy nudge" variant="quiet" />
                  </template>
                </CommitmentRow>
              </ul>
            </LoadState>
          </div>

          <!-- 3. This week's work -->
          <div v-else-if="step === 3 && entries">
            <LoadState :state="entries">
              <template v-if="!entries.items.length">
                <p class="py-2 font-medium">Nothing logged this week. Add a few lines from memory.</p>
                <LogEntryForm class="!p-0 !border-0" />
              </template>
              <ul v-else>
                <ReviewWinRow v-for="e in entries.items" :key="e.id" :entry="e" :goals="activeGoals" :people="peopleById" />
              </ul>
            </LoadState>
          </div>

          <!-- 4. Inbox check -->
          <div v-else-if="step === 4 && created">
            <CommitmentForm compact />
            <h3 class="font-semibold mt-6 mb-1">Added this week</h3>
            <LoadState :state="created" :rows="2">
              <p v-if="!created.items.length" class="text-muted py-2">Nothing added this week yet.</p>
              <ul>
                <CommitmentRow v-for="c in created.items" :key="c.id" :c="c" />
              </ul>
            </LoadState>
          </div>

          <!-- 5. Goals -->
          <div v-else-if="step === 5">
            <LoadState :state="goals">
              <p v-if="!missing.length" class="py-4 font-medium">All goals checked in.</p>
              <div v-for="g in missing" :key="g.id" class="py-3 border-b border-line last:border-0">
                <p class="font-medium mb-2">{{ g.title }}</p>
                <CheckinForm :goal="g" :month="month" />
              </div>
            </LoadState>
          </div>

          <!-- 6. Done -->
          <div v-else-if="step === 6">
            <dl class="grid grid-cols-2 sm:grid-cols-3 gap-4">
              <div v-for="[label, n] in statRows(completed?.stats ?? r.stats)" :key="label">
                <dt class="meta">{{ label }}</dt>
                <dd class="text-section font-semibold">{{ n }}</dd>
              </div>
            </dl>
            <template v-if="!completed">
              <label for="reflection" class="label mt-6">Reflection</label>
              <textarea id="reflection" v-model="notes" class="field" rows="4" maxlength="5000" placeholder="What went well? What would you change?" @input="keepDraft" />
            </template>
            <div v-else role="status" class="mt-6 border-l-2 border-accent pl-3">
              <p class="font-medium">Review complete for the {{ weekLabel(r.weekStart, me.today).toLowerCase() }}.</p>
              <NuxtLink to="/log" class="underline underline-offset-4">Back to the log</NuxtLink>
            </div>
          </div>

          <div class="flex justify-between gap-2 mt-6 pt-4 border-t border-line">
            <button v-if="step > 1" class="btn btn-secondary" @click="go(step - 1)">Back</button>
            <button v-if="step < 6" class="btn btn-primary ml-auto" @click="go(step + 1)">Next</button>
            <button v-else-if="!completed" class="btn btn-primary ml-auto" :disabled="completing" @click="complete">
              {{ r.review?.completedAt ? 'Complete again' : 'Complete review' }}
            </button>
          </div>
        </section>
      </template>
    </LoadState>

    <details class="mt-8">
      <summary class="cursor-pointer font-medium py-2 select-none">Past reviews</summary>
      <LoadState :state="history" :rows="2">
        <p v-if="!history.items.length" class="text-muted py-2">No reviews yet.</p>
        <ul class="flex flex-col gap-3 mt-2">
          <li v-for="h in history.items" :key="h.id" class="card p-3">
            <div class="flex flex-wrap justify-between gap-2">
              <span class="font-semibold">{{ weekLabel(h.weekStart, me.today) }}</span>
              <span v-if="h.completedAt" class="meta">Completed {{ formatDateTime(h.completedAt, me.timeZone) }}</span>
            </div>
            <p v-if="h.stats" class="meta mt-1">
              {{ h.stats.logEntries }} log entries · {{ h.stats.commitmentsCompleted }} completed · {{ h.stats.openIOwe }} owed by you ·
              {{ h.stats.openTheyOwe }} owed to you · {{ h.stats.winsAdded }} wins · {{ h.stats.goalsCheckedIn }} goals checked in
            </p>
            <p v-if="h.notes" class="mt-2 whitespace-pre-line break-words">{{ h.notes }}</p>
          </li>
        </ul>
        <button v-if="history.nextCursor" class="btn btn-secondary mt-3" @click="data.loadMore(history)">Show more</button>
      </LoadState>
    </details>
  </div>
</template>
