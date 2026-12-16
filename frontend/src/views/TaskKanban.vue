<script setup lang="ts">
// Project tasks kanban (Odoo project.task kanban). ?project=ID groups by the project's stages;
// ?mine=1 is "My Tasks", grouped by personal stage. Drag & drop, quick create, folding, stage
// management, state bubble menu, priority star, activities and assignee avatar.
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, type ModelMeta, type Row } from '../api'
import { fmtDate } from '../format'
import { state as session } from '../store'
import { activityBus, activityChanged, dueLabel, stateOf, typeIcon } from '../activity'
import ActivityDialog from './ActivityDialog.vue'

const route = useRoute(), router = useRouter()
const app = route.params.app as string
const projectId = Number(route.query.project) || 0
const mine = !projectId
const title = mine ? 'My Tasks' : String(route.query.t || 'Tasks')

const meta = ref<ModelMeta>(), stageMeta = ref<ModelMeta>()
const stages = ref<Row[]>([]), tasks = ref<Row[]>([]), users = ref<Row[]>([])
const q = ref(''), msg = ref(''), hideClosed = ref(true)

const PERSONAL = [{ id: 'inbox', name: 'Inbox' }, { id: 'today', name: 'Today' }, { id: 'week', name: 'This Week' }, { id: 'month', name: 'This Month' },
  { id: 'later', name: 'Later' }, { id: 'done', name: 'Done', fold: true }, { id: 'cancel', name: 'Cancelled', fold: true }]
const STATES: Record<string, { label: string; icon: string; cls: string }> = {
  '01_in_progress': { label: 'In Progress', icon: '◯', cls: 'prog' }, '02_changes_requested': { label: 'Changes Requested', icon: '!', cls: 'chg' },
  '03_approved': { label: 'Approved', icon: '✓', cls: 'appr' }, '1_done': { label: 'Done', icon: '✔', cls: 'done' }, '1_canceled': { label: 'Cancelled', icon: '✕', cls: 'canc' },
}

async function load() {
  const fs = mine ? [`user_id=${session.uid}`] : [`project_id=${projectId}`]
  try { tasks.value = (await api.list('project.task', q.value, fs)).sort((a, b) => (a.sequence ?? 0) - (b.sequence ?? 0) || a.id - b.id); msg.value = '' }
  catch (e: any) { msg.value = e.message }
}
async function loadStages() {
  if (!mine) stages.value = (await api.list('project.task.type', '', [`project_id=${projectId}`])).sort((a, b) => (a.sequence ?? 0) - (b.sequence ?? 0) || a.id - b.id)
}
onMounted(async () => {
  meta.value = await api.meta('project.task')
  stageMeta.value = await api.meta('project.task.type').catch(() => undefined)
  users.value = await api.list('res.users').catch(() => [])
  await loadStages(); await load()
})
watch(() => activityBus.tick, load)

type Col = { key: string; label: string; stage?: Row; personal?: string; fold: boolean; rows: Row[] }
const visible = computed(() => tasks.value.filter((t) => !mine || !hideClosed.value || !['1_done', '1_canceled'].includes(t.state) || ['done', 'cancel'].includes(t.personal_stage)))
const cols = computed<Col[]>(() => mine
  ? PERSONAL.map((p) => ({ key: 'p' + p.id, label: p.name, personal: p.id, fold: !!p.fold, rows: visible.value.filter((t) => (t.personal_stage || 'inbox') === p.id) }))
  : stages.value.map((s) => ({ key: 's' + s.id, label: s.name, stage: s, fold: !!s.fold, rows: visible.value.filter((t) => t.stage_id === s.id) })))

const folded = ref<Set<string>>(new Set(JSON.parse(localStorage.getItem('task:fold') || '[]')))
const isFolded = (c: Col) => folded.value.has(c.key) || (c.fold && !folded.value.has('!' + c.key))
function toggleFold(c: Col) {
  const f = new Set(folded.value)
  if (isFolded(c)) { f.delete(c.key); if (c.fold) f.add('!' + c.key) } else { f.add(c.key); f.delete('!' + c.key) }
  folded.value = f; localStorage.setItem('task:fold', JSON.stringify([...f]))
}

