<script setup lang="ts">
// CRM > Sales > Teams / Sales > Orders > Sales Teams (Odoo crm.team kanban dashboard): one card per
// team with the Pipeline button, open / overdue opportunities, unassigned leads, quotations, orders
// to invoice, the monthly invoicing target bar and the "Pipeline: New Opportunities" weekly graph.
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, type ModelMeta, type TeamCard } from '../api'
import { fmtMoney } from '../format'

const route = useRoute(), router = useRouter()
const app = route.params.app as string
const teams = ref<TeamCard[]>([]), meta = ref<ModelMeta>(), msg = ref(''), q = ref('')
const menuFor = ref(0), editTarget = ref(0), targetVal = ref(0)
const tip = ref<{ team: number; i: number } | null>(null)

async function load() {
  try { teams.value = await api.teamDashboard(); msg.value = '' } catch (e: any) { msg.value = e.message }
}
onMounted(async () => { meta.value = await api.meta('crm.team'); await load() })
const shown = computed(() => teams.value.filter((t) => !q.value || t.name.toLowerCase().includes(q.value.toLowerCase())))
const canWrite = computed(() => meta.value?.access?.write !== false)
const canCreate = computed(() => meta.value?.access?.create !== false)

const COLORS = ['', '#f06050', '#f4a460', '#f7cd1f', '#6cc1ed', '#814968', '#eb7e7f', '#2c8397', '#475577', '#d6145f', '#30c381', '#9365b8']
const initials = (n?: string) => (n ?? '?').split(' ').map((w) => w[0]).slice(0, 2).join('').toUpperCase()
const hue = (n?: string) => [...(n ?? '')].reduce((h, c) => (h * 31 + c.charCodeAt(0)) % 360, 11)
const compact = new Intl.NumberFormat('en-US', { notation: 'compact', maximumFractionDigits: 1 })
const money = (v?: number) => 'Rp ' + compact.format(v ?? 0)
const pct = (t: TeamCard) => t.invoiced_target ? Math.round(((t.invoiced ?? 0) / t.invoiced_target) * 100) : 0
const month = new Date().toLocaleDateString('en-US', { month: 'long' })

// ---- navigation (each figure opens the matching records, like Odoo's dashboard links) ----
const teamFacet = (t: TeamCard) => ({ f: [`team_id=${t.id}`], fl: [t.name] })
function list(model: string, title: string, t: TeamCard, filters: string[] = [], extra: Record<string, string> = {}) {
  const tf = teamFacet(t)
  router.push({ path: `/a/${app}/m/${model}`, query: { t: title, f: [...tf.f, ...filters], fl: [...tf.fl, ...filters.map(() => '')], ...extra } })
}
const pipeline = (t: TeamCard, flt = '') => router.push({ path: `/a/${app}/v/crm-pipeline`, query: { team: t.id, tn: t.name, ...(flt ? { flt } : {}) } })
const quotations = (t: TeamCard) => list('sale.order', 'Quotations', t, ['state=draft,sent'])
const orders = (t: TeamCard) => list('sale.order', 'Sales Orders', t, ['state=sale'])
const toInvoice = (t: TeamCard) => list('sale.order', 'Orders to Invoice', t, ['invoice_status=to invoice'])
const invoices = (t: TeamCard) => list('account.move', 'Invoices', t, ['move_type=out_invoice'])
const leads = (t: TeamCard) => list('crm.lead', 'Leads', t, ['type=lead'])
const edit = (t: TeamCard) => router.push({ path: `/a/${app}/m/crm.team/${t.id}`, query: { t: 'Sales Teams' } })
const graphOpen = (t: TeamCard) => list('crm.lead', 'Pipeline', t, ['type=opportunity'])

async function patch(t: TeamCard, v: Partial<TeamCard>) {
  Object.assign(t, v)
  try { await api.update('crm.team', t.id, v as any) } catch (e: any) { msg.value = e.message; await load() }
}
function startTarget(t: TeamCard) { if (!canWrite.value) return; editTarget.value = t.id; targetVal.value = t.invoiced_target || 0 }
async function saveTarget(t: TeamCard) { editTarget.value = 0; await patch(t, { invoiced_target: Number(targetVal.value) || 0 }) }

