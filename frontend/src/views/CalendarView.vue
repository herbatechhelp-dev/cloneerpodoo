<script setup lang="ts">
// Generic calendar view (Odoo <calendar>): month / week / day scales, a side panel with a mini
// calendar and the colour legend (click to hide), drag & drop to reschedule, click on a slot to
// quick create, click on an event for its popover. The model's CalSpec says which fields to use.
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, type ModelMeta, type Row } from '../api'
import { display } from '../format'
import { SERIES } from '../pivot'

// marks: optional day highlights (yyyy-mm-dd → label), e.g. public holidays / mandatory days in Time Off
const props = defineProps<{ meta: ModelMeta; filters: string[]; q: string; marks?: Record<string, { label: string; kind: string }> }>()
const markOf = (d: Date) => props.marks?.[`${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`]
const route = useRoute(), router = useRouter()
const model = props.meta.name
const spec = props.meta.calendar!
type Scale = 'month' | 'week' | 'day'
const scale = ref<Scale>((sessionStorage.getItem('cal:' + model) as Scale) || spec.mode || 'week')
const cursor = ref(sod(new Date()))
const rows = ref<Row[]>([]), msg = ref('')
const hidden = ref<Set<string>>(new Set())

// ---- dates (local time; the API speaks "YYYY-MM-DD[ HH:MM:SS]") ----
function sod(d: Date) { return new Date(d.getFullYear(), d.getMonth(), d.getDate()) }
function addDays(d: Date, n: number) { const x = new Date(d); x.setDate(x.getDate() + n); return x }
function monday(d: Date) { return addDays(sod(d), -((d.getDay() + 6) % 7)) }
function parse(v: unknown): Date | null {
  const s = String(v ?? ''); if (s.length < 10) return null
  const [y, m, d] = s.slice(0, 10).split('-').map(Number)
  const [hh, mi, ss] = s.length > 10 ? s.slice(11).split(':').map(Number) : [0, 0, 0]
  return new Date(y, m - 1, d, hh || 0, mi || 0, ss || 0)
}
const p2 = (n: number) => String(n).padStart(2, '0')
const fmtD = (d: Date) => `${d.getFullYear()}-${p2(d.getMonth() + 1)}-${p2(d.getDate())}`
const fmtDT = (d: Date) => `${fmtD(d)} ${p2(d.getHours())}:${p2(d.getMinutes())}:00`
const sameDay = (a: Date, b: Date) => a.getFullYear() === b.getFullYear() && a.getMonth() === b.getMonth() && a.getDate() === b.getDate()
const hm = (d: Date) => d.toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' })
const today = ref(new Date())
setInterval(() => (today.value = new Date()), 60_000)

const fld = (n?: string) => props.meta.fields.find((f) => f.name === n)
const isDate = fld(spec.start)?.type === 'date'
const colorF = fld(spec.color)
const canWrite = computed(() => props.meta.access?.write !== false && !props.meta.readonly)
const canCreate = computed(() => props.meta.access?.create !== false && !props.meta.readonly)
// quick create only when the title is the one thing still required (else open the form)
const quick = computed(() => props.meta.fields.every((f) => !f.required || f.default || f.computed || [props.meta.nameField, spec.start, spec.stop].includes(f.name)))
const subF = props.meta.fields.find((f) => f.type === 'many2one' && f.inList && f.name !== spec.color && f.required)

// ---- visible window ----
const range = computed(() => {
  const c = cursor.value
  if (scale.value === 'day') return { from: c, to: addDays(c, 1) }
  if (scale.value === 'week') { const m = monday(c); return { from: m, to: addDays(m, 7) } }
  const m = monday(new Date(c.getFullYear(), c.getMonth(), 1))
  return { from: m, to: addDays(m, 42) }
})
const days = computed(() => { const out: Date[] = []; for (let d = range.value.from; d < range.value.to; d = addDays(d, 1)) out.push(d); return out })
const title = computed(() => {
  const c = cursor.value
  if (scale.value === 'month') return c.toLocaleDateString('en-US', { month: 'long', year: 'numeric' })
  if (scale.value === 'day') return c.toLocaleDateString('en-US', { weekday: 'long', month: 'long', day: 'numeric', year: 'numeric' })
  const a = range.value.from, b = addDays(range.value.to, -1)
  return a.getMonth() === b.getMonth() ? `${a.toLocaleDateString('en-US', { month: 'long' })} ${a.getDate()} – ${b.getDate()}, ${b.getFullYear()}`
    : `${a.toLocaleDateString('en-US', { month: 'short', day: 'numeric' })} – ${b.toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric' })}`
})
const weekNo = computed(() => { const d = addDays(monday(cursor.value), 3), y = new Date(d.getFullYear(), 0, 4); return 1 + Math.round((d.getTime() - monday(y).getTime()) / 6048e5) })

