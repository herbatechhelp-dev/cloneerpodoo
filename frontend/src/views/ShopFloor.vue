<script setup lang="ts">
// Shop Floor (Odoo 19 mrp_workorder app): work center tabs with counts, the operators panel and a
// card per work order with step, timer against the expected duration, component warning and
// Start / Pause / Mark as Done. Finishing the last step offers to close the production.
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, type ShopFloorData, type SfOrder } from '../api'

const route = useRoute(), router = useRouter()
const app = route.params.app as string
const data = ref<ShopFloorData>({ centers: [], orders: [], employees: [], server_now: '' })
const msg = ref(''), busy = ref(0), loaded = ref(false), q = ref('')
const center = ref<number | 'all' | 'mine'>(Number(localStorage.getItem('sf.center')) || 'all')
const operators = ref<number[]>(JSON.parse(localStorage.getItem('sf.operators') || '[]'))
const active = ref<number>(Number(localStorage.getItem('sf.active')) || 0)
const picking = ref(false), closeOffer = ref<SfOrder | null>(null), lot = ref(''), closeErr = ref('')
const tick = ref(Date.now())
let skew = 0, timer = 0, poll = 0

const parse = (s: string) => new Date(s.replace(' ', 'T')).getTime()
async function load() {
  try {
    const d = await api.shopFloor()
    skew = Date.now() - parse(d.server_now)
    data.value = d
    if (!operators.value.length) { const me = d.employees.find((e) => e.mine); if (me) { operators.value = [me.id]; active.value = me.id; save() } }
    if (typeof center.value === 'number' && !d.centers.some((c) => c.id === center.value)) center.value = 'all'
    loaded.value = true
  } catch (e: any) { msg.value = e.message }
}
onMounted(() => { load(); timer = window.setInterval(() => (tick.value = Date.now()), 1000); poll = window.setInterval(load, 30000) })
onUnmounted(() => { clearInterval(timer); clearInterval(poll) })

function save() {
  localStorage.setItem('sf.operators', JSON.stringify(operators.value)); localStorage.setItem('sf.active', String(active.value))
  localStorage.setItem('sf.center', typeof center.value === 'number' ? String(center.value) : '')
}
const pickCenter = (c: number | 'all' | 'mine') => { center.value = c; save() }
const emp = (id: number) => data.value.employees.find((e) => e.id === id)
function addOperator(id: number) { if (!operators.value.includes(id)) operators.value.push(id); active.value = id; picking.value = false; save() }
function removeOperator(id: number) { operators.value = operators.value.filter((x) => x !== id); if (active.value === id) active.value = operators.value[0] ?? 0; save() }
const activeName = computed(() => emp(active.value)?.name)

const shown = computed(() => {
  const s = q.value.toLowerCase()
  return data.value.orders.filter((o) =>
    (center.value === 'all' || (center.value === 'mine' ? o.employee_id === active.value && !!active.value : o.workcenter_id === center.value)) &&
    (!s || [o.production, o.product, o.name, o.workcenter].some((v) => v.toLowerCase().includes(s))))
})
const mineCount = computed(() => data.value.orders.filter((o) => active.value && o.employee_id === active.value).length)

// ---- time: duration (minutes) + the running session, shown hh:mm:ss ----
const elapsed = (o: SfOrder) => o.duration * 60 + (o.running_from ? Math.max(0, (tick.value - skew - parse(o.running_from)) / 1000) : 0)
const clock = (sec: number) => { const s = Math.floor(sec); return [Math.floor(s / 3600), Math.floor(s / 60) % 60, s % 60].map((n) => String(n).padStart(2, '0')).join(':') }
const pct = (o: SfOrder) => o.duration_expected ? Math.min(100, (elapsed(o) / 60 / o.duration_expected) * 100) : 0
const over = (o: SfOrder) => o.duration_expected > 0 && elapsed(o) / 60 > o.duration_expected
const planned = (o: SfOrder) => {
  if (!o.planned_at) return ''
  const d = new Date(parse(o.planned_at)), t = new Date(); t.setHours(0, 0, 0, 0)
  const days = Math.round((new Date(d).setHours(0, 0, 0, 0) - t.getTime()) / 864e5)
  const hm = d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
  return (days === 0 ? 'Today' : days === -1 ? 'Yesterday' : days === 1 ? 'Tomorrow' : d.toLocaleDateString([], { day: 'numeric', month: 'short' })) + ', ' + hm
}
const late = (o: SfOrder) => o.planned_at && parse(o.planned_at) < tick.value - skew && o.state !== 'progress'
const fmtQty = (n: number) => n.toLocaleString(undefined, { maximumFractionDigits: 2 })

