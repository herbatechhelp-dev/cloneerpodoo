<script setup lang="ts">
// Project > Projects (Odoo project kanban): one card per project with favourite star, colour,
// customer, dates, task counter, status bullet and manager avatar; quick create for managers.
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, type ModelMeta, type Row } from '../api'
import { fmtDate } from '../format'

const route = useRoute(), router = useRouter()
const app = route.params.app as string
const meta = ref<ModelMeta>(), projects = ref<Row[]>([]), q = ref(''), msg = ref('')
const onlyFav = ref(false), menuFor = ref(0), statusFor = ref(0)
const creating = ref<string | null>(null)

async function load() {
  try { projects.value = (await api.list('project.project', q.value)).sort((a, b) => (b.is_favorite ? 1 : 0) - (a.is_favorite ? 1 : 0) || (a.sequence ?? 0) - (b.sequence ?? 0) || a.id - b.id) }
  catch (e: any) { msg.value = e.message }
}
onMounted(async () => { meta.value = await api.meta('project.project'); await load() })
const shown = computed(() => projects.value.filter((p) => !onlyFav.value || p.is_favorite))
const canWrite = computed(() => meta.value?.access?.write !== false)
const canCreate = computed(() => meta.value?.access?.create !== false)

const COLORS = ['', '#f06050', '#f4a460', '#f7cd1f', '#6cc1ed', '#814968', '#eb7e7f', '#2c8397', '#475577', '#d6145f', '#30c381', '#9365b8']
const STATUS: Record<string, { label: string; color: string }> = {
  to_define: { label: 'Set Status', color: '#6b6b75' }, on_track: { label: 'On Track', color: 'var(--success)' }, at_risk: { label: 'At Risk', color: 'var(--warning)' },
  off_track: { label: 'Off Track', color: 'var(--danger)' }, on_hold: { label: 'On Hold', color: '#5ba4f5' }, done: { label: 'Done', color: '#9887ef' },
}
const initials = (n?: string) => (n ?? '?').split(' ').map((w) => w[0]).slice(0, 2).join('').toUpperCase()
const hue = (n?: string) => [...(n ?? '')].reduce((h, c) => (h * 31 + c.charCodeAt(0)) % 360, 11)
const tagList = (t?: string) => String(t ?? '').split(',').map((x) => x.trim()).filter(Boolean)

async function patch(p: Row, v: Row) {
  Object.assign(p, v)
  try { await api.update('project.project', p.id, v) } catch (e: any) { msg.value = e.message; await load() }
}
const openTasks = (p: Row) => router.push({ path: `/a/${app}/v/tasks`, query: { project: p.id, t: p.name } })
const openForm = (p: Row) => router.push({ path: `/a/${app}/m/project.project/${p.id}`, query: { t: 'Projects' } })
async function create() {
  const name = (creating.value ?? '').trim()
  if (!name) return
  try { const r = await api.create('project.project', { name, privacy_visibility: 'employees' }); creating.value = null; openTasks({ id: r.id, name }) }
  catch (e: any) { msg.value = e.message }
}
</script>

