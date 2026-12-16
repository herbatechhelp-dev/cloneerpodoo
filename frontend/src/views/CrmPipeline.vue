<script setup lang="ts">
// CRM > My Pipeline (Odoo 19 crm_kanban): stage columns with activity progress bars and revenue
// sums, draggable cards, quick create, folding, stage management, and the Forecast variant
// (grouped by expected closing month).
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, type ModelMeta, type Row } from '../api'
import { fmtDate, fmtMoney } from '../format'
import { state as session } from '../store'
import { activityBus, activityChanged, dueLabel, stateOf, typeIcon } from '../activity'
import ActivityDialog from './ActivityDialog.vue'

const route = useRoute(), router = useRouter()
const app = route.params.app as string
const forecast = route.query.group === 'forecast'
const title = forecast ? 'Forecast' : 'Pipeline'

const meta = ref<ModelMeta>(), stageMeta = ref<ModelMeta>()
const stages = ref<Row[]>([]), leads = ref<Row[]>([]), partners = ref<Row[]>([]), users = ref<Row[]>([])
const q = ref(''), msg = ref(''), panel = ref(false)

// ---- search facets (Odoo: "My Pipeline" is the default filter of the action) ----
type Facet = { key: string; label: string }
const FILTERS: Facet[] = [
  { key: 'mine', label: 'My Pipeline' }, { key: 'unassigned', label: 'Unassigned' },
  { key: 'open', label: 'Open Opportunities' }, { key: 'won', label: 'Won' }, { key: 'lost', label: 'Lost' },
  { key: 'late', label: 'Late Activities' }, { key: 'today', label: 'Today Activities' }, { key: 'future', label: 'Future Activities' },
]
// opened from a Sales Team card: the team replaces "My Pipeline", plus the clicked figure
const teamId = Number(route.query.team) || 0
const initial: Facet[] = teamId ? [{ key: 'team', label: `Sales Team: ${route.query.tn ?? teamId}` }] : route.query.all ? [] : [FILTERS[0]]
if (route.query.flt === 'open') initial.push(FILTERS[2])
if (route.query.flt === 'overdue') initial.push({ key: 'overdue', label: 'Overdue Opportunities' })
const facets = ref<Facet[]>(initial)
const groupBy = ref<'stage' | 'user' | 'month'>(forecast ? 'month' : 'stage')
const has = (k: string) => facets.value.some((f) => f.key === k)
function toggle(f: Facet) {
  const i = facets.value.findIndex((x) => x.key === f.key)
  i >= 0 ? facets.value.splice(i, 1) : facets.value.push(f)
  load()
}

async function load() {
  const filters = ['type=opportunity']
  if (has('mine')) filters.push(`user_id=${session.uid}`)
  if (has('team')) filters.push(`team_id=${teamId}`)
  if (has('overdue')) filters.push('won_status=pending')
  if (has('lost')) filters.push('active=0', 'won_status=lost')
  else if (has('won')) filters.push('won_status=won')
  else if (has('open')) filters.push('won_status=pending')
  try {
    let rows = await api.list('crm.lead', q.value, filters)
    if (has('unassigned')) rows = rows.filter((r) => !r.user_id)
    if (has('overdue')) { const today = new Date().toLocaleDateString('sv-SE'); rows = rows.filter((r) => r.date_deadline && r.date_deadline < today) }
    const acts = ['late', 'today', 'future'].filter(has).map((k) => ({ late: 'overdue', today: 'today', future: 'planned' })[k])
    if (acts.length) rows = rows.filter((r) => acts.includes(r.activity_state))
    leads.value = rows
    msg.value = ''
  } catch (e: any) { msg.value = e.message }
}
onMounted(async () => {
  meta.value = await api.meta('crm.lead')
  stageMeta.value = await api.meta('crm.stage').catch(() => undefined)
  stages.value = sortStages(await api.list('crm.stage'))
  partners.value = await api.list('res.partner').catch(() => [])
  users.value = await api.list('res.users').catch(() => [])
  await load()
})
const sortStages = (s: Row[]) => [...s].sort((a, b) => (a.sequence ?? 0) - (b.sequence ?? 0) || a.id - b.id)

