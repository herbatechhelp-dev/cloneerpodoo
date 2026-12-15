<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { api, type Row } from '../api'

const props = defineProps<{ model: string; id: string }>()
const msgs = ref<Row[]>([])
const mode = ref<'' | 'message' | 'note'>('')
const body = ref('')

async function load() { msgs.value = await api.chatter(props.model, props.id) }
onMounted(load)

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
      <button class="btn" disabled title="Activities are not implemented yet">Activity</button>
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
    <div class="thread">
      <template v-for="g in grouped" :key="g.day">
        <div class="date"><span>{{ g.day }}</span></div>
        <div v-for="m in g.items" :key="m.id" class="msg">
          <span class="av">A</span>
          <div>
            <div class="meta"><b>{{ m.author }}</b> {{ time(m.date) }}<span v-if="m.kind === 'note'" class="note">· Note</span></div>
            <div v-if="m.kind === 'tracking' && m.new_value" class="track">{{ m.old_value }} <span class="arr">→</span> <span class="nv">{{ m.new_value }}</span> <i>(Status)</i></div>
            <div v-else class="txt" :class="{ notebg: m.kind === 'note' }">{{ m.body }}</div>
          </div>
        </div>
      </template>
    </div>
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
.track { color: var(--text); } .arr { color: var(--muted); } .nv { color: #5ba4f5; font-weight: 500; } .track i { color: var(--muted); }
</style>
