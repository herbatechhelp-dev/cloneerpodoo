<script setup lang="ts">
// Employees > Departments (Odoo 19 hr.department kanban): a card per department with the manager,
// the Employees button and the absent-today / time off requests figures.
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, type ModelMeta, type Row } from '../api'

const route = useRoute(), router = useRouter()
const app = route.params.app as string
const meta = ref<ModelMeta>(), depts = ref<Row[]>([]), q = ref(''), msg = ref(''), menuFor = ref(0)
onMounted(async () => {
  try { meta.value = await api.meta('hr.department'); depts.value = await api.list('hr.department') } catch (e: any) { msg.value = e.message }
})
const shown = computed(() => depts.value.filter((d) => !q.value || d.name.toLowerCase().includes(q.value.toLowerCase())).sort((a, b) => (a.parent_id ? 1 : 0) - (b.parent_id ? 1 : 0) || a.name.localeCompare(b.name)))
const canWrite = computed(() => meta.value?.access?.write !== false)
const COLORS = ['', '#f06050', '#f4a460', '#f7cd1f', '#6cc1ed', '#814968', '#eb7e7f', '#2c8397', '#475577', '#d6145f', '#30c381', '#9365b8']
const initials = (n?: string) => (n ?? '?').split(' ').map((w) => w[0]).slice(0, 2).join('').toUpperCase()
const hue = (n?: string) => [...(n ?? '')].reduce((h, c) => (h * 31 + c.charCodeAt(0)) % 360, 11)

const employees = (d: Row) => router.push({ path: `/a/${app}/v/employees`, query: { department: d.id } })
const leaves = (d: Row, state: string, label: string) => router.push({ path: `/a/${app}/m/hr.leave`, query: { t: `${d.name}: ${label}`, f: [`state=${state}`] } })
const edit = (d: Row) => router.push({ path: `/a/${app}/m/hr.department/${d.id}`, query: { t: 'Departments' } })
async function color(d: Row, i: number) {
  d.color = i; menuFor.value = 0
  try { await api.update('hr.department', d.id, { color: i }) } catch (e: any) { msg.value = e.message }
}
</script>

<template>
  <div class="dk" @click="menuFor = 0">
    <div class="cp">
      <button v-if="meta?.access?.create !== false" class="btn primary" @click="router.push({ path: `/a/${app}/m/hr.department/new`, query: { t: 'Departments' } })">New</button>
      <div class="crumbs"><span class="current big">Departments</span></div>
      <div class="search"><span class="mag">🔍</span><input v-model="q" placeholder="Search..." /></div>
      <span class="sp" />
      <div class="switch"><button class="btn on" title="Kanban">▥</button>
        <button class="btn" title="List" @click="router.push({ path: `/a/${app}/m/hr.department`, query: { t: 'Departments', view: 'list' } })">☰</button></div>
    </div>
    <div v-if="msg" class="alert">{{ msg }}</div>
    <div class="grid">
      <article v-for="d in shown" :key="d.id" class="card" :style="{ '--cc': COLORS[d.color] || 'transparent' }">
        <header>
          <div class="nm"><a class="t" @click="employees(d)">{{ d.name }}</a><div v-if="d.parent_id_name" class="par">{{ d.parent_id_name }} /</div></div>
          <button class="dots" title="Options" @click.stop="menuFor = menuFor === d.id ? 0 : d.id">⋮</button>
          <div v-if="menuFor === d.id" class="dropdown dmenu" @click.stop>
            <div class="header">View</div><a @click="employees(d)">Employees</a><a @click="leaves(d, 'confirm', 'Time Off Requests')">Time Off Requests</a>
            <template v-if="canWrite"><div class="sep" />
              <div class="colors"><span v-for="(c, i) in COLORS" :key="i" class="sw" :class="{ on: (d.color ?? 0) === i }" :style="{ background: c || 'transparent' }" @click="color(d, i)" /></div>
              <a @click="edit(d)">Configuration</a></template>
          </div>
        </header>
        <div class="body">
          <button class="btn primary" @click="employees(d)">{{ d.total_employee }} {{ d.total_employee === 1 ? 'Employee' : 'Employees' }}</button>
          <div class="stats">
            <a v-if="d.absence_of_today" class="row warn" @click="employees(d)"><span>Absent Today</span><b>{{ d.absence_of_today }}</b></a>
            <a v-if="d.leave_to_approve_count" class="row" @click="leaves(d, 'confirm', 'Time Off Requests')"><span>Time Off Requests</span><b>{{ d.leave_to_approve_count }}</b></a>
          </div>
        </div>
        <div v-if="d.manager_id" class="mgr">
          <span class="av" :style="{ background: `hsl(${hue(d.manager_id_name)} 42% 36%)` }">{{ initials(d.manager_id_name) }}</span>
          <span><small>Manager</small>{{ d.manager_id_name }}</span>
        </div>
      </article>
    </div>
  </div>
