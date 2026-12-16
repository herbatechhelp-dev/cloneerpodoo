<script setup lang="ts">
// Odoo graph view: bar / line / pie over one or two group-bys and one measure, with stacked
// bars, sorting, hover tooltips, legend, and drill-down to the list. Plain SVG.
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { api, type GroupRow, type ModelMeta } from '../api'
import { type Ctx, SERIES, drillFilters, fmtCompact, fmtMeasure, groupChoices, measureFields, measureLabel, measureValue, specLabel } from '../pivot'

const props = defineProps<{ meta: ModelMeta; filters: string[]; q: string; ctx: Ctx }>()
const emit = defineEmits<{ (e: 'drill', filters: string[], labels: string[]): void }>()

const gbs = ref<string[]>([...props.ctx.rows, ...props.ctx.cols].slice(0, 2))
const measure = ref(props.ctx.measures[0] ?? '__count')
const chart = ref<'bar' | 'line' | 'pie'>(props.ctx.chart)
const stacked = ref(true), order = ref<0 | 1 | -1>(0)
const data = ref<GroupRow[]>([]), err = ref(''), loading = ref(false)
const measOpen = ref(false), gbOpen = ref(false)

async function load() {
  if (!gbs.value.length) { const first = groupChoices(props.meta)[0]; if (first) gbs.value = [first.spec] }
  loading.value = true; err.value = ''
  try { data.value = await api.group(props.meta.name, gbs.value, measure.value === '__count' ? [] : [measure.value], props.filters, props.q) }
  catch (e: any) { err.value = e.message; data.value = [] }
  loading.value = false
}
watch(() => [props.filters, props.q], load, { deep: true, immediate: true })

// ---- shape the data: categories (x) × series ----
const v = (g: GroupRow) => measureValue(measure.value, g.sums, g.count)
type Cat = { key: string | number | null; label: string; vals: Map<string, number>; total: number; keys: Map<string, (string | number | null)[]> }
const shaped = computed(() => {
  const cats = new Map<string, Cat>(), seriesTot = new Map<string, number>()
  for (const g of data.value) {
    const ck = String(g.keys[0]), s = gbs.value.length > 1 ? g.labels[1] : measureLabel(props.meta, measure.value)
    const c = cats.get(ck) ?? { key: g.keys[0], label: g.labels[0], vals: new Map(), total: 0, keys: new Map() }
    c.vals.set(s, (c.vals.get(s) ?? 0) + v(g)); c.total += v(g); c.keys.set(s, g.keys)
    cats.set(ck, c); seriesTot.set(s, (seriesTot.get(s) ?? 0) + Math.abs(v(g)))
  }
  // at most 8 series: the largest 7 keep their slot, the rest fold into "Other"
  let series = [...seriesTot.keys()]
  if (series.length > 8) {
    const keep = new Set([...seriesTot.entries()].sort((a, b) => b[1] - a[1]).slice(0, 7).map(([k]) => k))
    for (const c of cats.values()) {
      let other = 0
      for (const [k, x] of [...c.vals]) if (!keep.has(k)) { other += x; c.vals.delete(k) }
      if (other) c.vals.set('Other', other)
    }
    series = [...series.filter((s) => keep.has(s)), 'Other']
  }
  let list = [...cats.values()]
  if (order.value) list = list.sort((a, b) => (a.total - b.total) * order.value)
  return { cats: list, series }
})
// colour follows the series name (first-seen order), never its rank
const colorOf = (s: string) => (s === 'Other' ? '#6b6b75' : SERIES[shaped.value.series.indexOf(s) % SERIES.length])

// ---- layout ----
const box = ref<HTMLElement>()
const W = ref(900), H = 420
let ro: ResizeObserver | undefined
onMounted(() => { ro = new ResizeObserver(([e]) => (W.value = Math.max(360, e.contentRect.width))); if (box.value) ro.observe(box.value) })
onUnmounted(() => ro?.disconnect())
const pad = { l: 64, r: 16, t: 16, b: 64 }
const iw = computed(() => W.value - pad.l - pad.r), ih = H - pad.t - pad.b