// ---- drag & drop ----
const canWrite = computed(() => meta.value?.access?.write !== false)
const dragId = ref<number | null>(null), over = ref('')
async function drop(c: Col) {
  const t = tasks.value.find((x) => x.id === dragId.value)
  over.value = ''; dragId.value = null
  if (!t || !canWrite.value) return
  const patch: Row = c.stage ? { stage_id: c.stage.id } : { personal_stage: c.personal }
  if (c.stage ? t.stage_id === c.stage.id : t.personal_stage === c.personal) return
  await save(t, patch)
}
async function save(t: Row, patch: Row) {
  Object.assign(t, patch)
  try { await api.update('project.task', t.id, patch); Object.assign(t, await api.get('project.task', t.id)) }
  catch (e: any) { msg.value = e.message; await load() }
}

// ---- quick create ----
const quick = ref<{ col: string; name: string; user_id: number | null } | null>(null)
async function addQuick(c: Col, edit = false) {
  const v = quick.value
  if (!v || !v.name.trim()) return
  const body: Row = { name: v.name.trim(), user_id: v.user_id, state: '01_in_progress' }
  if (c.stage) { body.project_id = projectId; body.stage_id = c.stage.id } else body.personal_stage = c.personal
  try {
    const r = await api.create('project.task', body)
    if (edit) return openTask(r.id)
    quick.value = { col: c.key, name: '', user_id: v.user_id }; await load()
  } catch (e: any) { msg.value = e.message }
}

// ---- stages ----
const canStage = computed(() => !mine && stageMeta.value?.access?.create !== false && !!stageMeta.value)
const newStage = ref<string | null>(null), colMenu = ref('')
async function addStage() {
  const name = (newStage.value ?? '').trim()
  if (!name) { newStage.value = null; return }
  const seq = Math.max(0, ...stages.value.map((s) => s.sequence ?? 0)) + 1
  try { await api.create('project.task.type', { name, sequence: seq, project_id: projectId }); newStage.value = null; await loadStages() } catch (e: any) { msg.value = e.message }
}
async function deleteStage(c: Col) {
  colMenu.value = ''
  if (c.rows.length) { msg.value = 'Move the tasks of this stage before deleting it.'; return }
  if (!confirm(`Delete stage "${c.label}"?`)) return
  try { await api.remove('project.task.type', c.stage!.id); await loadStages() } catch (e: any) { msg.value = e.message }
}

// ---- card bits ----
const openTask = (id: number) => router.push({ path: `/a/${app}/m/project.task/${id}`, query: { t: title } })
const stateMenu = ref(0), actOpen = ref(0), actList = ref<Row[]>([]), actDialog = ref<{ id: number; activity: Row | null } | null>(null)
async function toggleActs(t: Row) {
  if (actOpen.value === t.id) { actOpen.value = 0; return }
  actOpen.value = t.id; actList.value = await api.activities('project.task', t.id).catch(() => [])
}
async function markDone(a: Row) { await api.activityDone(a.id); actOpen.value = 0; activityChanged() }
const initials = (n?: string) => (n ?? '?').split(' ').map((w) => w[0]).slice(0, 2).join('').toUpperCase()
const hue = (n?: string) => [...(n ?? '')].reduce((h, c) => (h * 31 + c.charCodeAt(0)) % 360, 11)
const tagList = (t?: string) => String(t ?? '').split(',').map((x) => x.trim()).filter(Boolean)
const late = (t: Row) => t.date_deadline && t.date_deadline < new Date().toLocaleDateString('sv-SE') && !['1_done', '1_canceled'].includes(t.state)
const COLORS = ['', '#f06050', '#f4a460', '#f7cd1f', '#6cc1ed', '#814968', '#eb7e7f', '#2c8397', '#475577', '#d6145f', '#30c381', '#9365b8']
</script>

