<script setup lang="ts">
import { computed, onMounted, provide, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, type Field, type ModelMeta, type Row } from '../api'
import { badge, display, fmtMoney } from '../format'
import Chatter from './Chatter.vue'
import FieldInput from './FieldInput'
import WizardDialog from './WizardDialog.vue'

const route = useRoute(), router = useRouter()
const app = route.params.app as string
const model = route.params.model as string
const id = route.params.id as string
const isNew = id === 'new'
const listTitle = (route.query.t as string) || ''

const meta = ref<ModelMeta>(), rec = ref<Row>({}), msg = ref(''), err = ref(false)
const rel = ref<Record<string, Row[]>>({})
const childMeta = ref<Record<string, ModelMeta>>({})
const smart = ref<Awaited<ReturnType<typeof api.smart>>>([])
const tab = ref(''), gear = ref(false), dirty = ref(false), chatterKey = ref(0)
let pristine = ''

async function loadRel(m: string) { if (!rel.value[m]) rel.value[m] = await api.list(m) }
async function reload() {
  rec.value = await api.get(model, id)
  pristine = JSON.stringify(rec.value); dirty.value = false
  smart.value = await api.smart(model, id)
  chatterKey.value++
}
onMounted(async () => {
  meta.value = await api.meta(model)
  for (const f of meta.value.fields) {
    if (f.type === 'many2one' && f.relation) await loadRel(f.relation)
    if (f.type === 'one2many' && f.relation) {
      const cm = await api.meta(f.relation)
      childMeta.value[f.name] = cm
      for (const c of cols(f)) if (c.type === 'many2one' && c.relation) await loadRel(c.relation)
    }
  }
  if (!isNew) await reload()
  else {
    const r: Row = {}
    for (const f of meta.value.fields) if (f.default) r[f.name] = f.default
    // d=field=value, may repeat (calendar slot: start and stop)
    for (const d of ([] as string[]).concat((route.query.d as any) ?? [])) {
      const i = d.indexOf('='), k = d.slice(0, i), v = d.slice(i + 1)
      const ft = meta.value.fields.find((f) => f.name === k)?.type
      r[k] = ft === 'many2one' || ft === 'boolean' ? Number(v) : v
    }
    for (const f of meta.value.fields) if (f.type === 'one2many') r[f.name] = []
    rec.value = r
    pristine = JSON.stringify(r)
  }
})
watch(rec, () => { dirty.value = JSON.stringify(rec.value) !== pristine }, { deep: true })

const sf = computed(() => meta.value?.stateField ?? '')
const state = computed(() => (sf.value ? rec.value[sf.value] : ''))
const canWrite = computed(() => (isNew ? meta.value?.access?.create : meta.value?.access?.write) !== false)
const editable = computed(() => canWrite.value && !meta.value?.lockStates?.includes(state.value))
const stateLabel = (s: string) => meta.value?.fields.find((f) => f.name === sf.value)?.options?.find((o) => o.value === s)?.label ?? s
const cond = (c?: string) => { if (!c) return true; const [k, v] = c.split('='); return String(rec.value[k]) === v }
const buttons = computed(() => (isNew ? [] : meta.value?.buttons?.filter((b) => b.states.includes(state.value) && cond(b.if)) ?? []))
const steps = computed(() => { if (meta.value?.stage) return []; const s = meta.value?.steps ?? []; return state.value && !s.includes(state.value) ? [...s, state.value] : s })
// many2one stage status bar (crm stage_id): stages in sequence order, clicking one saves the record
const stageF = computed(() => meta.value?.fields.find((f) => f.name === meta.value?.stage))
const stages = computed(() => [...(rel.value[stageF.value?.relation ?? ''] ?? [])].filter((st) => !meta.value?.stageScope || st[meta.value.stageScope] === rec.value[meta.value.stageScope]).sort((a, b) => (a.sequence ?? 0) - (b.sequence ?? 0) || a.id - b.id))
async function setStage(sid: number) {
  if (!editable.value || isNew || rec.value[meta.value!.stage!] === sid) return
  rec.value[meta.value!.stage!] = sid
  await save()
}
const ribbon = computed(() => {
  const f = meta.value?.fields.find((x) => x.name === meta.value?.ribbon)
  const v = f ? rec.value[f.name] : ''
  if (!f || !v || v === f.options?.[0]?.value) return null
  return { cls: v, label: (f.options?.find((o) => o.value === v)?.label ?? v).toUpperCase() }
})

