<script setup lang="ts">
import type { Goal } from '~/types'
import { goalSchema, check } from '~/utils/schemas'

const data = useData()
const actions = useActions()
const goals = data.list<Goal>('goals')
const active = computed(() => goals.items.filter(g => g.status === 'active'))
const closed = computed(() => goals.items.filter(g => g.status !== 'active'))
const form = reactive({ title: '', description: '', targetDate: '' })
const errors = ref<Record<string, string>>({})
const titleInput = ref<HTMLInputElement>()
const route = useRoute()
const closedOpen = ref(false)

// a highlight inside the closed section opens it first
watch(() => [route.query.highlight, goals.status], () => {
  const id = String(route.query.highlight ?? '')
  if (id && closed.value.some(g => g.id === id || g.checkins.some(c => c.id === id))) closedOpen.value = true
}, { immediate: true })
useHighlight(() => goals.status === 'ready')

async function add() {
  const r = check(goalSchema, form)
  if (!r.ok) {
    errors.value = r.errors
    return
  }
  errors.value = {}
  Object.assign(form, { title: '', description: '', targetDate: '' })
  titleInput.value?.focus()
  await actions.createGoal(r.data).catch(() => {})
}

function move(i: number, delta: number) {
  const list = [...active.value]
  const j = i + delta
  if (j < 0 || j >= list.length) return
  ;[list[i], list[j]] = [list[j]!, list[i]!]
  actions.reorderGoals(list).catch(() => {})
}

// drag to reorder
const dragging = ref<number | null>(null)
const armed = ref<number | null>(null)
const disarm = () => { if (dragging.value === null) armed.value = null }
onMounted(() => window.addEventListener('pointerup', disarm))
onBeforeUnmount(() => window.removeEventListener('pointerup', disarm))
function drop(to: number) {
  const from = dragging.value
  dragging.value = null
  if (from === null || from === to) return
  const list = [...active.value]
  const [g] = list.splice(from, 1)
  list.splice(to, 0, g!)
  actions.reorderGoals(list).catch(() => {})
}
</script>

<template>
  <div class="max-w-[800px]">
    <h1 class="text-title font-semibold mb-6">Goals</h1>
    <form class="card p-4 flex flex-col gap-2 mb-6" novalidate @submit.prevent="add">
      <div>
        <label for="goal-title" class="sr-only">Goal title</label>
        <input id="goal-title" ref="titleInput" v-model="form.title" class="field" placeholder="Goal" maxlength="100" data-shortcut="new" autocomplete="off" :aria-invalid="!!errors.title">
        <p v-if="errors.title" class="field-error">{{ errors.title }}</p>
      </div>
      <div class="grid gap-2 sm:grid-cols-[1fr_170px_auto]">
        <input v-model="form.description" class="field" placeholder="Description (optional)" maxlength="1000" aria-label="Description">
        <input v-model="form.targetDate" type="date" class="field" aria-label="Target date">
        <button type="submit" class="btn btn-primary">Add goal</button>
      </div>
    </form>

    <LoadState :state="goals" :rows="3">
      <p v-if="!goals.items.length" class="py-8 text-center text-muted">No goals yet. Add the ones from your last review or 1:1.</p>
      <TransitionGroup tag="div" name="fade" class="flex flex-col gap-4">
        <GoalCard
          v-for="(g, i) in active" :key="data.rowKey(g.id)" :goal="g" :first="i === 0" :last="i === active.length - 1"
                    :draggable="armed === i" :class="dragging === i && 'opacity-50'" @arm="armed = i"
          @move="move(i, $event)" @dragstart="dragging = i" @dragend="dragging = null; armed = null" @dragover.prevent @drop.prevent="drop(i)"
        />
      </TransitionGroup>
      <details v-if="closed.length" class="mt-6" :open="closedOpen" @toggle="closedOpen = ($event.target as HTMLDetailsElement).open">
        <summary class="cursor-pointer font-medium py-2 select-none">Achieved and abandoned ({{ closed.length }})</summary>
        <div class="flex flex-col gap-4 mt-2">
          <GoalCard v-for="g in closed" :key="g.id" :goal="g" />
        </div>
      </details>
    </LoadState>
  </div>
</template>