</template>

<style scoped>
.dk { display: flex; flex-direction: column; flex: 1; min-height: 0; }
.cp { display: flex; align-items: center; gap: 12px; padding: 8px 16px; background: var(--surface); border-bottom: 1px solid var(--border); min-height: 60px; }
.search { flex: 0 1 420px; display: flex; align-items: center; gap: 4px; border: 1px solid var(--border); border-radius: 4px; padding: 2px 4px; background: #000; }
.search input { flex: 1; border: 0; } .mag { padding: 0 4px; opacity: .7; } .sp { flex: 1; }
.switch { display: flex; } .switch .btn { border-radius: 0; } .switch .btn:first-child { border-radius: 4px 0 0 4px; } .switch .btn:last-child { border-radius: 0 4px 4px 0; }
.switch .btn.on { background: var(--arrow-cur); color: #fff; border-color: var(--link); }
.alert { background: #2a0e0e; color: #ffc9c9; padding: 6px 16px; }
.grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(300px, 1fr)); gap: 12px; padding: 16px; overflow: auto; align-content: start; }
.card { background: var(--surface2); border: 1px solid var(--border); border-left: 3px solid var(--cc, transparent); border-radius: 8px; padding: 12px 14px; display: flex; flex-direction: column; gap: 12px; animation: pop .18s both; }
.card:hover { border-color: #3a3a45; box-shadow: 0 6px 20px #000a; }
header { display: flex; gap: 8px; position: relative; align-items: flex-start; }
.nm { flex: 1; } .t { font-size: 16px; font-weight: 600; color: var(--text-strong); cursor: pointer; } .t:hover { color: var(--link); } .par { color: var(--muted); font-size: 12px; order: -1; }
.nm { display: flex; flex-direction: column; }
.dots { background: none; border: 0; color: var(--muted); font-size: 18px; padding: 0 4px; border-radius: 4px; } .dots:hover { background: var(--hover); }
.dmenu { right: 0; top: 28px; min-width: 200px; z-index: 5; }
.colors { display: flex; flex-wrap: wrap; gap: 4px; padding: 6px 20px 8px; } .sw { width: 18px; height: 18px; border-radius: 3px; border: 1px solid var(--border); cursor: pointer; } .sw.on { outline: 2px solid var(--link); }
.body { display: flex; gap: 14px; align-items: flex-start; } .body .btn { min-width: 120px; }
.stats { flex: 1; display: flex; flex-direction: column; gap: 2px; }
.row { display: flex; justify-content: space-between; font-size: 13px; color: var(--link); cursor: pointer; } .row b { color: var(--text); font-weight: 500; } .row.warn span { color: var(--warning); }
.mgr { display: flex; align-items: center; gap: 8px; border-top: 1px solid var(--border); padding-top: 10px; font-size: 13px; }
.mgr small { display: block; color: var(--muted); font-size: 11px; }
.av { width: 28px; height: 28px; border-radius: 50%; display: grid; place-items: center; color: #fff; font-size: 11px; font-weight: 600; }
</style>
