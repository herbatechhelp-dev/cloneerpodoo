<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api } from '../api'
import { fmtMoney } from '../format'

// Accounting > Review > Inventory > Inventory Valuation (periodic closing), like Odoo 19.
const date = ref(new Date().toISOString().slice(0, 10))
const rep = ref<Awaited<ReturnType<typeof api.stockClosing>>>()
const msg = ref(''), err = ref(false)
async function load() { rep.value = await api.stockClosing(date.value) }
onMounted(load)
async function generate() {
  try { const r = await api.postStockClosing(date.value); msg.value = `Closing entry ${r.entry} posted.`; err.value = false; await load() }
  catch (e: any) { msg.value = e.message; err.value = true }
}
const asOf = () => new Date(date.value + 'T00:00:00').toLocaleDateString('en-US')
</script>
<template>
  <div class="sc">
    <div class="cp">
      <button class="btn" @click="generate">Generate Entry</button>
      <div class="crumbs"><span class="current big">Inventory Valuation</span></div>
      <label class="asof">📅 As of {{ asOf() }}<input type="date" v-model="date" @change="load" /></label>
    </div>
    <div v-if="msg" class="alert" :class="{ err }">{{ msg }}</div>
    <div class="scroll">
      <div v-if="rep" class="sheet">
        <div class="sec"><span class="t link">Initial Balance</span><b>{{ fmtMoney(rep.initialTotal) }}</b></div>
        <div v-for="l in rep.initial" :key="'i' + l.account" class="row"><span>{{ l.account }}</span><span>{{ fmtMoney(l.value) }}</span></div>
        <div class="sec gap"><span class="t link">Inventory Loss</span><b>{{ fmtMoney(rep.inventoryLoss) }}</b></div>
        <template v-if="rep.lossLines.length">
          <div class="row head"><span /><span>Debit</span><span>Credit</span></div>
          <div v-for="(l, i) in rep.lossLines" :key="'l' + i" class="row three"><span>{{ l.account }}</span><span>{{ l.debit ? fmtMoney(l.debit) : '' }}</span><span>{{ l.credit ? fmtMoney(l.credit) : '' }}</span></div>
        </template>
        <div class="sec gap"><span class="t link">Cost of Production</span><b>{{ fmtMoney(rep.productionCost) }}</b></div>
        <template v-if="rep.productionLines.length">
          <div class="row head"><span /><span>Debit</span><span>Credit</span></div>
          <div v-for="(l, i) in rep.productionLines" :key="'p' + i" class="row three"><span>{{ l.account }}</span><span>{{ l.debit ? fmtMoney(l.debit) : '' }}</span><span>{{ l.credit ? fmtMoney(l.credit) : '' }}</span></div>
        </template>
        <div class="sec gap"><span class="t">Stock Variation</span><b>{{ fmtMoney(rep.variationTotal) }}</b></div>
        <template v-if="rep.variation.length">
          <div class="row head"><span /><span>Debit</span><span>Credit</span></div>
          <div v-for="(l, i) in rep.variation" :key="'v' + i" class="row three">
            <span>{{ l.account }}</span><span>{{ l.debit ? fmtMoney(l.debit) : '' }}</span><span>{{ l.credit ? fmtMoney(l.credit) : '' }}</span>
          </div>
        </template>
        <div class="sec gap"><span class="t">Ending Stock</span><b>{{ fmtMoney(rep.endingTotal) }}</b></div>
        <div v-for="l in rep.ending" :key="'e' + l.account" class="row"><span>{{ l.account }}</span><span>{{ fmtMoney(l.value) }}</span></div>
        <p v-if="rep.posted" class="posted">Closing entry {{ rep.posted }} is posted for this date.</p>
      </div>
    </div>
  </div>
</template>
<style scoped>
.sc { display: flex; flex-direction: column; flex: 1; min-height: 0; }
.asof { position: relative; margin: 0 auto; background: var(--btn2); padding: 5px 12px; border-radius: 4px; font-weight: 600; cursor: pointer; }
.asof input { position: absolute; inset: 0; opacity: 0; cursor: pointer; }
.alert { background: #0d2a1d; color: #b9f0cf; padding: 6px 16px; } .alert.err { background: #2a0e0e; color: #ffc9c9; }
.scroll { flex: 1; overflow: auto; padding: 24px; }
.sheet { max-width: 800px; margin: 0 auto; background: var(--surface); border: 1px solid var(--border); border-radius: 4px; padding: 24px; }
.sec { display: grid; grid-template-columns: 1fr 1fr; background: var(--surface2); padding: 6px 12px; }
.sec.gap { margin-top: 20px; }
.sec .t { font-weight: 700; } .sec .link { color: var(--link); } .sec b { font-weight: 700; }
.row { display: grid; grid-template-columns: 1fr 1fr; padding: 6px 16px; border-bottom: 1px solid var(--border); }
.row.three, .row.head { grid-template-columns: 1fr 0.5fr 0.5fr; }
.row.head { color: var(--text-strong); border-bottom: 1px solid var(--border); }
.posted { color: var(--muted); margin-top: 16px; }
</style>