async function load() {
  try {
    rows.value = await api.list(model, props.q, props.filters, { cal_from: fmtD(range.value.from), cal_to: fmtD(range.value.to) })
    msg.value = ''
  } catch (e: any) { msg.value = e.message }
}
watch([range, () => props.filters, () => props.q], load, { deep: true })
watch(scale, (s) => { sessionStorage.setItem('cal:' + model, s); scrollToMorning() })
// the shell grows with its content, so the calendar sizes itself to the window bottom
const root = ref<HTMLElement>(), height = ref(600)
const fit = () => { if (root.value) height.value = Math.max(420, window.innerHeight - root.value.getBoundingClientRect().top) }
onMounted(async () => { fit(); window.addEventListener('resize', fit); await load(); scrollToMorning() })
onUnmounted(() => window.removeEventListener('resize', fit))
function move(n: number) {
  const c = cursor.value
  cursor.value = scale.value === 'month' ? new Date(c.getFullYear(), c.getMonth() + n, 1) : addDays(c, n * (scale.value === 'week' ? 7 : 1))
}

// ---- events ----
type Ev = { id: number; row: Row; title: string; sub: string; start: Date; end: Date; allDay: boolean; key: string; label: string; color: string }
function colorOf(r: Row): { key: string; label: string; color: string } {
  if (!colorF) return { key: '', label: '', color: SERIES[0] }
  const v = r[colorF.name]
  if (v == null || v === '' || v === false) return { key: 'none', label: 'None', color: '#6b6b75' }
  if (colorF.type === 'many2one') return { key: String(v), label: r[colorF.name + '_name'] ?? String(v), color: SERIES[Number(v) % SERIES.length] }
  const i = colorF.options?.findIndex((o) => o.value === v) ?? 0
  return { key: String(v), label: colorF.options?.[i]?.label ?? String(v), color: SERIES[Math.max(0, i) % SERIES.length] }
}
const allEvents = computed<Ev[]>(() => rows.value.flatMap((r) => {
  const s = parse(r[spec.start]); if (!s) return []
  let e: Date | null = spec.stop ? parse(r[spec.stop]) : null
  if (!e && spec.duration) e = new Date(s.getTime() + (Number(r[spec.duration]) || 1) * 36e5)
  if (!e) e = isDate ? s : new Date(s.getTime() + 36e5)
  if (e < s) e = s
  const allDay = isDate || (!!spec.allDay && !!Number(r[spec.allDay]))
  // a required many2one (the employee of a leave) is the headline, the record name the detail
  const who = subF ? r[subF.name + '_name'] ?? '' : ''
  return [{ id: r.id, row: r, title: who || r[props.meta.nameField] || '(no title)', sub: who ? r[props.meta.nameField] ?? '' : '', start: s, end: e, allDay, ...colorOf(r) }]
}))
const events = computed(() => allEvents.value.filter((e) => !hidden.value.has(e.key)))
const onDay = (e: Ev, d: Date) => e.allDay ? sod(e.start) <= d && d <= sod(e.end) : e.start < addDays(d, 1) && (e.end > d || (sameDay(e.start, d)))
const dayEvents = (d: Date) => events.value.filter((e) => onDay(e, d)).sort((a, b) => Number(b.allDay) - Number(a.allDay) || a.start.getTime() - b.start.getTime())
const legend = computed(() => {
  const m = new Map<string, { key: string; label: string; color: string; n: number }>()
  for (const e of allEvents.value) { const x = m.get(e.key); x ? x.n++ : m.set(e.key, { key: e.key, label: e.label, color: e.color, n: 1 }) }
  return [...m.values()].sort((a, b) => a.label.localeCompare(b.label))
})
function toggleKey(k: string) { const s = new Set(hidden.value); s.has(k) ? s.delete(k) : s.add(k); hidden.value = s }
const bg = (c: string) => c + '33'

