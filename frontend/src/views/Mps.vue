<script setup lang="ts">
// Planning > Master Production Schedule (Odoo 19 mrp_mps): a block per product and warehouse with
// one column per period. Forecasted Demand and Suggested Replenishment are editable; the
// replenishment cell is colored by what was already launched (to launch / to relaunch / too much /
// launched) for the periods within the lead time. "Replenish" launches RFQs or MOs for them.
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, type MpsData, type MpsRow, type MpsCell, type CreatedDoc } from '../api'

const route = useRoute(), router = useRouter()
const app = route.params.app as string
const period = ref<'month' | 'week' | 'day'>((localStorage.getItem('mps.period') as any) || 'month')
const data = ref<MpsData>({ period: 'month', periods: [], rows: [], today: '', can_write: false })
const q = ref(''), onlyTodo = ref(false), busy = ref(false), sel = ref<number[]>([]), rowsMenu = ref(false)
const msg = ref(''), note = ref<{ text: string; links: CreatedDoc[] } | null>(null)

type RowKey = 'starting' | 'forecast' | 'indirect' | 'actual' | 'replenish' | 'incoming' | 'safety'
const rowDefs: { key: RowKey; label: string }[] = [
  { key: 'starting', label: 'Starting Inventory' },
  { key: 'forecast', label: '− Forecasted Demand' },
  { key: 'indirect', label: '− Indirect Demand Forecast' },
  { key: 'actual', label: 'Actual Demand' },
  { key: 'replenish', label: '+ Suggested Replenishment' },
  { key: 'incoming', label: 'Actual Replenishment' },
  { key: 'safety', label: '= Forecasted Inventory' },
]
const shownRows = ref<Record<RowKey, boolean>>({ starting: true, forecast: true, indirect: true, actual: true, replenish: true, incoming: true, safety: true,
  ...JSON.parse(localStorage.getItem('mps.rows') || '{}') })
watch(shownRows, (v) => localStorage.setItem('mps.rows', JSON.stringify(v)), { deep: true })
const visible = computed(() => rowDefs.filter((r) => r.key === 'forecast' || r.key === 'replenish' || shownRows.value[r.key]))

async function load() {
  try { data.value = await api.mps(period.value); sel.value = sel.value.filter((id) => data.value.rows.some((r) => r.id === id)) } catch (e: any) { msg.value = e.message }
}
onMounted(load)
watch(period, (p) => { localStorage.setItem('mps.period', p); load() })

