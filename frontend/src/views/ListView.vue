<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, type Field, type ModelMeta, type Row } from '../api'
import { badge, display, isMoney } from '../format'
import { parseCtx } from '../pivot'
import PivotView from './PivotView.vue'
import GraphView from './GraphView.vue'
import CalendarView from './CalendarView.vue'

const route = useRoute(), router = useRouter()
const model = route.params.model as string
const title = (route.query.t as string) || ''
const PAGE = 80

const meta = ref<ModelMeta>(), rows = ref<Row[]>([])
const q = ref(''), panel = ref(false), gear = ref(false)
type ViewType = 'list' | 'kanban' | 'pivot' | 'graph' | 'calendar'
const view = ref<ViewType>((route.query.view as ViewType) || (sessionStorage.getItem('view:' + model) as ViewType) || 'list')
const searched = ref('') // the search text actually applied (pivot/graph follow it)
const offset = ref(0)
const selected = ref<Set<number>>(new Set())
const groupBy = ref('')
const msg = ref('')

type Facet = { label: string; filter: string }
const facets = ref<Facet[]>([])

function filterLabel(f: string) {
  const [k0, v] = f.split('=')
  const neg = k0.endsWith('!'), k = neg ? k0.slice(0, -1) : k0
  const fld = meta.value?.fields.find((x) => x.name === k)
  if (!fld) return f
  if (neg) return v ? `${fld.label} is not ${v}` : `${fld.label} is set`
  if (fld.type === 'many2one') return title || v
  const vals = v.split(',').map((x) => fld.options?.find((o) => o.value === x)?.label ?? x)
  return vals.join(' or ')
}
const facetFilters = computed(() => facets.value.map((f) => f.filter))
const ctx = computed(() => meta.value ? parseCtx(route.query.ctx as string, meta.value) : null)
async function load() {
  searched.value = q.value
  rows.value = await api.list(model, q.value, facets.value.map((f) => f.filter))
  offset.value = 0
  selected.value = new Set()
  sessionStorage.setItem('ids:' + model, JSON.stringify(rows.value.map((r) => r.id)))
}
onMounted(async () => {
  meta.value = await api.meta(model)
  if (view.value === 'calendar' && !meta.value.calendar) view.value = 'list'
  // f may repeat (drill-down from pivot/graph); fl carries the group labels for the facets
  const fs = ([] as string[]).concat((route.query.f as any) ?? []), fl = ([] as string[]).concat((route.query.fl as any) ?? [])
  facets.value = fs.map((f, i) => {
    const fld = meta.value?.fields.find((x) => x.name === f.split('=')[0])
    return { filter: f, label: fl[i] ? (fld ? `${fld.label}: ${fl[i]}` : fl[i]) : filterLabel(f) }
  })
  await load()
})

const cols = computed(() => meta.value?.fields.filter((f) => f.inList) ?? [])
const page = computed(() => rows.value.slice(offset.value, offset.value + PAGE))
const pagerText = computed(() => rows.value.length ? `${offset.value + 1}-${Math.min(offset.value + PAGE, rows.value.length)} / ${rows.value.length}` : '0 / 0')
const isState = (f: Field) => f.name === meta.value?.stateField || f.widget === 'badge'
const isStar = (f: Field) => f.widget === 'priority'
// editable list (e.g. Physical Inventory): inline fields, per-row and whole-list buttons
const inline = (f: Field) => !!meta.value?.inlineEdit?.includes(f.name) && meta.value?.access?.write !== false
const rowBtns = (r: Row) => (meta.value?.rowButtons ?? []).filter((b) => b.states.includes(meta.value?.stateField ? r[meta.value.stateField] : '') && (!b.if || String(r[b.if.split('=')[0]]) === b.if.split('=')[1]))
async function saveInline(r: Row, f: Field, v: string) {
  try { await api.update(model, r.id, { [f.name]: v === '' ? null : Number(v) }); await reload() } catch (e: any) { msg.value = e.message }
}
async function rowAction(r: Row, name: string) {
  try { await api.action(model, r.id, name); msg.value = ''; await reload() } catch (e: any) { msg.value = e.message }
}
async function listAction(name: string) {
  try { await api.collectionAction(model, name); msg.value = ''; await reload() } catch (e: any) { msg.value = e.message }
}
// reload keeping the current page
async function reload() { const o = offset.value; await load(); offset.value = o }
const stateField = computed(() => meta.value?.fields.find((f) => f.name === meta.value?.stateField))
const muted = (r: Row) => ['cancel', 'rejected'].includes(r[meta.value?.stateField ?? ''])