// Layout like Odoo: priority star + title, two field groups, then a notebook of pages.
const nameF = computed(() => meta.value?.fields.find((f) => f.name === meta.value?.nameField))
const stars = computed(() => meta.value?.fields.filter((f) => f.widget === 'priority' && !f.page) ?? [])
const TOTALS = ['amount_untaxed', 'amount_tax', 'amount_total']
// field.if: "field=value" / "field!=value" (Odoo's invisible attribute)
const shown = (f: Field) => { if (!f.if) return true; const neg = f.if.includes('!='); const [k, v] = f.if.split(neg ? '!=' : '='); return (String(rec.value[k] ?? '') === v) !== neg }
const head = computed(() => meta.value?.fields.filter((f) => shown(f) && !f.page && !f.listOnly && f.type !== 'one2many' && f.type !== 'text' && (f.name !== sf.value || !!meta.value?.stage)
  && f.widget !== 'priority' && !TOTALS.includes(f.name) && f.name !== meta.value?.nameField) ?? [])
const headTexts = computed(() => meta.value?.fields.filter((f) => shown(f) && !f.page && f.type === 'text') ?? [])
const sided = computed(() => head.value.some((f) => f.right))
const left = computed(() => (sided.value ? head.value.filter((f) => !f.right) : head.value.slice(0, Math.ceil(head.value.length / 2))))
const right = computed(() => (sided.value ? head.value.filter((f) => f.right) : head.value.slice(Math.ceil(head.value.length / 2))))
// pages holding line tables come first, like Odoo's notebooks
const pages = computed(() => {
  const fs = meta.value?.fields.filter((f) => f.page && !f.listOnly && shown(f)) ?? []
  const all = [...new Set(fs.map((f) => f.page!))]
  const withLines = all.filter((p) => fs.some((f) => f.page === p && f.type === 'one2many'))
  return [...withLines, ...all.filter((p) => !withLines.includes(p))]
})
// keep the active tab valid when conditional pages appear/disappear (and once the record is loaded)
let picked = false // until the user picks a tab, follow the first page (conditional pages appear once the record loads)
watch(() => pages.value, (ps) => { if (!picked || !ps.includes(tab.value)) tab.value = ps[0] ?? '' }, { immediate: true })
const inPage = (p: string) => meta.value?.fields.filter((f) => f.page === p && !f.listOnly && shown(f)) ?? []
// totals only under priced lines (invoices/orders), debit/credit sums under journal items
const priced = (p: string) => pageO2m(p).some((f) => childMeta.value[f.name]?.subtotal?.length)
const sumCol = (f: Field, c: string) => (rec.value[f.name] ?? []).reduce((s: number, l: Row) => s + (Number(l[c]) || 0), 0)
const hasDC = (f: Field) => cols(f).some((c) => c.name === 'debit') && cols(f).some((c) => c.name === 'credit')
const pageO2m = (p: string) => inPage(p).filter((f) => f.type === 'one2many')
const pageFields = (p: string) => inPage(p).filter((f) => f.type !== 'one2many' && !(pageO2m(p).length && f.type === 'text'))
const pageTerms = (p: string) => (pageO2m(p).length ? inPage(p).filter((f) => f.type === 'text') : [])

// line columns: explicit per form ("field" / "field:Label") or the child's list fields
function cols(f: Field): Field[] {
  const cm = childMeta.value[f.name]
  if (!cm) return []
  if (f.columns?.length) return f.columns.map((c) => { const [n, l] = c.split(':'); const cf = cm.fields.find((x) => x.name === n)!; return l ? { ...cf, label: l } : cf }).filter(Boolean)
  return cm.fields.filter((c) => c.inList && c.name !== f.inverse)
}
const taxOf = (tid: unknown) => rel.value['account.tax']?.find((t) => t.id === tid)
function lineAmounts(cm: ModelMeta, l: Row): [number, number] {
  if (!cm.subtotal?.[0]) return [0, 0]
  const sub = (Number(l[cm.subtotal[0]]) || 0) * (Number(l[cm.subtotal[1]]) || 0)
  const t = taxOf(l.tax_id)
  if (!t) return [sub, 0]
  if (t.price_include) { const u = sub / (1 + t.amount / 100); return [u, sub - u] }
  return [sub, (sub * t.amount) / 100]
}
const hasTotal = computed(() => meta.value?.fields.some((f) => f.name === 'amount_total'))
const totals = computed(() => {
  let u = 0, t = 0
  for (const f of meta.value?.fields.filter((x) => x.type === 'one2many') ?? []) for (const l of rec.value[f.name] ?? []) { const [a, b] = lineAmounts(childMeta.value[f.name], l); u += a; t += b }
  return { u, t }
})
const relName = (c: Field, v: unknown) => rel.value[c.relation!]?.find((x) => x.id === v)?.display_name ?? ''
const lineEditable = (f: Field) => editable.value && !f.readonly