const list = computed(() => {
  const s = q.value.toLowerCase()
  return data.value.rows.filter((r) => (!s || [r.product, r.default_code, r.warehouse].some((v) => v.toLowerCase().includes(s))) && (!onlyTodo.value || r.to_replenish))
})
const todo = computed(() => data.value.rows.filter((r) => r.to_replenish).length)
const fmt = (n: number) => (Math.abs(n) < 1e-9 ? '0' : n.toLocaleString(undefined, { maximumFractionDigits: 2 }))
const val = (c: MpsCell, k: RowKey) => ({ starting: c.starting, forecast: c.forecast, indirect: c.indirect, actual: c.actual_demand, replenish: c.replenish, incoming: c.incoming, safety: c.safety })[k]
const stateText: Record<string, string> = {
  to_launch: 'To replenish: nothing launched yet', to_relaunch: 'Partly launched: replenish the rest',
  to_correct: 'More launched than suggested', launched: 'Launched',
}
function cellClass(r: MpsRow, c: MpsCell, k: RowKey) {
  if (k === 'replenish') return [c.in_lead_time && c.state ? 'st-' + c.state : '', c.replenish_manual ? 'manual' : '']
  if (k === 'safety') return c.safety < 0 ? 'neg' : c.safety < r.forecast_target_qty - 1e-9 ? 'low' : ''
  if (k === 'actual' || k === 'incoming' || k === 'indirect') return val(c, k) ? 'info' : 'zero'
  return ''
}
function cellTitle(r: MpsRow, c: MpsCell, k: RowKey) {
  if (k === 'replenish') {
    const s = c.state ? (c.in_lead_time ? stateText[c.state] : 'Planned (outside the lead time)') : ''
    return [s, c.replenish_manual ? 'Set by hand' : '', `Actual replenishment ${fmt(c.incoming)}`].filter(Boolean).join(' · ')
  }
  if (k === 'safety') return `Target ${fmt(r.forecast_target_qty)}`
  if (k === 'indirect' && r.parents.length) return 'From ' + r.parents.join(', ')
  return ''
}
async function setCell(r: MpsRow, c: MpsCell, field: 'forecast' | 'replenish' | 'reset', ev?: Event) {
  let value = 0
  if (ev) {
    const raw = (ev.target as HTMLInputElement).value.trim()
    value = raw === '' ? 0 : Number(raw)
    if (Number.isNaN(value)) return
    if (field === 'forecast' && value === c.forecast) return
    if (field === 'replenish' && value === c.replenish) return
  }
  msg.value = ''
  try { await api.mpsCell(r.id, { key: c.key, period: period.value, field, value }); await load() } catch (e: any) { msg.value = e.message; await load() }
}
async function replenish(ids: number[]) {
  busy.value = true; msg.value = ''; note.value = null
  try {
    const res = await api.mpsReplenish(ids, period.value, data.value.periods.length)
    note.value = res.created.length ? { text: 'Replenished:', links: res.created.filter((c, i, a) => a.findIndex((x) => x.model === c.model && x.id === c.id) === i) }
      : { text: 'Nothing to replenish within the lead times.', links: [] }
    sel.value = []; await load()
  } catch (e: any) { msg.value = e.message; await load() } finally { busy.value = false }
}
const openDoc = (l: { model: string; id: number }) => router.push({ path: `/a/${app}/m/${l.model}/${l.id}`, query: { t: 'Master Production Schedule' } })
const openLine = (id: number | 'new') => router.push({ path: `/a/${app}/m/mrp.production.schedule/${id}`, query: { t: 'Master Production Schedule' } })
const trig: Record<string, string> = { manual: 'Manual', automated: 'Automated', never: 'Never' }
</script>