// Filters panel: one toggle per state value + one per select field option
const filterChoices = computed(() => {
  const out: { group: string; items: Facet[] }[] = []
  for (const f of meta.value?.fields ?? []) {
    if (f.type !== 'select' || f.computed) continue
    out.push({ group: f.label, items: (f.options ?? []).map((o) => ({ label: o.label, filter: `${f.name}=${o.value}` })) })
  }
  return out
})
const groupChoices = computed(() => meta.value?.fields.filter((f) => (f.type === 'select' || f.type === 'many2one') && f.inList) ?? [])
function toggleFilter(fc: Facet) {
  const i = facets.value.findIndex((x) => x.filter === fc.filter)
  if (i >= 0) facets.value.splice(i, 1)
  else {
    // same field: merge values into one facet (Odoo ORs filters of the same group)
    const k = fc.filter.split('=')[0]
    const same = facets.value.find((x) => x.filter.startsWith(k + '='))
    if (same) { same.filter += ',' + fc.filter.split('=')[1]; same.label = filterLabel(same.filter) }
    else facets.value.push({ ...fc })
  }
  load()
}
const active = (fc: Facet) => facets.value.some((x) => { const [k, v] = x.filter.split('='); const [k2, v2] = fc.filter.split('='); return k === k2 && v.split(',').includes(v2) })
function removeFacet(i: number) { facets.value.splice(i, 1); load() }

const groups = computed(() => {
  if (!groupBy.value) return null
  const f = meta.value!.fields.find((x) => x.name === groupBy.value)!
  const m = new Map<string, Row[]>()
  for (const r of rows.value) { const k = display(f, r) || 'None'; m.set(k, [...(m.get(k) ?? []), r]) }
  return [...m.entries()]
})
const folded = ref<Set<string>>(new Set())
function fold(k: string) { const s = new Set(folded.value); s.has(k) ? s.delete(k) : s.add(k); folded.value = s }

// Kanban columns: grouped by status when the model has one
const kanbanCols = computed(() => {
  const sf = stateField.value
  if (!sf) return [{ key: '', label: '', rows: rows.value }]
  return (sf.options ?? []).map((o) => ({ key: o.value, label: o.label, rows: rows.value.filter((r) => r[sf.name] === o.value) }))
})
const m2oFirst = computed(() => meta.value?.fields.find((f) => f.type === 'many2one' && f.inList))
const moneyField = computed(() => meta.value?.fields.find((f) => isMoney(f) && f.inList) ?? meta.value?.fields.find((f) => f.type === 'float' && f.inList))
const dateField = computed(() => meta.value?.fields.find((f) => f.type === 'date' && f.inList))

