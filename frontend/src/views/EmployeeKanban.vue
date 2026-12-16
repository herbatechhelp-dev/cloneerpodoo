<script setup lang="ts">
// Employees / Directory (Odoo 19 hr.employee): kanban with the Departments search panel, presence
// status, tags and contact lines, plus the Hierarchy view (org chart expanded level by level).
// ?directory=1 is the read-only directory everyone can open; ?department=ID preselects a department.
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, type ModelMeta, type Row } from '../api'

const route = useRoute(), router = useRouter()
const app = route.params.app as string
const directory = !!route.query.directory
const title = directory ? 'Directory' : 'Employees'
const meta = ref<ModelMeta>(), emps = ref<Row[]>([]), depts = ref<Row[]>([]), q = ref(''), msg = ref('')
const dept = ref<number>(Number(route.query.department) || 0)
const mode = ref<'kanban' | 'hierarchy'>((route.query.mode as any) || 'kanban')

onMounted(async () => {
  try {
    meta.value = await api.meta('hr.employee')
    ;[emps.value, depts.value] = await Promise.all([api.list('hr.employee'), api.list('hr.department').catch(() => [])])
  } catch (e: any) { msg.value = e.message }
})
const canCreate = computed(() => !directory && meta.value?.access?.create !== false)

// ---- departments panel (tree with counts, like Odoo's search panel) ----
type DNode = { d: Row; depth: number; count: number }
const deptTree = computed<DNode[]>(() => {
  const out: DNode[] = [], kids = (pid: number | null) => depts.value.filter((d) => (d.parent_id || null) === pid).sort((a, b) => a.name.localeCompare(b.name))
  const count = (id: number): number => emps.value.filter((e) => e.department_id === id).length + depts.value.filter((d) => d.parent_id === id).reduce((s, d) => s + count(d.id), 0)
  const walk = (pid: number | null, depth: number) => { for (const d of kids(pid)) { out.push({ d, depth, count: count(d.id) }); walk(d.id, depth + 1) } }
  walk(null, 0)
  return out
})
const subtree = (id: number): number[] => [id, ...depts.value.filter((d) => d.parent_id === id).flatMap((d) => subtree(d.id))]
const shown = computed(() => {
  const ids = dept.value ? new Set(subtree(dept.value)) : null
  const s = q.value.toLowerCase()
  return emps.value.filter((e) => (!ids || ids.has(e.department_id)) && (!s || [e.name, e.job_title, e.work_email, e.department_id_name].some((v) => String(v ?? '').toLowerCase().includes(s))))
    .sort((a, b) => a.name.localeCompare(b.name))
})

// ---- cards ----
const initials = (n?: string) => (n ?? '?').split(' ').map((w) => w[0]).slice(0, 2).join('').toUpperCase()
const hue = (n?: string) => [...(n ?? '')].reduce((h, c) => (h * 31 + c.charCodeAt(0)) % 360, 11)
const tagList = (t?: string) => String(t ?? '').split(',').map((x) => x.trim()).filter(Boolean)
const PRESENCE: Record<string, { cls: string; label: string }> = {
  present: { cls: 'on', label: 'Present' }, absent: { cls: 'off', label: 'Absent (time off)' }, undetermined: { cls: 'na', label: 'Status undetermined' },
}
const open = (e: Row) => router.push({ path: `/a/${app}/m/hr.employee/${e.id}`, query: { t: title } })

// ---- hierarchy: roots on top, each expanded node opens its direct reports on the next row ----
const byId = computed(() => new Map(emps.value.map((e) => [e.id, e])))
const reports = (id: number) => emps.value.filter((e) => e.parent_id === id).sort((a, b) => a.name.localeCompare(b.name))
const path = ref<number[]>([])
const roots = computed(() => emps.value.filter((e) => !e.parent_id || !byId.value.has(e.parent_id)).sort((a, b) => a.name.localeCompare(b.name)))
const levels = computed(() => {
  const rows: { items: Row[]; open?: number }[] = [{ items: roots.value, open: path.value[0] }]
  path.value.forEach((id, i) => rows.push({ items: reports(id), open: path.value[i + 1] }))
  return rows
})
function toggle(level: number, e: Row) {
  if (path.value[level] === e.id) path.value = path.value.slice(0, level)
  else path.value = [...path.value.slice(0, level), e.id]
}
function focus(e: Row) {
  // show the chain from the top to this employee, expanded on it
  const chain: number[] = []
  for (let x: Row | undefined = e; x; x = x.parent_id ? byId.value.get(x.parent_id) : undefined) chain.unshift(x.id)
  path.value = chain
  mode.value = 'hierarchy'
}
</script>

