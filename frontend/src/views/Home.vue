<script setup lang="ts">
import { state } from '../store'
</script>
<template>
  <div class="home">
    <div class="banner">Database neutralized for testing: no emails sent, etc.</div>
    <div class="top"><span>{{ state.company }}</span><span class="av">A</span></div>
    <div class="grid">
      <router-link v-for="a in state.menus" :key="a.name" :to="`/a/${encodeURIComponent(a.name)}`" class="app">
        <div class="ico" :style="{ color: a.color }">{{ a.icon }}</div>
        <div>{{ a.name }}</div>
      </router-link>
    </div>
  </div>
</template>
<style scoped>
.home { min-height: 100vh; background: radial-gradient(circle at 30% 20%, #1b3a4b, #0b1b27 70%); color: #e6edf3; }
.top { display: flex; justify-content: flex-end; align-items: center; gap: 12px; padding: 8px 18px; font-size: 13px; }
.av { width: 26px; height: 26px; border-radius: 4px; background: #b04ccd; display: grid; place-items: center; }
.grid { max-width: 760px; margin: 50px auto; display: grid; grid-template-columns: repeat(6, 1fr); gap: 28px 10px; }
.app { text-align: center; font-size: 13px; }
.ico { width: 56px; height: 56px; margin: 0 auto 6px; border-radius: 10px; background: #14222d; display: grid; place-items: center; font-size: 26px; box-shadow: inset 0 0 0 1px #ffffff14; }
.app:hover .ico { background: #1c3040; }
@media (max-width: 720px) { .grid { grid-template-columns: repeat(3, 1fr); } }
</style>
