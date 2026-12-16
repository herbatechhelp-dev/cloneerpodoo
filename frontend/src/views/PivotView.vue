<script setup lang="ts">
// Odoo pivot view: row/column headers expand by a chosen field (click a header), measures
// dropdown, flip axis, expand all, sort by clicking a measure header, CSV download and
// drill-down to the list.
import { computed, ref, watch } from 'vue'
import { api, type GroupRow, type ModelMeta } from '../api'
import { type Ctx, drillFilters, fmtMeasure, groupChoices, measureFields, measureLabel, measureValue, specLabel } from '../pivot'

const props = defineProps<{ meta: ModelMeta; filters: string[]; q: string; ctx: Ctx }>()
const emit = defineEmits<{ (e: 'drill', filters: string[], labels: string[]): void }>()

const rows = ref<string[]>([...props.ctx.rows]), cols = ref<string[]>([...props.ctx.cols]), measures = ref<string[]>([...props.ctx.measures])
const leaves = ref<GroupRow[]>([]), loading = ref(false), err = ref('')
const collapsed = ref<Set<string>>(new Set())
const menu = ref<{ axis: 'row' | 'col'; key: string; depth: number; x: number; y: number } | null>(null)
const measOpen = ref(false)
const sort = ref<{ col: string; m: string; dir: 1 | -1 } | null>(null)
let onlyExpand: { depth: number; key: string } | null = null

const K = (ks: unknown[]) => JSON.stringify(ks)
async function load() {
  loading.value = true; err.value = ''
  try {
    leaves.value = await api.group(props.meta.name, [...rows.value, ...cols.value], measures.value.filter((m) => m !== '__count'), props.filters, props.q)
  } catch (e: any) { err.value = e.message; leaves.value = [] }
  loading.value = false
  if (onlyExpand) { // Odoo expands only the clicked header: collapse its siblings at that depth
    const { depth, key } = onlyExpand
    const s = new Set(collapsed.value)
    for (const n of allNodes(rowTree.value)) if (n.depth === depth && n.key !== key) s.add(n.key)
    collapsed.value = s; onlyExpand = null
  }
}
watch(() => [props.filters, props.q], load, { deep: true, immediate: true })

type Node = { key: string; keys: unknown[]; label: string; labels: string[]; depth: number; children: Node[] }
function tree(n: number, offset: number): Node {
  const root: Node = { key: K([]), keys: [], label: 'Total', labels: [], depth: 0, children: [] }
  const index = new Map<string, Node>([[root.key, root]])
  for (const g of leaves.value) {
    let parent = root
    for (let d = 1; d <= n; d++) {
      const keys = g.keys.slice(offset, offset + d), k = K(keys)
      let node = index.get(k)
      if (!node) { node = { key: k, keys, label: g.labels[offset + d - 1], labels: g.labels.slice(offset, offset + d), depth: d, children: [] }; index.set(k, node); parent.children.push(node) }
      parent = node
    }
  }
  return root
}
const rowTree = computed(() => tree(rows.value.length, 0))
const colTree = computed(() => tree(cols.value.length, rows.value.length))
function allNodes(n: Node): Node[] { return [n, ...n.children.flatMap(allNodes)] }

// aggregates for every (row prefix, column prefix) pair
const agg = computed(() => {
  const m = new Map<string, { sums: Record<string, number>; count: number }>()
  const R = rows.value.length, C = cols.value.length
  for (const g of leaves.value) {
    const rk = g.keys.slice(0, R), ck = g.keys.slice(R)
    for (let i = 0; i <= R; i++) for (let j = 0; j <= C; j++) {
      const k = K(rk.slice(0, i)) + '|' + K(ck.slice(0, j))
      const e = m.get(k) ?? { sums: {}, count: 0 }
      e.count += g.count
      for (const [mm, v] of Object.entries(g.sums)) e.sums[mm] = (e.sums[mm] ?? 0) + v
      m.set(k, e)
    }
  }
  return m
})
const val = (rk: string, ck: string, m: string) => { const e = agg.value.get(rk + '|' + ck); return e ? measureValue(m, e.sums, e.count) : null }

// visible rows (depth-first, honouring collapsed headers and sorting)
const visibleRows = computed(() => {
  const out: Node[] = []
  const walk = (n: Node) => {
    out.push(n)
    if (collapsed.value.has(n.key)) return
    let kids = n.children
    if (sort.value) { const s = sort.value; kids = [...kids].sort((a, b) => ((val(a.key, s.col, s.m) ?? 0) - (val(b.key, s.col, s.m) ?? 0)) * s.dir) }
    kids.forEach(walk)
  }
  walk(rowTree.value)
  return out
})
const colLeaves = computed(() => allNodes(colTree.value).filter((n) => n.depth === cols.value.length && n.depth > 0))
const leafCount = (n: Node): number => (n.children.length ? n.children.reduce((a, c) => a + leafCount(c), 0) : 1)
const headerLevels = computed(() => Array.from({ length: cols.value.length }, (_, d) => allNodes(colTree.value).filter((n) => n.depth === d + 1)))
const M = computed(() => measures.value.length)