function setView(v: ViewType) { view.value = v; sessionStorage.setItem('view:' + model, v) }
// drill-down from a pivot cell / graph mark: the list of those records
function drill(fs: string[], labels: string[]) {
  const base = facets.value.map((f) => f.filter)
  router.push({ path: route.path, query: { t: title || meta.value?.label, view: 'list', f: [...base, ...fs], fl: [...base.map(() => ''), ...labels] } })
}
function open(id: number | string) {
  const fs = facets.value.map((f) => f.filter).filter((f) => !f.split('=')[1].includes(','))
  const d = id === 'new' && fs.length ? { d: fs[0] } : {}
  router.push({ path: `/a/${route.params.app}/m/${model}/${id}`, query: { ...d, t: title || meta.value?.label } })
}
function toggleAll(e: Event) { selected.value = (e.target as HTMLInputElement).checked ? new Set(page.value.map((r) => r.id)) : new Set() }
function toggle(id: number) { const s = new Set(selected.value); s.has(id) ? s.delete(id) : s.add(id); selected.value = s }
async function deleteSelected() {
  if (!confirm(`Are you sure you want to delete ${selected.value.size} record(s)?`)) return
  const errs: string[] = []
  for (const id of selected.value) { try { await api.remove(model, id) } catch (e: any) { errs.push(e.message) } }
  msg.value = errs.length ? `${errs.length} record(s) could not be deleted: ${errs[0]}` : ''
  await load()
}
function exportCsv() {
  gear.value = false
  const src = selected.value.size ? rows.value.filter((r) => selected.value.has(r.id)) : rows.value
  const esc = (s: string) => `"${String(s).replaceAll('"', '""')}"`
  const csv = [cols.value.map((c) => esc(c.label)).join(','), ...src.map((r) => cols.value.map((c) => esc(display(c, r))).join(','))].join('\n')
  const a = document.createElement('a')
  a.href = URL.createObjectURL(new Blob([csv], { type: 'text/csv' }))
  a.download = `${model}.csv`
  a.click()
}
</script>
<template>
  <div v-if="meta" class="lv" @click="panel = false; gear = false">
    <div class="cp">
      <button v-if="!meta.readonly && meta.access?.create !== false" class="btn primary" @click="open('new')">New</button>
      <button v-for="b in meta.listButtons ?? []" :key="b.name" class="btn" :class="{ primary: b.primary }" @click="listAction(b.name)">{{ b.label }}</button>
      <div class="crumbs"><span class="current big">{{ title || meta.label }}
        <span class="gear" @click.stop="gear = !gear">⚙</span>
        <div v-if="gear" class="dropdown" style="top:100px" @click.stop><a @click="exportCsv">⇩ Export</a></div>
      </span></div>
      <div class="search" @click.stop>
        <span class="mag">🔍</span>
        <span v-for="(fc, i) in facets" :key="fc.filter" class="facet"><b>⏷</b>{{ fc.label }}<i @click="removeFacet(i)">✕</i></span>
        <span v-if="groupBy" class="facet gb"><b>≡</b>{{ meta.fields.find((f) => f.name === groupBy)?.label }}<i @click="groupBy = ''">✕</i></span>
        <input v-model="q" placeholder="Search..." @keyup.enter="load" />
        <button class="toggle" @click="panel = !panel">▾</button>
        <div v-if="panel" class="dropdown panel">
          <div class="pcol">
            <div class="ph"><span class="ico f">⏷</span> Filters</div>
            <template v-for="g in filterChoices" :key="g.group">
              <a v-for="it in g.items" :key="it.filter" :class="{ on: active(it) }" @click="toggleFilter(it)">{{ it.label }}</a>
              <div class="sep" />
            </template>
          </div>
          <div class="pcol">
            <div class="ph"><span class="ico g">≡</span> Group By</div>
            <a v-for="f in groupChoices" :key="f.name" :class="{ on: groupBy === f.name }" @click="groupBy = groupBy === f.name ? '' : f.name; panel = false">{{ f.label }}</a>
          </div>
        </div>
      </div>
      <template v-if="selected.size">
        <span class="sel">{{ selected.size }} selected</span>
        <button v-if="!meta.readonly && meta.access?.unlink !== false" class="btn" @click="deleteSelected">🗑 Delete</button>
      </template>
      <span class="sp" />
      <div class="pager" v-if="view === 'list' && !groups">
        <span>{{ pagerText }}</span>
        <button class="btn" :disabled="offset === 0" @click="offset = Math.max(0, offset - PAGE)">‹</button>
        <button class="btn" :disabled="offset + PAGE >= rows.length" @click="offset += PAGE">›</button>
      </div>
      <div class="switch">
        <button class="btn" :class="{ on: view === 'list' }" title="List" @click="setView('list')">☰</button>
        <button class="btn" :class="{ on: view === 'kanban' }" title="Kanban" @click="setView('kanban')">▥</button>
        <button class="btn" :class="{ on: view === 'pivot' }" title="Pivot" @click="setView('pivot')">▦</button>
        <button class="btn" :class="{ on: view === 'graph' }" title="Graph" @click="setView('graph')">📊</button>
        <button v-if="meta.calendar" class="btn" :class="{ on: view === 'calendar' }" title="Calendar" @click="setView('calendar')">📅</button>
      </div>
    </div>
    <div v-if="msg" class="alert">{{ msg }}</div>

    <PivotView v-if="view === 'pivot' && ctx" :meta="meta" :filters="facetFilters" :q="searched" :ctx="ctx" @drill="drill" />
    <GraphView v-else-if="view === 'graph' && ctx" :meta="meta" :filters="facetFilters" :q="searched" :ctx="ctx" @drill="drill" />
    <CalendarView v-else-if="view === 'calendar' && meta.calendar" :meta="meta" :filters="facetFilters" :q="searched" />
    <div v-else-if="view === 'list'" class="scroll">
      <table class="list">
        <thead><tr>
          <th class="cb"><input type="checkbox" @change="toggleAll" :checked="selected.size > 0 && selected.size === page.length" /></th>
          <th v-for="f in cols" :key="f.name" :class="{ n: f.type === 'float', st: isStar(f) }">{{ isStar(f) ? '' : f.label }}</th>
          <th v-if="meta.rowButtons?.length" />
        </tr></thead>
        <tbody v-if="!groups">
          <tr v-for="r in page" :key="r.id" :class="{ muted: muted(r) }" @click="open(r.id)">
            <td class="cb" @click.stop><input type="checkbox" :checked="selected.has(r.id)" @change="toggle(r.id)" /></td>
            <td v-for="f in cols" :key="f.name" :class="{ n: f.type === 'float', b: f.name === meta.nameField }">
              <span v-if="isStar(f)" class="star" :class="{ on: Number(r[f.name]) > 0 }">{{ Number(r[f.name]) > 0 ? '★' : '☆' }}</span>
              <span v-else-if="isState(f)" class="badge" :class="badge(r[f.name])">{{ display(f, r) }}</span>
              <input v-else-if="inline(f)" class="inl" type="number" step="any" :value="r[f.name] ?? ''" :placeholder="display(meta.fields.find((x) => x.name === 'quantity') ?? f, r)" @click.stop @change="saveInline(r, f, ($event.target as HTMLInputElement).value)" />
              <template v-else>{{ display(f, r) }}</template>
            </td>
            <td v-if="meta.rowButtons?.length" class="rb" @click.stop><button v-for="b in rowBtns(r)" :key="b.name" class="btn" :class="{ primary: b.primary }" @click="rowAction(r, b.name)">{{ b.label }}</button></td>
          </tr>
          <tr v-if="!rows.length"><td :colspan="cols.length + 1" class="empty">No record found. Let's create one!</td></tr>
        </tbody>
        <tbody v-else v-for="[k, rs] in groups" :key="k">
          <tr class="grp" @click="fold(k)"><td :colspan="cols.length + 1">{{ folded.has(k) ? '▸' : '▾' }} {{ k }} ({{ rs.length }})</td></tr>
          <template v-if="!folded.has(k)">
            <tr v-for="r in rs" :key="r.id" :class="{ muted: muted(r) }" @click="open(r.id)">
              <td class="cb" @click.stop><input type="checkbox" :checked="selected.has(r.id)" @change="toggle(r.id)" /></td>
              <td v-for="f in cols" :key="f.name" :class="{ n: f.type === 'float', b: f.name === meta.nameField }">
                <span v-if="isStar(f)" class="star" :class="{ on: Number(r[f.name]) > 0 }">{{ Number(r[f.name]) > 0 ? '★' : '☆' }}</span>
              <span v-else-if="isState(f)" class="badge" :class="badge(r[f.name])">{{ display(f, r) }}</span>
                <template v-else>{{ display(f, r) }}</template>
              </td>
            </tr>
          </template>
        </tbody>
      </table>
    </div>

    <div v-else class="kanban">
      <div v-for="c in kanbanCols" :key="c.key" class="kcol" :class="{ single: !c.key }">
        <div v-if="c.key" class="khead"><b>{{ c.label }}</b><span>{{ c.rows.length }}</span></div>
        <div v-for="r in c.rows" :key="r.id" class="card" @click="open(r.id)">
          <div class="ktitle">{{ r[meta.nameField] }}</div>
          <div v-if="m2oFirst" class="ksub">{{ display(m2oFirst, r) }}</div>
          <div class="kfoot">
            <span class="kdate">{{ dateField ? display(dateField, r) : '' }}</span>
            <b v-if="moneyField">{{ display(moneyField, r) }}</b>
          </div>
          <span v-if="stateField && !c.key" class="badge" :class="badge(r[stateField.name])">{{ display(stateField, r) }}</span>
        </div>
      </div>
    </div>
  </div>