<template>
  <div class="pk" @click="menuFor = 0; statusFor = 0">
    <div class="cp">
      <button v-if="canCreate" class="btn primary" @click.stop="creating = ''">New</button>
      <div class="crumbs"><span class="current big">Projects</span></div>
      <div class="search">
        <span class="mag">🔍</span>
        <span v-if="onlyFav" class="facet"><b>⏷</b>My Favorites<i @click="onlyFav = false">✕</i></span>
        <input v-model="q" placeholder="Search..." @keyup.enter="load" />
      </div>
      <a class="fav-toggle" :class="{ on: onlyFav }" @click="onlyFav = !onlyFav">★ Favorites</a>
      <span class="sp" />
      <div class="switch"><button class="btn on" title="Kanban">▥</button>
        <button class="btn" title="List" @click="router.push({ path: `/a/${app}/m/project.project`, query: { t: 'Projects', view: 'list' } })">☰</button></div>
    </div>
    <div v-if="msg" class="alert">{{ msg }} <a class="link" @click="msg = ''">✕</a></div>

    <div class="grid">
      <div v-if="creating !== null" class="card new" @click.stop>
        <div class="t">Create a Project</div>
        <input v-model="creating" placeholder="e.g. Office Party" autofocus @keyup.enter="create" @keyup.esc="creating = null" />
        <div class="row"><button class="btn primary" @click="create">Create</button><button class="btn" @click="creating = null">Discard</button></div>
      </div>
      <article v-for="p in shown" :key="p.id" class="card" :style="{ '--cc': COLORS[p.color] || 'transparent' }" @click="openTasks(p)">
        <div class="top">
          <span class="star" :class="{ on: p.is_favorite }" :title="p.is_favorite ? 'Remove from favorites' : 'Add to favorites'" @click.stop="canWrite && patch(p, { is_favorite: p.is_favorite ? 0 : 1 })">{{ p.is_favorite ? '★' : '☆' }}</span>
          <div class="nm">
            <div class="t">{{ p.name }}</div>
            <div v-if="p.partner_id_name" class="sub">{{ p.partner_id_name }}</div>
          </div>
          <button class="dots" title="Options" @click.stop="menuFor = menuFor === p.id ? 0 : p.id">⋮</button>
          <div v-if="menuFor === p.id" class="dropdown pmenu" @click.stop>
            <div class="header">View</div>
            <a @click="openTasks(p)">Tasks</a>
            <a @click="router.push({ path: `/a/${app}/m/project.task`, query: { t: p.name, view: 'pivot', f: `project_id=${p.id}`, fl: p.name, ctx: 'rows=stage_id&cols=user_id&measures=__count,allocated_hours' } })">Tasks Analysis</a>
            <template v-if="canWrite"><div class="sep" /><div class="header">Settings</div><a @click="openForm(p)">Edit</a>
              <div class="colors"><span v-for="(c, i) in COLORS" :key="i" class="sw" :class="{ on: (p.color ?? 0) === i }" :style="{ background: c || 'transparent' }" @click="patch(p, { color: i }); menuFor = 0" /></div></template>
          </div>
        </div>
        <div v-if="p.date_start || p.date" class="dates">📅 {{ fmtDate(p.date_start) }} <template v-if="p.date">→ {{ fmtDate(p.date) }}</template></div>
        <div v-if="tagList(p.tag_names).length" class="tags"><span v-for="t in tagList(p.tag_names)" :key="t" class="tag" :class="'c' + (t.length % 8)">{{ t }}</span></div>
        <div class="foot" @click.stop>
          <a class="cnt" @click="openTasks(p)"><b>{{ p.open_task_count }}</b> {{ p.label_tasks || 'Tasks' }}</a>
          <span class="sp" />
          <span class="st" :title="STATUS[p.last_update_status]?.label" @click="canWrite && (statusFor = statusFor === p.id ? 0 : p.id)">
            <i :style="{ background: STATUS[p.last_update_status]?.color }" />{{ p.last_update_status === 'to_define' ? '' : STATUS[p.last_update_status]?.label }}
          </span>
          <div v-if="statusFor === p.id" class="dropdown smenu">
            <a v-for="(s, k) in STATUS" :key="k" @click="patch(p, { last_update_status: k }); statusFor = 0"><i class="dot" :style="{ background: s.color }" />{{ s.label }}</a>
          </div>
          <span v-if="p.user_id" class="av" :title="p.user_id_name" :style="{ background: `hsl(${hue(p.user_id_name)} 45% 38%)` }">{{ initials(p.user_id_name) }}</span>
        </div>
      </article>
      <div v-if="!shown.length && creating === null" class="empty-state"><div class="big">📁</div><h3>No projects found</h3><p>Create projects to organize your tasks.</p></div>
    </div>
  </div>
</template>