// header interactions
const choices = computed(() => groupChoices(props.meta).filter((c) => ![...rows.value, ...cols.value].includes(c.spec)))
function rowClick(n: Node, ev: MouseEvent) {
  const hasKids = n.depth < rows.value.length && n.children.length > 0
  if (hasKids) {
    const s = new Set(collapsed.value); s.has(n.key) ? s.delete(n.key) : s.add(n.key); collapsed.value = s
    return
  }
  openMenu('row', n.key, n.depth, ev)
}
function colClick(n: Node, ev: MouseEvent) {
  if (n.depth < cols.value.length) { cols.value = cols.value.slice(0, n.depth); load(); return } // collapse
  openMenu('col', n.key, n.depth, ev)
}
function openMenu(axis: 'row' | 'col', key: string, depth: number, ev: MouseEvent) {
  const r = (ev.currentTarget as HTMLElement).getBoundingClientRect()
  menu.value = { axis, key, depth, x: r.left, y: r.bottom }
}
function pick(spec: string) {
  const mn = menu.value!
  menu.value = null
  if (mn.axis === 'row') {
    rows.value = [...rows.value.slice(0, mn.depth), spec]
    const s = new Set(collapsed.value); s.delete(mn.key); collapsed.value = s
    onlyExpand = { depth: mn.depth, key: mn.key }
  } else cols.value = [...cols.value.slice(0, mn.depth), spec]
  load()
}
function toggleMeasure(m: string) {
  const i = measures.value.indexOf(m)
  if (i >= 0) { if (measures.value.length > 1) measures.value.splice(i, 1) } else measures.value.push(m)
  load()
}
function flip() { [rows.value, cols.value] = [cols.value, rows.value]; collapsed.value = new Set(); sort.value = null; load() }
function expandAll() { collapsed.value = new Set() }
function sortBy(col: string, m: string) {
  const s = sort.value
  sort.value = s && s.col === col && s.m === m ? { col, m, dir: s.dir === 1 ? -1 : 1 } : { col, m, dir: -1 }
}
function drill(r: Node, c: Node | null) {
  const specs = [...rows.value.slice(0, r.depth), ...cols.value.slice(0, c?.depth ?? 0)]
  const keys = [...(r.keys as any[]), ...((c?.keys as any[]) ?? [])]
  const fs = drillFilters(props.meta, specs, keys)
  if (fs) emit('drill', fs, [...r.labels, ...(c?.labels ?? [])])
}
function download() {
  const esc = (s: unknown) => `"${String(s ?? '').replaceAll('"', '""')}"`
  const head = ['', ...colLeaves.value.flatMap((c) => measures.value.map((m) => `${c.label} - ${measureLabel(props.meta, m)}`)), ...measures.value.map((m) => `Total - ${measureLabel(props.meta, m)}`)]
  const lines = visibleRows.value.map((r) => [' '.repeat(r.depth * 2) + r.label, ...colLeaves.value.flatMap((c) => measures.value.map((m) => val(r.key, c.key, m) ?? '')), ...measures.value.map((m) => val(r.key, K([]), m) ?? '')])
  const csv = [head, ...lines].map((l) => l.map(esc).join(',')).join('\n')
  const a = document.createElement('a')
  a.href = URL.createObjectURL(new Blob([csv], { type: 'text/csv' }))
  a.download = `${props.meta.name}-pivot.csv`
  a.click()
}
const sortIcon = (col: string, m: string) => (sort.value?.col === col && sort.value.m === m ? (sort.value.dir === 1 ? ' ▴' : ' ▾') : '')
defineExpose({ state: () => ({ rows: rows.value, cols: cols.value, measures: measures.value }) })
</script>

