<script setup lang="ts">
// Time Off > My Time > Dashboard (Odoo 19 hr_holidays dashboard): a card per time off type with the
// days available (allocated − taken − planned) or taken this year for no-limit types, buttons to
// request time off or an allocation, and the calendar of the employee's time off with public
// holidays and mandatory days marked. Officers can switch employee and see what waits for approval.
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, type ModelMeta, type TimeOffDashboard } from '../api'
import CalendarView from './CalendarView.vue'

const route = useRoute(), router = useRouter()
const app = route.params.app as string
const data = ref<TimeOffDashboard>(), meta = ref<ModelMeta>(), msg = ref('')
const emp = ref<number>(Number(route.query.employee) || 0)
const calKey = ref(0)

async function load() {
  try {
    data.value = await api.timeOffDashboard(emp.value || undefined)
    emp.value = data.value.employee.id
  } catch (e: any) { msg.value = e.message }
}
onMounted(async () => { meta.value = await api.meta('hr.leave').catch(() => undefined); await load() })
watch(emp, (v, o) => { if (o && v !== o) { load(); calKey.value++ } })

const COLORS = ['#55555f', '#f06050', '#f4a460', '#f7cd1f', '#6cc1ed', '#814968', '#eb7e7f', '#2c8397', '#475577', '#d6145f', '#30c381', '#9365b8']
const fmt = (n: number) => n.toLocaleString(undefined, { maximumFractionDigits: 1 })
const until = (d?: string) => d ? new Date(d + 'T00:00').toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' }) : ''
const short = (d: string) => new Date(d + 'T00:00').toLocaleDateString(undefined, { day: 'numeric', month: 'short' })
const usedPct = (c: TimeOffDashboard['cards'][number]) => c.allocated ? Math.min(100, (c.taken / c.allocated) * 100) : 0
const plannedPct = (c: TimeOffDashboard['cards'][number]) => c.allocated ? Math.min(100 - usedPct(c), (c.planned / c.allocated) * 100) : 0

// calendar marks: every day of the public holidays and mandatory days
const marks = computed(() => {
  const out: Record<string, { label: string; kind: string }> = {}
  const add = (list: { name: string; date_from: string; date_to: string }[], kind: string) => {
    for (const h of list) for (let d = new Date(h.date_from + 'T00:00'); d <= new Date(h.date_to + 'T00:00'); d.setDate(d.getDate() + 1)) {
      const k = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
      if (!out[k] || kind === 'mandatory') out[k] = { label: h.name, kind }
    }
  }
  if (data.value) { add(data.value.holidays, 'holiday'); add(data.value.mandatory, 'mandatory') }
  return out
})
const upcoming = computed(() => {
  const t = new Date().toISOString().slice(0, 10)
  return [...(data.value?.holidays ?? []).map((h) => ({ ...h, kind: 'holiday' })), ...(data.value?.mandatory ?? []).map((h) => ({ ...h, kind: 'mandatory' }))]
    .filter((h) => h.date_to >= t).sort((a, b) => a.date_from.localeCompare(b.date_from)).slice(0, 4)
})

const newLeave = (type?: number) => router.push({ path: `/a/${app}/m/hr.leave/new`, query: { t: 'Dashboard', d: [`employee_id=${emp.value}`, ...(type ? [`holiday_status_id=${type}`] : [])] } })
const newAlloc = () => router.push({ path: `/a/${app}/m/hr.leave.allocation/new`, query: { t: 'Dashboard', d: [`employee_id=${emp.value}`] } })
const leavesOf = (type: number, name: string) => router.push({ path: `/a/${app}/m/hr.leave`, query: { t: name, f: [`employee_id=${emp.value}`, `holiday_status_id=${type}`] } })
const toApprove = () => router.push({ path: `/a/${app}/m/hr.leave`, query: { t: 'Time Off', f: ['state=confirm'], fl: ['To Approve'] } })
const allocToApprove = () => router.push({ path: `/a/${app}/m/hr.leave.allocation`, query: { t: 'Allocations', f: ['state=confirm'], fl: ['To Approve'] } })
</script>