<template>
  <div class="tk" @click="stateMenu = 0; actOpen = 0; colMenu = ''">
    <div class="cp">
      <button v-if="meta?.access?.create !== false" class="btn primary" @click.stop="cols[0] && (quick = { col: cols[0].key, name: '', user_id: session.uid })">New</button>
      <div class="crumbs">
        <router-link v-if="!mine" :to="`/a/${app}/v/projects`" class="link">Projects</router-link>
        <span class="current big">{{ title }}</span>
      </div>
      <div class="search">
        <span class="mag">🔍</span>
        <span v-if="mine" class="facet"><b>⏷</b>My Tasks</span>
        <span v-if="mine && hideClosed" class="facet"><b>⏷</b>Open Tasks<i @click="hideClosed = false">✕</i></span>
        <input v-model="q" placeholder="Search..." @keyup.enter="load" />
      </div>
      <span class="sp" />
      <div class="switch"><button class="btn on" title="Kanban">▥</button>
        <button class="btn" title="List" @click="router.push({ path: `/a/${app}/m/project.task`, query: { t: title, view: 'list', f: mine ? `user_id=${session.uid}` : `project_id=${projectId}`, fl: mine ? session.user : title } })">☰</button></div>
    </div>
    <div v-if="msg" class="alert">{{ msg }} <a class="link" @click="msg = ''">✕</a></div>

    <div class="board">
      <section v-for="c in cols" :key="c.key" class="col" :class="{ folded: isFolded(c), over: over === c.key }"
        @dragover.prevent="over = c.key" @dragleave="over === c.key && (over = '')" @drop.prevent="drop(c)">
        <div v-if="isFolded(c)" class="fold-v" @click="toggleFold(c)"><span>{{ c.label }}</span><b>{{ c.rows.length }}</b></div>
        <template v-else>
          <header>
            <span class="cname" @click="toggleFold(c)">{{ c.label }}</span><span class="cnt">{{ c.rows.length }}</span>
            <span class="sp" />
            <button v-if="c.stage && canStage" class="ic" title="Settings" @click.stop="colMenu = colMenu === c.key ? '' : c.key">⚙</button>
            <button v-if="meta?.access?.create !== false" class="ic plus" title="Quick add" @click.stop="quick = { col: c.key, name: '', user_id: session.uid }">+</button>
            <div v-if="colMenu === c.key" class="dropdown cmenu" @click.stop>
              <a @click="toggleFold(c); colMenu = ''">Fold</a>
              <a @click="router.push({ path: `/a/${app}/m/project.task.type/${c.stage!.id}`, query: { t: 'Task Stages' } })">Edit</a>
              <a @click="deleteStage(c)">Delete</a>
            </div>
          </header>
          <div class="bar"><span v-for="k in ['01_in_progress', '02_changes_requested', '03_approved', '1_done']" :key="k" :class="STATES[k].cls"
            :style="{ flex: c.rows.filter((t) => t.state === k).length }" :title="`${STATES[k].label}: ${c.rows.filter((t) => t.state === k).length}`" /></div>

          <div v-if="quick?.col === c.key" class="card quick" @click.stop>
            <input v-model="quick.name" placeholder="Task Title" autofocus @keyup.enter="addQuick(c)" @keyup.esc="quick = null" />
            <select v-model="quick.user_id"><option :value="null">Unassigned</option><option v-for="u in users" :key="u.id" :value="u.id">{{ u.name }}</option></select>
            <div class="qbtn"><button class="btn primary" @click="addQuick(c)">Add</button><button class="btn" @click="addQuick(c, true)">Edit</button><button class="btn icon" title="Discard" @click="quick = null">🗑</button></div>
          </div>

          <div class="cards">
            <article v-for="t in c.rows" :key="t.id" class="card" :class="{ dragging: dragId === t.id, closed: ['1_done', '1_canceled'].includes(t.state) }"
              :style="{ '--cc': COLORS[t.color] || 'transparent' }" :draggable="canWrite" @dragstart="dragId = t.id" @dragend="dragId = null; over = ''" @click="openTask(t.id)">
              <div class="t">{{ t.name }}</div>
              <div v-if="mine && t.project_id_name" class="pn">{{ t.project_id_name }}</div>
              <div v-else-if="mine" class="pn private">🔒 Private</div>
              <div v-if="tagList(t.tag_names).length" class="tags"><span v-for="g in tagList(t.tag_names)" :key="g" class="tag" :class="'c' + (g.length % 8)">{{ g }}</span></div>
              <div v-if="t.date_deadline" class="dl" :class="{ late: late(t) }">📅 {{ fmtDate(t.date_deadline) }}</div>
              <div class="foot" @click.stop>
                <span class="star" :class="{ on: t.priority === '1' }" :title="t.priority === '1' ? 'High' : 'Low'" @click="canWrite && save(t, { priority: t.priority === '1' ? '0' : '1' })">{{ t.priority === '1' ? '★' : '☆' }}</span>
                <span class="act" :class="t.activity_state || 'none'" :title="t.activity_summary || 'Schedule an activity'" @click="toggleActs(t)">🕓</span>
                <div v-if="actOpen === t.id" class="dropdown actpop">
                  <div v-for="a in actList" :key="a.id" class="pa">
                    <div class="header">{{ typeIcon(a.activity_type_id_name) }} {{ a.activity_type_id_name || 'Activity' }}</div>
                    <div class="meta">{{ a.summary }}<br /><b :class="'s-' + stateOf(a.date_deadline)">{{ dueLabel(a.date_deadline) }}</b> · {{ a.user_id_name }}</div>
                    <div class="row2"><a @click="markDone(a)">✓ Mark Done</a><a @click="actDialog = { id: t.id, activity: a }; actOpen = 0">✎ Edit</a></div>
                  </div>
                  <div v-if="!actList.length" class="meta">No activity planned.</div>
                  <div class="sep" /><a @click="actDialog = { id: t.id, activity: null }; actOpen = 0">+ Schedule an activity</a>
                </div>
                <span class="sp" />
                <span v-if="t.allocated_hours" class="hrs">{{ t.allocated_hours }}h</span>
                <span class="state" :class="STATES[t.state]?.cls" :title="STATES[t.state]?.label" @click="canWrite && (stateMenu = stateMenu === t.id ? 0 : t.id)">{{ STATES[t.state]?.icon }}</span>
                <div v-if="stateMenu === t.id" class="dropdown smenu">
                  <a v-for="(s, k) in STATES" :key="k" :class="{ on: t.state === k }" @click="save(t, { state: k }); stateMenu = 0"><span class="state sm" :class="s.cls">{{ s.icon }}</span>{{ s.label }}</a>
                </div>
                <span v-if="t.user_id" class="av" :title="t.user_id_name" :style="{ background: `hsl(${hue(t.user_id_name)} 45% 38%)` }">{{ initials(t.user_id_name) }}</span>
              </div>
            </article>
            <div v-if="!c.rows.length && quick?.col !== c.key" class="hint">Drop tasks here</div>
          </div>
        </template>
      </section>
      <section v-if="canStage" class="col addcol">
        <div v-if="newStage === null" class="addst" @click.stop="newStage = ''">+ Stage</div>
        <div v-else class="card quick" @click.stop><input v-model="newStage" placeholder="Stage..." autofocus @keyup.enter="addStage" @keyup.esc="newStage = null" />
          <div class="qbtn"><button class="btn primary" @click="addStage">Add</button><button class="btn" @click="newStage = null">Discard</button></div></div>
      </section>
    </div>
    <ActivityDialog v-if="actDialog" model="project.task" :id="actDialog.id" :activity="actDialog.activity" @close="actDialog = null" />
  </div>