</template>
<style scoped>
.lv { display: flex; flex-direction: column; flex: 1; min-height: 0; }
.gear { font-size: 13px; cursor: pointer; opacity: .8; position: relative; }
.search { position: relative; flex: 0 1 460px; margin-left: auto; display: flex; align-items: center; gap: 4px; border: 1px solid var(--border); border-radius: 4px; padding: 2px 0 2px 8px; background: var(--surface); }
.search:focus-within { border-color: var(--link); }
.mag { font-size: 12px; opacity: .8; }
.search input { border: 0; min-width: 80px; flex: 1; }
.facet { display: inline-flex; align-items: center; gap: 6px; background: var(--btn2); border-radius: 3px; font-size: 13px; padding: 0 6px 0 0; white-space: nowrap; }
.facet b { background: var(--primary); color: #fff; padding: 1px 6px; border-radius: 3px 0 0 3px; font-weight: 400; }
.facet.gb b { background: #0f7b74; }
.facet i { font-style: normal; cursor: pointer; opacity: .7; }
.toggle { border: 0; border-left: 1px solid var(--border); background: transparent; color: var(--text); padding: 3px 10px; }
.panel { top: 34px; right: 0; display: flex; min-width: 440px; padding: 10px 0; }
.pcol { flex: 1; border-right: 1px solid var(--border); } .pcol:last-child { border: 0; }
.ph { padding: 0 20px 6px; font-weight: 700; } .ico.f { color: var(--tab); } .ico.g { color: var(--link); }
.panel a.on::before { content: '✓ '; color: var(--link); }
.sel { color: var(--link); }
.sp { flex: 0; }
.switch { display: flex; } .switch .btn { border-radius: 0; background: var(--btn2); } .switch .btn:first-child { border-radius: 4px 0 0 4px; } .switch .btn:last-child { border-radius: 0 4px 4px 0; }
.switch .btn.on { background: var(--arrow-cur); color: #fff; border-color: var(--link); }
.alert { background: #2a0e0e; color: #ffc9c9; border-bottom: 1px solid #6b2323; padding: 6px 16px; }
.scroll { overflow: auto; flex: 1; }
table.list { width: 100%; border-collapse: collapse; }
.list th { text-align: left; font-weight: 500; color: var(--text-strong); padding: 10px 8px; border-bottom: 1px solid var(--border); position: sticky; top: 0; background: var(--surface); white-space: nowrap; }
.list td { padding: 9px 8px; border-bottom: 1px solid var(--border); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; max-width: 340px; }
.list .cb { width: 36px; padding-left: 16px; } .list .cb input { width: auto; accent-color: var(--primary); }
.list .n { text-align: right; } .list .b { font-weight: 700; }
.list tbody tr { cursor: pointer; } .list tbody tr:hover { background: var(--hover); }
.list tr.muted td { color: var(--muted); }
.list tr.grp td { background: var(--surface); font-weight: 700; }
.star { color: var(--muted); font-size: 16px; } .star.on { color: #f3cc00; } th.st { width: 30px; }
.inl { width: 110px; text-align: right; border: 1px solid var(--border); border-radius: 3px; padding: 2px 6px; }
.rb { white-space: nowrap; } .rb .btn { margin-left: 4px; padding: 2px 8px; }
.empty { text-align: center; color: var(--muted); padding: 40px !important; }
.kanban { display: flex; gap: 12px; padding: 12px 16px; overflow: auto; flex: 1; align-items: flex-start; }
.kcol { flex: 0 0 300px; display: flex; flex-direction: column; gap: 8px; }
.kcol.single { flex: 1; flex-direction: row; flex-wrap: wrap; }
.kcol.single .card { width: 300px; }
.khead { display: flex; justify-content: space-between; padding: 4px 2px; font-size: 15px; } .khead span { color: var(--muted); }
.card { position: relative; background: var(--surface); border: 1px solid var(--border); border-radius: 4px; padding: 10px 12px; cursor: pointer; }
.card:hover { border-color: var(--link); }
.ktitle { font-weight: 700; color: var(--text-strong); } .ksub { color: var(--text); }
.kfoot { display: flex; justify-content: space-between; margin-top: 6px; color: var(--muted); }
.kfoot b { color: var(--text); }
.card .badge { position: absolute; top: 10px; right: 10px; }
</style>