function niceMax(x: number) {
  if (x <= 0) return 1
  const p = 10 ** Math.floor(Math.log10(x)), n = x / p
  return (n <= 1 ? 1 : n <= 2 ? 2 : n <= 5 ? 5 : 10) * p
}
const yMax = computed(() => {
  const { cats } = shaped.value
  const m = chart.value === 'bar' && stacked.value ? Math.max(0, ...cats.map((c) => [...c.vals.values()].reduce((a, b) => a + Math.max(0, b), 0)))
    : Math.max(0, ...cats.flatMap((c) => [...c.vals.values()]))
  return niceMax(m)
})
const ticks = computed(() => Array.from({ length: 6 }, (_, i) => (yMax.value / 5) * i))
const y = (val: number) => pad.t + ih - (val / yMax.value) * ih
const band = computed(() => iw.value / Math.max(1, shaped.value.cats.length))
const xMid = (i: number) => pad.l + band.value * (i + 0.5)
const rotate = computed(() => band.value < 90)
const short = (s: string, n = rotate.value ? 16 : 22) => (s.length > n ? s.slice(0, n - 1) + '…' : s)

// rounded data-end (top) bar anchored to the baseline
function barPath(x: number, w: number, y0: number, y1: number, round: boolean) {
  const h = y0 - y1, r = round ? Math.min(4, w / 2, h) : 0
  if (h <= 0) return ''
  return `M${x},${y0}V${y1 + r}Q${x},${y1} ${x + r},${y1}H${x + w - r}Q${x + w},${y1} ${x + w},${y1 + r}V${y0}Z`
}
type Bar = { d: string; color: string; cat: Cat; s: string; val: number; cx: number; cy: number }
const bars = computed<Bar[]>(() => {
  const out: Bar[] = [], { cats, series } = shaped.value
  const gap = 2, groupW = Math.min(band.value * 0.7, 140)
  cats.forEach((c, i) => {
    const x0 = xMid(i) - groupW / 2
    if (stacked.value || series.length === 1) {
      let acc = 0
      const present = series.filter((s) => (c.vals.get(s) ?? 0) > 0)
      present.forEach((s, j) => {
        const val = c.vals.get(s)!, top = y(acc + val), bot = y(acc) - (j > 0 ? gap : 0)
        out.push({ d: barPath(x0, groupW, bot, top, j === present.length - 1), color: colorOf(s), cat: c, s, val, cx: xMid(i), cy: top })
        acc += val
      })
    } else {
      const bw = (groupW - gap * (series.length - 1)) / series.length
      series.forEach((s, j) => {
        const val = c.vals.get(s) ?? 0
        if (val <= 0) return
        const x = x0 + j * (bw + gap)
        out.push({ d: barPath(x, bw, y(0), y(val), true), color: colorOf(s), cat: c, s, val, cx: x + bw / 2, cy: y(val) })
      })
    }
  })
  return out
})
const lines = computed(() => shaped.value.series.map((s) => ({
  s, color: colorOf(s),
  pts: shaped.value.cats.map((c, i) => ({ x: xMid(i), y: y(c.vals.get(s) ?? 0), val: c.vals.get(s) ?? 0, cat: c })),
})))
// pie: categories as slices (series ignored), largest 7 + Other
const slices = computed(() => {
  let cats = shaped.value.cats.map((c) => ({ label: c.label, val: Math.max(0, c.total), cat: c as Cat | null })).filter((c) => c.val > 0).sort((a, b) => b.val - a.val)
  if (cats.length > 8) { const rest = cats.slice(7).reduce((a, c) => a + c.val, 0); cats = [...cats.slice(0, 7), { label: 'Other', val: rest, cat: null }] }
  const total = cats.reduce((a, c) => a + c.val, 0) || 1
  const cx = W.value / 2 - 120, cy = H / 2, r = Math.min(H / 2 - 20, 170)
  let a0 = -Math.PI / 2
  return cats.map((c, i) => {
    const a1 = a0 + (c.val / total) * Math.PI * 2, large = a1 - a0 > Math.PI ? 1 : 0
    const p = (a: number) => `${cx + r * Math.cos(a)},${cy + r * Math.sin(a)}`
    const d = cats.length === 1 ? `M${cx - r},${cy}a${r},${r} 0 1,0 ${2 * r},0a${r},${r} 0 1,0 ${-2 * r},0` : `M${cx},${cy}L${p(a0)}A${r},${r} 0 ${large} 1 ${p(a1)}Z`
    const mid = (a0 + a1) / 2
    const s = { ...c, d, color: c.label === 'Other' ? '#6b6b75' : SERIES[i % SERIES.length], pct: (c.val / total) * 100, lx: cx + r * 0.62 * Math.cos(mid), ly: cy + r * 0.62 * Math.sin(mid) }
    a0 = a1
    return s
  })
})