// ---- week / day time grid ----
const HOUR = 48
const grid = ref<HTMLElement>()
function scrollToMorning() { nextTick(() => grid.value && (grid.value.scrollTop = 7 * HOUR)) }
function timed(d: Date) {
  const segs = events.value.filter((e) => !e.allDay && onDay(e, d)).map((e) => {
    const s = e.start < d ? d : e.start, end = e.end > addDays(d, 1) ? addDays(d, 1) : e.end
    const top = ((s.getTime() - d.getTime()) / 36e5) * HOUR
    return { e, s, end, top, height: Math.max(20, ((end.getTime() - s.getTime()) / 36e5) * HOUR - 2), col: 0, cols: 1 }
  }).sort((a, b) => a.s.getTime() - b.s.getTime())
  // overlapping events share the column width (greedy column packing per cluster)
  let cluster: typeof segs = [], ends: number[] = [], clusterEnd = 0
  const flush = () => { for (const x of cluster) x.cols = ends.length; cluster = []; ends = [] }
  for (const x of segs) {
    if (x.s.getTime() >= clusterEnd) flush()
    let c = ends.findIndex((t) => t <= x.s.getTime())
    if (c < 0) { c = ends.length; ends.push(0) }
    ends[c] = x.end.getTime(); x.col = c; cluster.push(x); clusterEnd = Math.max(clusterEnd, x.end.getTime())
  }
  flush()
  return segs
}
const nowTop = computed(() => ((today.value.getHours() * 60 + today.value.getMinutes()) / 60) * HOUR)
function slotAt(d: Date, ev: MouseEvent | DragEvent) {
  const y = (ev as MouseEvent).offsetY, mins = Math.max(0, Math.min(1410, Math.round((y / HOUR) * 2) * 30))
  return new Date(d.getFullYear(), d.getMonth(), d.getDate(), 0, mins)
}

// ---- create ----
const creating = ref<{ start: Date; end: Date; allDay: boolean; name: string } | null>(null)
function slotValues(c: { start: Date; end: Date; allDay: boolean }) {
  const v: Row = {}
  if (isDate) { v[spec.start] = fmtD(c.start); if (spec.stop) v[spec.stop] = fmtD(c.end) }
  else {
    v[spec.start] = fmtDT(c.start)
    if (spec.stop) v[spec.stop] = c.allDay ? `${fmtD(c.end)} 23:59:00` : fmtDT(c.end)
    if (spec.allDay) v[spec.allDay] = c.allDay ? 1 : 0
    if (spec.duration && !spec.stop) v[spec.duration] = (c.end.getTime() - c.start.getTime()) / 36e5 || 1
  }
  return v
}
function newAt(start: Date, allDay: boolean) {
  if (!canCreate.value) return
  allDay = allDay || isDate
  if (allDay && !isDate && !spec.allDay) { start = new Date(start.getFullYear(), start.getMonth(), start.getDate(), 9); allDay = false }
  const end = allDay ? start : new Date(start.getTime() + 36e5)
  const c = { start, end, allDay, name: '' }
  if (quick.value) creating.value = c
  else openForm('new', slotValues(c))
}
async function createQuick() {
  const c = creating.value; if (!c || !c.name.trim()) return
  try { await api.create(model, { [props.meta.nameField]: c.name.trim(), ...slotValues(c) }); creating.value = null; await load() } catch (e: any) { msg.value = e.message }
}
function openForm(id: number | 'new', defaults: Row = {}) {
  router.push({ path: `/a/${route.params.app}/m/${model}/${id}`, query: { t: (route.query.t as string) || props.meta.label, d: Object.entries(defaults).map(([k, v]) => `${k}=${v}`) } })
}