// ---- columns ----
type Col = { key: string; label: string; stage?: Row; rows: Row[]; date?: string }
const monthKey = (d?: string) => (d ? d.slice(0, 7) : '')
const monthLabel = (k: string) => (k ? new Date(k + '-01T00:00:00').toLocaleDateString('en-US', { month: 'long', year: 'numeric' }) : 'None')
const cols = computed<Col[]>(() => {
  if (groupBy.value === 'stage') return stages.value.map((s) => ({ key: 's' + s.id, label: s.name, stage: s, rows: leads.value.filter((l) => l.stage_id === s.id) }))
  if (groupBy.value === 'user') {
    const keys = [...new Set(leads.value.map((l) => l.user_id ?? 0))]
    return keys.map((u) => ({ key: 'u' + u, label: users.value.find((x) => x.id === u)?.name ?? 'None', rows: leads.value.filter((l) => (l.user_id ?? 0) === u) }))
  }
  // forecast: this month and the next three are always shown, like Odoo's fill_temporal
  const now = new Date(), months = new Set<string>()
  for (let i = 0; i < 4; i++) months.add(new Date(now.getFullYear(), now.getMonth() + i, 15).toISOString().slice(0, 7))
  for (const l of leads.value) if (monthKey(l.date_deadline) >= monthKey(now.toISOString())) months.add(monthKey(l.date_deadline))
  const ks = [...months].sort()
  const out: Col[] = ks.map((k) => ({ key: 'm' + k, label: monthLabel(k), rows: leads.value.filter((l) => monthKey(l.date_deadline) === k), date: k }))
  const none = leads.value.filter((l) => !l.date_deadline)
  if (none.length) out.push({ key: 'm', label: 'None', rows: none, date: '' })
  return out
})

// progress bar: activity state per column, click a segment to filter the column (Odoo progressbar)
const barFilter = ref<Record<string, string>>({})
const SEG = [{ k: 'planned', c: 'var(--success)', t: 'Planned' }, { k: 'today', c: 'var(--warning)', t: 'Today' }, { k: 'overdue', c: 'var(--danger)', t: 'Overdue' }]
const segs = (c: Col) => SEG.map((s) => ({ ...s, n: c.rows.filter((r) => r.activity_state === s.k).length })).filter((s) => s.n)
const visible = (c: Col) => (barFilter.value[c.key] ? c.rows.filter((r) => r.activity_state === barFilter.value[c.key]) : c.rows)
const sum = (c: Col) => visible(c).reduce((a, r) => a + (Number(r.expected_revenue) || 0), 0)
const compact = new Intl.NumberFormat('en-US', { notation: 'compact', maximumFractionDigits: 1 })
function toggleSeg(c: Col, k: string) { barFilter.value[c.key] = barFilter.value[c.key] === k ? '' : k }

// folding (client-side, like Odoo's per-column fold toggle)
const folded = ref<Set<string>>(new Set(JSON.parse(localStorage.getItem('crm:fold') || '[]')))
const isFolded = (c: Col) => folded.value.has(c.key) || (!!c.stage?.fold && !folded.value.has('!' + c.key))
function toggleFold(c: Col) {
  const f = folded.value
  if (isFolded(c)) { f.delete(c.key); if (c.stage?.fold) f.add('!' + c.key) } else { f.add(c.key); f.delete('!' + c.key) }
  folded.value = new Set(f); localStorage.setItem('crm:fold', JSON.stringify([...f])); colMenu.value = ''
}

// ---- drag & drop ----
const dragId = ref<number | null>(null), over = ref('')
const canWrite = computed(() => meta.value?.access?.write !== false)
async function drop(c: Col) {
  const id = dragId.value; over.value = ''; dragId.value = null
  const l = leads.value.find((x) => x.id === id)
  if (!l || !canWrite.value) return
  const patch: Row = {}
  if (c.stage) { if (l.stage_id === c.stage.id) return; patch.stage_id = c.stage.id }
  else if (c.key.startsWith('u')) patch.user_id = Number(c.key.slice(1)) || null
  else if (c.date !== undefined) { // forecast: closing date moves to the end of that month
    if (!c.date) patch.date_deadline = null
    else { const [y, m] = c.date.split('-').map(Number); patch.date_deadline = new Date(Date.UTC(y, m, 0)).toISOString().slice(0, 10) }
  }
  Object.assign(l, patch) // optimistic
  try { await api.update('crm.lead', l.id, patch); Object.assign(l, await api.get('crm.lead', l.id)) }
  catch (e: any) { msg.value = e.message; await load() }
}

