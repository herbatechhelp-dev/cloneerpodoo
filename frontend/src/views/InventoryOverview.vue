<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, type Row } from '../api'

// Odoo Inventory Overview: one card per operation type with its open transfers.
const route = useRoute(), router = useRouter()
const app = route.params.app as string
const types = ref<Row[]>([]), pickings = ref<Row[]>([]), mos = ref<Row[]>([]), q = ref('')
onMounted(async () => {
  ;[types.value, pickings.value, mos.value] = await Promise.all([api.list('stock.picking.type'), api.list('stock.picking'), api.list('mrp.production')])
  types.value.sort((a, b) => a.id - b.id)
})
const nowStr = new Date().toISOString().replace('T', ' ').slice(0, 19)
const cards = computed(() => types.value
  .filter((t) => !q.value || t.complete_name.toLowerCase().includes(q.value.toLowerCase()))
  .map((t) => {
    const docs = t.code === 'mrp_operation' ? mos.value.filter((m) => m.picking_type_id === t.id) : pickings.value.filter((p) => p.picking_type_id === t.id)
    const open = docs.filter((d) => ['assigned', 'confirmed', 'progress'].includes(d.state))
    const late = open.filter((d) => (d.scheduled_date || d.date_start || '') < nowStr).length
    const waiting = docs.filter((d) => d.state === 'draft' || d.state === 'waiting').length
    return { t, open: open.length, late, waiting, ops: docs.filter((d) => d.state !== 'done' && d.state !== 'cancel').length }
  }))
const verb = (code: string) => (code === 'incoming' ? 'To Receive' : code === 'mrp_operation' ? 'To Manufacture' : 'To Process')
function openList(t: Row) {
  const m = t.code === 'mrp_operation' ? 'mrp.production' : 'stock.picking'
  router.push({ path: `/a/${app}/m/${m}`, query: { t: t.name, f: `picking_type_id=${t.id}` } })
}
</script>
<template>
  <div class="ovw">
    <div class="cp">
      <div class="crumbs"><span class="current big">Inventory Overview</span></div>
      <div class="search"><span>🔍</span><input v-model="q" placeholder="Search..." /></div>
      <div class="pager"><span>1-{{ cards.length }} / {{ cards.length }}</span></div>
    </div>
    <div class="grid">
      <div v-for="c in cards" :key="c.t.id" class="card" :class="{ hl: c.t.code === 'incoming' }">
        <a class="title" @click="openList(c.t)">{{ c.t.name }}</a>
        <div class="wh">{{ c.t.warehouse_id_name }}</div>
        <div class="row">
          <button class="btn primary" @click="openList(c.t)">{{ c.open ? `${c.open} ${verb(c.t.code)}` : 'Open' }}</button>
          <div v-if="c.late || c.waiting || c.ops" class="stats">
            <a v-if="c.waiting" @click="openList(c.t)"><span>Waiting</span><b>{{ c.waiting }}</b></a>
            <a v-if="c.late" @click="openList(c.t)"><span>Late</span><b>{{ c.late }}</b></a>
            <a v-if="c.ops" @click="openList(c.t)"><span>Operations</span><b>{{ c.ops }}</b></a>
          </div>
        </div>
        <div v-if="c.late" class="bar" :style="{ height: Math.min(80, 20 + c.late * 15) + 'px' }" />
      </div>
    </div>
  </div>
</template>
<style scoped>
.ovw { display: flex; flex-direction: column; flex: 1; min-height: 0; }
.search { margin: 0 auto; width: 460px; display: flex; gap: 6px; align-items: center; border: 1px solid var(--border); border-radius: 4px; padding: 3px 8px; }
.search input { border: 0; }
.grid { flex: 1; overflow: auto; display: grid; grid-template-columns: 1fr 1fr; gap: 6px; padding: 6px; align-content: start; }
.card { background: var(--surface); border: 1px solid var(--border); border-radius: 4px; padding: 12px 14px; min-height: 120px; position: relative; }
.card.hl { border-left: 2px solid #5bc0de; }
.title { color: var(--link); font-size: 16px; cursor: pointer; }
.wh { font-size: 13px; color: var(--text); }
.row { display: flex; justify-content: space-between; align-items: flex-start; margin-top: 12px; }
.stats { min-width: 140px; font-size: 13px; }
.stats a { display: flex; justify-content: space-between; color: var(--link); cursor: pointer; line-height: 1.6; }
.stats b { font-weight: 400; margin-left: 24px; }
.bar { width: 50px; background: #e86479; margin-top: 12px; }
</style>