async function run(o: SfOrder, op: 'start' | 'pause' | 'done') {
  busy.value = o.id; msg.value = ''
  try {
    await api.shopFloorOp(o.id, op, active.value)
    if (op === 'done' && o.step === o.steps) { closeOffer.value = o; lot.value = o.lot ?? ''; closeErr.value = '' }
    await load()
  } catch (e: any) { msg.value = e.message } finally { busy.value = 0 }
}
async function closeProduction() {
  const o = closeOffer.value; if (!o) return
  closeErr.value = ''
  try {
    if (o.tracked && lot.value.trim() !== (o.lot ?? '')) await api.update('mrp.production', o.production_id, { lot_producing: lot.value.trim() })
    await api.action('mrp.production', o.production_id, 'produce'); closeOffer.value = null; await load()
  } catch (e: any) { closeErr.value = e.message }
}
const openMO = (o: SfOrder) => router.push({ path: `/a/${app}/m/mrp.production/${o.production_id}`, query: { t: 'Shop Floor' } })
const initials = (n?: string) => (n ?? '?').split(' ').map((w) => w[0]).slice(0, 2).join('').toUpperCase()
const hue = (n?: string) => [...(n ?? '')].reduce((h, c) => (h * 31 + c.charCodeAt(0)) % 360, 11)
const STATE: Record<string, string> = { ready: 'Ready', progress: 'In Progress', pending: 'Waiting for previous step', waiting: 'Waiting for components' }
</script>

<template>
  <div class="sf" @click="picking = false">
    <nav class="tabs">
      <button :class="{ on: center === 'all' }" @click="pickCenter('all')">All <em>{{ data.orders.length }}</em></button>
      <button :class="{ on: center === 'mine' }" :disabled="!active" @click="pickCenter('mine')">My <em>{{ mineCount }}</em></button>
      <span class="div" />
      <button v-for="c in data.centers" :key="c.id" :class="{ on: center === c.id }" @click="pickCenter(c.id)">{{ c.name }} <em>{{ c.count }}</em></button>
      <span class="sp" />
      <div class="search"><span class="mag">🔍</span><input v-model="q" placeholder="Search..." /></div>
    </nav>
    <div v-if="msg" class="alert">{{ msg }} <i @click="msg = ''">✕</i></div>

    <div class="body">
      <aside class="ops">
        <div class="ph">Operators</div>
        <div v-for="id in operators" :key="id" class="op" :class="{ on: active === id }" @click="active = id; save()">
          <span class="av" :style="{ background: `hsl(${hue(emp(id)?.name)} 42% 36%)` }">{{ initials(emp(id)?.name) }}</span>
          <span class="on-name"><b>{{ emp(id)?.name }}</b><small>{{ emp(id)?.job }}</small></span>
          <i class="x" title="Remove from the panel" @click.stop="removeOperator(id)">✕</i>
        </div>
        <div class="add-wrap" @click.stop>
          <button class="add" @click="picking = !picking">＋ Add operator</button>
          <div v-if="picking" class="dropdown pick">
            <a v-for="e in data.employees.filter((x) => !operators.includes(x.id))" :key="e.id" @click="addOperator(e.id)">
              <span class="av sm" :style="{ background: `hsl(${hue(e.name)} 42% 36%)` }">{{ initials(e.name) }}</span>{{ e.name }}<small>{{ e.department }}</small></a>
          </div>
        </div>
        <p class="hint" v-if="active">Work started here is logged for <b>{{ activeName }}</b>.</p>
      </aside>

      <div class="cards">
        <article v-for="o in shown" :key="o.id" class="card" :class="{ run: !!o.running_from, blocked: o.state === 'pending' }">
          <header @click="openMO(o)">
            <div class="ttl"><b>{{ o.production }}</b><span class="prod">{{ o.product }}</span></div>
            <div class="qty">{{ fmtQty(o.qty) }} <small>{{ o.uom }}</small></div>
          </header>
          <div class="meta">
            <span :class="{ late: late(o) }">🗓 {{ planned(o) }}</span>
            <span v-if="o.lot">🏷 {{ o.lot }}</span>
            <span class="wc" v-if="center === 'all' || center === 'mine'">⚙ {{ o.workcenter }}</span>
          </div>
          <div class="step">
            <div class="sn"><span class="badge" :class="o.state">{{ o.step }}/{{ o.steps }}</span><b>{{ o.name }}</b><span class="st">{{ o.running_from ? 'Running' : STATE[o.state] }}</span></div>
            <div class="time">
              <span class="clk" :class="{ over: over(o) }">{{ clock(elapsed(o)) }}</span>
              <span class="exp">/ {{ clock(o.duration_expected * 60) }} expected</span>
            </div>
            <div class="bar"><i :style="{ width: pct(o) + '%' }" :class="{ over: over(o) }" /></div>
            <div v-if="o.employee" class="who"><span class="av xs" :style="{ background: `hsl(${hue(o.employee)} 42% 36%)` }">{{ initials(o.employee) }}</span>{{ o.employee }}</div>
          </div>
          <div v-if="o.components === 'Not Available'" class="warn">⚠ Components not available in the source location</div>
          <footer>
            <button v-if="o.running_from" class="btn big pause" :disabled="busy === o.id" @click="run(o, 'pause')">❚❚ Pause</button>
            <button v-else class="btn big primary" :disabled="busy === o.id || o.state === 'pending'" @click="run(o, 'start')">▶ Start</button>
            <button class="btn big" :disabled="busy === o.id || o.state === 'pending'" @click="run(o, 'done')">✓ Mark as Done</button>
          </footer>
        </article>
        <div v-if="loaded && !shown.length" class="empty-state"><div class="big">🏭</div><h3>No work order to do</h3><p>Confirmed manufacturing orders with operations show up here.</p></div>
      </div>
    </div>

    <div v-if="closeOffer" class="modal-backdrop" @click.self="closeOffer = null">
      <div class="modal">
        <h3>All operations done</h3>
        <p><b>{{ closeOffer.production }}</b> ({{ closeOffer.product }}) is ready to close. Close the production now to consume the components and receive the finished product?</p>
        <label v-if="closeOffer.tracked" class="lot">Lot/Serial Number of the finished product<input v-model="lot" placeholder="e.g. VAB-2612A" @keyup.enter="closeProduction" /></label>
        <div v-if="closeErr" class="cerr">{{ closeErr }}</div>
        <div class="acts"><button class="btn primary" :disabled="closeOffer.tracked && !lot.trim()" @click="closeProduction">Close Production</button><button class="btn" @click="openMO(closeOffer)">Open Order</button><button class="btn" @click="closeOffer = null">Later</button></div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.sf { display: flex; flex-direction: column; flex: 1; min-height: 0; }