<template>
  <div class="ek">
    <div class="cp">
      <button v-if="canCreate" class="btn primary" @click="router.push({ path: `/a/${app}/m/hr.employee/new`, query: { t: title, ...(dept ? { d: `department_id=${dept}` } : {}) } })">New</button>
      <div class="crumbs"><span class="current big">{{ title }}</span></div>
      <div class="search"><span class="mag">🔍</span>
        <span v-if="dept && mode === 'kanban'" class="facet"><b>⏷</b>{{ depts.find((d) => d.id === dept)?.name }}<i @click="dept = 0">✕</i></span>
        <input v-model="q" placeholder="Search..." /></div>
      <span class="sp" />
      <span class="cnt">{{ mode === 'kanban' ? shown.length : emps.length }} employees</span>
      <div class="switch">
        <button class="btn" :class="{ on: mode === 'kanban' }" title="Kanban" @click="mode = 'kanban'">▥</button>
        <button class="btn" title="List" @click="router.push({ path: `/a/${app}/m/hr.employee`, query: { t: title, view: 'list' } })">☰</button>
        <button class="btn" :class="{ on: mode === 'hierarchy' }" title="Hierarchy" @click="mode = 'hierarchy'">⛬</button>
      </div>
    </div>
    <div v-if="msg" class="alert">{{ msg }}</div>

    <div class="body">
      <aside v-if="mode === 'kanban' && depts.length" class="panel">
        <div class="ph">🏢 Department</div>
        <a class="dn" :class="{ on: !dept }" @click="dept = 0"><span>All</span><em>{{ emps.length }}</em></a>
        <a v-for="n in deptTree" :key="n.d.id" class="dn" :class="{ on: dept === n.d.id }" :style="{ paddingLeft: 10 + n.depth * 14 + 'px' }" @click="dept = n.d.id">
          <span>{{ n.d.name }}</span><em>{{ n.count }}</em></a>
      </aside>

      <!-- kanban -->
      <div v-if="mode === 'kanban'" class="grid">
        <article v-for="e in shown" :key="e.id" class="card" @click="open(e)">
          <div class="av" :style="{ background: `hsl(${hue(e.name)} 42% 36%)` }">{{ initials(e.name) }}
            <i class="pres" :class="PRESENCE[e.presence_state]?.cls" :title="PRESENCE[e.presence_state]?.label + (e.leave_type_today ? ': ' + e.leave_type_today : '')">{{ e.presence_state === 'absent' ? '✈' : '' }}</i></div>
          <div class="info">
            <div class="nm">{{ e.name }}</div>
            <div class="job">{{ e.job_title || e.job_id_name }}</div>
            <div v-if="tagList(e.category_names).length" class="tags"><span v-for="t in tagList(e.category_names)" :key="t" class="tag" :class="'c' + (t.length % 8)">{{ t }}</span></div>
            <div v-if="e.work_email" class="ln">✉ {{ e.work_email }}</div>
            <div v-if="e.work_phone" class="ln">☏ {{ e.work_phone }}</div>
          </div>
          <div class="foot" @click.stop>
            <span v-if="e.presence_state === 'absent'" class="away">✈ {{ e.leave_type_today || 'Time Off' }}</span>
            <span class="sp" />
            <button v-if="e.parent_id || e.child_count" class="org" title="Show in hierarchy" @click="focus(e)">⛬</button>
            <span v-if="e.parent_id" class="mgr" :title="'Manager: ' + e.parent_id_name" :style="{ background: `hsl(${hue(e.parent_id_name)} 42% 36%)` }">{{ initials(e.parent_id_name) }}</span>
          </div>
        </article>
        <div v-if="!shown.length && !msg" class="empty-state"><div class="big">👥</div><h3>No employee found</h3></div>
      </div>

      <!-- hierarchy -->
      <div v-else class="hier">
        <div v-for="(lv, i) in levels" :key="i" class="lvl">
          <div v-if="i > 0" class="link" />
          <div class="nodes">
            <div v-for="e in lv.items" :key="e.id" class="node" :class="{ open: lv.open === e.id }">
              <div class="nc" @click="open(e)">
                <div class="av sm" :style="{ background: `hsl(${hue(e.name)} 42% 36%)` }">{{ initials(e.name) }}<i class="pres" :class="PRESENCE[e.presence_state]?.cls">{{ e.presence_state === 'absent' ? '✈' : '' }}</i></div>
                <div class="info"><div class="nm">{{ e.name }}</div><div class="job">{{ e.job_title }}</div><div class="dep">{{ e.department_id_name }}</div></div>
              </div>
              <button v-if="e.child_count" class="exp" :class="{ on: lv.open === e.id }" @click="toggle(i, e)">{{ lv.open === e.id ? '▴' : '▾' }} {{ e.child_count }} {{ e.child_count === 1 ? 'report' : 'reports' }}</button>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.ek { display: flex; flex-direction: column; flex: 1; min-height: 0; }