// ---- popover ----
const pop = ref<{ ev: Ev; x: number; y: number } | null>(null)
const popFields = computed(() => props.meta.fields.filter((f) => f.inList && ![props.meta.nameField, spec.start, spec.stop, spec.allDay].includes(f.name) && f.type !== 'one2many').slice(0, 5))
function openPop(ev: Ev, e: MouseEvent) {
  const w = 300, x = Math.min(e.clientX + 12, window.innerWidth - w - 12), y = Math.min(e.clientY, window.innerHeight - 260)
  pop.value = { ev, x, y }
}
function when(ev: Ev) {
  const o: Intl.DateTimeFormatOptions = { weekday: 'short', month: 'short', day: 'numeric' }
  if (ev.allDay) return sameDay(ev.start, ev.end) ? ev.start.toLocaleDateString('en-US', o) : `${ev.start.toLocaleDateString('en-US', o)} → ${ev.end.toLocaleDateString('en-US', o)}`
  return sameDay(ev.start, ev.end) ? `${ev.start.toLocaleDateString('en-US', o)} · ${hm(ev.start)} – ${hm(ev.end)}` : `${ev.start.toLocaleDateString('en-US', o)} ${hm(ev.start)} → ${ev.end.toLocaleDateString('en-US', o)} ${hm(ev.end)}`
}
async function remove(ev: Ev) {
  if (!confirm(`Delete "${ev.title}"?`)) return
  try { await api.remove(model, ev.id); pop.value = null; await load() } catch (e: any) { msg.value = e.message }
}

// ---- drag & drop rescheduling (keeps the duration) ----
const dragged = ref<Ev | null>(null), overKey = ref('')
async function dropTo(target: Date, keepTime: boolean) {
  const ev = dragged.value; dragged.value = null; overKey.value = ''
  if (!ev || !canWrite.value) return
  let s: Date
  if (keepTime || ev.allDay) s = new Date(target.getFullYear(), target.getMonth(), target.getDate(), ev.start.getHours(), ev.start.getMinutes())
  else s = target
  const shift = s.getTime() - ev.start.getTime()
  if (!shift) return
  const e = new Date(ev.end.getTime() + shift)
  const v: Row = {}
  v[spec.start] = isDate ? fmtD(s) : fmtDT(s)
  if (spec.stop) v[spec.stop] = isDate ? fmtD(e) : fmtDT(e)
  Object.assign(ev.row, v)
  try { await api.update(model, ev.id, v) } catch (err: any) { msg.value = err.message }
  await load()
}

// ---- mini calendar ----
const mini = ref(new Date(cursor.value.getFullYear(), cursor.value.getMonth(), 1))
watch(cursor, (c) => { if (c.getMonth() !== mini.value.getMonth() || c.getFullYear() !== mini.value.getFullYear()) mini.value = new Date(c.getFullYear(), c.getMonth(), 1) })
const miniDays = computed(() => { const m = monday(mini.value); return Array.from({ length: 42 }, (_, i) => addDays(m, i)) })
const inRange = (d: Date) => d >= range.value.from && d < range.value.to
const busy = (d: Date) => events.value.some((e) => onDay(e, d))
const WD = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun']
</script>

