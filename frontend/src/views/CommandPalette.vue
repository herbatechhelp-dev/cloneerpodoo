<script setup lang="ts">
// Ctrl+K command palette (Odoo 19 has the same): fuzzy search over every menu the user can open.
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { flatMenus, state } from '../store'

const router = useRouter()
const open = ref(false), q = ref(''), sel = ref(0), input = ref<HTMLInputElement>()
const all = computed(() => (state.menus.length ? flatMenus() : []))
function score(text: string, needle: string) {
  // subsequence match; consecutive and word-start hits score higher
  let s = 0, i = 0, prev = -2
  const t = text.toLowerCase()
  for (const ch of needle.toLowerCase()) {
    const j = t.indexOf(ch, i)
    if (j < 0) return -1
    s += j === prev + 1 ? 3 : 1
    if (j === 0 || t[j - 1] === ' ' || t[j - 1] === '/') s += 2
    prev = j; i = j + 1
  }
  return s - t.length / 100
}
const hits = computed(() => {
  const n = q.value.trim()
  if (!n) return all.value.slice(0, 12)
  return all.value
    .map((h) => ({ h, s: score([h.app.name, ...h.path].join(' / '), n) }))
    .filter((x) => x.s >= 0).sort((a, b) => b.s - a.s).slice(0, 14).map((x) => x.h)
})
watch(q, () => (sel.value = 0))
function show() { open.value = true; q.value = ''; nextTick(() => input.value?.focus()) }
function go(i = sel.value) { const h = hits.value[i]; if (h) { open.value = false; router.push(h.to) } }
function key(e: KeyboardEvent) {
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') { e.preventDefault(); open.value ? (open.value = false) : show() }
  else if (open.value && e.key === 'Escape') open.value = false
}
function nav(e: KeyboardEvent) {
  if (e.key === 'ArrowDown') { e.preventDefault(); sel.value = Math.min(sel.value + 1, hits.value.length - 1) }
  if (e.key === 'ArrowUp') { e.preventDefault(); sel.value = Math.max(sel.value - 1, 0) }
  if (e.key === 'Enter') go()
}
onMounted(() => window.addEventListener('keydown', key))
onBeforeUnmount(() => window.removeEventListener('keydown', key))
defineExpose({ show })
</script>
<template>
  <div v-if="open" class="cp-back" @click.self="open = false">
    <div class="cp-box">
      <div class="cp-in"><span>🔍</span><input ref="input" v-model="q" placeholder="Search menus..." @keydown="nav" /><span class="kbd">Esc</span></div>
      <div class="cp-list">
        <a v-for="(h, i) in hits" :key="h.to + i" :class="{ on: i === sel }" @mouseenter="sel = i" @click="go(i)">
          <span class="ico" :style="{ background: h.app.color }">{{ h.app.icon }}</span>
          <span class="txt"><b>{{ h.path[h.path.length - 1] }}</b><small>{{ [h.app.name, ...h.path.slice(0, -1)].join(' / ') }}</small></span>
          <span v-if="h.item.res" class="tag">soon</span>
        </a>
        <div v-if="!hits.length" class="none">No menu matches “{{ q }}”</div>
      </div>
      <div class="cp-foot"><span><span class="kbd">↑</span> <span class="kbd">↓</span> navigate</span><span><span class="kbd">Enter</span> open</span><span><span class="kbd">Ctrl</span> <span class="kbd">K</span> toggle</span></div>
    </div>
  </div>
</template>
<style scoped>
.cp-back { position: fixed; inset: 0; z-index: 100; background: #000a; backdrop-filter: blur(3px); display: grid; place-items: start center; padding-top: 12vh; animation: fade .12s; }
.cp-box { width: min(640px, 92vw); background: var(--surface); border: 1px solid var(--border); border-radius: 10px; box-shadow: var(--shadow); overflow: hidden; animation: pop .15s; }
.cp-in { display: flex; align-items: center; gap: 10px; padding: 12px 16px; border-bottom: 1px solid var(--border); }
.cp-in input { font-size: 16px; border: 0; padding: 4px 0; }
.cp-list { max-height: 52vh; overflow: auto; padding: 6px; }
.cp-list a { display: flex; align-items: center; gap: 12px; padding: 7px 10px; border-radius: 6px; cursor: pointer; }
.cp-list a.on { background: var(--hover); box-shadow: inset 2px 0 0 var(--link); }
.ico { width: 26px; height: 26px; border-radius: 6px; display: grid; place-items: center; font-size: 13px; color: #fff; flex: none; }
.txt { display: flex; flex-direction: column; min-width: 0; } .txt b { font-weight: 500; color: var(--text-strong); }
.txt small { color: var(--muted); font-size: 12px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.tag { margin-left: auto; font-size: 11px; color: var(--muted); border: 1px solid var(--border); border-radius: 10px; padding: 0 7px; }
.none { padding: 24px; text-align: center; color: var(--muted); }
.cp-foot { display: flex; gap: 18px; padding: 8px 16px; border-top: 1px solid var(--border); color: var(--muted); font-size: 12px; }
</style>