// ---- hover & drill ----
const tip = ref<{ x: number; y: number; title: string; rows: { color: string; label: string; val: number }[] } | null>(null)
function hoverBar(b: Bar) { tip.value = { x: b.cx, y: b.cy, title: b.cat.label, rows: [{ color: b.color, label: b.s, val: b.val }] } }
function hoverX(ev: MouseEvent) {
  const svg = ev.currentTarget as SVGSVGElement, r = svg.getBoundingClientRect()
  const i = Math.floor((ev.clientX - r.left - pad.l) / band.value)
  const c = shaped.value.cats[i]
  if (!c) { tip.value = null; return }
  tip.value = { x: xMid(i), y: pad.t + 10, title: c.label, rows: shaped.value.series.map((s) => ({ color: colorOf(s), label: s, val: c.vals.get(s) ?? 0 })) }
}
function drillCat(c: Cat | null, s?: string) {
  if (!c) return
  const keys = gbs.value.length > 1 && s ? c.keys.get(s) : [c.key]
  if (!keys) return
  const fs = drillFilters(props.meta, gbs.value.slice(0, keys.length), keys)
  if (fs) emit('drill', fs, gbs.value.length > 1 && s ? [c.label, s] : [c.label])
}
const choices = computed(() => groupChoices(props.meta).filter((c) => !gbs.value.includes(c.spec)))
function addGb(spec: string) { gbOpen.value = false; gbs.value = [...gbs.value, spec].slice(-2); load() }
function removeGb(i: number) { gbs.value.splice(i, 1); load() }
function setMeasure(m: string) { measure.value = m; measOpen.value = false; load() }
const fmt = (x: number) => fmtMeasure(props.meta, measure.value, x)
const totalAll = computed(() => shaped.value.cats.reduce((a, c) => a + c.total, 0))
</script>