function addLine(f: Field) {
  const l: Row = {}
  for (const c of cols(f)) if (c.type === 'float') l[c.name] = 0
  const cm = childMeta.value[f.name]
  if (cm.subtotal?.[0]) l[cm.subtotal[0]] = 1
  if ('product_uom_qty' in l && !cm.subtotal) l.product_uom_qty = 1
  rec.value[f.name].push(l)
}
function onLineM2o(f: Field, c: Field, l: Row) {
  if (c.name !== 'product_id') return
  const p = rel.value[c.relation!]?.find((x) => x.id === l[c.name])
  if (!p) return
  l.name = p.name
  for (const u of ['product_uom_id', 'product_uom']) if (cols(f).some((x) => x.name === u)) l[u] = p.uom_id
  const cm = childMeta.value[f.name]
  // 'auto': bills use the cost and purchase taxes, invoices the sales price and sales taxes
  const buy = c.priceFrom === 'standard_price' || (c.priceFrom === 'auto' && String(rec.value.move_type ?? '').startsWith('in_'))
  if (c.priceFrom && cm.subtotal?.[1]) l[cm.subtotal[1]] = p[buy ? 'standard_price' : 'list_price']
  if (cols(f).some((x) => x.name === 'tax_id')) l.tax_id = buy ? p.supplier_taxes_id : p.taxes_id
}

function payload(): Row {
  const body: Row = {}
  for (const f of meta.value!.fields) {
    if (f.readonly || f.computed || !shown(f)) continue
    if (f.type === 'one2many') {
      body[f.name] = (rec.value[f.name] ?? []).map((l: Row) => {
        const o: Row = {}
        for (const c of childMeta.value[f.name].fields) if (!c.readonly && !c.computed && c.name !== f.inverse && l[c.name] !== undefined) o[c.name] = l[c.name]
        return o
      })
    } else if (rec.value[f.name] !== undefined) body[f.name] = rec.value[f.name]
  }
  return body
}
function show(text: string, isErr = false) { msg.value = text; err.value = isErr }
const go = (rid: number | string) => router.replace({ path: `/a/${app}/m/${model}/${rid}`, query: { t: listTitle } })
async function save() {
  try {
    if (isNew) { const r = await api.create(model, payload()); go(r.id) }
    else { await api.update(model, id, payload()); await reload(); show('') }
    return true
  } catch (e: any) { show(e.message, true); return false }
}
async function discard() { if (isNew) router.back(); else { await reload(); show('') } }
const wizard = ref<{ name: string; model: string; title: string } | null>(null)
async function act(name: string, body?: Row) {
  if (isNew) return
  if (dirty.value && editable.value && !(await save())) return // Odoo saves before running a button
  const b = meta.value?.buttons?.find((x) => x.name === name)
  if (b?.wizard && !body) { wizard.value = { name, model: b.wizard, title: b.label }; return }
  wizard.value = null
  try {
    const r = await api.action(model, id, name, body)
    if (r.open) { router.push({ path: `/a/${app}/m/${r.open.model}/${r.open.id}` }); return }
    await reload(); show('')
  } catch (e: any) { show(e.message, true); await reload() }
}
function clickStep(s: string) { if (meta.value?.clickable && s !== state.value) act('to_' + s) }
async function del() {
  gear.value = false
  if (!confirm('Are you sure you want to delete this record?')) return
  try { await api.remove(model, id); router.push({ path: `/a/${app}/m/${model}`, query: { t: listTitle } }) } catch (e: any) { show(e.message, true) }
}
async function duplicate() {
  gear.value = false
  const body = payload()
  delete body[meta.value!.nameField]
  try { const r = await api.create(model, body); go(r.id) } catch (e: any) { show(e.message, true) }
}
function toggleStar(f: Field) {
  if (!editable.value) return
  const on = f.type === 'bool' ? !rec.value[f.name] : rec.value[f.name] !== '1'
  rec.value[f.name] = f.type === 'bool' ? (on ? 1 : 0) : on ? '1' : '0'
}
const starOn = (f: Field) => (f.type === 'bool' ? !!rec.value[f.name] : Number(rec.value[f.name]) > 0)

