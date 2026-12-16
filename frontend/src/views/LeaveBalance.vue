<script setup lang="ts">
// Time Off > Reporting > Balance (Odoo hr.leave.employee.type.report): per employee and time off
// type the allocated days, taken, planned (to approve) and what is left; negative balances in red.
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, type LeaveBalance } from '../api'

const route = useRoute(), router = useRouter()
const app = route.params.app as string
const data = ref<LeaveBalance>({ types: [], lines: [] }), q = ref(''), msg = ref(''), dept = ref('')
onMounted(async () => { try { data.value = await api.leaveBalance() } catch (e: any) { msg.value = e.message } })
const depts = computed(() => [...new Set(data.value.lines.map((l) => l.department).filter(Boolean))].sort())
const shown = computed(() => data.value.lines.filter((l) => (!dept.value || l.department === dept.value) && (!q.value || l.name.toLowerCase().includes(q.value.toLowerCase()))))
const total = (t: number, k: 'allocated' | 'taken' | 'planned' | 'left') => shown.value.reduce((s, l) => s + (l.cells[t]?.[k] ?? 0), 0)
const fmt = (n: number) => n.toLocaleString(undefined, { maximumFractionDigits: 1 })
const open = (emp: number, name: string, t: { id: number; name: string }) =>
  router.push({ path: `/a/${app}/m/hr.leave`, query: { t: `${name}: ${t.name}`, f: [`employee_id=${emp}`, `holiday_status_id=${t.id}`] } })
function exportCsv() {
  const head = ['Employee', 'Department', ...data.value.types.flatMap((t) => ['allocated', 'taken', 'planned', 'left'].map((k) => `${t.name} ${k}`))]
  const rows = shown.value.map((l) => [l.name, l.department, ...data.value.types.flatMap((t) => { const c = l.cells[t.id]; return [c.allocated, c.taken, c.planned, c.left] })])
  const csv = [head, ...rows].map((r) => r.map((v) => `"${String(v).replace(/"/g, '""')}"`).join(',')).join('\n')
  const a = document.createElement('a'); a.href = URL.createObjectURL(new Blob([csv], { type: 'text/csv' })); a.download = 'time-off-balance.csv'; a.click()
}
</script>

<template>
  <div class="lb">
    <div class="cp">
      <div class="crumbs"><span class="current big">Balance</span></div>
      <div class="search"><span class="mag">🔍</span><input v-model="q" placeholder="Search employee..." /></div>
      <select v-model="dept" class="dep"><option value="">All departments</option><option v-for="d in depts" :key="d" :value="d">{{ d }}</option></select>
      <span class="sp" /><button class="btn" title="Export CSV" @click="exportCsv">⤓ Export</button>
    </div>
    <div v-if="msg" class="alert">{{ msg }}</div>
    <div class="wrap">
      <table>
        <thead>
          <tr><th rowspan="2" class="emp">Employee</th><th v-for="t in data.types" :key="t.id" colspan="4" class="grp">{{ t.name }}</th></tr>
          <tr><template v-for="t in data.types" :key="'h' + t.id"><th>Allocated</th><th>Taken</th><th>Planned</th><th class="left">Left</th></template></tr>
        </thead>
        <tbody>
          <tr v-for="l in shown" :key="l.id">
            <td class="emp"><b>{{ l.name }}</b><small>{{ l.department }}</small></td>
            <template v-for="t in data.types" :key="l.id + '-' + t.id">
              <td class="n" :class="{ zero: !l.cells[t.id].allocated }">{{ fmt(l.cells[t.id].allocated) }}</td>
              <td class="n" :class="{ zero: !l.cells[t.id].taken }">{{ fmt(l.cells[t.id].taken) }}</td>
              <td class="n" :class="{ zero: !l.cells[t.id].planned }">{{ fmt(l.cells[t.id].planned) }}</td>
              <td class="n left" :class="{ neg: l.cells[t.id].left < 0, zero: !l.cells[t.id].left }"><a @click="open(l.id, l.name, t)">{{ fmt(l.cells[t.id].left) }}</a></td>
            </template>
          </tr>
          <tr v-if="!shown.length"><td :colspan="1 + data.types.length * 4" class="none">No employee</td></tr>
        </tbody>
        <tfoot v-if="shown.length">
          <tr><td class="emp">Total</td><template v-for="t in data.types" :key="'f' + t.id">
            <td class="n">{{ fmt(total(t.id, 'allocated')) }}</td><td class="n">{{ fmt(total(t.id, 'taken')) }}</td><td class="n">{{ fmt(total(t.id, 'planned')) }}</td><td class="n left">{{ fmt(total(t.id, 'left')) }}</td></template></tr>
        </tfoot>
      </table>
    </div>
  </div>
</template>

<style scoped>
.lb { display: flex; flex-direction: column; flex: 1; min-height: 0; }
.cp { display: flex; align-items: center; gap: 12px; padding: 8px 16px; background: var(--surface); border-bottom: 1px solid var(--border); min-height: 60px; }
.search { flex: 0 1 360px; display: flex; align-items: center; gap: 4px; border: 1px solid var(--border); border-radius: 4px; padding: 2px 4px; background: #000; }
.search input { flex: 1; border: 0; } .mag { padding: 0 4px; opacity: .7; } .sp { flex: 1; } .dep { width: auto; }
.alert { background: #2a0e0e; color: #ffc9c9; padding: 6px 16px; }
.wrap { flex: 1; overflow: auto; padding: 0 0 20px; }
table { border-collapse: collapse; width: 100%; font-size: 13px; }
th, td { padding: 6px 10px; border-bottom: 1px solid var(--border); white-space: nowrap; }
thead th { position: sticky; background: var(--surface); color: var(--muted); font-weight: 500; text-align: right; z-index: 1; }
thead tr:first-child th { top: 0; } thead tr:nth-child(2) th { top: 31px; }
th.grp { text-align: center; color: var(--text-strong); font-weight: 600; border-left: 1px solid var(--border); }
th.emp, td.emp { text-align: left; position: sticky; left: 0; background: var(--bg); z-index: 2; } thead th.emp { background: var(--surface); z-index: 3; }
td.emp b { font-weight: 500; display: block; } td.emp small { color: var(--muted); font-size: 11px; }
.n { text-align: right; font-variant-numeric: tabular-nums; } .zero { color: #55555f; }
.left { border-right: 1px solid var(--border); } td.left a { color: var(--link); cursor: pointer; font-weight: 600; } td.left.zero a { color: #55555f; } td.neg a { color: var(--danger); }
tbody tr:hover td { background: var(--hover); }
tfoot td { font-weight: 600; background: var(--surface); position: sticky; bottom: 0; }
.none { text-align: center; color: var(--muted); padding: 20px; }
</style>
