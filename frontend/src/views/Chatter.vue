<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { api, type Row } from '../api'
import { activityBus, activityChanged, dueLabel, stateOf, typeIcon } from '../activity'
import ActivityDialog from './ActivityDialog.vue'

const props = defineProps<{ model: string; id: string }>()
const msgs = ref<Row[]>([])
const mode = ref<'' | 'message' | 'note'>('')
const body = ref('')

const emit = defineEmits<{ (e: 'changed'): void }>()
const acts = ref<Row[]>([])
async function load() {
  ;[msgs.value, acts.value] = await Promise.all([api.chatter(props.model, props.id), api.activities(props.model, props.id).catch(() => [])])
}
onMounted(load)
watch(() => activityBus.tick, () => { load(); emit('changed') })

// activities (Odoo: "Planned Activities" above the thread)
const dialog = ref<{ activity: Row | null } | null>(null)
const showActs = ref(true), openInfo = ref(0), doneFor = ref(0), feedback = ref('')
async function markDone(a: Row, next = false) {
  await api.activityDone(a.id, feedback.value.trim())
  doneFor.value = 0; feedback.value = ''
  activityChanged()
  if (next) dialog.value = { activity: null }
}
async function cancelAct(a: Row) { await api.activityCancel(a.id); activityChanged() }
const fmtD = (d: string) => new Date(d.slice(0, 10) + 'T00:00:00').toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric' })
const initial = (n?: string) => (n ?? '?').trim()[0]?.toUpperCase() ?? '?'
const hue = (n?: string) => [...(n ?? '')].reduce((h, c) => (h * 31 + c.charCodeAt(0)) % 360, 11)