.cp { display: flex; align-items: center; gap: 12px; padding: 8px 16px; background: var(--surface); border-bottom: 1px solid var(--border); min-height: 60px; }
.search { flex: 0 1 460px; display: flex; align-items: center; gap: 4px; border: 1px solid var(--border); border-radius: 4px; padding: 2px 4px; background: #000; }
.search input { flex: 1; min-width: 80px; border: 0; } .mag { padding: 0 4px; opacity: .7; }
.facet { display: inline-flex; align-items: center; background: var(--btn2); border-radius: 3px; font-size: 13px; overflow: hidden; }
.facet b { background: var(--primary); color: #fff; padding: 1px 6px; font-weight: 400; margin-right: 6px; } .facet i { font-style: normal; padding: 0 6px; cursor: pointer; opacity: .7; }
.sp { flex: 1; } .cnt { color: var(--muted); font-size: 13px; }
.switch { display: flex; } .switch .btn { border-radius: 0; } .switch .btn:first-child { border-radius: 4px 0 0 4px; } .switch .btn:last-child { border-radius: 0 4px 4px 0; }
.switch .btn.on { background: var(--arrow-cur); color: #fff; border-color: var(--link); }
.alert { background: #2a0e0e; color: #ffc9c9; padding: 6px 16px; }
.body { flex: 1; display: flex; min-height: 0; }
.panel { flex: 0 0 220px; border-right: 1px solid var(--border); padding: 12px 8px; overflow: auto; background: var(--surface); }
.ph { font-weight: 600; font-size: 13px; color: var(--text-strong); padding: 0 10px 8px; }
.dn { display: flex; justify-content: space-between; gap: 8px; padding: 5px 10px; border-radius: 4px; font-size: 13px; cursor: pointer; color: var(--text); }
.dn:hover { background: var(--hover); } .dn.on { background: #8a568240; color: #fff; } .dn em { font-style: normal; color: var(--muted); font-size: 12px; }
.grid { flex: 1; display: grid; grid-template-columns: repeat(auto-fill, minmax(300px, 1fr)); gap: 10px; padding: 14px; overflow: auto; align-content: start; }
.card { display: grid; grid-template-columns: 64px 1fr; grid-template-rows: 1fr auto; gap: 4px 12px; background: var(--surface2); border: 1px solid var(--border); border-radius: 8px;
  padding: 12px; cursor: pointer; animation: pop .18s both; transition: border-color .12s, box-shadow .12s; min-height: 116px; }
.card:hover { border-color: #3a3a45; box-shadow: 0 6px 20px #000a; }
.av { position: relative; width: 64px; height: 64px; border-radius: 8px; display: grid; place-items: center; color: #fff; font-size: 22px; font-weight: 600; grid-row: 1 / 3; }
.av.sm { width: 44px; height: 44px; font-size: 15px; border-radius: 50%; }
.pres { position: absolute; right: -3px; bottom: -3px; width: 14px; height: 14px; border-radius: 50%; border: 2px solid var(--surface2); font-style: normal; font-size: 8px; display: grid; place-items: center; color: #fff; }
.pres.on { background: var(--success); } .pres.off { background: var(--warning); width: 18px; height: 18px; } .pres.na { background: #55555f; }
.info { min-width: 0; display: flex; flex-direction: column; gap: 2px; }
.nm { font-weight: 600; color: var(--text-strong); font-size: 15px; } .job { color: var(--muted); font-size: 13px; }
.ln { font-size: 12px; color: var(--text); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.tags { display: flex; flex-wrap: wrap; gap: 3px; margin: 2px 0; }
.foot { display: flex; align-items: center; gap: 6px; }
.away { font-size: 12px; color: var(--warning); }
.org { background: none; border: 0; color: var(--muted); padding: 0 4px; border-radius: 4px; font-size: 14px; } .org:hover { color: var(--link); background: var(--hover); }
.mgr { width: 22px; height: 22px; border-radius: 50%; display: grid; place-items: center; color: #fff; font-size: 9px; font-weight: 600; }
/* hierarchy */
.hier { flex: 1; overflow: auto; padding: 20px 16px 40px; display: flex; flex-direction: column; align-items: center; }
.lvl { display: flex; flex-direction: column; align-items: center; width: 100%; }
.link { width: 2px; height: 22px; background: var(--border); }
.nodes { display: flex; flex-wrap: wrap; justify-content: center; gap: 14px; padding: 12px 16px; border-top: 2px solid var(--border); border-radius: 10px; }
.lvl:first-child .nodes { border-top: 0; }
.node { display: flex; flex-direction: column; align-items: stretch; width: 230px; background: var(--surface2); border: 1px solid var(--border); border-radius: 8px; overflow: hidden; animation: pop .18s both; }
.node.open { border-color: var(--link); box-shadow: 0 0 0 1px var(--link); }
.nc { display: flex; gap: 10px; align-items: center; padding: 10px; cursor: pointer; } .nc:hover { background: var(--hover); }
.nc .pres { border-color: var(--surface2); }
.dep { font-size: 11px; color: var(--muted); }
.exp { border: 0; border-top: 1px solid var(--border); background: transparent; color: var(--link); font-size: 12px; padding: 5px; cursor: pointer; } .exp:hover, .exp.on { background: #19d3c114; }
.empty-state { grid-column: 1 / -1; }
</style>
