<script setup lang="ts">
// Inventory > Operations > Procurement > Replenishment (Odoo 19 stock.warehouse.orderpoint list):
// reordering rules with on hand / forecast, editable Min / Max / Multiple / To Order / Vendor,
// Order Once (row or selection), Automate / Manual trigger, Snooze and Run Scheduler. The default
// filter shows what needs ordering and is not snoozed, like Odoo's "To Reorder".
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, type OpRow, type ReplenishmentData } from '../api'

const route = useRoute(), router = useRouter()
const app = route.params.app as string
const data = ref<ReplenishmentData>({ rows: [], vendors: [], today: '' })
const msg = ref(''), note = ref<{ text: string; links: { model: string; id: number; name: string }[] } | null>(null)
const q = ref(''), busy = ref(false), sel = ref<number[]>([]), snoozeFor = ref(0)
const filter = ref<'reorder' | 'all' | 'manual' | 'auto' | 'snoozed'>('reorder')

async function load() {
  try { data.value = await api.replenishment(); sel.value = sel.value.filter((id) => data.value.rows.some((r) => r.id === id)) } catch (e: any) { msg.value = e.message }
}
onMounted(load)

const snoozed = (r: OpRow) => !!r.snoozed_until && r.snoozed_until >= data.value.today
const shown = computed(() => {
  const s = q.value.toLowerCase()
  return data.value.rows.filter((r) => {
    if (s && ![r.product, r.default_code, r.location, r.supplier].some((v) => v.toLowerCase().includes(s))) return false
    switch (filter.value) {
      case 'reorder': return r.qty_to_order > 0 && !snoozed(r)
      case 'manual': return r.trigger === 'manual'
      case 'auto': return r.trigger === 'auto'
      case 'snoozed': return snoozed(r)
      default: return true
    }
  })
})
const counts = computed(() => ({
  reorder: data.value.rows.filter((r) => r.qty_to_order > 0 && !snoozed(r)).length,
  snoozed: data.value.rows.filter(snoozed).length,
}))
const allSel = computed({ get: () => shown.value.length > 0 && shown.value.every((r) => sel.value.includes(r.id)), set: (v) => (sel.value = v ? shown.value.map((r) => r.id) : []) })
const vendorsOf = (r: OpRow) => data.value.vendors.filter((v) => v.product_id === r.product_id)
const fmt = (n: number) => n.toLocaleString(undefined, { maximumFractionDigits: 2 })
const tip = (r: OpRow) => `On hand ${fmt(r.qty_on_hand)} + incoming ${fmt(r.qty_incoming)} − demand ${fmt(r.qty_demand)} = ${fmt(r.qty_forecast)}`

async function save(r: OpRow, field: string, value: any) {
  msg.value = ''
  try { await api.update('stock.warehouse.orderpoint', r.id, { [field]: value }); await load() } catch (e: any) { msg.value = e.message; await load() }
}
function numIn(r: OpRow, field: keyof OpRow, ev: Event) {
  const v = Number((ev.target as HTMLInputElement).value)
  if (!Number.isNaN(v) && v !== r[field]) save(r, field, v)
}
function toOrderIn(r: OpRow, ev: Event) {
  const raw = (ev.target as HTMLInputElement).value.trim(), v = raw === '' ? 0 : Number(raw)
  if (!Number.isNaN(v) && v !== r.qty_to_order) save(r, 'qty_to_order_manual', v === r.qty_suggested ? 0 : v)
}
async function order(ids: number[]) {
  if (!ids.length) return
  busy.value = true; msg.value = ''; note.value = null
  try {
    const res = await api.replenishmentOrder(ids)
    const uniq = res.created.filter((c, i, a) => a.findIndex((x) => x.model === c.model && x.id === c.id) === i)
    note.value = { text: `${ids.length} ${ids.length === 1 ? 'rule' : 'rules'} ordered:`, links: uniq }
    sel.value = []; await load()
  } catch (e: any) { msg.value = e.message } finally { busy.value = false }
}
async function scheduler() {
  busy.value = true; msg.value = ''; note.value = null
  try {
    const res = await api.replenishmentScheduler()
    note.value = res.created.length ? { text: 'Scheduler ordered:', links: res.created } : { text: 'Scheduler: no automated rule needs ordering.', links: [] }
    await load()
  } catch (e: any) { msg.value = e.message } finally { busy.value = false }
}
async function snooze(r: OpRow, days: number) {
  snoozeFor.value = 0
  try { await api.replenishmentSnooze(r.id, days); await load() } catch (e: any) { msg.value = e.message }
}
const openDoc = (l: { model: string; id: number }) => router.push({ path: `/a/${app}/m/${l.model}/${l.id}`, query: { t: 'Replenishment' } })
const openRule = (r: OpRow) => router.push({ path: `/a/${app}/m/stock.warehouse.orderpoint/${r.id}`, query: { t: 'Replenishment' } })
const until = (d: string) => new Date(d + 'T00:00').toLocaleDateString(undefined, { day: 'numeric', month: 'short' })
</script>