// ---- quick create ----
const quick = ref<{ col: string; partner_id: number | null; name: string; email_from: string; phone: string; expected_revenue: number | null; priority: string } | null>(null)
function openQuick(c?: Col) {
  const col = c ?? cols.value[0]
  if (!col) return
  quick.value = { col: col.key, partner_id: null, name: '', email_from: '', phone: '', expected_revenue: null, priority: '0' }
}
function pickPartner() {
  const p = partners.value.find((x) => x.id === quick.value?.partner_id)
  if (p && quick.value) { quick.value.email_from ||= p.email ?? ''; quick.value.phone ||= p.phone ?? ''; quick.value.name ||= `${p.name}'s opportunity` }
}
async function addQuick(edit = false) {
  const v = quick.value
  if (!v) return
  const c = cols.value.find((x) => x.key === v.col)
  const body: Row = { type: 'opportunity', name: v.name || 'New opportunity', partner_id: v.partner_id, email_from: v.email_from, phone: v.phone,
    expected_revenue: v.expected_revenue ?? 0, priority: v.priority, user_id: session.uid, team_id: 1 }
  if (c?.stage) body.stage_id = c.stage.id
  if (c?.key.startsWith('u')) body.user_id = Number(c.key.slice(1)) || null
  if (c?.date) { const [y, m] = c.date.split('-').map(Number); body.date_deadline = new Date(Date.UTC(y, m, 0)).toISOString().slice(0, 10) }
  try {
    const r = await api.create('crm.lead', body)
    if (edit) return openLead(r.id)
    quick.value = null; await load(); openQuick(c)
  } catch (e: any) { msg.value = e.message }
}

// ---- cards ----
function openLead(id: number) {
  sessionStorage.setItem('ids:crm.lead', JSON.stringify(cols.value.flatMap((c) => c.rows.map((r) => r.id))))
  router.push({ path: `/a/${app}/m/crm.lead/${id}`, query: { t: title } })
}
async function setPriority(l: Row, n: number) {
  if (!canWrite.value) return
  l.priority = String(Number(l.priority) === n ? 0 : n)
  await api.update('crm.lead', l.id, { priority: l.priority }).catch((e) => (msg.value = e.message))
}
// activity popover on the card clock (Odoo KanbanActivity): the record's planned activities
const actOpen = ref(0), actList = ref<Row[]>([]), actDialog = ref<{ id: number; activity: Row | null } | null>(null)
async function toggleActs(l: Row) {
  if (actOpen.value === l.id) { actOpen.value = 0; return }
  actOpen.value = l.id
  actList.value = await api.activities('crm.lead', l.id).catch(() => [])
}
async function markDone(a: Row) {
  await api.activityDone(a.id)
  actOpen.value = 0
  activityChanged()
}
watch(() => activityBus.tick, load)
const initials = (n?: string) => (n ?? '?').split(' ').map((w) => w[0]).slice(0, 2).join('').toUpperCase()
const hue = (n?: string) => [...(n ?? '')].reduce((h, c) => (h * 31 + c.charCodeAt(0)) % 360, 11)
const tagList = (t?: string) => String(t ?? '').split(',').map((x) => x.trim()).filter(Boolean)
const COLORS = ['', '#f06050', '#f4a460', '#f7cd1f', '#6cc1ed', '#814968', '#eb7e7f', '#2c8397', '#475577', '#d6145f', '#30c381', '#9365b8']