<template>
  <div class="mps" @click="rowsMenu = false">
    <div class="cp">
      <button v-if="data.can_write" class="btn primary" :disabled="busy || (!sel.length && !todo)" :title="sel.length ? 'Replenish the selected products' : 'Replenish every product within its lead time'"
        @click="replenish(sel)">Replenish{{ sel.length ? ` (${sel.length})` : '' }}</button>
      <button v-if="data.can_write" class="btn" @click="openLine('new')">Add a Product</button>
      <div class="crumbs"><span class="current big">Master Production Schedule</span></div>
      <div class="search"><span class="mag">🔍</span><input v-model="q" placeholder="Search product, warehouse..." /></div>
      <span class="sp" />
      <div class="seg"><button v-for="p in (['month', 'week', 'day'] as const)" :key="p" :class="{ on: period === p }" @click="period = p">{{ p[0].toUpperCase() + p.slice(1) }}</button></div>
    </div>
    <div class="chips">
      <button :class="{ on: onlyTodo }" @click="onlyTodo = !onlyTodo">To Replenish <em>{{ todo }}</em></button>
      <span class="rw" @click.stop><button @click="rowsMenu = !rowsMenu">Rows ▾</button>
        <div v-if="rowsMenu" class="dropdown rmenu"><label v-for="r in rowDefs.filter((d) => d.key !== 'forecast' && d.key !== 'replenish')" :key="r.key">
          <input v-model="shownRows[r.key]" type="checkbox" /> {{ r.label.replace(/^[−+=] /, '') }}</label></div></span>
      <span class="legend"><i class="lg st-to_launch" />To launch <i class="lg st-to_relaunch" />To relaunch <i class="lg st-to_correct" />Too much <i class="lg st-launched" />Launched</span>
    </div>
    <div v-if="msg" class="alert">{{ msg }} <i @click="msg = ''">✕</i></div>
    <div v-if="note" class="ok">{{ note.text }} <a v-for="l in note.links" :key="l.model + l.id" @click="openDoc(l)">{{ l.name }}</a><i @click="note = null">✕</i></div>

    <div class="wrap">
      <table>
        <thead><tr>
          <th class="lab"><input v-if="data.can_write" type="checkbox" :checked="list.length > 0 && list.every((r) => sel.includes(r.id))"
            @change="sel = ($event.target as HTMLInputElement).checked ? list.map((r) => r.id) : []" /></th>
          <th v-for="(p, i) in data.periods" :key="p.key" class="n" :class="{ cur: i === 0 }">{{ p.label }}<small v-if="p.sub">{{ p.sub }}</small></th>
        </tr></thead>
        <tbody v-for="r in list" :key="r.id" class="blk">
          <tr class="ph">
            <td class="lab">
              <div class="pt">
                <input v-if="data.can_write" v-model="sel" type="checkbox" :value="r.id" />
                <a class="pn" @click="openLine(r.id)"><small v-if="r.default_code">[{{ r.default_code }}]</small> {{ r.product }}</a>
              </div>
              <div class="meta">
                <span>{{ r.warehouse }}</span>
                <span class="route" :class="r.route">{{ r.route === 'buy' ? 'Buy' : 'Manufacture' }}</span>
                <span :title="'Lead time ' + r.lead_days + ' days'">⏱ {{ r.lead_days }}d</span>
                <span class="trig" :class="r.replenish_trigger">{{ trig[r.replenish_trigger] }}</span>
              </div>
            </td>
            <td :colspan="data.periods.length" class="phr">
              <span class="tgt">Safety stock target <b>{{ fmt(r.forecast_target_qty) }}</b> {{ r.uom }} · Min <b>{{ fmt(r.min_to_replenish_qty) }}</b> · Max <b>{{ fmt(r.max_to_replenish_qty) }}</b>
                <template v-if="r.supplier"> · {{ r.supplier }}</template></span>
              <button v-if="data.can_write" class="btn sm" :class="{ primary: r.to_replenish }" :disabled="busy || !r.to_replenish" @click="replenish([r.id])">Replenish</button>
              <button class="btn sm" title="Settings" @click="openLine(r.id)">⚙</button>
            </td>
          </tr>
          <tr v-for="d in visible" :key="d.key" :class="['rw-' + d.key]">
            <td class="lab rl">{{ d.label }}</td>
            <td v-for="c in r.cells" :key="c.key" class="n" :class="cellClass(r, c, d.key)" :title="cellTitle(r, c, d.key)">
              <template v-if="d.key === 'forecast' && data.can_write">
                <input class="num" type="number" min="0" :value="c.forecast || ''" placeholder="0" @change="setCell(r, c, 'forecast', $event)" />
              </template>
              <template v-else-if="d.key === 'replenish' && data.can_write">
                <span class="rp"><input class="num" type="number" min="0" :value="c.replenish" @change="setCell(r, c, 'replenish', $event)" />
                  <i v-if="c.replenish_manual" class="reset" title="Back to the suggested quantity" @click="setCell(r, c, 'reset')">↺</i></span>
              </template>
              <template v-else>{{ fmt(val(c, d.key)) }}</template>
            </td>
          </tr>
        </tbody>
        <tbody v-if="!list.length"><tr><td :colspan="data.periods.length + 1" class="none">{{ onlyTodo ? 'Nothing to replenish within the lead times.' : 'No product in the Master Production Schedule' }}</td></tr></tbody>
      </table>
    </div>
  </div>
</template>