<template>
  <div class="tod">
    <div class="cp">
      <button class="btn primary" :disabled="!emp" @click="newLeave()">New Time Off</button>
      <button class="btn" :disabled="!emp" @click="newAlloc">New Allocation Request</button>
      <div class="crumbs"><span class="current big">Dashboard</span></div>
      <span class="sp" />
      <template v-if="data?.officer">
        <a v-if="data.to_approve" class="pill" @click="toApprove">{{ data.to_approve }} time off to approve</a>
        <a v-if="data.allocations_to_approve" class="pill" @click="allocToApprove">{{ data.allocations_to_approve }} allocations to approve</a>
        <select v-model.number="emp" class="emp" title="Employee"><option v-for="p in data.employees" :key="p.id" :value="p.id">{{ p.name }}</option></select>
      </template>
      <span v-else-if="data" class="who">{{ data.employee.name }}</span>
    </div>
    <div v-if="msg" class="alert">{{ msg }}</div>
    <div v-if="data && !data.employee.id" class="alert">Your user is not linked to an employee: ask HR to link it to see your time off.</div>

    <div v-if="data" class="cards">
      <article v-for="c in data.cards" :key="c.type_id" class="card" :style="{ '--c': COLORS[c.color] || COLORS[0] }" @click="leavesOf(c.type_id, c.name)">
        <div class="tn"><i class="dot" />{{ c.name }}</div>
        <template v-if="c.requires_allocation">
          <div class="big"><b>{{ fmt(c.available) }}</b><span>{{ c.available === 1 ? 'Day' : 'Days' }} available</span></div>
          <div class="meter" :title="`${fmt(c.taken)} taken, ${fmt(c.planned)} planned of ${fmt(c.allocated)}`"><i class="used" :style="{ width: usedPct(c) + '%' }" /><i class="plan" :style="{ width: plannedPct(c) + '%' }" /></div>
          <div class="sub">
            <span><b>{{ fmt(c.allocated) }}</b> allocated</span><span><b>{{ fmt(c.taken) }}</b> taken</span><span v-if="c.planned"><b>{{ fmt(c.planned) }}</b> planned</span>
          </div>
          <div class="valid">{{ c.accrual ? 'Accrual: earned until today' : c.valid_until ? `Valid until ${until(c.valid_until)}` : 'No end date' }}</div>
        </template>
        <template v-else>
          <div class="big"><b>{{ fmt(c.taken) }}</b><span>{{ c.taken === 1 ? 'Day' : 'Days' }} taken this year</span></div>
          <div class="sub"><span>No allocation needed</span><span v-if="c.planned"><b>{{ fmt(c.planned) }}</b> planned</span></div>
        </template>
        <button class="req" title="Request this type" @click.stop="newLeave(c.type_id)">＋</button>
      </article>
      <article v-if="upcoming.length" class="card days">
        <div class="tn">Upcoming</div>
        <div v-for="h in upcoming" :key="h.kind + h.date_from" class="hd" :class="h.kind">
          <span>{{ short(h.date_from) }}<template v-if="h.date_to !== h.date_from"> – {{ short(h.date_to) }}</template></span>
          <b>{{ h.name }}</b><small>{{ h.kind === 'mandatory' ? 'Mandatory day' : 'Public holiday' }}</small>
        </div>
      </article>
    </div>

    <CalendarView v-if="meta && data?.employee.id" :key="calKey" :meta="meta" :filters="[`employee_id=${emp}`]" q="" :marks="marks" />
  </div>
</template>

<style scoped>
.tod { display: flex; flex-direction: column; flex: 1; min-height: 0; }
.cp { display: flex; align-items: center; gap: 10px; padding: 8px 16px; background: var(--surface); border-bottom: 1px solid var(--border); min-height: 60px; }
.sp { flex: 1; } .who { color: var(--muted); }
.emp { width: auto; min-width: 200px; }
.pill { font-size: 13px; padding: 4px 10px; border-radius: 12px; background: #d28e0526; color: var(--warning); cursor: pointer; white-space: nowrap; } .pill:hover { background: #d28e0540; }
.alert { background: #2a0e0e; color: #ffc9c9; padding: 6px 16px; }
.cards { display: grid; grid-template-columns: repeat(auto-fill, minmax(230px, 1fr)); gap: 10px; padding: 12px 16px; border-bottom: 1px solid var(--border); }
.card { position: relative; background: var(--surface2); border: 1px solid var(--border); border-top: 3px solid var(--c); border-radius: 8px; padding: 10px 14px 12px; cursor: pointer; display: flex; flex-direction: column; gap: 6px; animation: pop .18s both; }
.card:hover { border-color: #3a3a45; border-top-color: var(--c); box-shadow: 0 6px 20px #000a; }
.tn { display: flex; align-items: center; gap: 6px; font-weight: 600; color: var(--text-strong); font-size: 13px; } .dot { width: 8px; height: 8px; border-radius: 50%; background: var(--c); }
.big { display: flex; align-items: baseline; gap: 6px; } .big b { font-size: 30px; font-weight: 700; color: var(--text-strong); font-variant-numeric: tabular-nums; line-height: 1.1; } .big span { color: var(--muted); font-size: 13px; }
.meter { display: flex; height: 6px; border-radius: 3px; background: #ffffff14; overflow: hidden; gap: 2px; } .meter i { display: block; height: 100%; } .meter .used { background: var(--c); } .meter .plan { background: repeating-linear-gradient(135deg, var(--c) 0 3px, transparent 3px 6px); }
.sub { display: flex; flex-wrap: wrap; gap: 2px 10px; font-size: 12px; color: var(--muted); } .sub b { color: var(--text); font-weight: 600; font-variant-numeric: tabular-nums; }
.valid { font-size: 11px; color: var(--muted); }
.req { position: absolute; top: 8px; right: 8px; background: none; border: 0; color: var(--muted); font-size: 16px; border-radius: 4px; padding: 0 6px; } .req:hover { color: var(--link); background: var(--hover); }
.days { cursor: default; border-top-color: var(--border); gap: 4px; } .days:hover { border-top-color: var(--border); box-shadow: none; }
.hd { display: grid; grid-template-columns: 92px 1fr; font-size: 12px; column-gap: 8px; } .hd span { color: var(--muted); grid-row: span 2; } .hd b { font-weight: 500; } .hd small { color: var(--muted); font-size: 11px; }
.hd.mandatory b { color: var(--danger); }
</style>
