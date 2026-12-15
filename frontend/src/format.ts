import type { Field, Row } from './api'

const MONEY = new Set(['amount_total', 'amount_untaxed', 'amount_tax', 'price_unit', 'price_subtotal', 'price_tax', 'list_price', 'standard_price', 'value'])
export const isMoney = (f: Field) => MONEY.has(f.name)

const num2 = new Intl.NumberFormat('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 })
export const fmtNum = (v: unknown) => num2.format(Number(v) || 0)
export const fmtMoney = (v: unknown) => 'Rp ' + fmtNum(v)

export function fmtDate(v: unknown) {
  if (!v || typeof v !== 'string') return ''
  const d = new Date(v.length <= 10 ? v + 'T00:00:00' : v)
  if (isNaN(+d)) return v
  const sameYear = d.getFullYear() === new Date().getFullYear()
  return d.toLocaleDateString('en-US', { month: 'short', day: 'numeric', ...(sameYear ? {} : { year: 'numeric' }) })
}

export function fmtDateTime(v: unknown) {
  if (!v || typeof v !== 'string') return ''
  const d = new Date(v.replace(' ', 'T'))
  if (isNaN(+d)) return v
  const sameYear = d.getFullYear() === new Date().getFullYear()
  return d.toLocaleString('en-US', { month: 'short', day: 'numeric', ...(sameYear ? {} : { year: 'numeric' }), hour: 'numeric', minute: '2-digit' })
}
// <input type=datetime-local> <-> "YYYY-MM-DD HH:MM:SS"
export const toLocal = (v: unknown) => (typeof v === 'string' && v ? v.replace(' ', 'T').slice(0, 16) : '')
export const fromLocal = (v: string) => (v ? v.replace('T', ' ') + ':00' : '')

export function display(f: Field, r: Row): string {
  const v = r[f.name]
  switch (f.type) {
    case 'bool': return v ? '✓' : ''
    case 'many2one': return r[f.name + '_name'] ?? ''
    case 'select': if (f.widget === 'priority3') return '★'.repeat(Number(v) || 0) + '☆'.repeat(3 - (Number(v) || 0))
      return f.options?.find((o) => o.value === v)?.label ?? (v ?? '')
    case 'float': return v == null ? '' : isMoney(f) || f.widget === 'monetary' ? fmtMoney(v) : f.widget === 'percent' ? `${fmtNum(v)} %` : fmtNum(v)
    case 'date': return fmtDate(v)
    case 'datetime': return fmtDateTime(v)
    default: return v ?? ''
  }
}

// Status badge colours, following Odoo's decoration-* conventions.
const BADGE: Record<string, string> = {
  sale: 'success', purchase: 'success', done: 'success', passed: 'success', pass: 'success',
  assigned: 'info', confirmed: 'info', sent: 'info',
  progress: 'warning', pending: 'warning', new: 'warning', none: 'muted',
  cancel: 'muted', rejected: 'danger', fail: 'danger',
  won: 'success', lost: 'danger', planned: 'success', today: 'warning', overdue: 'danger',
  karantina: 'warning', release: 'success', reject: 'danger', solved: 'success', confirmed_alert: 'info',
}
export const badge = (v: string) => BADGE[v] ?? ''
