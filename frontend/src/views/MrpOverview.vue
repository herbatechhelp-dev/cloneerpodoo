<script setup lang="ts">
// Manufacturing > Overview (Odoo stock.picking.type kanban for manufacturing): a card per
// manufacturing operation type with "N To Process", Waiting / Late / In Progress / To Close links,
// the open orders by planned start (Before, Yesterday, Today, Tomorrow, After) and a ⋮ menu.
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, type MrpCard } from '../api'

const route = useRoute(), router = useRouter()
const app = route.params.app as string
const cards = ref<MrpCard[]>([]), q = ref(''), msg = ref(''), menuFor = ref(0), canCreate = ref(true)
const tip = ref<{ card: number; i: number } | null>(null)

onMounted(async () => {
  try {
    const [c, m] = await Promise.all([api.mrpOverview(), api.meta('mrp.production')])
    cards.value = c; canCreate.value = m.access?.create !== false
  } catch (e: any) { msg.value = e.message }
})
const shown = computed(() => cards.value.filter((c) => !q.value || (c.name + ' ' + c.warehouse).toLowerCase().includes(q.value.toLowerCase())))

function orders(c: MrpCard, label: string, ids?: number[], extra: Record<string, string> = {}) {
  const query: Record<string, any> = { t: c.name, ...extra }
  if (ids) { query.f = [`id=${ids.join(',') || 0}`]; query.fl = [label] } else { query.f = [`picking_type_id=${c.id}`]; query.fl = [c.name] }
  router.push({ path: `/a/${app}/m/mrp.production`, query })
}
const newMO = (c: MrpCard) => router.push({ path: `/a/${app}/m/mrp.production/new`, query: { t: c.name, d: `picking_type_id=${c.id}` } })
const stats = (c: MrpCard) => [
  { label: 'Waiting', ids: c.waiting, cls: 'warn' }, { label: 'Late', ids: c.late, cls: 'bad' },
  { label: 'In Progress', ids: c.in_progress, cls: '' }, { label: 'To Close', ids: c.to_close, cls: '' }, { label: 'Draft', ids: c.draft, cls: 'muted' },
].filter((s) => s.ids.length)

// ---- graph: open orders by planned start; past buckets are late (status colour + label) ----
const GW = 300, GH = 92, BASE = 72
function bars(c: MrpCard) {
  const max = Math.max(1, ...c.graph.map((b) => b.ids.length)), slot = GW / c.graph.length, w = Math.min(22, slot - 26)
  return c.graph.map((b, i) => { const h = b.ids.length ? Math.max(4, (b.ids.length / max) * (BASE - 16)) : 0; return { ...b, n: b.ids.length, x: i * slot + (slot - w) / 2, w, h, y: BASE - h, cx: i * slot + slot / 2 } })
}
const barPath = (x: number, y: number, w: number, h: number) => {
  if (h <= 0) return ''
  const r = Math.min(4, h, w / 2)
  return `M${x},${BASE}V${y + r}Q${x},${y} ${x + r},${y}H${x + w - r}Q${x + w},${y} ${x + w},${y + r}V${BASE}Z`
}
const empty = (c: MrpCard) => c.graph.every((b) => !b.ids.length)
</script>

<template>
  <div class="mo" @click="menuFor = 0">
    <div class="cp">
      <div class="crumbs"><span class="current big">Manufacturing Overview</span></div>
      <div class="search"><span class="mag">🔍</span><input v-model="q" placeholder="Search..." /></div>
      <span class="sp" />
      <div class="pager"><span>1-{{ shown.length }} / {{ shown.length }}</span></div>
    </div>
    <div v-if="msg" class="alert">{{ msg }}</div>

    <div class="grid">
      <article v-for="c in shown" :key="c.id" class="card">
        <header>
          <div class="nm"><a class="t" @click="orders(c, c.name)">{{ c.name }}</a><div class="wh">{{ c.warehouse }}</div></div>
          <button class="dots" title="Options" @click.stop="menuFor = menuFor === c.id ? 0 : c.id">⋮</button>
          <div v-if="menuFor === c.id" class="dropdown omenu" @click.stop>
            <div class="cols">
              <div><div class="header">View</div>
                <a @click="orders(c, c.name)">All</a><a @click="orders(c, 'To Process', c.todo)">To Process</a><a @click="orders(c, 'Waiting', c.waiting)">Waiting</a>
                <a @click="orders(c, 'Late', c.late)">Late</a><a @click="orders(c, 'In Progress', c.in_progress)">In Progress</a></div>
              <div><div v-if="canCreate"><div class="header">New</div><a @click="newMO(c)">Manufacturing Order</a></div>
                <div class="header">Reporting</div>
                <a @click="orders(c, c.name, undefined, { view: 'pivot', ctx: 'rows=product_id&cols=state&measures=product_qty' })">Production Analysis</a>
                <a @click="orders(c, c.name, undefined, { view: 'graph', ctx: 'rows=date_start:week&measures=__count&chart=bar' })">Orders per Week</a></div>
            </div>
          </div>
        </header>

        <div class="body">
          <button class="btn primary" @click="c.todo.length ? orders(c, 'To Process', c.todo) : orders(c, c.name)">{{ c.todo.length ? `${c.todo.length} To Process` : 'Open' }}</button>
          <div class="stats">
            <a v-for="s in stats(c)" :key="s.label" class="row" :class="s.cls" @click="orders(c, s.label, s.ids)"><span>{{ s.label }}</span><b>{{ s.ids.length }}</b></a>
          </div>
        </div>

        <div class="graph">
          <div class="gt">Orders by planned start <span v-if="empty(c)" class="none">· nothing planned</span></div>
          <svg :viewBox="`0 0 ${GW} ${GH}`" role="img" :aria-label="c.graph.map((b) => `${b.label} ${b.ids.length}`).join(', ')" @mouseleave="tip = null">
            <line x1="0" :x2="GW" :y1="BASE + 0.5" :y2="BASE + 0.5" class="base" />
            <g v-for="(b, i) in bars(c)" :key="b.label">
              <path :d="barPath(b.x, b.y, b.w, b.h)" class="bar" :class="{ late: b.late, hot: tip?.card === c.id && tip.i === i }" />
              <text v-if="b.n" :x="b.cx" :y="b.y - 4" class="val">{{ b.n }}</text>
              <rect :x="b.cx - GW / 10" y="0" :width="GW / 5" :height="GH" fill="transparent" class="hit" @mouseenter="tip = { card: c.id, i }" @click="b.n && orders(c, b.label, b.ids)" />
              <text :x="b.cx" :y="GH - 4" class="xl" :class="{ late: b.late && b.n }">{{ b.label }}</text>
            </g>
          </svg>
          <div v-if="tip?.card === c.id" class="tip" :style="{ left: (bars(c)[tip.i].cx / GW) * 100 + '%' }">
            <b>{{ c.graph[tip.i].ids.length }}</b> {{ c.graph[tip.i].ids.length === 1 ? 'order' : 'orders' }} · {{ c.graph[tip.i].label }}<span v-if="c.graph[tip.i].late && c.graph[tip.i].ids.length"> (late)</span>
          </div>
        </div>
      </article>
      <div v-if="!shown.length && !msg" class="empty-state"><div class="big">🏭</div><h3>No manufacturing operation type</h3><p>Create one in Inventory › Configuration › Operation Types.</p></div>
    </div>
  </div>
