<script setup lang="ts">
// Navbar clock (Odoo ActivityMenu): my activities per model with late / today / future counts.
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api'
import { activityBus } from '../activity'

const router = useRouter()
const groups = ref<Awaited<ReturnType<typeof api.activitySystray>>>([])
const open = ref(false)
const badge = computed(() => groups.value.reduce((n, g) => n + g.overdue + g.today, 0))
async function load() { groups.value = await api.activitySystray().catch(() => []) }
let timer = 0
onMounted(() => { load(); timer = window.setInterval(load, 60000) })
onUnmounted(() => clearInterval(timer))
watch(() => activityBus.tick, load)
function go(model = '', filter = '') {
  open.value = false
  router.push({ path: '/a/Discuss/v/activities', query: { ...(model ? { model } : {}), ...(filter ? { state: filter } : {}) } })
}
const close = () => (open.value = false)
onMounted(() => document.addEventListener('click', close))
onUnmounted(() => document.removeEventListener('click', close))
</script>

<template>
  <div class="am" @click.stop>
    <button class="sys" title="Activities" @click="open = !open; open && load()">🕓<span v-if="badge" class="b">{{ badge }}</span></button>
    <div v-if="open" class="dropdown amd">
      <div v-if="!groups.length" class="none">Congratulations, you're done with your activities.</div>
      <a v-for="g in groups" :key="g.model" class="g" @click="go(g.model)">
        <span class="nm">{{ g.name }}</span>
        <span class="cs">
          <span class="c overdue" :class="{ z: !g.overdue }" @click.stop="go(g.model, 'overdue')">{{ g.overdue }} Late</span>
          <span class="c today" :class="{ z: !g.today }" @click.stop="go(g.model, 'today')">{{ g.today }} Today</span>
          <span class="c planned" :class="{ z: !g.planned }" @click.stop="go(g.model, 'planned')">{{ g.planned }} Future</span>
        </span>
      </a>
      <div class="sep" /><a class="all" @click="go()">View all activities</a>
    </div>
  </div>
</template>

<style scoped>
.am { position: relative; }
.sys { position: relative; }
.b { position: absolute; top: 4px; right: -2px; background: var(--danger); color: #fff; font-size: 10px; line-height: 15px; min-width: 15px; padding: 0 4px; border-radius: 8px; font-weight: 700; animation: pop .2s; }
.amd { right: 0; top: 40px; width: 340px; padding: 4px 0; }
.none { padding: 18px 16px; color: var(--muted); text-align: center; }
.g { display: flex; flex-direction: column; gap: 4px; padding: 8px 14px !important; cursor: pointer; }
.nm { color: var(--text-strong); font-weight: 600; }
.cs { display: flex; gap: 12px; font-size: 13px; }
.c.overdue { color: var(--danger); } .c.today { color: var(--warning); } .c.planned { color: var(--success); } .c.z { color: var(--muted); opacity: .6; }
.c:hover { text-decoration: underline; }
.all { text-align: center; color: var(--link) !important; cursor: pointer; }
</style>