<template>
  <div class="pv" @click="menu = null; measOpen = false">
    <div class="tb">
      <div class="dd" @click.stop>
        <button class="btn primary" @click="measOpen = !measOpen">Measures ▾</button>
        <div v-if="measOpen" class="dropdown mlist">
          <a v-for="f in measureFields(meta)" :key="f.name" :class="{ on: measures.includes(f.name) }" @click="toggleMeasure(f.name)">{{ f.label }}</a>
          <div class="sep" /><a :class="{ on: measures.includes('__count') }" @click="toggleMeasure('__count')">Count</a>
        </div>
      </div>
      <button class="btn" title="Flip axis" @click="flip">⇄</button>
      <button class="btn" title="Expand all" @click="expandAll">⤢</button>
      <button class="btn" title="Download (CSV)" @click="download">⇩</button>
      <span v-if="loading" class="muted">Loading…</span>
    </div>
    <div v-if="err" class="alert">{{ err }}</div>
    <div v-else-if="!leaves.length && !loading" class="empty-state"><div class="big">▦</div><h3>No data</h3><p>No records match the current filters.</p></div>
    <div v-else class="wrap">
      <table class="pt">
        <thead>
          <tr>
            <th class="corner" :rowspan="cols.length ? cols.length + 2 : 2" />
            <th v-if="cols.length" class="ch exp" :colspan="colLeaves.length * M" @click.stop="colClick(colTree, $event)">▾ Total</th>
            <th v-else class="ch" :colspan="M" @click.stop="colClick(colTree, $event)">▸ Total</th>
            <th v-if="cols.length" class="ch tot" :colspan="M" :rowspan="cols.length + 1">Total</th>
          </tr>
          <tr v-for="(lvl, d) in headerLevels" :key="d">
            <th v-for="n in lvl" :key="n.key" class="ch" :class="{ exp: n.depth < cols.length }" :colspan="leafCount(n) * M" @click.stop="colClick(n, $event)">
              {{ n.depth < cols.length ? '▾' : '▸' }} {{ n.label }}
            </th>
          </tr>
          <tr>
            <template v-for="c in colLeaves" :key="c.key">
              <th v-for="m in measures" :key="m" class="mh" @click="sortBy(c.key, m)">{{ measureLabel(meta, m) }}{{ sortIcon(c.key, m) }}</th>
            </template>
            <th v-for="m in measures" :key="'t' + m" class="mh" @click="sortBy(K([]), m)">{{ measureLabel(meta, m) }}{{ sortIcon(K([]), m) }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="r in visibleRows" :key="r.key" :class="{ total: r.depth === 0, sub: r.depth > 0 && r.depth < rows.length }">
            <th class="rh" :style="{ paddingLeft: 10 + r.depth * 18 + 'px' }" @click.stop="rowClick(r, $event)">
              <span class="tw">{{ r.depth < rows.length && r.children.length ? (collapsed.has(r.key) ? '▸' : '▾') : '▸' }}</span>{{ r.label }}
            </th>
            <template v-for="c in colLeaves" :key="c.key">
              <td v-for="m in measures" :key="m" class="n" @click="drill(r, c)">{{ val(r.key, c.key, m) === null ? '' : fmtMeasure(meta, m, val(r.key, c.key, m)!) }}</td>
            </template>
            <td v-for="m in measures" :key="'t' + m" class="n tcol" @click="drill(r, null)">{{ fmtMeasure(meta, m, val(r.key, K([]), m) ?? 0) }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <div v-if="menu" class="dropdown gmenu" :style="{ left: menu.x + 'px', top: menu.y + 'px' }" @click.stop>
      <div class="header">Group by</div>
      <a v-for="c in choices" :key="c.spec" @click="pick(c.spec)">{{ c.label }}</a>
    </div>
    <div class="legend muted" v-if="rows.length || cols.length">Rows: {{ rows.map((s) => specLabel(meta, s)).join(' › ') || '—' }} · Columns: {{ cols.map((s) => specLabel(meta, s)).join(' › ') || '—' }}</div>
  </div>
</template>

<style scoped>
.pv { display: flex; flex-direction: column; flex: 1; min-height: 0; padding: 10px 16px; gap: 10px; }
.tb { display: flex; gap: 6px; align-items: center; } .dd { position: relative; }
.mlist { top: 34px; left: 0; min-width: 220px; } .mlist a.on::before { content: '✓'; position: absolute; margin-left: -14px; color: var(--link); }
.mlist a { padding-left: 26px !important; }
.wrap { overflow: auto; flex: 1; border: 1px solid var(--border); border-radius: 6px; }
.pt { border-collapse: separate; border-spacing: 0; min-width: 100%; font-variant-numeric: tabular-nums; }
.pt th, .pt td { border-bottom: 1px solid var(--border); border-right: 1px solid #ffffff0d; padding: 6px 10px; white-space: nowrap; }
.pt thead th { position: sticky; background: var(--surface); z-index: 1; top: 0; }
.pt thead tr:nth-child(2) th { top: 31px; } .pt thead tr:nth-child(3) th { top: 62px; } .pt thead tr:nth-child(4) th { top: 93px; }
.corner { left: 0; z-index: 3 !important; min-width: 220px; }
.ch { cursor: pointer; text-align: left; font-weight: 600; color: var(--text-strong); } .ch:hover, .rh:hover { background: var(--hover) !important; }
.ch.exp { color: var(--link); } .ch.tot { cursor: default; vertical-align: bottom; }
.mh { cursor: pointer; text-align: right; font-weight: 500; color: var(--muted); font-size: 13px; } .mh:hover { color: var(--text); }
.rh { position: sticky; left: 0; background: var(--bg); text-align: left; font-weight: 500; cursor: pointer; z-index: 1; }
.tw { display: inline-block; width: 14px; color: var(--muted); }
.n { text-align: right; cursor: pointer; } .n:hover { background: var(--hover); }
tr.total th, tr.total td { font-weight: 700; color: var(--text-strong); background: var(--surface2); }
tr.sub th, tr.sub td { font-weight: 600; }
.tcol { background: #ffffff05; font-weight: 600; }
.gmenu { position: fixed; min-width: 220px; max-height: 50vh; overflow: auto; z-index: 60; }
.legend { font-size: 12px; } .muted { color: var(--muted); }
.alert { background: #2a0e0e; color: #ffc9c9; padding: 6px 12px; border-radius: 4px; }
</style>