<template>
  <div class="rp" @click="snoozeFor = 0">
    <div class="cp">
      <button class="btn primary" :disabled="busy || !sel.length" @click="order(sel)">Order{{ sel.length ? ` (${sel.length})` : '' }}</button>
      <button class="btn" :disabled="busy" title="Order every automated rule below its minimum" @click="scheduler">Run Scheduler</button>
      <button class="btn" @click="router.push({ path: `/a/${app}/m/stock.warehouse.orderpoint/new`, query: { t: 'Replenishment' } })">New</button>
      <div class="crumbs"><span class="current big">Replenishment</span></div>
      <div class="search"><span class="mag">🔍</span><input v-model="q" placeholder="Search product, location, vendor..." /></div>
      <span class="sp" />
      <span class="cnt">{{ shown.length }} / {{ data.rows.length }}</span>
    </div>
    <div class="chips">
      <button :class="{ on: filter === 'reorder' }" @click="filter = 'reorder'">To Reorder <em>{{ counts.reorder }}</em></button>
      <button :class="{ on: filter === 'manual' }" @click="filter = 'manual'">Trigger: Manual</button>
      <button :class="{ on: filter === 'auto' }" @click="filter = 'auto'">Trigger: Auto</button>
      <button :class="{ on: filter === 'snoozed' }" @click="filter = 'snoozed'">Snoozed <em>{{ counts.snoozed }}</em></button>
      <button :class="{ on: filter === 'all' }" @click="filter = 'all'">All</button>
    </div>
    <div v-if="msg" class="alert">{{ msg }} <i @click="msg = ''">✕</i></div>
    <div v-if="note" class="ok">{{ note.text }} <a v-for="l in note.links" :key="l.model + l.id" @click="openDoc(l)">{{ l.name }}</a><i @click="note = null">✕</i></div>

    <div class="wrap">
      <table>
        <thead><tr>
          <th class="ck"><input v-model="allSel" type="checkbox" /></th>
          <th>Product</th><th>Location</th><th>Route</th><th>Vendor</th>
          <th class="n">On Hand</th><th class="n">Forecast</th><th class="n">Min</th><th class="n">Max</th><th class="n">Multiple</th><th class="n">To Order</th><th>Unit</th><th>Trigger</th><th />
        </tr></thead>
        <tbody>
          <tr v-for="r in shown" :key="r.id" :class="{ snz: snoozed(r) }">
            <td class="ck"><input v-model="sel" type="checkbox" :value="r.id" /></td>
            <td class="prod"><a @click="openRule(r)"><small v-if="r.default_code">[{{ r.default_code }}]</small> {{ r.product }}</a></td>
            <td class="muted">{{ r.location }}</td>
            <td><span class="route" :class="r.route">{{ r.route === 'buy' ? 'Buy' : 'Manufacture' }}</span></td>
            <td>
              <select v-if="r.route === 'buy' && vendorsOf(r).length" class="vsel" :value="r.supplier_id" @change="save(r, 'supplier_id', Number(($event.target as HTMLSelectElement).value))">
                <option v-for="v in vendorsOf(r)" :key="v.id" :value="v.id">{{ v.name }}</option></select>
              <span v-else-if="r.route === 'buy'" class="warn">No vendor</span>
              <span v-else class="muted">{{ r.has_bom ? 'Bill of Materials' : 'No BoM' }}</span>
            </td>
            <td class="n">{{ fmt(r.qty_on_hand) }}</td>
            <td class="n fc" :class="{ neg: r.qty_forecast < 0, low: r.qty_forecast >= 0 && r.qty_forecast < r.product_min_qty }" :title="tip(r)">{{ fmt(r.qty_forecast) }}</td>
            <td class="n"><input class="num" type="number" min="0" :value="r.product_min_qty" @change="numIn(r, 'product_min_qty', $event)" /></td>
            <td class="n"><input class="num" type="number" min="0" :value="r.product_max_qty" @change="numIn(r, 'product_max_qty', $event)" /></td>
            <td class="n"><input class="num sm" type="number" min="0" :value="r.qty_multiple" @change="numIn(r, 'qty_multiple', $event)" /></td>
            <td class="n"><input class="num to" :class="{ manual: r.qty_to_order_manual > 0, zero: !r.qty_to_order }" type="number" min="0" :value="r.qty_to_order"
              :title="r.qty_to_order_manual > 0 ? `Set by hand (suggested ${fmt(r.qty_suggested)})` : 'Suggested quantity'" @change="toOrderIn(r, $event)" /></td>
            <td class="muted">{{ r.uom }}</td>
            <td><button class="trig" :class="r.trigger" :title="r.trigger === 'auto' ? 'Ordered by the scheduler: click for manual' : 'Click to automate'"
              @click="save(r, 'trigger', r.trigger === 'auto' ? 'manual' : 'auto')">{{ r.trigger === 'auto' ? 'Auto' : 'Manual' }}</button></td>
            <td class="acts" @click.stop>
              <button class="btn sm primary" :disabled="busy || !r.qty_to_order" @click="order([r.id])">Order Once</button>
              <span class="snw"><button class="btn sm" :title="snoozed(r) ? `Snoozed until ${until(r.snoozed_until!)}` : 'Snooze'" @click="snoozeFor = snoozeFor === r.id ? 0 : r.id">{{ snoozed(r) ? '💤 ' + until(r.snoozed_until!) : '💤' }}</button>
                <div v-if="snoozeFor === r.id" class="dropdown smenu"><a @click="snooze(r, 1)">1 Day</a><a @click="snooze(r, 7)">1 Week</a><a @click="snooze(r, 30)">1 Month</a><a v-if="snoozed(r)" @click="snooze(r, 0)">Unsnooze</a></div></span>
            </td>
          </tr>
          <tr v-if="!shown.length"><td colspan="14" class="none">{{ filter === 'reorder' ? 'Nothing to reorder: every product is above its minimum.' : 'No replenishment rule' }}</td></tr>
        </tbody>
      </table>
    </div>
  </div>