<style scoped>
.pk { display: flex; flex-direction: column; flex: 1; min-height: 0; }
.cp { display: flex; align-items: center; gap: 12px; padding: 8px 16px; background: var(--surface); border-bottom: 1px solid var(--border); min-height: 60px; }
.search { flex: 0 1 420px; display: flex; align-items: center; gap: 4px; border: 1px solid var(--border); border-radius: 4px; padding: 2px 4px; background: #000; }
.search input { flex: 1; min-width: 80px; border: 0; } .mag { padding: 0 4px; opacity: .7; }
.facet { display: inline-flex; align-items: center; background: var(--btn2); border-radius: 3px; font-size: 13px; overflow: hidden; }
.facet b { background: var(--primary); color: #fff; padding: 1px 6px; font-weight: 400; } .facet i { font-style: normal; padding: 0 6px; cursor: pointer; opacity: .7; }
.fav-toggle { color: var(--muted); cursor: pointer; font-size: 13px; } .fav-toggle.on { color: #f3cc00; }
.sp { flex: 1; }
.switch { display: flex; } .switch .btn { border-radius: 0; } .switch .btn:first-child { border-radius: 4px 0 0 4px; } .switch .btn:last-child { border-radius: 0 4px 4px 0; }
.switch .btn.on { background: var(--arrow-cur); color: #fff; border-color: var(--link); }
.alert { background: #2a0e0e; color: #ffc9c9; padding: 6px 16px; }
.grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(300px, 1fr)); gap: 12px; padding: 16px; overflow: auto; align-content: start; }
.card { position: relative; background: var(--surface2); border: 1px solid var(--border); border-left: 3px solid var(--cc, transparent); border-radius: 8px; padding: 12px 14px; cursor: pointer;
  display: flex; flex-direction: column; gap: 8px; min-height: 130px; transition: border-color .12s, box-shadow .12s, transform .12s; animation: pop .18s both; }
.card:hover { border-color: #3a3a45; box-shadow: 0 8px 24px #000b; transform: translateY(-1px); }
.top { display: flex; gap: 8px; align-items: flex-start; position: relative; }
.star { font-size: 18px; line-height: 1.1; color: var(--muted); cursor: pointer; } .star.on { color: #f3cc00; }
.nm { flex: 1; min-width: 0; } .t { font-weight: 600; color: var(--text-strong); font-size: 15px; line-height: 1.3; } .sub { color: var(--muted); font-size: 13px; }
.dots { background: none; border: 0; color: var(--muted); font-size: 18px; padding: 0 4px; border-radius: 4px; opacity: 0; } .card:hover .dots { opacity: 1; } .dots:hover { background: var(--hover); }
.pmenu { right: 0; top: 26px; min-width: 200px; cursor: default; z-index: 5; }
.colors { display: flex; flex-wrap: wrap; gap: 4px; padding: 6px 16px 8px; }
.sw { width: 18px; height: 18px; border-radius: 3px; border: 1px solid var(--border); cursor: pointer; } .sw.on { outline: 2px solid var(--link); }
.dates { color: var(--muted); font-size: 13px; }
.foot { position: relative; display: flex; align-items: center; gap: 10px; margin-top: auto; }
.cnt { color: var(--link); cursor: pointer; font-size: 13px; } .cnt b { font-size: 15px; }
.st { display: inline-flex; align-items: center; gap: 5px; font-size: 12px; color: var(--muted); cursor: pointer; } .st i { width: 10px; height: 10px; border-radius: 50%; }
.smenu { right: 0; top: 26px; min-width: 150px; cursor: default; z-index: 5; } .dot { display: inline-block; width: 9px; height: 9px; border-radius: 50%; margin-right: 8px; }
.av { width: 24px; height: 24px; border-radius: 50%; display: grid; place-items: center; color: #fff; font-size: 10px; font-weight: 600; }
.new { cursor: default; border-color: var(--primary); } .new input { border-bottom: 1px solid var(--border); padding: 4px 0; } .row { display: flex; gap: 6px; }
.empty-state { grid-column: 1 / -1; }
</style>
