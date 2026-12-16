<script setup lang="ts">
// Odoo "activity" view: documents as rows, activity types as columns; each cell shows the
// nearest activity coloured by state. Opened from the systray clock and "My Activities".
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, type Row } from '../api'
import { activityBus, activityChanged, dueLabel, stateOf, typeIcon } from '../activity'
import ActivityDialog from './ActivityDialog.vue'

const route = useRoute(), router = useRouter()
const model = ref(String(route.query.model ?? ''))
const all = ref(!!route.query.all)
const stateF = ref(String(route.query.state ?? ''))
const acts = ref<Row[]>([]), q = ref(''), cell = ref(''), feedback = ref('')
const dialog = ref<{ model: string; id: number; activity: Row | null } | null>(null)

async function load() { acts.value = await api.activityList(model.value, all.value) }
onMounted(load)
watch(() => activityBus.tick, load)
watch([model, all], load)

const filtered = computed(() => acts.value.filter((a) => (!stateF.value || stateOf(a.date_deadline) === stateF.value)
  && (!q.value || `${a.res_name} ${a.summary} ${a.user_id_name}`.toLowerCase().includes(q.value.toLowerCase()))))
const models = computed(() => [...new Map(acts.value.map((a) => [a.res_model, a.res_model_name])).entries()])
const types = computed(() => [...new Map(filtered.value.map((a) => [a.activity_type_id ?? 0, a.activity_type_id_name ?? 'Other'])).entries()])
type RowDoc = { key: string; model: string; id: number; name: string; modelName: string; cells: Record<number, Row[]> }
const docs = computed<RowDoc[]>(() => {
  const m = new Map<string, RowDoc>()
  for (const a of filtered.value) {
    const k = `${a.res_model}:${a.res_id}`
    if (!m.has(k)) m.set(k, { key: k, model: a.res_model, id: a.res_id, name: a.res_name, modelName: a.res_model_name, cells: {} })
    ;(m.get(k)!.cells[a.activity_type_id ?? 0] ??= []).push(a)
  }
  return [...m.values()].sort((x, y) => (first(x)?.date_deadline ?? '').localeCompare(first(y)?.date_deadline ?? ''))
})
const first = (d: RowDoc) => Object.values(d.cells).flat().sort((a, b) => a.date_deadline.localeCompare(b.date_deadline))[0]
const counts = computed(() => ({ overdue: 0, today: 0, planned: 0, ...Object.fromEntries(['overdue', 'today', 'planned'].map((k) => [k, acts.value.filter((a) => stateOf(a.date_deadline) === k).length])) }))
const totals = (tid: number) => { const xs = filtered.value.filter((a) => (a.activity_type_id ?? 0) === tid); return ['overdue', 'today', 'planned'].map((k) => ({ k, n: xs.filter((a) => stateOf(a.date_deadline) === k).length })) }

function openDoc(d: RowDoc) {
  const app = String(route.params.app)
  router.push({ path: `/a/${app}/m/${d.model}/${d.id}`, query: { t: 'Activities' } })
}
async function done(a: Row) { await api.activityDone(a.id, feedback.value); feedback.value = ''; cell.value = ''; activityChanged() }
const title = computed(() => (all.value ? 'Activities' : 'My Activities') + (model.value ? ` · ${models.value.find(([m]) => m === model.value)?.[1] ?? model.value}` : ''))
</script>

<template>
  <div class="av-page" @click="cell = ''">
    <div class="cp">
      <div class="crumbs"><span class="current big">{{ title }}</span></div>
      <div class="search">
        <span class="mag">🔍</span>
        <span v-if="!all" class="facet"><b>⏷</b>My Activities<i @click="all = true">✕</i></span>
        <span v-if="stateF" class="facet"><b>⏷</b>{{ { overdue: 'Late', today: 'Today', planned: 'Future' }[stateF] }}<i @click="stateF = ''">✕</i></span>
        <input v-model="q" placeholder="Search..." />
      </div>
      <span class="sp" />
      <div class="pills">
        <a :class="{ on: !all }" @click="all = !all">Mine</a>
        <a v-for="k in (['overdue', 'today', 'planned'] as const)" :key="k" :class="[k, { on: stateF === k }]" @click="stateF = stateF === k ? '' : k">
          {{ { overdue: 'Late', today: 'Today', planned: 'Future' }[k] }} <b>{{ counts[k] }}</b></a>
      </div>
      <select v-model="model" class="msel"><option value="">All documents</option><option v-for="[m, n] in models" :key="m" :value="m">{{ n }}</option></select>
    </div>

    <div v-if="!docs.length" class="empty-state"><div class="big">🎉</div><h3>No activities</h3><p>Nothing planned here. Schedule activities from the chatter of any document.</p></div>
    <div v-else class="wrap">
      <table class="matrix">
        <thead>
          <tr><th class="doc">Document</th>
            <th v-for="[tid, tn] in types" :key="tid">
              <div class="th">{{ typeIcon(tn) }} {{ tn }}</div>
              <div class="tbar"><span v-for="s in totals(tid)" :key="s.k" v-show="s.n" :class="s.k" :style="{ flex: s.n }" /></div>
            </th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="d in docs" :key="d.key">
            <td class="doc"><a class="link" @click="openDoc(d)">{{ d.name }}</a><small>{{ d.modelName }}</small></td>
            <td v-for="[tid] in types" :key="tid" class="cellw" @click.stop>
              <template v-if="d.cells[tid]">
                <div class="cellv" :class="stateOf(d.cells[tid][0].date_deadline)" @click="cell = cell === d.key + tid ? '' : d.key + tid">
                  {{ dueLabel(d.cells[tid][0].date_deadline) }}<span v-if="d.cells[tid].length > 1" class="more">+{{ d.cells[tid].length - 1 }}</span>
                </div>
                <div v-if="cell === d.key + tid" class="dropdown pop">
                  <div v-for="a in d.cells[tid]" :key="a.id" class="pa">
                    <div><b :class="'s-' + stateOf(a.date_deadline)">{{ dueLabel(a.date_deadline) }}</b> · {{ a.user_id_name }}</div>
                    <div class="ps">{{ a.summary || a.activity_type_id_name }}</div>
                    <textarea v-model="feedback" rows="2" placeholder="Write Feedback" />
                    <div class="pb"><button class="btn primary sm" @click="done(a)">Mark Done</button>
                      <button class="btn sm" @click="dialog = { model: d.model, id: d.id, activity: a }; cell = ''">Edit</button></div>
                  </div>
                </div>
              </template>
              <a v-else class="add" title="Schedule an activity" @click="dialog = { model: d.model, id: d.id, activity: null }">+</a>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <ActivityDialog v-if="dialog" :model="dialog.model" :id="dialog.id" :activity="dialog.activity" @close="dialog = null" />
  </div>