</template>

<style scoped>
.mo { display: flex; flex-direction: column; flex: 1; min-height: 0; }
.cp { display: flex; align-items: center; gap: 12px; padding: 8px 16px; background: var(--surface); border-bottom: 1px solid var(--border); min-height: 60px; }
.search { flex: 0 1 460px; display: flex; align-items: center; gap: 4px; border: 1px solid var(--border); border-radius: 4px; padding: 2px 4px; background: #000; margin-left: auto; }
.search input { flex: 1; border: 0; } .mag { padding: 0 4px; opacity: .7; } .sp { flex: 1; } .pager { color: var(--muted); font-size: 13px; }
.alert { background: #2a0e0e; color: #ffc9c9; padding: 6px 16px; }
.grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(380px, 1fr)); gap: 14px; padding: 16px; overflow: auto; align-content: start; }
.card { background: var(--surface2); border: 1px solid var(--border); border-radius: 8px; padding: 14px 16px 10px; display: flex; flex-direction: column; gap: 12px; animation: pop .18s both; transition: border-color .12s, box-shadow .12s; }
.card:hover { border-color: #3a3a45; box-shadow: 0 8px 24px #000b; }
header { display: flex; align-items: flex-start; gap: 8px; position: relative; }
.nm { flex: 1; min-width: 0; } .t { font-size: 16px; font-weight: 600; color: var(--text-strong); cursor: pointer; } .t:hover { color: var(--link); }
.wh { color: var(--muted); font-size: 13px; }
.dots { background: none; border: 0; color: var(--muted); font-size: 18px; padding: 0 4px; border-radius: 4px; } .dots:hover { background: var(--hover); color: var(--text); }
.omenu { right: 0; top: 28px; min-width: 340px; z-index: 6; } .cols { display: grid; grid-template-columns: 1fr 1fr; }
.body { display: flex; gap: 16px; align-items: flex-start; } .body .btn { min-width: 120px; }
.stats { flex: 1; display: flex; flex-direction: column; gap: 2px; }
.row { display: flex; justify-content: space-between; font-size: 13px; color: var(--link); cursor: pointer; } .row b { color: var(--text); font-weight: 500; font-variant-numeric: tabular-nums; }
.row:hover span { text-decoration: underline; } .row.bad span { color: var(--danger); } .row.warn span { color: var(--warning); } .row.muted span { color: var(--muted); }
.graph { position: relative; border-top: 1px solid var(--border); padding-top: 8px; }
.gt { font-size: 12px; color: var(--muted); } .none { font-style: italic; }
svg { width: 100%; height: auto; display: block; overflow: visible; }
.base { stroke: #2a2a31; } .bar { fill: #338ced; } .bar.late { fill: var(--danger); } .bar.hot { filter: brightness(1.25); }
.val { fill: var(--text); font-size: 10px; text-anchor: middle; font-variant-numeric: tabular-nums; }
.xl { fill: var(--muted); font-size: 9.5px; text-anchor: middle; } .xl.late { fill: var(--danger); }
.hit { cursor: pointer; }
.tip { position: absolute; top: 16px; transform: translateX(-50%); background: var(--surface); border: 1px solid var(--border); border-radius: 6px; box-shadow: var(--shadow);
  padding: 4px 9px; font-size: 12px; pointer-events: none; white-space: nowrap; z-index: 3; }
.empty-state { grid-column: 1 / -1; }
</style>
