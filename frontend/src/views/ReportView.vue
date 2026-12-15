<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api'
import { fmtNum } from '../format'

const route = useRoute(), router = useRouter()
const name = route.params.name as string
const y = new Date().getFullYear()
const from = ref(`${y}-01-01`), to = ref(new Date().toISOString().slice(0, 10))
const rep = ref<Awaited<ReturnType<typeof api.report>>>()
const folded = ref<Set<number>>(new Set())
const pointInTime = name === 'balance-sheet' || name.startsWith('aged')
async function load() { rep.value = await api.report(name, from.value, to.value); folded.value = new Set() }
onMounted(load)
// rows of level 2 under a folded level-1 row are hidden
function visible(i: number) {
  const rows = rep.value!.rows
  if (rows[i].level < 2) return true
  for (let j = i - 1; j >= 0; j--) if (rows[j].level < 2) return !folded.value.has(j)
  return true
}
function toggle(i: number) { const s = new Set(folded.value); s.has(i) ? s.delete(i) : s.add(i); folded.value = s }
function drill(link?: string, label?: string) {
  if (link) router.push({ path: `/a/${route.params.app}/m/account.move.line`, query: { t: label, f: `account_id=${link}` } })
}
const amount = (v: number) => (Math.abs(v) < 0.005 ? '' : 'Rp ' + fmtNum(v))
</script>
<template>
  <div class="rv">
    <div class="cp">
      <div class="crumbs"><span class="current big">{{ rep?.title }}</span></div>
      <span class="sp" />
      <label v-if="!pointInTime">From <input type="date" v-model="from" @change="load" /></label>
      <label>{{ pointInTime ? 'As of' : 'To' }} <input type="date" v-model="to" @change="load" /></label>
    </div>
    <div class="scroll" v-if="rep">
      <table>
        <thead><tr><th /><th v-for="c in rep.columns" :key="c" class="n">{{ c }}</th></tr></thead>
        <tbody>
          <template v-for="(r, i) in rep.rows" :key="i">
            <tr v-if="visible(i)" :class="['l' + r.level, { b: r.bold, link: r.link }]" @click="r.level === 1 && !r.link ? toggle(i) : drill(r.link, r.label)">
              <td :style="{ paddingLeft: 16 + r.level * 20 + 'px' }">
                <span v-if="r.level === 1 && rep.rows[i + 1]?.level === 2" class="caret">{{ folded.has(i) ? '▸' : '▾' }}</span>{{ r.label }}
              </td>
              <td v-for="(v, k) in r.values" :key="k" class="n">{{ amount(v) }}</td>
            </tr>
          </template>
        </tbody>
      </table>
    </div>
  </div>
</template>
<style scoped>
.rv { display: flex; flex-direction: column; flex: 1; min-height: 0; }
.sp { flex: 1; }
label { display: flex; align-items: center; gap: 6px; } label input { width: 150px; border: 1px solid var(--border); border-radius: 4px; }
.scroll { flex: 1; overflow: auto; padding: 12px 24px; }
table { width: 100%; max-width: 1200px; border-collapse: collapse; background: var(--surface); border: 1px solid var(--border); }
th { text-align: left; padding: 10px 16px; border-bottom: 1px solid var(--border); font-weight: 500; color: var(--text-strong); }
td { padding: 6px 16px; border-bottom: 1px solid var(--border); white-space: nowrap; }
.n { text-align: right; width: 170px; }
tr.b td { font-weight: 700; color: var(--text-strong); }
tr.l0 td { background: var(--surface2); }
tr.l1 { cursor: pointer; }
tr.link:hover td, tr.l1:hover td { background: var(--hover); }
tr.link td:first-child { color: var(--link); }
.caret { display: inline-block; width: 16px; color: var(--muted); }
</style>