async function send() {
  if (!body.value.trim() || !mode.value) return
  await api.post(props.model, props.id, body.value.trim(), mode.value)
  body.value = ''; mode.value = ''
  await load()
}
const day = (d: string) => new Date(d).toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric' })
const time = (d: string) => new Date(d).toLocaleString('en-US', { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' })
const grouped = computed(() => {
  const out: { day: string; items: Row[] }[] = []
  for (const m of msgs.value) {
    const d = day(m.date)
    if (out.at(-1)?.day !== d) out.push({ day: d, items: [] })
    out.at(-1)!.items.push(m)
  }
  return out
})
</script>

<template>
  <aside class="chatter">
    <div class="top">
      <button class="btn" :class="{ primary: mode !== 'note' }" @click="mode = mode === 'message' ? '' : 'message'">Send message</button>
      <button class="btn" :class="{ primary: mode === 'note' }" @click="mode = mode === 'note' ? '' : 'note'">Log note</button>
      <button class="btn" title="Schedule an activity" @click="dialog = { activity: null }">🕓 Activity</button>
      <span class="sp" />
      <span class="ic" title="Search messages">🔍</span><span class="ic" title="Attachments">📎</span><span class="ic f" title="Followers">👤<sup>1</sup></span>
    </div>
    <div v-if="mode" class="composer">
      <span class="av">A</span>
      <div class="box">
        <textarea v-model="body" rows="3" :placeholder="mode === 'note' ? 'Log an internal note...' : 'Send a message to followers...'" @keydown.ctrl.enter="send" />
        <button class="btn primary" :disabled="!body.trim()" @click="send">{{ mode === 'note' ? 'Log' : 'Send' }}</button>
      </div>
    </div>
    <div v-if="acts.length" class="acts">
      <div class="acts-h" @click="showActs = !showActs"><span>{{ showActs ? '▾' : '▸' }} Planned Activities</span><span class="cnt">{{ acts.length }}</span>
        <span v-for="k in ['overdue', 'today', 'planned']" :key="k" v-show="acts.some((a) => stateOf(a.date_deadline) === k)" class="dot" :class="k">{{ acts.filter((a) => stateOf(a.date_deadline) === k).length }}</span>
      </div>
      <template v-if="showActs">
        <div v-for="a in acts" :key="a.id" class="act">
          <span class="aav" :style="{ background: `hsl(${hue(a.user_id_name)} 45% 38%)` }">{{ initial(a.user_id_name) }}<i class="badge-ic" :class="stateOf(a.date_deadline)">{{ typeIcon(a.activity_type_id_name) }}</i></span>
          <div class="abody">
            <div class="aline">
              <b class="due" :class="stateOf(a.date_deadline)">{{ dueLabel(a.date_deadline) }}:</b>
              <span class="asum">“{{ a.summary || a.activity_type_id_name }}”</span>
              <span class="for">for {{ a.user_id_name }}</span>
              <a class="info" title="Info" @click="openInfo = openInfo === a.id ? 0 : a.id">ⓘ</a>
            </div>
            <div v-if="openInfo === a.id" class="ainfo">
              <div><span>Activity type</span>{{ a.activity_type_id_name }}</div>
              <div><span>Created</span>{{ a.create_user_id_name }}</div>
              <div><span>Assigned to</span>{{ a.user_id_name }}</div>
              <div><span>Due on</span>{{ fmtD(a.date_deadline) }}</div>
            </div>
            <div v-if="a.note" class="anote">{{ a.note }}</div>
            <div class="abtn">
              <a @click="doneFor = doneFor === a.id ? 0 : a.id">✓ Mark Done</a>
              <a @click="dialog = { activity: a }">✎ Edit</a>
              <a @click="cancelAct(a)">✕ Cancel</a>
            </div>
            <div v-if="doneFor === a.id" class="donebox">
              <textarea v-model="feedback" rows="2" placeholder="Write Feedback" autofocus @keydown.ctrl.enter="markDone(a)" />
              <div><button class="btn primary sm" @click="markDone(a, true)">Done &amp; Schedule Next</button><button class="btn sm" @click="markDone(a)">Done</button><button class="btn sm" @click="doneFor = 0">Discard</button></div>
            </div>
          </div>
        </div>
      </template>
    </div>
    <div class="thread">
      <template v-for="g in grouped" :key="g.day">
        <div class="date"><span>{{ g.day }}</span></div>
        <div v-for="m in g.items" :key="m.id" class="msg">
          <span class="av">A</span>
          <div>
            <div class="meta"><b>{{ m.author }}</b> {{ time(m.date) }}<span v-if="m.kind === 'note'" class="note">· Note</span></div>
            <div v-if="m.kind === 'tracking' && m.new_value" class="track">{{ m.old_value }} <span class="arr">→</span> <span class="nv">{{ m.new_value }}</span> <i>(Status)</i></div>
            <div v-else class="txt" :class="{ notebg: m.kind === 'note', actdone: m.kind === 'activity' }">{{ m.body }}</div>
          </div>
        </div>
      </template>
    </div>
    <ActivityDialog v-if="dialog" :model="model" :id="id" :activity="dialog.activity" @close="dialog = null" />
  </aside>
</template>

<style scoped>
.chatter { flex: 0 0 38%; max-width: 560px; overflow: auto; padding: 8px 16px; background: var(--bg); }
.top { display: flex; align-items: center; gap: 4px; margin-bottom: 8px; }
.top .btn:not(.primary) { background: var(--btn2); }
.sp { flex: 1; } .ic { padding: 0 6px; opacity: .8; font-size: 14px; } .ic sup { color: var(--link); }
.composer { display: flex; gap: 10px; margin: 8px 0 12px; }
.box { flex: 1; display: flex; flex-direction: column; gap: 6px; align-items: flex-start; }
.box textarea { border: 1px solid var(--border); border-radius: 4px; padding: 6px 8px; background: var(--surface); }
.date { display: flex; align-items: center; gap: 12px; color: var(--muted); font-size: 13px; margin: 14px 0 10px; }
.date::before, .date::after { content: ''; flex: 1; border-top: 1px solid var(--border); }
.msg { display: flex; gap: 10px; margin-bottom: 14px; }
.av { flex: none; width: 32px; height: 32px; border-radius: 4px; background: #9b2fae; color: #fff; display: grid; place-items: center; font-size: 15px; }
.meta { font-size: 12px; color: var(--muted); } .meta b { color: var(--text); font-weight: 700; margin-right: 4px; }
.note { margin-left: 4px; }
.txt { white-space: pre-wrap; } .notebg { background: var(--surface); border-radius: 4px; padding: 4px 8px; display: inline-block; }
.actdone { background: #0f2a1a; border-left: 3px solid var(--success); border-radius: 4px; padding: 4px 8px; display: inline-block; }
.acts { border: 1px solid var(--border); border-radius: 8px; padding: 6px 10px 2px; margin: 4px 0 10px; background: var(--surface); }
.acts-h { display: flex; align-items: center; gap: 6px; cursor: pointer; font-weight: 600; color: var(--text-strong); padding: 2px 0 6px; }
.acts-h .cnt { color: var(--muted); font-weight: 400; }
.dot { font-size: 11px; border-radius: 9px; padding: 0 6px; color: #000; font-weight: 700; }
.dot.overdue, .badge-ic.overdue { background: var(--danger); } .dot.today, .badge-ic.today { background: var(--warning); } .dot.planned, .badge-ic.planned { background: var(--success); }
.act { display: flex; gap: 10px; padding: 8px 0; border-top: 1px solid #ffffff0a; }
.aav { position: relative; flex: none; width: 32px; height: 32px; border-radius: 50%; display: grid; place-items: center; color: #fff; font-weight: 600; }
.badge-ic { position: absolute; right: -5px; bottom: -4px; width: 17px; height: 17px; border-radius: 50%; font-size: 9px; font-style: normal; display: grid; place-items: center; color: #000; box-shadow: 0 0 0 2px var(--surface); }
.abody { flex: 1; min-width: 0; }
.aline { display: flex; flex-wrap: wrap; gap: 4px 6px; align-items: baseline; }
.due.overdue { color: var(--danger); } .due.today { color: var(--warning); } .due.planned { color: var(--success); }
.asum { color: var(--text-strong); } .for { color: var(--muted); font-size: 13px; } .info { color: var(--muted); cursor: pointer; }
.ainfo { margin: 6px 0; font-size: 13px; display: grid; gap: 2px; } .ainfo span { display: inline-block; width: 100px; color: var(--muted); }
.anote { font-size: 13px; color: var(--muted); white-space: pre-wrap; margin-top: 2px; }
.abtn { display: flex; gap: 14px; margin-top: 4px; font-size: 13px; } .abtn a { color: var(--muted); cursor: pointer; } .abtn a:hover { color: var(--link); }
.donebox { margin-top: 6px; display: flex; flex-direction: column; gap: 6px; } .donebox textarea { border: 1px solid var(--border); border-radius: 4px; padding: 4px 8px; background: var(--bg); }
.donebox div { display: flex; gap: 6px; } .btn.sm { padding: 2px 10px; font-size: 13px; }
.track { color: var(--text); } .arr { color: var(--muted); } .nv { color: #5ba4f5; font-weight: 500; } .track i { color: var(--muted); }
</style>