const ids: number[] = JSON.parse(sessionStorage.getItem('ids:' + model) || '[]')
const idx = computed(() => ids.indexOf(Number(id)))
const step = (d: number) => { const n = ids[(idx.value + d + ids.length) % ids.length]; if (n) go(n) }
const openSmart = (s: { model: string; filter: string; label: string }) => router.push({ path: `/a/${app}/m/${s.model}`, query: { t: s.label, f: s.filter } })
const openRel = (f: Field) => { const v = rec.value[f.name]; if (v && f.relation) router.push({ path: `/a/${app}/m/${f.relation}/${v}` }) }
const back = () => router.push({ path: `/a/${app}/m/${model}`, query: { t: listTitle } })
provide('form', { rec, editable, rel, openRel })
</script>

<template>
  <div v-if="meta" class="fv" @click="gear = false">
    <WizardDialog v-if="wizard" :wizard="wizard.model" :title="wizard.title" @close="wizard = null" @confirm="(v) => act(wizard!.name, v)" />
    <div class="cp">
      <button v-if="!meta.readonly && meta.access?.create !== false" class="btn outline" @click="router.push({ path: `/a/${app}/m/${model}/new`, query: { t: listTitle } })">New</button>
      <div class="crumbs">
        <span class="parent" @click="back">{{ listTitle || meta.label }}</span>
        <span class="current">
          {{ isNew ? 'New' : rec[meta.nameField] }}
          <span v-if="!isNew && !meta.readonly && (meta.access?.create !== false || meta.access?.unlink !== false)" class="gear" @click.stop="gear = !gear">⚙
            <div v-if="gear" class="dropdown" style="top:22px;left:0" @click.stop><a v-if="meta.access?.create !== false" @click="duplicate">⧉ Duplicate</a><a v-if="meta.access?.unlink !== false" @click="del">🗑 Delete</a></div>
          </span>
          <template v-if="dirty || isNew">
            <span class="dirty" title="Save manually" @click="save">☁︎⇡</span>
            <span class="dirty" title="Discard all changes" @click="discard">↶</span>
          </template>
        </span>
      </div>
      <div class="smart">
        <button v-for="s in smart" :key="s.label" class="stat" @click="openSmart(s)">
          <span class="si">{{ s.icon }}</span><span><b>{{ s.label }}</b><em>{{ s.count }}</em></span>
        </button>
      </div>
      <div v-if="!isNew && idx >= 0" class="pager">
        <span>{{ idx + 1 }} / {{ ids.length }}</span>
        <button class="btn" @click="step(-1)">‹</button><button class="btn" @click="step(1)">›</button>
      </div>
    </div>

    <div class="body">
      <div class="formcol">
        <div v-if="msg" class="alert" :class="{ err }">{{ msg }}</div>
        <div v-if="!isNew && !canWrite && !meta.readonly" class="alert ro-note">🔒 Read-only: your access rights do not allow editing this record.</div>
        <div class="statusbar" v-if="sf || buttons.length || stageF">
          <div class="btns"><button v-for="(b, i) in buttons" :key="b.name + i" class="btn" :class="{ primary: b.primary }" @click="act(b.name)">{{ b.label }}</button></div>
          <div v-if="stageF && !isNew" class="arrows click">
            <span v-for="st in stages" :key="st.id" class="arrow" :class="{ cur: rec[stageF.name] === st.id }" @click="setStage(st.id)"><span>{{ st.name }}</span></span>
          </div>
          <div v-if="sf && steps.length" class="arrows" :class="{ click: meta.clickable }">
            <span v-for="s in steps" :key="s" class="arrow" :class="{ cur: state === s, bad: state === s && ['cancel', 'rejected', 'fail'].includes(s) }" @click="clickStep(s)"><span>{{ stateLabel(s) }}</span></span>
          </div>
          <span v-else-if="sf && state && !stageF" class="badge" :class="badge(state)">{{ stateLabel(state) }}</span>
        </div>
        <div class="sheet">
          <div v-if="ribbon" class="ribbon" :class="ribbon.cls">{{ ribbon.label }}</div>
          <div v-if="['paid', 'in_payment', 'partial', 'reversed'].includes(rec.payment_state)" class="ribbon" :class="rec.payment_state">{{ { paid: 'PAID', in_payment: 'IN PAYMENT', partial: 'PARTIAL', reversed: 'REVERSED' }[rec.payment_state as string] }}</div>
          <div class="title">
            <span v-for="f in stars" :key="f.name" class="star" :class="{ on: starOn(f) }" @click="toggleStar(f)">{{ starOn(f) ? '★' : '☆' }}</span>
            <div class="tl">
              <h1 v-if="nameF?.readonly">{{ isNew ? 'New' : rec[meta.nameField] }}</h1>
              <input v-else v-model="rec[meta.nameField]" class="h1in" :placeholder="nameF?.label" :disabled="!editable" />
            </div>
          </div>
          <div class="groups">
            <div class="grp" v-for="(colf, ci) in [left, right]" :key="ci">
              <div class="row" v-for="f in colf" :key="f.name">
                <label>{{ f.label }}</label>
                <div class="val"><FieldInput :f="f" /></div>
              </div>
            </div>
          </div>
          <div v-for="t in headTexts" :key="t.name" class="row full"><label>{{ t.label }}</label><textarea v-model="rec[t.name]" rows="3" :disabled="!editable || t.readonly" /></div>

          <template v-if="pages.length">
            <div class="tabs"><a v-for="p in pages" :key="p" :class="{ on: tab === p }" @click="tab = p; picked = true">{{ p }}</a></div>
            <div v-for="p in pages" v-show="tab === p" :key="p" class="tabpane">
              <template v-for="f in pageO2m(p)" :key="f.name">
                <table class="lines" v-if="childMeta[f.name]">
                  <thead><tr><th v-if="lineEditable(f)" class="h" /><th v-for="c in cols(f)" :key="c.name" :class="{ n: c.type === 'float' }">{{ c.label }}</th><th v-if="lineEditable(f)" /></tr></thead>
                  <tbody>
                    <tr v-for="(l, i) in rec[f.name]" :key="i">
                      <td v-if="lineEditable(f)" class="h">⠿</td>
                      <td v-for="c in cols(f)" :key="c.name" :class="{ n: c.type === 'float' }">
                        <template v-if="c.name === 'price_subtotal'">{{ fmtMoney(lineAmounts(childMeta[f.name], l)[0]) }}</template>
                        <template v-else-if="c.readonly || !lineEditable(f)">
                          <span v-if="c.type === 'many2one'" :class="{ link: c.name === 'product_id' }">{{ relName(c, l[c.name]) || l[c.name + '_name'] }}</span>
                          <span v-else-if="c.name === 'state'" class="badge" :class="badge(l[c.name])">{{ display(c, l) }}</span>
                          <template v-else>{{ display(c, l) }}</template>
                        </template>
                        <select v-else-if="c.type === 'many2one'" v-model="l[c.name]" :class="{ link: c.name === 'product_id' }" @change="onLineM2o(f, c, l)">
                          <option :value="null"></option>
                          <option v-for="o in rel[c.relation!]" :key="o.id" :value="o.id">{{ o.display_name ?? o.name }}</option>
                        </select>
                        <input v-else-if="c.type === 'float'" type="number" step="any" v-model.number="l[c.name]" />
                        <input v-else v-model="l[c.name]" />
                      </td>
                      <td v-if="lineEditable(f)" class="x"><span @click="rec[f.name].splice(i, 1)">🗑</span></td>
                    </tr>
                    <tr v-if="hasDC(f) && rec[f.name]?.length" class="sum">
                      <td v-if="lineEditable(f)" /><td v-for="c in cols(f)" :key="c.name" :class="{ n: c.type === 'float' }">{{ c.name === 'debit' || c.name === 'credit' ? fmtMoney(sumCol(f, c.name)) : '' }}</td><td v-if="lineEditable(f)" />
                    </tr>
                    <tr v-if="hasDC(f) && Math.abs(sumCol(f, 'debit') - sumCol(f, 'credit')) > 0.005" class="unbal"><td :colspan="cols(f).length + 2">Unbalanced by {{ fmtMoney(sumCol(f, 'debit') - sumCol(f, 'credit')) }}</td></tr>
                    <tr v-if="lineEditable(f)" class="add"><td /><td :colspan="cols(f).length + 1">
                      <a class="link" @click="addLine(f)">{{ cols(f).some((c) => c.name === 'product_id') ? 'Add a product' : 'Add a line' }}</a>
                    </td></tr>
                    <tr v-if="!rec[f.name]?.length && !lineEditable(f)"><td :colspan="cols(f).length" class="none">No records</td></tr>
                  </tbody>
                </table>
              </template>
              <div v-if="pageO2m(p).length && (pageTerms(p).length || (hasTotal && priced(p)))" class="foot">
                <textarea v-for="t in pageTerms(p)" :key="t.name" v-model="rec[t.name]" rows="2" :placeholder="t.label + '...'" :disabled="!editable" class="terms" />
                <div v-if="hasTotal && priced(p)" class="totals">
                  <div><span>Untaxed Amount:</span><b>{{ fmtMoney(totals.u) }}</b></div>
                  <div v-if="totals.t"><span>Taxes:</span><b>{{ fmtMoney(totals.t) }}</b></div>
                  <div class="grand"><span>Total:</span><b>{{ fmtMoney(totals.u + totals.t) }}</b></div>
                  <div v-if="'amount_residual' in rec && rec.state === 'posted'" class="due"><span>Amount Due:</span><b>{{ fmtMoney(rec.amount_residual) }}</b></div>
                </div>
              </div>
              <div v-if="pageFields(p).length" class="groups pagegrid">
                <template v-for="(f, fi) in pageFields(p)" :key="f.name">
                <div v-if="f.section && f.section !== pageFields(p)[fi - 1]?.section" class="section-h">{{ f.section }}</div>
                <div class="row" :class="{ full: f.type === 'text' }">
                  <label>{{ f.label }}</label>
                  <div class="val">
                    <textarea v-if="f.type === 'text'" v-model="rec[f.name]" rows="3" :disabled="!editable || f.readonly" />
                    <FieldInput v-else :f="f" />
                  </div>
                </div>
                </template>
              </div>
            </div>
          </template>
        </div>
      </div>
      <Chatter v-if="!isNew" :key="chatterKey" :model="model" :id="id" />
    </div>
  </div>