<style scoped>
.mps { display: flex; flex-direction: column; flex: 1; min-height: 0; }
.cp { display: flex; align-items: center; gap: 10px; padding: 8px 16px; background: var(--surface); border-bottom: 1px solid var(--border); min-height: 60px; }
.search { flex: 0 1 340px; display: flex; align-items: center; gap: 4px; border: 1px solid var(--border); border-radius: 4px; padding: 2px 4px; background: #000; }
.search input { flex: 1; border: 0; } .mag { padding: 0 4px; opacity: .7; } .sp { flex: 1; }
.seg { display: flex; border: 1px solid var(--border); border-radius: 4px; overflow: hidden; }
.seg button { background: transparent; border: 0; color: var(--text); padding: 4px 12px; font-size: 13px; } .seg button.on { background: var(--primary); color: #fff; }
.chips { display: flex; gap: 6px; padding: 8px 16px; border-bottom: 1px solid var(--border); align-items: center; }
.chips button { background: transparent; border: 1px solid var(--border); color: var(--text); border-radius: 14px; padding: 3px 12px; font-size: 13px; }
.chips button.on { background: var(--primary); border-color: var(--primary); color: #fff; } .chips em { font-style: normal; opacity: .8; margin-left: 4px; }
.rw { position: relative; } .rmenu { top: 30px; left: 0; min-width: 210px; z-index: 6; padding: 6px 0; }
.rmenu label { display: flex; gap: 8px; align-items: center; padding: 4px 12px; font-size: 13px; cursor: pointer; } .rmenu input { width: auto; }
.legend { margin-left: auto; display: flex; gap: 6px; align-items: center; color: var(--muted); font-size: 12px; }
.lg { display: inline-block; width: 12px; height: 12px; border-radius: 3px; margin-left: 8px; }
.alert, .ok { padding: 6px 16px; display: flex; gap: 8px; align-items: center; flex-wrap: wrap; } .alert { background: #2a0e0e; color: #ffc9c9; } .ok { background: #0b2a1a; color: #a6f0c6; }
.alert i, .ok i { margin-left: auto; cursor: pointer; font-style: normal; } .ok a { color: var(--link); cursor: pointer; font-weight: 600; }
.wrap { flex: 1; overflow: auto; }
table { border-collapse: separate; border-spacing: 0; font-size: 13px; min-width: 100%; }
th, td { padding: 3px 8px; white-space: nowrap; border-bottom: 1px solid #1c1c22; }
thead th { position: sticky; top: 0; background: var(--surface); color: var(--muted); font-weight: 500; z-index: 3; border-bottom: 1px solid var(--border); }
thead th small { display: block; font-size: 11px; opacity: .8; } thead th.cur { color: var(--text-strong); }
.lab { position: sticky; left: 0; background: var(--bg, #000); z-index: 2; min-width: 250px; max-width: 290px; text-align: left; border-right: 1px solid var(--border); }
thead th.lab { z-index: 4; background: var(--surface); } .lab input { width: auto; }
.n { text-align: right; font-variant-numeric: tabular-nums; min-width: 104px; }
.blk tr.ph td { background: var(--surface); border-top: 1px solid var(--border); padding-top: 6px; padding-bottom: 6px; }
.pt { display: flex; gap: 8px; align-items: center; } .pn { color: var(--text-strong); cursor: pointer; font-weight: 600; white-space: normal; } .pn:hover { color: var(--link); } .pn small { color: var(--muted); font-weight: 400; }
.meta { display: flex; gap: 8px; align-items: center; color: var(--muted); font-size: 12px; margin-top: 2px; flex-wrap: wrap; }
.route { font-size: 11px; padding: 0 7px; border-radius: 9px; } .route.buy { background: #338ced26; color: #8cc4ff; } .route.manufacture { background: #0aac2326; color: #6fe08a; }
.trig { font-size: 11px; border: 1px solid var(--border); border-radius: 9px; padding: 0 7px; } .trig.automated { border-color: var(--primary); color: #e7c6e1; } .trig.never { opacity: .6; }
.phr { text-align: left; } .phr .tgt { color: var(--muted); font-size: 12px; margin-right: 12px; } .phr .tgt b { color: var(--text); font-weight: 600; }
.phr .btn { margin-right: 4px; } .btn.sm { padding: 1px 8px; font-size: 12px; }
.rl { color: var(--muted); padding-left: 32px; }
.rw-forecast .rl, .rw-replenish .rl, .rw-safety .rl { color: var(--text); }
.rw-safety td { font-weight: 600; border-bottom-color: var(--border); }
.num { width: 92px; text-align: right; padding: 1px 6px; font-variant-numeric: tabular-nums; background: transparent; border: 1px solid #2a2a33; }
.num:focus { border-color: var(--primary); background: #000; }
.rp { display: inline-flex; align-items: center; gap: 2px; } .reset { cursor: pointer; font-style: normal; color: var(--link); font-size: 13px; }
td.manual .num { color: var(--link); border-color: var(--link); }
td.st-to_launch, .lg.st-to_launch { background: #0aac2333; } td.st-to_relaunch, .lg.st-to_relaunch { background: #e9a23b33; }
td.st-to_correct, .lg.st-to_correct { background: #d4433b38; } td.st-launched, .lg.st-launched { background: #ffffff12; }
td.st-launched .num { color: var(--muted); }
td.info { color: var(--text); } td.zero { color: #55555f; }
td.neg { color: var(--danger); } td.low { color: var(--warning); }
.none { text-align: center; color: var(--muted); padding: 24px; }
</style>
