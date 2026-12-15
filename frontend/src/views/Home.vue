<script setup lang="ts">
import { computed, ref } from 'vue'
import { state } from '../store'
import CommandPalette from './CommandPalette.vue'
import UserMenu from './UserMenu.vue'

const palette = ref<InstanceType<typeof CommandPalette>>()
const greet = computed(() => {
  const h = new Date().getHours()
  return h < 11 ? 'Selamat pagi' : h < 15 ? 'Selamat siang' : h < 19 ? 'Selamat sore' : 'Selamat malam'
})
</script>
<template>
  <div class="home">
    <div class="banner">Database neutralized for testing: no emails sent, etc.</div>
    <div class="top"><span v-if="state.debug" title="Developer mode">🐞</span><span>{{ state.company }}</span><UserMenu /></div>
    <div class="hello">{{ greet }}, <b>{{ state.user }}</b></div>
    <button class="search" @click="palette?.show()"><span>⌕</span> Search apps and menus <span class="kbd">Ctrl K</span></button>
    <div class="grid">
      <router-link v-for="(a, i) in state.menus" :key="a.name" :to="`/a/${encodeURIComponent(a.name)}`" class="app" :style="{ '--c': a.color, animationDelay: i * 18 + 'ms' }">
        <div class="ico">{{ a.icon }}</div>
        <div class="name">{{ a.name }}</div>
      </router-link>
    </div>
    <div v-if="!state.menus.length" class="empty-state"><div class="big">🔒</div><h3>No apps for this user</h3><p>Ask an administrator to grant access rights.</p></div>
    <CommandPalette ref="palette" />
  </div>
</template>
<style scoped>
.home { min-height: 100vh; color: #e6edf3; background:
  radial-gradient(900px 500px at 15% -10%, #8a56821c, transparent 60%), radial-gradient(800px 500px at 100% 110%, #19d3c112, transparent 60%), #000; }
.top { display: flex; justify-content: flex-end; align-items: center; gap: 14px; padding: 8px 18px; font-size: 13px; }
.hello { text-align: center; margin-top: 28px; font-size: 15px; color: var(--muted); } .hello b { color: var(--text-strong); font-weight: 500; }
.search { display: flex; align-items: center; gap: 10px; margin: 14px auto 0; width: min(420px, 86vw); padding: 8px 14px; border-radius: 22px;
  background: #0d0d10; border: 1px solid var(--border); color: var(--muted); font-size: 14px; transition: border-color .15s, box-shadow .15s; }
.search:hover { border-color: #3a3a44; box-shadow: var(--ring); } .search .kbd { margin-left: auto; }
.grid { max-width: 780px; margin: 42px auto 60px; display: grid; grid-template-columns: repeat(6, 1fr); gap: 30px 10px; }
.app { text-align: center; font-size: 13px; animation: pop .3s both; }
.ico { width: 60px; height: 60px; margin: 0 auto 8px; border-radius: 14px; display: grid; place-items: center; font-size: 26px; color: #fff;
  background: linear-gradient(145deg, color-mix(in srgb, var(--c) 92%, #fff 8%), color-mix(in srgb, var(--c) 70%, #000 30%));
  box-shadow: 0 6px 18px color-mix(in srgb, var(--c) 28%, transparent), inset 0 1px 0 #ffffff30; transition: transform .15s, box-shadow .15s; }
.app:hover .ico { transform: translateY(-3px) scale(1.04); box-shadow: 0 10px 26px color-mix(in srgb, var(--c) 45%, transparent), inset 0 1px 0 #ffffff40; }
.name { color: #d9dbe2; } .app:hover .name { color: #fff; }
@media (max-width: 720px) { .grid { grid-template-columns: repeat(3, 1fr); } }
</style>
