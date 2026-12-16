// Shared helpers for activities (Odoo mail.activity): due labels, colours, and a tiny event bus
// so the chatter, the systray clock and the views refresh each other.
import { reactive } from 'vue'

export const activityBus = reactive({ tick: 0 })
export const activityChanged = () => { activityBus.tick++ }

const DAY = 86400000
export function daysLeft(deadline: string) {
  const d = new Date(deadline.slice(0, 10) + 'T00:00:00').getTime()
  const t = new Date(); t.setHours(0, 0, 0, 0)
  return Math.round((d - t.getTime()) / DAY)
}
export function dueLabel(deadline: string) {
  const n = daysLeft(deadline)
  if (n === 0) return 'Today'
  if (n === 1) return 'Tomorrow'
  if (n === -1) return 'Yesterday'
  return n < 0 ? `${-n} days overdue` : `Due in ${n} days`
}
export const stateOf = (deadline: string) => { const n = daysLeft(deadline); return n < 0 ? 'overdue' : n === 0 ? 'today' : 'planned' }
export const TYPE_ICON: Record<string, string> = { Email: '✉', Call: '📞', Meeting: '👥', 'To-Do': '✔', 'Upload Document': '⬆', 'Request Signature': '✍', Exception: '⚠' }
export const typeIcon = (name?: string, icon?: string) => icon || TYPE_ICON[name ?? ''] || '🕓'