</template>

<style scoped>
.tk { display: flex; flex-direction: column; flex: 1; min-height: 0; }
.cp { display: flex; align-items: center; gap: 12px; padding: 8px 16px; background: var(--surface); border-bottom: 1px solid var(--border); min-height: 60px; }

.search { flex: 0 1 460px; display: flex; align-items: center; gap: 4px; border: 1px solid var(--border); border-radius: 4px; padding: 2px 4px; background: #000; }
.search input { flex: 1; min-width: 80px; border: 0; } .mag { padding: 0 4px; opacity: .7; }
.facet { display: inline-flex; align-items: center; background: var(--btn2); border-radius: 3px; font-size: 13px; overflow: hidden; }
.facet b { background: var(--primary); color: #fff; padding: 1px 6px; font-weight: 400; } .facet i { font-style: normal; padding: 0 6px; cursor: pointer; opacity: .7; }
.facet > :nth-child(2):not(i) { padding: 0 6px; }
.sp { flex: 1; }
.switch { display: flex; } .switch .btn { border-radius: 0; } .switch .btn:first-child { border-radius: 4px 0 0 4px; } .switch .btn:last-child { border-radius: 0 4px 4px 0; }
.switch .btn.on { background: var(--arrow-cur); color: #fff; border-color: var(--link); }
.alert { background: #2a0e0e; color: #ffc9c9; padding: 6px 16px; }
.board { flex: 1; display: flex; overflow: auto; padding-bottom: 12px; min-height: 0; }
.col { flex: 0 0 300px; display: flex; flex-direction: column; padding: 0 8px; border-right: 1px solid #ffffff08; min-height: 100%; transition: background .12s; }
.col.over { background: #19d3c10d; box-shadow: inset 0 0 0 1px #19d3c140; }
.col.folded { flex: 0 0 44px; cursor: pointer; padding: 0; }
.fold-v { writing-mode: vertical-rl; display: flex; align-items: center; gap: 10px; padding: 14px 0; margin: 0 auto; font-weight: 500; }
.fold-v b { writing-mode: horizontal-tb; font-weight: 400; font-size: 12px; background: var(--btn2); border-radius: 10px; padding: 0 6px; }
header { position: sticky; top: 0; z-index: 2; background: var(--bg); display: flex; align-items: center; gap: 6px; padding: 12px 2px 4px; }
.cname { font-size: 16px; font-weight: 500; color: var(--text-strong); cursor: pointer; } .cnt { color: var(--muted); font-size: 13px; }
.ic { background: none; border: 0; color: var(--muted); font-size: 14px; padding: 2px 6px; border-radius: 4px; opacity: 0; }
.col:hover .ic, .ic.plus { opacity: 1; } .ic:hover { background: var(--hover); color: var(--text); } .ic.plus { font-size: 18px; line-height: 1; }
.cmenu { right: 30px; top: 38px; min-width: 120px; }
.bar { display: flex; height: 6px; border-radius: 3px; overflow: hidden; background: #1d1d23; gap: 1px; margin: 2px 2px 10px; }
.prog { background: #6b6b75; } .chg { background: var(--danger); } .appr { background: var(--success); } .done { background: #9887ef; } .canc { background: #3a3a45; }
.cards { display: flex; flex-direction: column; gap: 8px; }
.card { position: relative; background: var(--surface2); border: 1px solid var(--border); border-left: 3px solid var(--cc, transparent); border-radius: 6px; padding: 10px 12px; cursor: pointer;
  display: flex; flex-direction: column; gap: 4px; transition: border-color .12s, box-shadow .12s; animation: pop .18s both; }
.card:hover { border-color: #3a3a45; box-shadow: 0 6px 20px #000a; }
.card.dragging { opacity: .45; transform: rotate(1.5deg); } .card.closed .t { text-decoration: line-through; color: var(--muted); }
.t { font-weight: 600; color: var(--text-strong); line-height: 1.3; } .pn { color: var(--muted); font-size: 13px; } .pn.private { font-style: italic; }
.dl { font-size: 12px; color: var(--muted); } .dl.late { color: var(--danger); }
.foot { position: relative; display: flex; align-items: center; gap: 8px; margin-top: 4px; }
.star { color: var(--muted); font-size: 16px; cursor: pointer; } .star.on { color: #f3cc00; }
.act { cursor: pointer; font-size: 14px; filter: grayscale(1); opacity: .5; }
.act.planned, .act.today, .act.overdue { filter: none; opacity: 1; color: transparent; }
.act.planned { text-shadow: 0 0 0 var(--success); } .act.today { text-shadow: 0 0 0 var(--warning); } .act.overdue { text-shadow: 0 0 0 var(--danger); }
.actpop { left: 30px; top: 20px; min-width: 250px; cursor: default; z-index: 5; } .pa { padding: 4px 0; } .pa + .pa { border-top: 1px solid var(--border); }
.row2 { display: flex; } .row2 a { flex: 1; }
.s-overdue { color: var(--danger); } .s-today { color: var(--warning); } .s-planned { color: var(--success); }
.hrs { font-size: 12px; color: var(--muted); }
.state { width: 20px; height: 20px; border-radius: 50%; display: grid; place-items: center; font-size: 11px; font-weight: 700; color: #000; cursor: pointer; flex: none; }
.state.prog { background: transparent; color: var(--muted); border: 1.5px solid #6b6b75; font-size: 9px; }
.state.sm { width: 16px; height: 16px; font-size: 9px; margin-right: 8px; display: inline-grid; vertical-align: middle; }
.smenu { right: 0; top: 26px; min-width: 190px; cursor: default; z-index: 5; } .smenu a.on { color: var(--link); }
.av { width: 22px; height: 22px; border-radius: 50%; display: grid; place-items: center; color: #fff; font-size: 10px; font-weight: 600; }
.hint { color: var(--muted); font-size: 13px; text-align: center; padding: 18px 0; border: 1px dashed var(--border); border-radius: 6px; opacity: 0; transition: opacity .12s; }
.col.over .hint, .col:hover .hint { opacity: 1; }
.quick { cursor: default; gap: 8px; margin-bottom: 8px; border-color: var(--primary); } .quick input, .quick select { border-bottom: 1px solid var(--border); padding: 3px 0; }
.qbtn { display: flex; gap: 6px; }
.addcol { flex-basis: 220px; padding-top: 12px; }
.addst { color: var(--muted); cursor: pointer; padding: 8px 10px; border-radius: 6px; } .addst:hover { background: var(--hover); color: var(--text); }
</style>