// ---- weekly graph geometry (thin bars, 4px rounded tops anchored on the baseline) ----
const GW = 300, GH = 96, BASE = 78
function bars(t: TeamCard) {
  const g = t.graph ?? []
  const sample = g.every((b) => !b.value)
  const vals = sample ? [3, 5, 2, 6, 4] : g.map((b) => b.value)
  const max = Math.max(1, ...vals), slot = GW / Math.max(1, g.length), w = Math.min(22, slot - 26)
  return { sample, items: g.map((b, i) => { const h = Math.max(vals[i] ? 3 : 0, (vals[i] / max) * (BASE - 14)); return { ...b, x: i * slot + (slot - w) / 2, w, h, y: BASE - h, cx: i * slot + slot / 2 } }) }
}
const barPath = (x: number, y: number, w: number, h: number) => {
  if (h <= 0) return ''
  const r = Math.min(4, h, w / 2)
  return `M${x},${BASE}V${y + r}Q${x},${y} ${x + r},${y}H${x + w - r}Q${x + w},${y} ${x + w},${y + r}V${BASE}Z`
}
</script>

<template>
  <div class="st" @click="menuFor = 0">
    <div class="cp">
      <button v-if="canCreate" class="btn primary" @click="router.push({ path: `/a/${app}/m/crm.team/new`, query: { t: 'Sales Teams' } })">New</button>
      <div class="crumbs"><span class="current big">Sales Teams</span></div>
      <div class="search"><span class="mag">🔍</span><input v-model="q" placeholder="Search..." /></div>
      <span class="sp" />
      <div class="switch"><button class="btn on" title="Kanban">▥</button>
        <button class="btn" title="List" @click="router.push({ path: `/a/${app}/m/crm.team`, query: { t: 'Sales Teams', view: 'list' } })">☰</button></div>
    </div>
    <div v-if="msg" class="alert">{{ msg }} <a class="link" @click="msg = ''">✕</a></div>

    <div class="grid">
      <article v-for="t in shown" :key="t.id" class="card" :style="{ '--cc': COLORS[t.color] || 'transparent' }">
        <header>
          <div class="nm">
            <a class="t" @click="pipeline(t)">{{ t.name }}</a>
            <div v-if="t.alias" class="alias">✉ {{ t.alias }}@</div>
          </div>
          <div class="members">
            <span v-for="m in t.members.slice(0, 4)" :key="m" class="av" :title="m" :style="{ background: `hsl(${hue(m)} 45% 38%)` }">{{ initials(m) }}</span>
            <span v-if="t.members.length > 4" class="av more">+{{ t.members.length - 4 }}</span>
          </div>
          <button class="dots" title="Options" @click.stop="menuFor = menuFor === t.id ? 0 : t.id">⋮</button>
          <div v-if="menuFor === t.id" class="dropdown tmenu" @click.stop>
            <div class="cols">
              <div><div class="header">View</div>
                <a v-if="t.use_opportunities" @click="pipeline(t)">Pipeline</a><a v-if="t.use_leads" @click="leads(t)">Leads</a>
                <a @click="quotations(t)">Quotations</a><a @click="orders(t)">Sales Orders</a><a @click="toInvoice(t)">To Invoice</a></div>
              <div><div class="header">Reporting</div>
                <a @click="list('crm.lead', 'Pipeline Analysis', t, ['type=opportunity'], { view: 'graph', ctx: 'rows=stage_id&measures=__count&chart=bar' })">Pipeline</a>
                <a @click="list('sale.order', 'Sales Analysis', t, ['state=sale'], { view: 'graph', ctx: 'rows=date_order:month&measures=amount_untaxed&chart=bar' })">Sales</a>
                <a @click="invoices(t)">Invoices</a></div>
            </div>
            <template v-if="canWrite"><div class="sep" />
              <div class="colors"><span v-for="(c, i) in COLORS" :key="i" class="sw" :class="{ on: t.color === i }" :style="{ background: c || 'transparent' }" @click="patch(t, { color: i }); menuFor = 0" /></div>
              <a @click="edit(t)">Configuration</a></template>
          </div>
        </header>

        <div class="body">
          <div class="main">
            <button v-if="t.use_opportunities" class="btn primary" @click="pipeline(t)">Pipeline</button>
            <button v-else class="btn primary" @click="quotations(t)">Quotations</button>
          </div>
          <div class="stats">
            <a v-if="t.open_opportunities" class="row" @click="pipeline(t, 'open')"><span>{{ t.open_opportunities.count }} Open Opportunities</span><b>{{ money(t.open_opportunities.amount) }}</b></a>
            <a v-if="t.overdue_opportunities" class="row" :class="{ bad: t.overdue_opportunities.count }" @click="pipeline(t, 'overdue')"><span>{{ t.overdue_opportunities.count }} Overdue Opportunities</span><b>{{ money(t.overdue_opportunities.amount) }}</b></a>
            <a v-if="t.unassigned_leads" class="row" @click="leads(t)"><span>{{ t.unassigned_leads.count }} Unassigned Leads</span></a>
            <a v-if="t.quotations" class="row" @click="quotations(t)"><span>{{ t.quotations.count }} Quotations</span><b>{{ money(t.quotations.amount) }}</b></a>
            <a v-if="t.to_invoice" class="row" @click="toInvoice(t)"><span>{{ t.to_invoice.count }} Orders to Invoice</span><b>{{ money(t.to_invoice.amount) }}</b></a>
          </div>
        </div>

        <div v-if="t.invoiced !== undefined" class="target">
          <div class="tl"><a class="link" @click="invoices(t)">Invoicing {{ month }}</a>
            <span v-if="editTarget === t.id" class="tin">Target <input v-model.number="targetVal" type="number" min="0" autofocus @keyup.enter="saveTarget(t)" @keyup.esc="editTarget = 0" @blur="saveTarget(t)" /></span>
            <span v-else-if="t.invoiced_target" class="tv" :class="{ ed: canWrite }" :title="canWrite ? 'Click to change the target' : ''" @click="startTarget(t)">{{ money(t.invoiced) }} / {{ money(t.invoiced_target) }}</span>
            <a v-else-if="canWrite" class="link set" @click="startTarget(t)">Click to define an invoicing target</a>
            <span v-else class="tv">{{ money(t.invoiced) }}</span>
          </div>
          <div v-if="t.invoiced_target" class="pb" role="progressbar" :aria-valuenow="pct(t)" aria-valuemin="0" aria-valuemax="100" :title="`${fmtMoney(t.invoiced)} invoiced (${pct(t)}%)`">
            <span :style="{ width: Math.min(100, pct(t)) + '%' }" :class="{ over: pct(t) >= 100 }" /><em>{{ pct(t) }}%</em>
          </div>
        </div>

        <div v-if="t.graph?.length" class="graph">
          <div class="gt">Pipeline: New Opportunities <span v-if="bars(t).sample" class="sample">Sample data</span></div>
          <svg :viewBox="`0 0 ${GW} ${GH}`" role="img" :aria-label="`New opportunities per week: ${t.graph.map((b) => b.label + ' ' + b.value).join(', ')}`" @mouseleave="tip = null">
            <line :x1="0" :x2="GW" :y1="BASE + 0.5" :y2="BASE + 0.5" class="base" />
            <g v-for="(b, i) in bars(t).items" :key="b.from">
              <path :d="barPath(b.x, b.y, b.w, b.h)" class="bar" :class="{ sample: bars(t).sample, hot: tip?.team === t.id && tip.i === i }" />
              <rect :x="b.cx - GW / 10" :y="0" :width="GW / 5" :height="GH" fill="transparent" class="hit" @mouseenter="tip = { team: t.id, i }" @click="!bars(t).sample && graphOpen(t)" />
              <text :x="b.cx" :y="GH - 4" class="xl" :class="{ cur: i === t.graph.length - 1 }">{{ b.label }}</text>
            </g>
          </svg>
          <div v-if="tip?.team === t.id && !bars(t).sample" class="tip" :style="{ left: (bars(t).items[tip.i].cx / GW) * 100 + '%' }">
            <b>{{ t.graph[tip.i].value }}</b> new {{ t.graph[tip.i].value === 1 ? 'opportunity' : 'opportunities' }}<br /><span>{{ t.graph[tip.i].label }}</span>
          </div>
        </div>
      </article>
      <div v-if="!shown.length" class="empty-state"><div class="big">👥</div><h3>No sales team found</h3><p>Create a sales team to organize your salespeople and follow their results.</p></div>
    </div>
  </div>