<template>
  <div ref="root" class="cal" :style="{ height: height + 'px' }" @click="pop = null">
    <aside class="side">
      <div class="mini">
        <div class="mh"><button class="ic" @click="mini = new Date(mini.getFullYear(), mini.getMonth() - 1, 1)">‹</button>
          <b>{{ mini.toLocaleDateString('en-US', { month: 'long', year: 'numeric' }) }}</b>
          <button class="ic" @click="mini = new Date(mini.getFullYear(), mini.getMonth() + 1, 1)">›</button></div>
        <div class="mg">
          <span v-for="w in WD" :key="w" class="wd">{{ w[0] }}</span>
          <button v-for="d in miniDays" :key="d.getTime()" class="md" :class="{ out: d.getMonth() !== mini.getMonth(), rng: inRange(d), td: sameDay(d, today), dot: busy(d) }"
            @click="cursor = d">{{ d.getDate() }}</button>
        </div>
      </div>
      <div v-if="colorF" class="legend">
        <div class="lh">{{ colorF.label }}</div>
        <label v-for="l in legend" :key="l.key" class="li" :class="{ off: hidden.has(l.key) }">
          <input type="checkbox" :checked="!hidden.has(l.key)" @change="toggleKey(l.key)" />
          <i :style="{ background: l.color }" /><span>{{ l.label }}</span><em>{{ l.n }}</em>
        </label>
        <div v-if="!legend.length" class="none">Nothing in this period.</div>
      </div>
    </aside>

    <section class="main">
      <div class="bar">
        <button class="btn" @click="cursor = sod(new Date())">Today</button>
        <div class="nav"><button class="btn" title="Previous" @click="move(-1)">‹</button><button class="btn" title="Next" @click="move(1)">›</button></div>
        <h2>{{ title }}</h2><span v-if="scale === 'week'" class="wk">Week {{ weekNo }}</span>
        <span class="sp" />
        <div class="scales"><button v-for="s in (['day', 'week', 'month'] as Scale[])" :key="s" class="btn" :class="{ on: scale === s }" @click="scale = s">{{ s[0].toUpperCase() + s.slice(1) }}</button></div>
      </div>
      <div v-if="msg" class="alert">{{ msg }} <a class="link" @click="msg = ''">✕</a></div>

      <!-- month -->
      <div v-if="scale === 'month'" class="month">
        <div v-for="w in WD" :key="w" class="mhd">{{ w }}</div>
        <div v-for="d in days" :key="d.getTime()" class="cell" :class="[{ out: d.getMonth() !== cursor.getMonth(), td: sameDay(d, today), over: overKey === 'm' + d.getTime() }, markOf(d) ? 'mk-' + markOf(d)!.kind : '']"
          @click.self="newAt(d, true)" @dragover.prevent="overKey = 'm' + d.getTime()" @drop.prevent="dropTo(d, true)">
          <div class="dn" @click="cursor = d; scale = 'day'"><span>{{ d.getDate() }}</span><em v-if="markOf(d)" class="mk" :title="markOf(d)!.label">{{ markOf(d)!.label }}</em></div>
          <div v-for="ev in dayEvents(d).slice(0, 3)" :key="ev.id" class="ev" :class="{ allday: ev.allDay }" :style="{ '--c': ev.color, background: ev.allDay ? bg(ev.color) : undefined }"
            :draggable="canWrite" @dragstart="dragged = ev" @dragend="dragged = null; overKey = ''" @click.stop="openPop(ev, $event)">
            <i v-if="!ev.allDay" class="bul" /><b v-if="!ev.allDay">{{ hm(ev.start) }}</b> {{ ev.title }}<small v-if="ev.sub"> · {{ ev.sub }}</small>
          </div>
          <a v-if="dayEvents(d).length > 3" class="more" @click.stop="cursor = d; scale = 'day'">+{{ dayEvents(d).length - 3 }} more</a>
        </div>
      </div>

      <!-- week / day -->
      <div v-else class="tg">
        <div class="thead" :style="{ gridTemplateColumns: `56px repeat(${days.length}, 1fr)` }">
          <div />
          <div v-for="d in days" :key="d.getTime()" class="dh" :class="{ td: sameDay(d, today) }" @click="cursor = d; scale = 'day'">
            <span>{{ d.toLocaleDateString('en-US', { weekday: 'short' }) }}</span><b>{{ d.getDate() }}</b><em v-if="markOf(d)" class="mk" :class="'k-' + markOf(d)!.kind">{{ markOf(d)!.label }}</em></div>
          <div class="adl">All day</div>
          <div v-for="d in days" :key="'a' + d.getTime()" class="ad" :class="{ over: overKey === 'a' + d.getTime() }" @click.self="newAt(d, true)"
            @dragover.prevent="overKey = 'a' + d.getTime()" @drop.prevent="dropTo(d, true)">
            <div v-for="ev in dayEvents(d).filter((e) => e.allDay)" :key="ev.id" class="ev allday" :style="{ '--c': ev.color, background: bg(ev.color) }"
              :draggable="canWrite" @dragstart="dragged = ev" @dragend="dragged = null; overKey = ''" @click.stop="openPop(ev, $event)">{{ ev.title }}<small v-if="ev.sub"> · {{ ev.sub }}</small></div>
          </div>
        </div>
        <div ref="grid" class="tbody">
          <div class="tgrid" :style="{ gridTemplateColumns: `56px repeat(${days.length}, 1fr)`, height: 24 * HOUR + 'px' }">
            <div class="hours"><span v-for="h in 24" :key="h" :style="{ top: (h - 1) * HOUR + 'px' }">{{ h === 1 ? '' : p2(h - 1) + ':00' }}</span></div>
            <div v-for="d in days" :key="d.getTime()" class="col" :class="{ td: sameDay(d, today), over: overKey === 't' + d.getTime() }"
              @click.self="newAt(slotAt(d, $event), false)" @dragover.prevent="overKey = 't' + d.getTime()" @drop.prevent="dropTo(slotAt(d, $event), false)">
              <div v-for="x in timed(d)" :key="x.e.id" class="tev" :style="{ '--c': x.e.color, top: x.top + 'px', height: x.height + 'px', left: `calc(${(100 / x.cols) * x.col}% + 2px)`, width: `calc(${100 / x.cols}% - 4px)`, background: bg(x.e.color) }"
                :draggable="canWrite" @dragstart="dragged = x.e" @dragend="dragged = null; overKey = ''" @click.stop="openPop(x.e, $event)">
                <b>{{ x.e.title }}</b><span v-if="x.height > 30">{{ hm(x.e.start) }} – {{ hm(x.e.end) }}</span><span v-if="x.height > 48 && x.e.sub">{{ x.e.sub }}</span>
              </div>
              <div v-if="sameDay(d, today)" class="now" :style="{ top: nowTop + 'px' }" />
            </div>
          </div>
        </div>
      </div>
    </section>

    <!-- event popover -->
    <div v-if="pop" class="pop" :style="{ left: pop.x + 'px', top: pop.y + 'px', '--c': pop.ev.color }" @click.stop>
      <div class="ph"><i /><b>{{ pop.ev.title }}<small v-if="pop.ev.sub">{{ pop.ev.sub }}</small></b><a class="x" @click="pop = null">✕</a></div>
      <div class="pw">🕓 {{ when(pop.ev) }}</div>
      <div v-for="f in popFields" :key="f.name" class="pf"><span>{{ f.label }}</span><em>{{ display(f, pop.ev.row) || '—' }}</em></div>
      <div class="pb">
        <button class="btn primary" @click="openForm(pop.ev.id)">{{ canWrite ? 'Edit' : 'Open' }}</button>
        <button v-if="props.meta.access?.unlink !== false && !props.meta.readonly" class="btn" @click="remove(pop.ev)">Delete</button>
      </div>
    </div>

    <!-- quick create -->
    <div v-if="creating" class="qc-bg" @click.self="creating = null">
      <div class="qc">
        <h3>New {{ props.meta.label.replace(/s$/, '') }}</h3>
        <div class="qw">🕓 {{ creating.allDay ? creating.start.toLocaleDateString('en-US', { weekday: 'long', month: 'long', day: 'numeric' }) : `${creating.start.toLocaleDateString('en-US', { weekday: 'short', month: 'short', day: 'numeric' })} · ${hm(creating.start)} – ${hm(creating.end)}` }}</div>
        <input v-model="creating.name" :placeholder="fld(props.meta.nameField)?.label ?? 'Name'" autofocus @keyup.enter="createQuick" @keyup.esc="creating = null" />
        <div class="qb"><button class="btn primary" @click="createQuick">Create</button>
          <button class="btn" @click="openForm('new', { [props.meta.nameField]: creating.name, ...slotValues(creating) }); creating = null">Edit</button>
          <button class="btn" @click="creating = null">Discard</button></div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.cal { flex: none; display: flex; min-height: 0; }