// ---- stages (sales managers) ----
const colMenu = ref(''), newStage = ref<string | null>(null)
const canStage = computed(() => groupBy.value === 'stage' && stageMeta.value?.access?.create !== false && !!stageMeta.value)
async function addStage() {
  const name = (newStage.value ?? '').trim()
  if (!name) { newStage.value = null; return }
  const seq = Math.max(0, ...stages.value.filter((s) => !s.is_won).map((s) => s.sequence ?? 0)) + 1
  try { await api.create('crm.stage', { name, sequence: seq }); stages.value = sortStages(await api.list('crm.stage')); newStage.value = null }
  catch (e: any) { msg.value = e.message }
}
async function deleteStage(c: Col) {
  colMenu.value = ''
  if (c.rows.length) { msg.value = 'Move or archive the opportunities of this stage before deleting it.'; return }
  if (!confirm(`Delete stage "${c.label}"?`)) return
  try { await api.remove('crm.stage', c.stage!.id); stages.value = stages.value.filter((s) => s.id !== c.stage!.id) } catch (e: any) { msg.value = e.message }
}
const listView = () => router.push({ path: `/a/${app}/m/crm.lead`, query: { t: title, f: has('mine') ? `user_id=${session.uid}` : 'type=opportunity' } })
</script>

<template>
  <div class="pl" @click="panel = false; colMenu = ''; actOpen = 0">
    <div class="cp">
      <button v-if="meta?.access?.create !== false" class="btn primary" @click.stop="openQuick()">New</button>
      <div class="crumbs"><span class="current big">{{ title }}</span></div>
      <div class="search" @click.stop>
        <span class="mag">🔍</span>
        <span v-for="f in facets" :key="f.key" class="facet"><b>⏷</b>{{ f.label }}<i @click="toggle(f)">✕</i></span>
        <span v-if="groupBy !== 'stage'" class="facet gb"><b>≡</b>{{ { user: 'Salesperson', month: 'Expected Closing: Month', stage: '' }[groupBy] }}<i @click="groupBy = 'stage'">✕</i></span>
        <input v-model="q" placeholder="Search..." @keyup.enter="load" />
        <button class="toggle" @click="panel = !panel">▾</button>
        <div v-if="panel" class="dropdown panel">
          <div class="pcol">
            <div class="ph"><span class="ico f">⏷</span> Filters</div>
            <a v-for="(f, i) in FILTERS" :key="f.key" :class="{ on: has(f.key), gap: i === 2 || i === 5 }" @click="toggle(f)">{{ f.label }}</a>
          </div>
          <div class="pcol">
            <div class="ph"><span class="ico g">≡</span> Group By</div>
            <a :class="{ on: groupBy === 'stage' }" @click="groupBy = 'stage'">Stage</a>
            <a :class="{ on: groupBy === 'user' }" @click="groupBy = 'user'">Salesperson</a>
            <a :class="{ on: groupBy === 'month' }" @click="groupBy = 'month'">Expected Closing</a>
          </div>
        </div>
      </div>
      <span class="sp" />
      <div class="switch"><button class="btn on" title="Kanban">▥</button><button class="btn" title="List" @click="listView">☰</button></div>
    </div>
    <div v-if="msg" class="alert">{{ msg }} <a class="link" @click="msg = ''">✕</a></div>

    <div class="board">
      <section v-for="c in cols" :key="c.key" class="col" :class="{ folded: isFolded(c), over: over === c.key }"
        @dragover.prevent="over = c.key" @dragleave="over === c.key && (over = '')" @drop.prevent="drop(c)">
        <template v-if="isFolded(c)">
          <div class="fold-v" @click="toggleFold(c)"><span>{{ c.label }}</span><b>{{ c.rows.length }}</b></div>
        </template>
        <template v-else>
          <header>
            <span class="cname" @click="toggleFold(c)" :title="'Fold ' + c.label">{{ c.label }}</span>
            <span class="cnt">{{ visible(c).length }}</span>
            <span class="sp" />
            <button v-if="c.stage && canStage" class="ic" title="Settings" @click.stop="colMenu = colMenu === c.key ? '' : c.key">⚙</button>
            <button v-if="meta?.access?.create !== false" class="ic plus" title="Quick add" @click.stop="openQuick(c)">+</button>
            <div v-if="colMenu === c.key" class="dropdown cmenu" @click.stop>
              <a @click="toggleFold(c)">Fold</a>
              <a @click="router.push({ path: `/a/${app}/m/crm.stage/${c.stage!.id}`, query: { t: 'Stages' } })">Edit</a>
              <a @click="deleteStage(c)">Delete</a>
            </div>
          </header>
          <div class="bar">
            <div class="track">
              <span v-for="s in segs(c)" :key="s.k" class="seg" :class="{ dim: barFilter[c.key] && barFilter[c.key] !== s.k }"
                :style="{ flex: s.n, background: s.c }" :title="`${s.t}: ${s.n}`" @click="toggleSeg(c, s.k)" />
              <span v-if="!segs(c).length" class="seg empty" />
            </div>
            <span class="sum" :title="fmtMoney(sum(c))">Rp {{ compact.format(sum(c)) }}</span>
          </div>

          <div v-if="quick?.col === c.key" class="card quick" @click.stop>
            <label>Organization / Contact</label>
            <select v-model="quick.partner_id" @change="pickPartner"><option :value="null" /><option v-for="p in partners" :key="p.id" :value="p.id">{{ p.name }}</option></select>
            <label>Opportunity</label><input v-model="quick.name" placeholder="e.g. Product Pricing" @keyup.enter="addQuick()" />
            <label>Email</label><input v-model="quick.email_from" placeholder="e.g. email@yourcompany.com" />
            <label>Phone</label><input v-model="quick.phone" placeholder="e.g. 0123456789" />
            <div class="qrow"><span class="rp">Rp</span><input v-model.number="quick.expected_revenue" type="number" placeholder="0.00" />
              <span class="stars3"><span v-for="n in 3" :key="n" class="st" :class="{ on: n <= Number(quick.priority) }" @click="quick.priority = String(Number(quick.priority) === n ? 0 : n)">{{ n <= Number(quick.priority) ? '★' : '☆' }}</span></span>
            </div>
            <div class="qbtn"><button class="btn primary" @click="addQuick()">Add</button><button class="btn" @click="addQuick(true)">Edit</button><button class="btn icon" title="Discard" @click="quick = null">🗑</button></div>
          </div>

          <div class="cards">
            <article v-for="l in visible(c)" :key="l.id" class="card" :class="{ dragging: dragId === l.id }" :style="{ '--cc': COLORS[l.color] || 'transparent' }"
              :draggable="canWrite" @dragstart="dragId = l.id" @dragend="dragId = null; over = ''" @click="openLead(l.id)">
              <div class="t">{{ l.name }}</div>
              <div v-if="l.expected_revenue" class="rev">{{ fmtMoney(l.expected_revenue) }}</div>
              <div v-if="l.partner_id_name || l.partner_name || l.contact_name" class="pn">{{ l.partner_id_name || l.partner_name || l.contact_name }}</div>
              <div v-if="tagList(l.tag_ids).length" class="tags"><span v-for="t in tagList(l.tag_ids)" :key="t" class="tag" :class="'c' + (t.length % 8)">{{ t }}</span></div>
              <div class="foot" @click.stop>
                <span class="stars3"><span v-for="n in 3" :key="n" class="st" :class="{ on: n <= Number(l.priority), ro: !canWrite }" @click="setPriority(l, n)">{{ n <= Number(l.priority) ? '★' : '☆' }}</span></span>
                <span class="act" :class="l.activity_state || 'none'" :title="l.activity_summary || 'Schedule an activity'" @click="toggleActs(l)">🕓</span>
                <div v-if="actOpen === l.id" class="dropdown actpop">
                  <div v-for="a in actList" :key="a.id" class="pa">
                    <div class="header">{{ typeIcon(a.activity_type_id_name) }} {{ a.activity_type_id_name || 'Activity' }}</div>
                    <div class="meta">{{ a.summary }}<br /><b :class="'s-' + stateOf(a.date_deadline)">{{ dueLabel(a.date_deadline) }}</b> · {{ a.user_id_name }}</div>
                    <div class="row2"><a @click="markDone(a)">✓ Mark Done</a><a @click="actDialog = { id: l.id, activity: a }; actOpen = 0">✎ Edit</a></div>
                  </div>
                  <div v-if="!actList.length" class="meta">No activity planned.</div>
                  <div class="sep" /><a @click="actDialog = { id: l.id, activity: null }; actOpen = 0">+ Schedule an activity</a>
                </div>
                <span class="sp" />
                <span v-if="l.date_deadline && groupBy !== 'month'" class="dl" :class="{ late: l.date_deadline < new Date().toISOString().slice(0, 10) && l.won_status === 'pending' }">{{ fmtDate(l.date_deadline) }}</span>
                <span v-if="l.user_id" class="av" :title="l.user_id_name" :style="{ background: `hsl(${hue(l.user_id_name)} 50% 40%)` }">{{ initials(l.user_id_name) }}</span>
              </div>
            </article>
            <div v-if="!visible(c).length && !quick" class="hint">Drop opportunities here</div>
          </div>
        </template>
      </section>

      <section v-if="canStage" class="col addcol">
        <div v-if="newStage === null" class="addst" @click.stop="newStage = ''">+ Stage</div>
        <div v-else class="card quick" @click.stop><input v-model="newStage" placeholder="Stage..." autofocus @keyup.enter="addStage" @keyup.esc="newStage = null" />
          <div class="qbtn"><button class="btn primary" @click="addStage">Add</button><button class="btn" @click="newStage = null">Discard</button></div></div>
      </section>
    </div>
    <ActivityDialog v-if="actDialog" model="crm.lead" :id="actDialog.id" :activity="actDialog.activity" @close="actDialog = null" />
  </div>