</template>

<style scoped>
.av-page { display: flex; flex-direction: column; flex: 1; min-height: 0; }
.cp { display: flex; align-items: center; gap: 12px; padding: 8px 16px; background: var(--surface); border-bottom: 1px solid var(--border); min-height: 60px; flex-wrap: wrap; }
.search { flex: 0 1 420px; display: flex; align-items: center; gap: 4px; border: 1px solid var(--border); border-radius: 4px; padding: 2px 4px; background: #000; }
.search input { flex: 1; min-width: 80px; border: 0; } .mag { padding: 0 4px; opacity: .7; }
.facet { display: inline-flex; align-items: center; background: var(--btn2); border-radius: 3px; font-size: 13px; overflow: hidden; }
.facet b { background: var(--primary); color: #fff; padding: 1px 6px; font-weight: 400; } .facet i { font-style: normal; padding: 0 6px; cursor: pointer; opacity: .7; }
.sp { flex: 1; }
.pills { display: flex; gap: 4px; } .pills a { padding: 3px 10px; border-radius: 14px; border: 1px solid var(--border); cursor: pointer; font-size: 13px; }
.pills a b { margin-left: 2px; } .pills a.on { background: var(--hover); border-color: var(--link); }
.pills .overdue b { color: var(--danger); } .pills .today b { color: var(--warning); } .pills .planned b { color: var(--success); }
.msel { border: 1px solid var(--border); border-radius: 4px; padding: 3px 6px; }
.wrap { overflow: auto; padding: 0 0 16px; }
.matrix { border-collapse: collapse; min-width: 100%; }
.matrix th, .matrix td { border-bottom: 1px solid var(--border); padding: 8px 12px; text-align: left; }
.matrix th { position: sticky; top: 0; background: var(--surface); z-index: 1; font-weight: 600; min-width: 150px; }
.th { color: var(--text-strong); white-space: nowrap; }
.tbar { display: flex; height: 4px; margin-top: 6px; border-radius: 2px; overflow: hidden; background: #1d1d23; }
.tbar .overdue { background: var(--danger); } .tbar .today { background: var(--warning); } .tbar .planned { background: var(--success); }
.doc { min-width: 260px; } td.doc { display: flex; flex-direction: column; } td.doc small { color: var(--muted); font-size: 12px; }
tbody tr:hover { background: var(--hover); }
.cellw { position: relative; }
.cellv { display: inline-block; padding: 2px 10px; border-radius: 4px; font-size: 13px; cursor: pointer; color: #000; font-weight: 600; }
.cellv.overdue { background: var(--danger); } .cellv.today { background: var(--warning); } .cellv.planned { background: var(--success); }
.more { margin-left: 6px; font-weight: 400; }
.add { opacity: 0; color: var(--muted); cursor: pointer; font-size: 18px; } tr:hover .add { opacity: 1; }
.pop { top: 32px; left: 0; width: 280px; padding: 8px 12px; cursor: default; }
.pa + .pa { border-top: 1px solid var(--border); margin-top: 8px; padding-top: 8px; }
.ps { color: var(--text-strong); margin: 2px 0 6px; }
.pa textarea { width: 100%; border: 1px solid var(--border); border-radius: 4px; padding: 4px 6px; background: var(--bg); }
.pb { display: flex; gap: 6px; margin-top: 6px; } .btn.sm { padding: 2px 10px; font-size: 13px; }
.s-overdue { color: var(--danger); } .s-today { color: var(--warning); } .s-planned { color: var(--success); }
</style>