.side { flex: 0 0 236px; border-right: 1px solid var(--border); padding: 12px; overflow: auto; display: flex; flex-direction: column; gap: 18px; background: var(--surface); }
.mh { display: flex; align-items: center; justify-content: space-between; margin-bottom: 6px; } .mh b { font-size: 13px; }
.ic { background: none; border: 0; color: var(--muted); font-size: 16px; padding: 0 6px; border-radius: 4px; } .ic:hover { background: var(--hover); color: var(--text); }
.mg { display: grid; grid-template-columns: repeat(7, 1fr); gap: 1px; text-align: center; }
.wd { font-size: 11px; color: var(--muted); padding: 2px 0; }
.md { position: relative; background: none; border: 0; color: var(--text); font-size: 12px; height: 26px; border-radius: 4px; cursor: pointer; }
.md:hover { background: var(--hover); } .md.out { color: #55555f; } .md.rng { background: #8a568233; }
.md.td { color: #fff; font-weight: 700; } .md.td::before { content: ''; position: absolute; inset: 2px 4px; border-radius: 50%; background: var(--primary); z-index: -1; }
.md.dot::after { content: ''; position: absolute; bottom: 2px; left: 50%; width: 3px; height: 3px; margin-left: -1.5px; border-radius: 50%; background: var(--link); }
.mini .mg { isolation: isolate; }
.lh { font-weight: 600; font-size: 13px; color: var(--text-strong); margin-bottom: 6px; }
.li { display: flex; align-items: center; gap: 7px; padding: 3px 2px; font-size: 13px; cursor: pointer; border-radius: 4px; } .li:hover { background: var(--hover); }
.li i { width: 12px; height: 12px; border-radius: 3px; flex: none; } .li span { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.li em { font-style: normal; color: var(--muted); font-size: 12px; } .li.off span, .li.off i { opacity: .4; } .li input { accent-color: var(--primary); margin: 0; width: auto; flex: none; }
.none { color: var(--muted); font-size: 12px; }
.main { flex: 1; display: flex; flex-direction: column; min-width: 0; min-height: 0; }
.bar { display: flex; align-items: center; gap: 10px; padding: 8px 14px; border-bottom: 1px solid var(--border); }
.bar h2 { font-size: 17px; font-weight: 600; margin: 0; color: var(--text-strong); } .wk { font-size: 12px; color: var(--muted); background: var(--btn2); padding: 1px 8px; border-radius: 10px; }
.nav, .scales { display: flex; } .nav .btn, .scales .btn { border-radius: 0; } .nav .btn:first-child, .scales .btn:first-child { border-radius: 4px 0 0 4px; }
.nav .btn:last-child, .scales .btn:last-child { border-radius: 0 4px 4px 0; } .scales .btn.on { background: var(--arrow-cur); color: #fff; border-color: var(--link); }
.sp { flex: 1; } .alert { background: #2a0e0e; color: #ffc9c9; padding: 6px 16px; }
/* month */
.month { flex: 1; display: grid; grid-template-columns: repeat(7, 1fr); grid-template-rows: 28px repeat(6, 1fr); overflow: auto; min-height: 0; }
.mhd { font-size: 12px; color: var(--muted); padding: 6px 8px; border-bottom: 1px solid var(--border); text-align: right; }
.cell { border-right: 1px solid #ffffff0d; border-bottom: 1px solid #ffffff0d; padding: 2px 4px 4px; min-height: 96px; display: flex; flex-direction: column; gap: 2px; cursor: cell; overflow: hidden; }
.cell.mk-holiday { background: repeating-linear-gradient(135deg, #ffffff07 0 6px, transparent 6px 12px); } .cell.mk-mandatory { box-shadow: inset 0 3px 0 var(--danger); background: #e0525210; }
.mk { display: block; font-style: normal; font-size: 10.5px; color: var(--muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; } .cell.mk-mandatory .mk, .mk.k-mandatory { color: var(--danger); }
.dn { display: flex; flex-direction: row-reverse; align-items: center; gap: 6px; min-width: 0; }
.cell.out { background: #ffffff05; } .cell.out .dn { color: #55555f; } .cell.over { background: #19d3c114; }
.dn { text-align: right; font-size: 12px; color: var(--muted); padding: 2px; cursor: pointer; } .dn span { display: inline-grid; place-items: center; min-width: 22px; height: 22px; border-radius: 11px; }
.dn:hover span { background: var(--hover); } .cell.td .dn span { background: var(--primary); color: #fff; font-weight: 700; }
.ev { font-size: 12px; line-height: 18px; padding: 0 6px; border-radius: 3px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; cursor: pointer; color: var(--text); }
.ev:hover { background: var(--hover); } .ev.allday { border-left: 3px solid var(--c); } .ev.allday:hover { filter: brightness(1.25); }
.ev b { font-weight: 600; margin-right: 2px; } .bul { display: inline-block; width: 7px; height: 7px; border-radius: 50%; background: var(--c); margin-right: 5px; vertical-align: 1px; }
.ev small { color: var(--muted); font-size: 11px; }
.more { font-size: 12px; color: var(--link); padding: 0 6px; cursor: pointer; }
/* time grid */
.tg { flex: 1; display: flex; flex-direction: column; min-height: 0; }
.thead { display: grid; border-bottom: 1px solid var(--border); padding-right: 8px; }
.dh { text-align: center; padding: 6px 0 4px; cursor: pointer; display: flex; flex-direction: column; } .dh span { font-size: 12px; color: var(--muted); } .dh b { font-size: 20px; font-weight: 500; }
.dh.td b { color: var(--link); } .dh:hover { background: var(--hover); }
.adl { font-size: 11px; color: var(--muted); padding: 6px 4px; text-align: right; }
.ad { border-left: 1px solid #ffffff0d; padding: 2px; min-height: 26px; display: flex; flex-direction: column; gap: 2px; cursor: cell; } .ad.over { background: #19d3c114; }
.tbody { flex: 1; overflow-y: scroll; min-height: 0; }
.tgrid { display: grid; position: relative; background-image: repeating-linear-gradient(to bottom, #ffffff10 0 1px, transparent 1px 24px, #ffffff07 24px 25px, transparent 25px 48px); }
.hours { position: relative; } .hours span { position: absolute; right: 8px; transform: translateY(-50%); font-size: 11px; color: var(--muted); }
.col { position: relative; border-left: 1px solid #ffffff0d; cursor: cell; } .col.td { background: #8a568212; } .col.over { background: #19d3c10f; }
.tev { position: absolute; border-left: 3px solid var(--c); border-radius: 4px; padding: 2px 6px; font-size: 12px; overflow: hidden; cursor: pointer; display: flex; flex-direction: column;
  color: var(--text); box-shadow: 0 0 0 2px var(--bg); line-height: 1.3; }
.tev:hover { filter: brightness(1.3); z-index: 2; } .tev b { font-weight: 600; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; } .tev span { color: var(--muted); font-size: 11px; }
.now { position: absolute; left: 0; right: 0; height: 2px; background: var(--danger); z-index: 3; pointer-events: none; }
.now::before { content: ''; position: absolute; left: -5px; top: -4px; width: 10px; height: 10px; border-radius: 50%; background: var(--danger); }
/* popover + quick create */
.pop { position: fixed; z-index: 40; width: 300px; background: var(--surface); border: 1px solid var(--border); border-top: 3px solid var(--c); border-radius: 6px; box-shadow: var(--shadow); padding: 10px 14px 12px; animation: pop .12s ease-out; }
.ph { display: flex; align-items: flex-start; gap: 8px; } .ph i { width: 10px; height: 10px; border-radius: 3px; background: var(--c); margin-top: 5px; flex: none; }
.ph b { flex: 1; font-size: 15px; color: var(--text-strong); } .ph small { display: block; font-weight: 400; font-size: 13px; color: var(--muted); } .x { color: var(--muted); cursor: pointer; }
.pw { color: var(--muted); font-size: 13px; margin: 6px 0 8px; }
.pf { display: flex; justify-content: space-between; gap: 12px; font-size: 13px; padding: 2px 0; } .pf span { color: var(--muted); } .pf em { font-style: normal; text-align: right; }
.pb { display: flex; gap: 6px; margin-top: 10px; }
.qc-bg { position: fixed; inset: 0; background: #0009; z-index: 45; display: grid; place-items: start center; padding-top: 18vh; }
.qc { width: 420px; background: var(--surface); border: 1px solid var(--border); border-radius: 8px; box-shadow: var(--shadow); padding: 16px 18px; display: flex; flex-direction: column; gap: 10px; animation: pop .14s ease-out; }
.qc h3 { margin: 0; font-size: 16px; } .qw { color: var(--muted); font-size: 13px; } .qc input { border-bottom: 1px solid var(--link); padding: 6px 0; font-size: 15px; } .qb { display: flex; gap: 6px; }
</style>
