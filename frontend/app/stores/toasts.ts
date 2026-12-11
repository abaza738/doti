import { defineStore } from 'pinia'

export interface Toast {
  id: number
  message: string
  kind: 'info' | 'error'
  action?: { label: string; run: () => void }
}

let seq = 0

export const useToasts = defineStore('toasts', () => {
  const toasts = ref<Toast[]>([])

  function show(t: Omit<Toast, 'id'>, ms = 6000) {
    const id = ++seq
    toasts.value = [...toasts.value.slice(-2), { ...t, id }]
    setTimeout(() => dismiss(id), ms)
    return id
  }
  function dismiss(id: number) {
    toasts.value = toasts.value.filter(t => t.id !== id)
  }
  const error = (message: string) => show({ message, kind: 'error' })
  const info = (message: string) => show({ message, kind: 'info' }, 3000)
  /** "Deleted. Undo" for 6 seconds. */
  const undo = (message: string, run: () => void) => show({ message, kind: 'info', action: { label: 'Undo', run } })

  /** Runs the newest toast's action (Ctrl+Z). Returns false when there is none. */
  function undoLast() {
    const t = toasts.value.findLast(t => t.action)
    if (!t) return false
    t.action!.run()
    dismiss(t.id)
    return true
  }

  return { toasts, show, dismiss, error, info, undo, undoLast }
})