<template>
  <div class="gv" @click="measOpen = false; gbOpen = false">
    <div class="tb">
      <div class="dd" @click.stop>
        <button class="btn primary" @click="measOpen = !measOpen">{{ measureLabel(meta, measure) }} ▾</button>
        <div v-if="measOpen" class="dropdown mlist">
          <a v-for="f in measureFields(meta)" :key="f.name" :class="{ on: measure === f.name }" @click="setMeasure(f.name)">{{ f.label }}</a>
          <div class="sep" /><a :class="{ on: measure === '__count' }" @click="setMeasure('__count')">Count</a>
        </div>
      </div>
      <div class="seg">
        <button class="btn" :class="{ on: chart === 'bar' }" title="Bar Chart" @click="chart = 'bar'">▮▮</button>
        <button class="btn" :class="{ on: chart === 'line' }" title="Line Chart" @click="chart = 'line'">⟋</button>
        <button class="btn" :class="{ on: chart === 'pie' }" title="Pie Chart" @click="chart = 'pie'">◔</button>
      </div>
      <button v-if="chart === 'bar' && shaped.series.length > 1" class="btn" :class="{ on: stacked }" title="Stacked" @click="stacked = !stacked">☰ Stacked</button>
      <div class="seg" v-if="chart !== 'pie'">
        <button class="btn" :class="{ on: order === 1 }" title="Ascending" @click="order = order === 1 ? 0 : 1">↑</button>
        <button class="btn" :class="{ on: order === -1 }" title="Descending" @click="order = order === -1 ? 0 : -1">↓</button>
      </div>
      <span class="gb">
        <span v-for="(g, i) in gbs" :key="g" class="facet"><b>≡</b>{{ specLabel(meta, g) }}<i @click="removeGb(i)">✕</i></span>
        <span class="dd" @click.stop><a class="addgb" @click="gbOpen = !gbOpen">+ Group by</a>
          <div v-if="gbOpen" class="dropdown glist"><a v-for="c in choices" :key="c.spec" @click="addGb(c.spec)">{{ c.label }}</a></div>
        </span>
      </span>
      <span class="sp" />
      <span class="tot">Total: <b>{{ fmt(totalAll) }}</b></span>
    </div>
    <div v-if="err" class="alert">{{ err }}</div>
    <div ref="box" class="chart">
      <div v-if="!shaped.cats.length && !loading" class="empty-state"><div class="big">📊</div><h3>No data</h3><p>No records match the current filters.</p></div>
      <svg v-else :width="W" :height="H" @mouseleave="tip = null" @mousemove="chart === 'line' && hoverX($event)">
        <template v-if="chart !== 'pie'">
          <g class="grid">
            <template v-for="t in ticks" :key="t">
              <line :x1="pad.l" :x2="W - pad.r" :y1="y(t)" :y2="y(t)" :class="{ base: t === 0 }" />
              <text :x="pad.l - 8" :y="y(t) + 4" text-anchor="end">{{ fmtCompact(t) }}</text>
            </template>
          </g>
          <g class="xl">
            <text v-for="(c, i) in shaped.cats" :key="String(c.key)" :x="xMid(i)" :y="H - pad.b + 18"
              :text-anchor="rotate ? 'end' : 'middle'" :transform="rotate ? `rotate(-35 ${xMid(i)} ${H - pad.b + 18})` : undefined">{{ short(c.label) }}<title>{{ c.label }}</title></text>
          </g>
          <g v-if="chart === 'bar'">
            <path v-for="(b, i) in bars" :key="i" :d="b.d" :fill="b.color" class="bar" :class="{ dim: tip && tip.title !== b.cat.label }"
              @mouseenter="hoverBar(b)" @mouseleave="tip = null" @click="drillCat(b.cat, b.s)" />
          </g>
          <g v-else>
            <line v-if="tip" class="cross" :x1="tip.x" :x2="tip.x" :y1="pad.t" :y2="pad.t + ih" />
            <g v-for="l in lines" :key="l.s">
              <polyline :points="l.pts.map((p) => `${p.x},${p.y}`).join(' ')" fill="none" :stroke="l.color" stroke-width="2" stroke-linejoin="round" />
              <circle v-for="(p, i) in l.pts" :key="i" :cx="p.x" :cy="p.y" r="4" :fill="l.color" class="dotm" @click="drillCat(p.cat, l.s)" />
            </g>
          </g>
        </template>
        <g v-else>
          <path v-for="s in slices" :key="s.label" :d="s.d" :fill="s.color" class="slice"
            @mouseenter="tip = { x: s.lx, y: s.ly, title: s.label, rows: [{ color: s.color, label: `${s.pct.toFixed(1)} %`, val: s.val }] }" @mouseleave="tip = null" @click="drillCat(s.cat)" />
        </g>
      </svg>
      <div v-if="tip" class="tip" :style="{ left: tip.x + 'px', top: tip.y + 'px' }">
        <div class="tt">{{ tip.title }}</div>
        <div v-for="r in tip.rows" :key="r.label" class="tr"><i :style="{ background: r.color }" />{{ r.label }}<b>{{ fmt(r.val) }}</b></div>
      </div>
      <div v-if="chart === 'pie' && slices.length" class="plegend">
        <div v-for="s in slices" :key="s.label" class="li"><i :style="{ background: s.color }" /><span class="ln">{{ s.label }}</span><span class="lv">{{ fmt(s.val) }}</span><span class="lp">{{ s.pct.toFixed(1) }}%</span></div>
      </div>
      <div v-else-if="shaped.series.length > 1" class="legend">
        <span v-for="s in shaped.series" :key="s" class="li"><i :style="{ background: colorOf(s) }" />{{ s }}</span>
      </div>
    </div>
  </div>
