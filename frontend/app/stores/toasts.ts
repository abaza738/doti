import { defineStore } from 'pinia'

export interface Toast {
  id: number
  message: string
  kind: 'info' | 'error'
  action?: { label: string; run: () => void }
  sticky?: boolean // stays until dismissed
}

let seq = 0

export const useToasts = defineStore('toasts', () => {
  const toasts = ref<Toast[]>([])

  function show(t: Omit<Toast, 'id'>, ms = 6000) {
    const id = ++seq
    const old = new Set(toasts.value.filter(x => !x.sticky).slice(0, -2))
    toasts.value = [...toasts.value.filter(x => !old.has(x)), { ...t, id }]
    if (!t.sticky) setTimeout(() => dismiss(id), ms)
    return id
  }
  function dismiss(id: number) {
    toasts.value = toasts.value.filter(t => t.id !== id)
  }
  const error = (message: string) => show({ message, kind: 'error' })
  const info = (message: string) => show({ message, kind: 'info' }, 3000)
  /** "Deleted. Undo" for 6 seconds. */
  const undo = (message: string, run: () => void) => show({ message, kind: 'info', action: { label: 'Undo', run } })

  /** A save that did not go through. Stays up, because it holds what the user typed. */
  const retry = (message: string, run: () => void) => show({ message, kind: 'error', sticky: true, action: { label: 'Try again', run } })

  /** Runs the newest Undo (Ctrl+Z). Returns false when there is none. */
  function undoLast() {
    const t = toasts.value.findLast(t => t.action?.label === 'Undo')
    if (!t) return false
    t.action!.run()
    dismiss(t.id)
    return true
  }

  return { toasts, show, dismiss, error, info, undo, retry, undoLast }
})