</template>

<style scoped>
.pl { display: flex; flex-direction: column; flex: 1; min-height: 0; }
.cp { display: flex; align-items: center; gap: 12px; padding: 8px 16px; background: var(--surface); border-bottom: 1px solid var(--border); min-height: 60px; }
.search { position: relative; flex: 0 1 520px; display: flex; align-items: center; gap: 4px; border: 1px solid var(--border); border-radius: 4px; padding: 2px 4px; background: #000; flex-wrap: wrap; }
.search input { flex: 1; min-width: 80px; border: 0; }
.mag { padding: 0 4px; opacity: .7; } .toggle { background: none; border: 0; color: var(--text); }
.facet { display: inline-flex; align-items: center; background: var(--btn2); border-radius: 3px; font-size: 13px; overflow: hidden; }
.facet b { background: var(--primary); color: #fff; padding: 1px 6px; font-weight: 400; } .facet.gb b { background: #0f7b74; }
.facet i { font-style: normal; padding: 0 6px; cursor: pointer; opacity: .7; } .facet > :nth-child(2) { padding: 0 6px; }
.panel { top: 32px; left: 0; display: flex; min-width: 420px; }
.pcol { flex: 1; padding: 4px 0; } .pcol + .pcol { border-left: 1px solid var(--border); }
.ph { padding: 4px 16px 6px; font-weight: 700; color: var(--text-strong); } .ico.f { color: #d08fc4; } .ico.g { color: #19d3c1; }
.pcol a { display: block; padding: 4px 20px; } .pcol a.on::before { content: '✓'; position: absolute; margin-left: -14px; color: var(--link); }
.pcol a.gap { margin-top: 6px; border-top: 1px solid var(--border); padding-top: 8px; }
.sp { flex: 1; }
.switch { display: flex; } .switch .btn { border-radius: 0; } .switch .btn:first-child { border-radius: 4px 0 0 4px; } .switch .btn:last-child { border-radius: 0 4px 4px 0; }
.switch .btn.on { background: var(--arrow-cur); color: #fff; border-color: var(--link); }
.alert { background: #2a0e0e; color: #ffc9c9; padding: 6px 16px; border-bottom: 1px solid #6b2323; }

.board { flex: 1; display: flex; gap: 0; overflow: auto; padding: 0 0 12px; align-items: stretch; min-height: 0; }
.col { flex: 0 0 300px; display: flex; flex-direction: column; padding: 0 8px; border-right: 1px solid #ffffff08; min-height: 100%; transition: background .12s; }
.col.over { background: #19d3c10d; box-shadow: inset 0 0 0 1px #19d3c140; }
.col.folded { flex: 0 0 44px; cursor: pointer; padding: 0; }
.fold-v { writing-mode: vertical-rl; display: flex; align-items: center; gap: 10px; padding: 14px 0; margin: 0 auto; color: var(--text); font-weight: 500; }
.fold-v b { writing-mode: horizontal-tb; font-weight: 400; font-size: 12px; background: var(--btn2); border-radius: 10px; padding: 0 6px; }
header { position: sticky; top: 0; z-index: 2; background: var(--bg); display: flex; align-items: center; gap: 6px; padding: 12px 2px 4px; }
.cname { font-size: 16px; font-weight: 500; color: var(--text-strong); cursor: pointer; } .cnt { color: var(--muted); font-size: 13px; }
.ic { background: none; border: 0; color: var(--muted); font-size: 14px; padding: 2px 6px; border-radius: 4px; opacity: 0; transition: opacity .12s; }
.col:hover .ic, .ic.plus { opacity: 1; } .ic:hover { background: var(--hover); color: var(--text); } .ic.plus { font-size: 18px; line-height: 1; }
.cmenu { right: 30px; top: 38px; min-width: 120px; }
.bar { display: flex; align-items: center; gap: 10px; padding: 2px 2px 10px; }
.track { flex: 1; display: flex; height: 6px; border-radius: 3px; overflow: hidden; background: #1d1d23; gap: 1px; }
.seg { cursor: pointer; transition: opacity .12s; } .seg.dim { opacity: .25; } .seg.empty { flex: 1; background: #1d1d23; cursor: default; }
.sum { font-size: 13px; color: var(--text-strong); font-variant-numeric: tabular-nums; white-space: nowrap; }
.cards { display: flex; flex-direction: column; gap: 8px; }
.card { position: relative; background: var(--surface2); border: 1px solid var(--border); border-left: 3px solid var(--cc, transparent); border-radius: 6px; padding: 10px 12px;
  cursor: pointer; transition: border-color .12s, transform .12s, box-shadow .12s; animation: pop .18s both; }
.card:hover { border-color: #3a3a45; box-shadow: 0 6px 20px #000a; }
.card.dragging { opacity: .45; transform: rotate(1.5deg); }
.t { font-weight: 600; color: var(--text-strong); margin-bottom: 2px; line-height: 1.3; }
.rev { font-size: 13px; } .pn { color: var(--muted); font-size: 13px; }
.card .tags { margin-top: 6px; }
.foot { position: relative; display: flex; align-items: center; gap: 8px; margin-top: 8px; }
.act { cursor: pointer; font-size: 14px; filter: grayscale(1); opacity: .5; }
.act.planned { filter: none; opacity: 1; text-shadow: 0 0 0 var(--success); color: transparent; }
.act.today { filter: none; opacity: 1; text-shadow: 0 0 0 var(--warning); color: transparent; }
.act.overdue { filter: none; opacity: 1; text-shadow: 0 0 0 var(--danger); color: transparent; }
.actpop { left: 40px; top: 20px; min-width: 250px; cursor: default; z-index: 5; }
.pa { padding: 4px 0; } .pa + .pa { border-top: 1px solid var(--border); }
.row2 { display: flex; } .row2 a { flex: 1; }
.s-overdue { color: var(--danger); } .s-today { color: var(--warning); } .s-planned { color: var(--success); }
.dl { font-size: 12px; color: var(--muted); } .dl.late { color: var(--danger); }
.av { width: 22px; height: 22px; border-radius: 50%; display: grid; place-items: center; color: #fff; font-size: 10px; font-weight: 600; }
.hint { color: var(--muted); font-size: 13px; text-align: center; padding: 18px 0; border: 1px dashed var(--border); border-radius: 6px; opacity: 0; transition: opacity .12s; }
.col.over .hint, .col:hover .hint { opacity: 1; }
.quick { cursor: default; display: flex; flex-direction: column; gap: 2px; margin-bottom: 8px; border-color: var(--primary); }
.quick label { font-size: 12px; color: var(--muted); margin-top: 6px; } .quick input, .quick select { border-bottom: 1px solid var(--border); }
.qrow { display: flex; align-items: center; gap: 6px; margin-top: 8px; } .qrow input { flex: 1; } .rp { color: var(--muted); }
.qbtn { display: flex; gap: 6px; margin-top: 10px; }
.addcol { flex-basis: 220px; padding-top: 12px; }
.addst { color: var(--muted); cursor: pointer; padding: 8px 10px; border-radius: 6px; } .addst:hover { background: var(--hover); color: var(--text); }
</style>
