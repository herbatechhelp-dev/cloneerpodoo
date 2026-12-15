<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, type Row } from '../api'
import { fmtMoney } from '../format'

// Accounting Dashboard: one card per journal, like Odoo's journal kanban.
const route = useRoute(), router = useRouter()
const app = route.params.app as string
const journals = ref<Row[]>([]), moves = ref<Row[]>([]), accounts = ref<Row[]>([])
onMounted(async () => {
  ;[journals.value, moves.value, accounts.value] = await Promise.all([api.list('account.journal'), api.list('account.move'), api.list('account.account')])
  journals.value.sort((a, b) => a.id - b.id)
})
const today = new Date().toISOString().slice(0, 10)
const typeOf = (j: Row) => (j.type === 'sale' ? 'out_invoice' : 'in_invoice')
const cards = computed(() => journals.value.filter((j) => ['sale', 'purchase', 'bank', 'cash', 'general'].includes(j.type)).map((j) => {
  const ms = moves.value.filter((m) => m.journal_id === j.id)
  const inv = ms.filter((m) => m.move_type !== 'entry')
  const draft = inv.filter((m) => m.state === 'draft')
  const unpaid = inv.filter((m) => m.state === 'posted' && m.amount_residual > 0.005)
  const late = unpaid.filter((m) => (m.invoice_date_due || '') < today)
  const bal = accounts.value.find((a) => a.id === j.default_account_id)?.current_balance ?? 0
  return { j, draft, unpaid, late, bal, entries: ms.length,
    sum: (l: Row[]) => l.reduce((s, m) => s + (m.amount_residual ?? m.amount_total ?? 0), 0) }
}))
const list = (_j: Row, f: string, t: string) => router.push({ path: `/a/${app}/m/account.move`, query: { t, f } })
const newDoc = (j: Row) => router.push({ path: `/a/${app}/m/account.move/new`, query: { t: j.type === 'sale' ? 'Invoices' : 'Bills', d: `move_type=${typeOf(j)}` } })
const payments = (j: Row) => router.push({ path: `/a/${app}/m/account.payment`, query: { t: j.name, f: `journal_id=${j.id}` } })
</script>
<template>
  <div class="dash">
    <div class="cp"><div class="crumbs"><span class="current big">Accounting Dashboard</span></div></div>
    <div class="grid">
      <div v-for="c in cards" :key="c.j.id" class="card">
        <div class="head"><a class="title" @click="list(c.j, `journal_id=${c.j.id}`, c.j.name)">{{ c.j.name }}</a><span class="code">{{ c.j.code }}</span></div>
        <div class="row">
          <div class="actions">
            <button v-if="c.j.type === 'sale'" class="btn primary" @click="newDoc(c.j)">New Invoice</button>
            <button v-else-if="c.j.type === 'purchase'" class="btn primary" @click="newDoc(c.j)">Upload</button>
            <button v-else-if="c.j.type === 'bank' || c.j.type === 'cash'" class="btn primary" @click="payments(c.j)">Payments</button>
            <button v-else class="btn" @click="list(c.j, `journal_id=${c.j.id}`, c.j.name)">Entries</button>
          </div>
          <div class="stats">
            <template v-if="c.j.type === 'sale' || c.j.type === 'purchase'">
              <a @click="list(c.j, 'state=draft', 'To Validate')"><span>{{ c.draft.length }} To Validate</span><b>{{ fmtMoney(c.sum(c.draft)) }}</b></a>
              <a @click="list(c.j, `move_type=${typeOf(c.j)}`, 'Unpaid')"><span>{{ c.unpaid.length }} Unpaid</span><b>{{ fmtMoney(c.sum(c.unpaid)) }}</b></a>
              <a @click="list(c.j, `move_type=${typeOf(c.j)}`, 'Late')" class="late"><span>{{ c.late.length }} Late</span><b>{{ fmtMoney(c.sum(c.late)) }}</b></a>
            </template>
            <template v-else-if="c.j.type === 'bank' || c.j.type === 'cash'">
              <a><span>Balance in GL</span><b>{{ fmtMoney(c.bal) }}</b></a>
            </template>
            <template v-else><a><span>Entries</span><b>{{ c.entries }}</b></a></template>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
<style scoped>
.dash { display: flex; flex-direction: column; flex: 1; min-height: 0; }
.grid { flex: 1; overflow: auto; display: grid; grid-template-columns: repeat(auto-fill, minmax(440px, 1fr)); gap: 8px; padding: 8px; align-content: start; }
.card { background: var(--surface); border: 1px solid var(--border); border-radius: 4px; padding: 12px 16px; min-height: 130px; }
.head { display: flex; justify-content: space-between; }
.title { color: var(--link); font-size: 16px; cursor: pointer; } .code { color: var(--muted); font-size: 12px; }
.row { display: flex; justify-content: space-between; margin-top: 14px; gap: 16px; }
.stats { min-width: 230px; font-size: 13px; }
.stats a { display: flex; justify-content: space-between; gap: 16px; color: var(--link); cursor: pointer; line-height: 1.7; }
.stats a.late { color: #e86479; } .stats b { font-weight: 400; color: var(--text); }
</style>