</template>

<style scoped>
.st { display: flex; flex-direction: column; flex: 1; min-height: 0; }
.cp { display: flex; align-items: center; gap: 12px; padding: 8px 16px; background: var(--surface); border-bottom: 1px solid var(--border); min-height: 60px; }
.search { flex: 0 1 420px; display: flex; align-items: center; gap: 4px; border: 1px solid var(--border); border-radius: 4px; padding: 2px 4px; background: #000; }
.search input { flex: 1; min-width: 80px; border: 0; } .mag { padding: 0 4px; opacity: .7; }
.sp { flex: 1; }
.switch { display: flex; } .switch .btn { border-radius: 0; } .switch .btn:first-child { border-radius: 4px 0 0 4px; } .switch .btn:last-child { border-radius: 0 4px 4px 0; }
.switch .btn.on { background: var(--arrow-cur); color: #fff; border-color: var(--link); }
.alert { background: #2a0e0e; color: #ffc9c9; padding: 6px 16px; }
.grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(380px, 1fr)); gap: 14px; padding: 16px; overflow: auto; align-content: start; }
.card { position: relative; background: var(--surface2); border: 1px solid var(--border); border-left: 3px solid var(--cc, transparent); border-radius: 8px; padding: 14px 16px 10px;
  display: flex; flex-direction: column; gap: 12px; animation: pop .18s both; transition: border-color .12s, box-shadow .12s; }
.card:hover { border-color: #3a3a45; box-shadow: 0 8px 24px #000b; }
header { display: flex; align-items: flex-start; gap: 10px; position: relative; }
.nm { flex: 1; min-width: 0; } .t { font-size: 17px; font-weight: 600; color: var(--text-strong); cursor: pointer; } .t:hover { color: var(--link); }
.alias { color: var(--muted); font-size: 12px; margin-top: 2px; }
.members { display: flex; } .av { width: 24px; height: 24px; border-radius: 50%; display: grid; place-items: center; color: #fff; font-size: 10px; font-weight: 600; border: 2px solid var(--surface2); margin-left: -6px; }
.av.more { background: var(--btn2); color: var(--text); }
.dots { background: none; border: 0; color: var(--muted); font-size: 18px; padding: 0 4px; border-radius: 4px; } .dots:hover { background: var(--hover); color: var(--text); }
.tmenu { right: 0; top: 28px; min-width: 330px; z-index: 6; } .cols { display: grid; grid-template-columns: 1fr 1fr; }
.colors { display: flex; flex-wrap: wrap; gap: 4px; padding: 6px 20px 8px; }
.sw { width: 18px; height: 18px; border-radius: 3px; border: 1px solid var(--border); cursor: pointer; } .sw.on { outline: 2px solid var(--link); }
.body { display: flex; gap: 16px; align-items: flex-start; }
.main { flex: 0 0 auto; } .main .btn { min-width: 96px; }
.stats { flex: 1; display: flex; flex-direction: column; gap: 3px; min-width: 0; }
.row { display: flex; justify-content: space-between; gap: 8px; font-size: 13px; color: var(--link); cursor: pointer; padding: 1px 0; }
.row b { color: var(--text); font-weight: 500; font-variant-numeric: tabular-nums; } .row:hover span { text-decoration: underline; }
.row.bad span { color: var(--danger); }
.target { border-top: 1px solid var(--border); padding-top: 10px; display: flex; flex-direction: column; gap: 6px; }
.tl { display: flex; justify-content: space-between; align-items: center; gap: 8px; font-size: 13px; }
.tv { color: var(--text); font-variant-numeric: tabular-nums; } .tv.ed { cursor: pointer; border-bottom: 1px dashed var(--border); } .set { font-size: 12px; }
.tin { display: flex; align-items: center; gap: 6px; color: var(--muted); } .tin input { width: 130px; border-bottom: 1px solid var(--link); text-align: right; }
.pb { position: relative; height: 16px; border-radius: 8px; background: #1d1d23; overflow: hidden; }
.pb span { position: absolute; inset: 0 auto 0 0; background: var(--primary); border-radius: 8px; transition: width .4s ease; } .pb span.over { background: var(--success); }
.pb em { position: absolute; inset: 0; display: grid; place-items: center; font-style: normal; font-size: 11px; color: #fff; }
.graph { position: relative; border-top: 1px solid var(--border); padding-top: 8px; }
.gt { font-size: 12px; color: var(--muted); margin-bottom: 2px; } .sample { margin-left: 6px; padding: 0 6px; border-radius: 8px; background: var(--btn2); font-size: 11px; }
svg { width: 100%; height: auto; display: block; overflow: visible; }
.base { stroke: #2a2a31; stroke-width: 1; }
.bar { fill: #338ced; transition: fill .12s; } .bar.hot { fill: #5aa3f2; } .bar.sample { fill: #2a2a31; }
.hit { cursor: pointer; }
.xl { fill: var(--muted); font-size: 9.5px; text-anchor: middle; } .xl.cur { fill: var(--text); font-weight: 600; }
.tip { position: absolute; top: 18px; transform: translateX(-50%); background: var(--surface); border: 1px solid var(--border); border-radius: 6px; box-shadow: var(--shadow);
  padding: 5px 9px; font-size: 12px; pointer-events: none; white-space: nowrap; z-index: 3; color: var(--text); }
.tip span { color: var(--muted); }
.empty-state { grid-column: 1 / -1; }
</style>