</template>


<style scoped>
.fv { display: flex; flex-direction: column; flex: 1; min-height: 0; }
.gear { position: relative; font-size: 13px; cursor: pointer; opacity: .8; }
.dirty { cursor: pointer; color: var(--tab); font-size: 14px; }
.smart { flex: 1; display: flex; justify-content: center; }
.stat { display: flex; align-items: center; gap: 8px; background: transparent; border: 1px solid var(--border); color: var(--text); padding: 3px 14px; min-width: 104px; text-align: left; }
.stat + .stat { border-left: 0; }
.stat:first-child { border-radius: 4px 0 0 4px; } .stat:last-child { border-radius: 0 4px 4px 0; }
.stat:hover { background: var(--hover); }
.stat .si { font-size: 16px; } .stat b { display: block; font-weight: 400; font-size: 12px; line-height: 1.2; } .stat em { font-style: normal; color: var(--tab); font-size: 12px; }
.body { flex: 1; display: flex; min-height: 0; }
.formcol { flex: 1 1 62%; overflow: auto; padding: 8px 16px 24px; border-right: 1px solid var(--border); }
.alert { background: #0d2a1d; color: #b9f0cf; border: 1px solid #1d5a3c; padding: 6px 12px; border-radius: 4px; margin-bottom: 8px; }
.alert.ro-note { background: var(--surface2); color: var(--muted); border-color: var(--border); }
.alert.err { background: #2a0e0e; color: #ffc9c9; border-color: #6b2323; }
.statusbar { display: flex; align-items: center; justify-content: space-between; gap: 8px; margin-bottom: 8px; min-height: 30px; }
.btns { display: flex; gap: 4px; flex-wrap: wrap; }
.arrows { display: flex; }
.arrows.click .arrow { cursor: pointer; }
.arrow { position: relative; background: var(--btn2); color: var(--muted); padding: 4px 14px 4px 22px; margin-left: -6px; font-size: 14px; font-weight: 500;
  clip-path: polygon(0 0, calc(100% - 12px) 0, 100% 50%, calc(100% - 12px) 100%, 0 100%, 12px 50%); }
.arrow:first-child { padding-left: 14px; margin-left: 0; clip-path: polygon(0 0, calc(100% - 12px) 0, 100% 50%, calc(100% - 12px) 100%, 0 100%); }
.arrow.cur { background: var(--link); color: #fff; }
.arrow.cur > span { position: relative; z-index: 1; }
.arrow.cur::before { content: ''; position: absolute; inset: 1px 1px 1px 2px; background: var(--arrow-cur); clip-path: inherit; }
.arrow.bad { background: var(--danger); } .arrow.bad::before { background: #3a1415; }
.sheet { position: relative; overflow: hidden; background: var(--surface); border: 1px solid var(--border); border-radius: 4px; padding: 16px 16px 24px; }
.title { display: flex; align-items: flex-start; gap: 8px; margin-bottom: 12px; }
.tl { flex: 1; }
.star { font-size: 26px; line-height: 1.4; cursor: pointer; color: var(--muted); } .star.on { color: #f3cc00; }
.title h1 { font-size: 34px; font-weight: 500; margin: 0; color: var(--text-strong); line-height: 1.2; }
.h1in { font-size: 30px; font-weight: 500; }
.groups { display: grid; grid-template-columns: 1fr 1fr; gap: 0 32px; }
.row { display: flex; align-items: flex-start; min-height: 34px; padding: 3px 0; }
.row.full { grid-column: 1 / -1; }
.row label { flex: 0 0 34%; font-weight: 500; color: var(--text); padding-top: 3px; }
.row.full label { flex-basis: 17%; }
.val { flex: 1; min-width: 0; padding-top: 1px; }
.val :deep(.ro) { display: inline-block; padding: 2px 4px; }
.val :deep(.chk) { width: auto; accent-color: var(--primary); }
.tabs { display: flex; gap: 2px; border-bottom: 1px solid var(--border); margin-top: 20px; flex-wrap: wrap; }
.tabs a { padding: 8px 16px; background: var(--btn2); cursor: pointer; border-top: 2px solid transparent; }
.tabs a.on { background: transparent; color: var(--tab); border-top-color: var(--tab); border-left: 1px solid var(--border); border-right: 1px solid var(--border); }
.tabpane { padding-top: 4px; }
.pagegrid { margin-top: 12px; }
.lines { width: 100%; border-collapse: collapse; }
.lines th { text-align: left; font-weight: 700; color: var(--text-strong); padding: 10px 8px; border-bottom: 1px solid var(--border); white-space: nowrap; }
.lines td { padding: 8px; border-bottom: 1px solid var(--border); vertical-align: top; }
.lines .h { width: 18px; color: var(--muted); padding-right: 0; cursor: grab; }
.lines .n { text-align: right; } .lines .n input { text-align: right; }
.lines .x { width: 28px; cursor: pointer; opacity: .7; }
.lines tr.add td { border-bottom: 0; }
.lines .none { color: var(--muted); text-align: center; }
.lines tr.sum td { font-weight: 700; border-bottom: 0; }
.lines tr.unbal td { color: #e86479; border-bottom: 0; }
select.link { color: var(--link); }
.foot { display: flex; justify-content: space-between; gap: 24px; margin-top: 12px; align-items: flex-start; }
.terms { flex: 1; color: var(--muted); }
.totals { min-width: 300px; margin-left: auto; border-top: 1px solid var(--border); }
.totals div { display: flex; justify-content: space-between; padding: 4px 0; }
.totals .due { font-weight: 700; }
.ribbon { position: absolute; top: 22px; right: -44px; width: 180px; text-align: center; transform: rotate(45deg); background: var(--success); color: #fff; font-weight: 700; font-size: 13px; padding: 4px 0; z-index: 2; }
.ribbon.in_payment, .ribbon.partial { background: var(--info); } .ribbon.lost { background: var(--danger); } .ribbon.reversed { background: var(--muted); }
.totals .grand { font-size: 18px; border-top: 1px solid var(--border); margin-top: 4px; padding-top: 6px; }
</style>