.tabs { display: flex; align-items: center; gap: 4px; padding: 8px 12px; background: var(--surface); border-bottom: 1px solid var(--border); overflow-x: auto; min-height: 56px; }
.tabs button { background: transparent; border: 1px solid transparent; color: var(--text); padding: 7px 12px; border-radius: 6px; white-space: nowrap; font-size: 14px; }
.tabs button:hover:not(:disabled) { background: var(--hover); } .tabs button.on { background: var(--primary); color: #fff; } .tabs button:disabled { opacity: .45; }
.tabs em { font-style: normal; font-size: 12px; background: #ffffff1c; border-radius: 9px; padding: 0 7px; margin-left: 4px; font-variant-numeric: tabular-nums; }
.div { width: 1px; align-self: stretch; background: var(--border); margin: 0 6px; } .sp { flex: 1; }
.search { flex: 0 0 260px; display: flex; align-items: center; gap: 4px; border: 1px solid var(--border); border-radius: 4px; padding: 2px 4px; background: #000; }
.search input { flex: 1; border: 0; } .mag { padding: 0 4px; opacity: .7; }
.alert { background: #2a0e0e; color: #ffc9c9; padding: 6px 16px; display: flex; justify-content: space-between; } .alert i { cursor: pointer; font-style: normal; }
.body { flex: 1; display: flex; min-height: 0; }
.ops { flex: 0 0 230px; border-right: 1px solid var(--border); background: var(--surface); padding: 12px 8px; overflow: auto; display: flex; flex-direction: column; gap: 4px; }
.ph { font-weight: 600; font-size: 13px; color: var(--text-strong); padding: 0 8px 6px; }
.op { display: flex; align-items: center; gap: 8px; padding: 6px 8px; border-radius: 6px; cursor: pointer; border: 1px solid transparent; }
.op:hover { background: var(--hover); } .op.on { border-color: var(--link); background: #19d3c114; }
.on-name { flex: 1; min-width: 0; display: flex; flex-direction: column; } .on-name b { font-weight: 500; font-size: 13px; } .on-name small { color: var(--muted); font-size: 11px; }
.x { font-style: normal; opacity: 0; color: var(--muted); padding: 0 4px; } .op:hover .x { opacity: 1; }
.av { width: 32px; height: 32px; border-radius: 50%; display: grid; place-items: center; color: #fff; font-size: 12px; font-weight: 600; flex: none; }
.av.sm { width: 22px; height: 22px; font-size: 9px; } .av.xs { width: 18px; height: 18px; font-size: 8px; }
.add-wrap { position: relative; } .add { width: 100%; background: transparent; border: 1px dashed var(--border); color: var(--link); padding: 6px; border-radius: 6px; margin-top: 4px; }
.pick { left: 0; right: 0; top: 36px; max-height: 320px; overflow: auto; z-index: 6; } .pick a { display: flex; align-items: center; gap: 8px; } .pick small { margin-left: auto; color: var(--muted); font-size: 11px; }
.hint { font-size: 12px; color: var(--muted); padding: 8px; margin: 0; }
.cards { flex: 1; display: grid; grid-template-columns: repeat(auto-fill, minmax(330px, 1fr)); gap: 12px; padding: 14px; overflow: auto; align-content: start; }
.card { background: var(--surface2); border: 1px solid var(--border); border-radius: 8px; display: flex; flex-direction: column; animation: pop .18s both; overflow: hidden; }
.card.run { border-color: var(--success); box-shadow: 0 0 0 1px var(--success) inset; } .card.blocked { opacity: .72; }
header { display: flex; justify-content: space-between; gap: 10px; padding: 12px 14px 4px; cursor: pointer; } header:hover b { color: var(--link); }
.ttl { display: flex; flex-direction: column; min-width: 0; } .ttl b { color: var(--text-strong); font-size: 15px; } .prod { color: var(--muted); font-size: 13px; }
.qty { font-size: 18px; font-weight: 600; white-space: nowrap; font-variant-numeric: tabular-nums; } .qty small { font-size: 12px; color: var(--muted); font-weight: 400; }
.meta { display: flex; flex-wrap: wrap; gap: 4px 12px; padding: 0 14px 8px; font-size: 12px; color: var(--muted); } .meta .late { color: var(--danger); }
.step { border-top: 1px solid var(--border); padding: 10px 14px; display: flex; flex-direction: column; gap: 6px; }
.sn { display: flex; align-items: center; gap: 8px; } .sn b { flex: 1; font-weight: 600; } .st { font-size: 12px; color: var(--muted); }
.card.run .st { color: var(--success); }
.badge { font-size: 11px; border-radius: 9px; padding: 1px 7px; background: #ffffff14; font-variant-numeric: tabular-nums; } .badge.progress { background: #0aac2333; color: #6fe08a; } .badge.ready { background: #338ced33; color: #8cc4ff; }
.time { display: flex; align-items: baseline; gap: 6px; } .clk { font-size: 26px; font-weight: 600; font-variant-numeric: tabular-nums; letter-spacing: .5px; } .clk.over { color: var(--danger); }
.exp { font-size: 12px; color: var(--muted); font-variant-numeric: tabular-nums; }
.bar { height: 4px; background: #ffffff12; border-radius: 2px; overflow: hidden; } .bar i { display: block; height: 100%; background: var(--success); transition: width .8s linear; } .bar i.over { background: var(--danger); }
.who { display: flex; align-items: center; gap: 6px; font-size: 12px; color: var(--muted); }
.warn { margin: 0 14px 8px; padding: 6px 10px; border-radius: 6px; background: #d28e0522; color: var(--warning); font-size: 12px; }
footer { display: flex; gap: 8px; padding: 10px 14px 14px; margin-top: auto; }
.btn.big { flex: 1; padding: 10px; font-size: 15px; } .btn.big:disabled { opacity: .35; cursor: not-allowed; filter: grayscale(.6); } .btn.pause { background: var(--warning); color: #000; border-color: var(--warning); }
.modal-backdrop { position: fixed; inset: 0; background: #000a; display: grid; place-items: center; z-index: 50; }
.modal { background: var(--surface2); border: 1px solid var(--border); border-radius: 8px; padding: 20px; max-width: 460px; box-shadow: var(--shadow); }
.modal h3 { margin: 0 0 8px; }
.lot { display: flex; flex-direction: column; gap: 4px; font-size: 13px; color: var(--muted); margin-top: 10px; } .lot input { font-size: 15px; }
.cerr { margin-top: 10px; padding: 6px 10px; border-radius: 6px; background: #2a0e0e; color: #ffc9c9; font-size: 13px; } .acts { display: flex; gap: 8px; margin-top: 16px; }
.empty-state { grid-column: 1 / -1; }
</style>