</template>

<style scoped>
.rp { display: flex; flex-direction: column; flex: 1; min-height: 0; }
.cp { display: flex; align-items: center; gap: 10px; padding: 8px 16px; background: var(--surface); border-bottom: 1px solid var(--border); min-height: 60px; }
.search { flex: 0 1 380px; display: flex; align-items: center; gap: 4px; border: 1px solid var(--border); border-radius: 4px; padding: 2px 4px; background: #000; }
.search input { flex: 1; border: 0; } .mag { padding: 0 4px; opacity: .7; } .sp { flex: 1; } .cnt { color: var(--muted); font-size: 13px; }
.chips { display: flex; gap: 6px; padding: 8px 16px; border-bottom: 1px solid var(--border); }
.chips button { background: transparent; border: 1px solid var(--border); color: var(--text); border-radius: 14px; padding: 3px 12px; font-size: 13px; }
.chips button.on { background: var(--primary); border-color: var(--primary); color: #fff; } .chips em { font-style: normal; opacity: .8; margin-left: 4px; }
.alert, .ok { padding: 6px 16px; display: flex; gap: 8px; align-items: center; } .alert { background: #2a0e0e; color: #ffc9c9; } .ok { background: #0b2a1a; color: #a6f0c6; }
.alert i, .ok i { margin-left: auto; cursor: pointer; font-style: normal; } .ok a { color: var(--link); cursor: pointer; font-weight: 600; }
.wrap { flex: 1; overflow: auto; }
table { border-collapse: collapse; width: 100%; font-size: 13px; }
th, td { padding: 5px 8px; border-bottom: 1px solid var(--border); white-space: nowrap; }
thead th { position: sticky; top: 0; background: var(--surface); color: var(--muted); font-weight: 500; text-align: left; z-index: 1; }
.n { text-align: right; font-variant-numeric: tabular-nums; } th.n { text-align: right; }
.ck { width: 28px; } .ck input { width: auto; }
.prod a { color: var(--text-strong); cursor: pointer; } .prod a:hover { color: var(--link); } .prod small { color: var(--muted); }
.muted { color: var(--muted); } .warn { color: var(--warning); font-size: 12px; }
.route { font-size: 11px; padding: 1px 8px; border-radius: 9px; } .route.buy { background: #338ced26; color: #8cc4ff; } .route.manufacture { background: #0aac2326; color: #6fe08a; }
.vsel { width: auto; max-width: 210px; padding: 2px 4px; font-size: 13px; }
.fc { cursor: help; } .fc.neg { color: var(--danger); font-weight: 600; } .fc.low { color: var(--warning); }
.num { width: 84px; text-align: right; padding: 2px 6px; font-variant-numeric: tabular-nums; } .num.sm { width: 64px; }
.num.to { font-weight: 600; width: 96px; } .num.to.manual { color: var(--link); border-color: var(--link); } .num.to.zero { color: #55555f; font-weight: 400; }
.trig { font-size: 12px; border-radius: 9px; padding: 1px 10px; border: 1px solid var(--border); background: transparent; color: var(--muted); }
.trig.auto { background: #8a568233; border-color: var(--primary); color: #e7c6e1; }
.acts { display: flex; gap: 4px; align-items: center; } .btn.sm { padding: 2px 8px; font-size: 12px; }
.snw { position: relative; } .smenu { right: 0; top: 26px; min-width: 120px; z-index: 5; }
tr.snz td { opacity: .55; } tr.snz td.acts { opacity: 1; }
tbody tr:hover td { background: var(--hover); }
.none { text-align: center; color: var(--muted); padding: 24px; }
</style>
