// Shared helpers for the pivot and graph views (Odoo read_group based views).
import type { Field, ModelMeta } from './api'
import { isMoney } from './format'

export type Ctx = { rows: string[]; cols: string[]; measures: string[]; chart: 'bar' | 'line' | 'pie' }
export function parseCtx(s: string | undefined | null, meta: ModelMeta): Ctx {
  const p = new URLSearchParams(s ?? '')
  const list = (k: string) => (p.get(k) ?? '').split(',').filter(Boolean)
  const measures = list('measures').filter((m) => m === '__count' || measureFields(meta).some((f) => f.name === m))
  return { rows: list('rows'), cols: list('cols'), measures: measures.length ? measures : ['__count'], chart: (p.get('chart') as Ctx['chart']) || 'bar' }
}

// stored numeric fields are measures; stored select/many2one/bool/date fields can be grouped
export const measureFields = (meta: ModelMeta) => meta.fields.filter((f) => (f.type === 'float' || f.type === 'int') && !f.computed && !/(^|_)(id|sequence|color)$/.test(f.name))
export type GbChoice = { spec: string; label: string }
export function groupChoices(meta: ModelMeta): GbChoice[] {
  const out: GbChoice[] = []
  for (const f of meta.fields) {
    if (f.computed) continue
    if (f.type === 'select' || f.type === 'many2one' || f.type === 'bool') out.push({ spec: f.name, label: f.label })
    if (f.type === 'date' || f.type === 'datetime')
      for (const iv of ['year', 'quarter', 'month', 'week', 'day']) out.push({ spec: `${f.name}:${iv}`, label: `${f.label}: ${iv[0].toUpperCase()}${iv.slice(1)}` })
  }
  return out
}
export function specLabel(meta: ModelMeta, spec: string) {
  const [n, iv] = spec.split(':')
  const f = meta.fields.find((x) => x.name === n)
  return (f?.label ?? n) + (iv ? `: ${iv[0].toUpperCase()}${iv.slice(1)}` : '')
}
export const measureLabel = (meta: ModelMeta, m: string) => (m === '__count' ? 'Count' : meta.fields.find((f) => f.name === m)?.label ?? m)

// averaged measures (Odoo group_operator="avg"): rates and unit prices
const AVG = /probability|price_unit|percent|rate$/
export const isAvg = (m: string) => AVG.test(m)
export function measureValue(m: string, sums: Record<string, number>, count: number) {
  if (m === '__count') return count
  const v = sums[m] ?? 0
  return isAvg(m) ? (count ? v / count : 0) : v
}
const n0 = new Intl.NumberFormat('en-US', { maximumFractionDigits: 0 })
const n2 = new Intl.NumberFormat('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 })
export function fmtMeasure(meta: ModelMeta, m: string, v: number) {
  if (m === '__count') return n0.format(v)
  const f = meta.fields.find((x) => x.name === m) as Field | undefined
  if (f && (isMoney(f) || f.widget === 'monetary')) return 'Rp ' + n2.format(v)
  return n2.format(v)
}
const compact = new Intl.NumberFormat('en-US', { notation: 'compact', maximumFractionDigits: 1 })
export const fmtCompact = (v: number) => compact.format(v)

// drill-down: group keys that a list filter can express (f_<field>=<value>)
export function drillFilters(meta: ModelMeta, specs: string[], keys: (string | number | null)[]) {
  const out: string[] = []
  for (let i = 0; i < specs.length; i++) {
    const [n, iv] = specs[i].split(':')
    if (iv || keys[i] === null || keys[i] === '') return null
    const f = meta.fields.find((x) => x.name === n)
    out.push(`${n}=${f?.type === 'bool' ? (keys[i] ? 1 : 0) : keys[i]}`)
  }
  return out
}

// categorical palette, dark mode (validated against the black surface, fixed order)
export const SERIES = ['#338ced', '#e76624', '#00a888', '#d28e05', '#e24d8b', '#0aac23', '#9887ef', '#eb6263']