</template>

<style scoped>
.gv { display: flex; flex-direction: column; flex: 1; min-height: 0; padding: 10px 16px; gap: 10px; }
.tb { display: flex; gap: 6px; align-items: center; flex-wrap: wrap; } .dd { position: relative; }
.mlist, .glist { top: 34px; left: 0; min-width: 220px; max-height: 50vh; overflow: auto; }
.mlist a { padding-left: 26px !important; } .mlist a.on::before { content: '✓'; position: absolute; margin-left: -14px; color: var(--link); }
.seg { display: flex; } .seg .btn { border-radius: 0; } .seg .btn:first-child { border-radius: 4px 0 0 4px; } .seg .btn:last-child { border-radius: 0 4px 4px 0; }
.btn.on { background: var(--arrow-cur); color: #fff; border-color: var(--link); }
.gb { display: inline-flex; gap: 6px; align-items: center; margin-left: 8px; }
.facet { display: inline-flex; align-items: center; background: var(--btn2); border-radius: 3px; font-size: 13px; overflow: hidden; }
.facet b { background: #0f7b74; color: #fff; padding: 1px 6px; font-weight: 400; } .facet i { font-style: normal; padding: 0 6px; cursor: pointer; opacity: .7; }
.addgb { color: var(--link); cursor: pointer; font-size: 13px; }
.sp { flex: 1; } .tot { color: var(--muted); } .tot b { color: var(--text-strong); font-variant-numeric: tabular-nums; }
.chart { position: relative; flex: 1; min-height: 440px; }
svg { display: block; font-size: 12px; }
.grid line { stroke: #ffffff12; } .grid line.base { stroke: #ffffff40; }
.grid text, .xl text { fill: var(--muted); }
.bar { cursor: pointer; transition: opacity .12s; } .bar.dim { opacity: .45; }
.slice { cursor: pointer; stroke: var(--bg); stroke-width: 2; transition: opacity .12s; } .slice:hover { opacity: .85; }
.dotm { stroke: var(--bg); stroke-width: 2; cursor: pointer; }
.cross { stroke: #ffffff40; stroke-dasharray: 3 3; }
.tip { position: absolute; transform: translate(-50%, calc(-100% - 10px)); background: var(--surface2); border: 1px solid var(--border); border-radius: 6px; padding: 6px 10px; pointer-events: none; box-shadow: var(--shadow); white-space: nowrap; z-index: 5; }
.tt { font-weight: 600; color: var(--text-strong); margin-bottom: 2px; }
.tr { display: flex; align-items: center; gap: 6px; font-size: 13px; } .tr i { width: 10px; height: 10px; border-radius: 2px; } .tr b { margin-left: auto; padding-left: 14px; font-variant-numeric: tabular-nums; color: var(--text-strong); }
.legend { display: flex; flex-wrap: wrap; gap: 14px; justify-content: center; padding-top: 6px; font-size: 13px; }
.li { display: inline-flex; align-items: center; gap: 6px; } .li i { width: 10px; height: 10px; border-radius: 2px; flex: none; }
.plegend { position: absolute; right: 24px; top: 40px; display: grid; gap: 8px; min-width: 260px; font-size: 13px; }
.plegend .li { display: grid; grid-template-columns: 10px 1fr auto 52px; gap: 8px; }
.lv { font-variant-numeric: tabular-nums; color: var(--text-strong); } .lp { color: var(--muted); text-align: right; }
.alert { background: #2a0e0e; color: #ffc9c9; padding: 6px 12px; border-radius: 4px; }
</style>
