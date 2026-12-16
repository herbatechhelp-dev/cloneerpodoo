<script setup lang="ts">
// "Schedule Activity" dialog (Odoo mail.activity form in a dialog): type, due date from the
// type's delay, summary, assignee, note; Schedule / Mark as Done / Discard.
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { api, type Row } from '../api'
import { state as session } from '../store'
import { activityChanged } from '../activity'

const props = defineProps<{ model: string; id: string | number; activity?: Row | null }>()
const emit = defineEmits<{ (e: 'close'): void; (e: 'saved'): void }>()
const types = ref<Row[]>([]), users = ref<Row[]>([])
const f = ref<Row>({ activity_type_id: null, date_deadline: '', summary: '', user_id: session.uid, note: '' })
const err = ref('')
const editing = computed(() => !!props.activity)

const addDays = (n: number, unit = 'days') => {
  const d = new Date()
  if (unit === 'weeks') d.setDate(d.getDate() + 7 * n)
  else if (unit === 'months') d.setMonth(d.getMonth() + n)
  else d.setDate(d.getDate() + n)
  return d.toLocaleDateString('sv-SE') // YYYY-MM-DD in local time
}
onMounted(async () => {
  const all = await api.list('mail.activity.type').catch(() => [] as Row[])
  // types for any model, or specific to this one (res_model), like Odoo's domain
  types.value = all.filter((t) => t.active !== 0 && (!t.res_model || t.res_model === props.model)).sort((a, b) => (a.sequence ?? a.id) - (b.sequence ?? b.id))
  users.value = await api.list('res.users').catch(() => [{ id: session.uid, name: session.user }])
  if (props.activity) {
    const a = props.activity
    f.value = { activity_type_id: a.activity_type_id, date_deadline: a.date_deadline, summary: a.summary ?? '', user_id: a.user_id, note: a.note ?? '' }
  } else if (types.value.length) {
    const def = types.value.find((t) => t.name === (props.model === 'hr.leave' ? 'Time Off Approval' : 'To-Do')) ?? types.value[0]
    f.value.activity_type_id = def.id
    applyType()
  }
  await nextTick(); ready = true
})
function applyType() { // due date and summary follow the chosen type (Odoo onchange)
  const t = types.value.find((x) => x.id === f.value.activity_type_id)
  if (!t) return
  f.value.date_deadline = addDays(t.delay_count ?? 0, t.delay_unit)
  if (t.summary && !f.value.summary) f.value.summary = t.summary
}
let ready = false
watch(() => f.value.activity_type_id, () => { if (ready) applyType() })
async function save(done = false) {
  err.value = ''
  if (!f.value.date_deadline) { err.value = 'Due Date is required.'; return }
  try {
    if (props.activity) {
      await api.activityUpdate(props.activity.id, f.value)
      if (done) await api.activityDone(props.activity.id)
    } else await api.schedule(props.model, props.id, { ...f.value, done })
    activityChanged(); emit('saved'); emit('close')
  } catch (e: any) { err.value = e.message }
}
</script>

<template>
  <div class="ad-back" @click.self="emit('close')">
    <div class="ad">
      <div class="ad-h"><span>{{ editing ? 'Edit Activity' : 'Schedule Activity' }}</span><button class="btn icon" @click="emit('close')">✕</button></div>
      <div class="ad-b">
        <div v-if="err" class="alert err">{{ err }}</div>
        <div class="types">
          <button v-for="t in types" :key="t.id" class="tp" :class="{ on: f.activity_type_id === t.id }" @click="f.activity_type_id = t.id">
            <span>{{ t.icon || '🕓' }}</span>{{ t.name }}
          </button>
        </div>
        <div class="grid">
          <label>Due Date</label><input v-model="f.date_deadline" type="date" />
          <label>Assigned to</label>
          <select v-model="f.user_id"><option v-for="u in users" :key="u.id" :value="u.id">{{ u.name }}</option></select>
          <label>Summary</label><input v-model="f.summary" placeholder="e.g. Discuss proposal" />
        </div>
        <textarea v-model="f.note" rows="3" placeholder="Log a note..." />
      </div>
      <div class="ad-f">
        <button class="btn primary" @click="save()">{{ editing ? 'Save' : 'Schedule' }}</button>
        <button class="btn" @click="save(true)">Mark as Done</button>
        <button class="btn" @click="emit('close')">Discard</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.ad-back { position: fixed; inset: 0; background: #000b; z-index: 95; display: grid; place-items: start center; padding-top: 10vh; animation: fade .12s; }
.ad { width: min(640px, 94vw); background: var(--surface); border: 1px solid var(--border); border-radius: 10px; box-shadow: var(--shadow); animation: pop .15s; }
.ad-h { display: flex; justify-content: space-between; align-items: center; padding: 12px 16px; border-bottom: 1px solid var(--border); font-size: 17px; color: var(--text-strong); }
.ad-b { padding: 16px; display: flex; flex-direction: column; gap: 14px; }
.types { display: flex; flex-wrap: wrap; gap: 6px; }
.tp { display: inline-flex; gap: 6px; align-items: center; background: var(--surface2); border: 1px solid var(--border); color: var(--text); border-radius: 16px; padding: 4px 12px; font-size: 13px; cursor: pointer; transition: border-color .12s, background .12s; }
.tp:hover { border-color: #3a3a45; } .tp.on { background: #19d3c11a; border-color: var(--link); color: var(--text-strong); }
.grid { display: grid; grid-template-columns: 110px 1fr; gap: 10px 12px; align-items: center; } .grid label { font-weight: 600; }
.grid input, .grid select { border-bottom: 1px solid var(--border); }
textarea { border: 1px solid var(--border); border-radius: 6px; padding: 6px 8px; background: var(--bg); }
.ad-f { display: flex; gap: 8px; padding: 12px 16px; border-top: 1px solid var(--border); }
.alert.err { background: #2a0e0e; color: #ffc9c9; padding: 6px 10px; border-radius: 4px; }
</style>
