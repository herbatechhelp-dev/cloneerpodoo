<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'
import { state } from '../store'
import type { Menu } from '../api'

const route = useRoute()
const app = computed(() => state.menus.find((a) => a.name === route.params.app))
const open = ref('')

function link(app: string, item: Menu, path: string[]) {
  const a = encodeURIComponent(app)
  if (item.view) return `/a/${a}/v/${item.view}`
  return item.model
    ? `/a/${a}/m/${item.model}?t=${encodeURIComponent(item.name)}` + (item.filter ? `&f=${encodeURIComponent(item.filter)}` : '')
    : `/a/${a}/p/${encodeURIComponent(path.join(' / '))}`
}
// Odoo dropdowns: direct children are items; grandchildren appear under a section header.
type Entry = { kind: 'header' | 'item'; m: Menu; path: string[] }
function entries(top: Menu): Entry[] {
  const out: Entry[] = []
  for (const c of top.children ?? []) {
    if (c.children?.length) {
      out.push({ kind: 'header', m: c, path: [] })
      for (const g of c.children) out.push({ kind: 'item', m: g, path: [top.name, c.name, g.name] })
    } else out.push({ kind: 'item', m: c, path: [top.name, c.name] })
  }
  return out
}
</script>
<template>
  <div v-if="app" class="shell" @click="open = ''">
    <div class="banner">Database neutralized for testing: no emails sent, etc.</div>
    <nav class="nav">
      <router-link to="/" class="home" title="Home Menu"><span class="appico" :style="{ background: app.color }">{{ app.icon }}</span></router-link>
      <router-link :to="`/a/${encodeURIComponent(app.name)}`" class="brand">{{ app.name }}</router-link>
      <div v-for="m in app.children" :key="m.name" class="item" :class="{ active: open === m.name }" @click.stop="open = open === m.name ? '' : m.name">
        <router-link v-if="!m.children?.length" :to="link(app.name, m, [m.name])">{{ m.name }}</router-link>
        <template v-else>
          <span>{{ m.name }}</span>
          <div v-if="open === m.name" class="dropdown menu-drop">
            <template v-for="e in entries(m)" :key="e.kind + e.m.name + e.path.join()">
              <div v-if="e.kind === 'header'" class="header">{{ e.m.name }}</div>
              <router-link v-else :to="link(app.name, e.m, e.path)" :class="{ indent: e.path.length > 2 }" @click.stop="open = ''">{{ e.m.name }}</router-link>
            </template>
          </div>
        </template>
      </div>
      <span class="sp" />
      <router-link to="/a/Discuss" class="sys" title="Discuss">💬</router-link>
      <span class="sys" title="Activities">🕓</span>
      <span class="co">{{ state.company }}</span>
      <span class="av">A<i /></span>
    </nav>
    <main><router-view :key="route.fullPath" /></main>
  </div>
</template>
<style scoped>
.shell { min-height: 100vh; display: flex; flex-direction: column; }
.nav { display: flex; align-items: center; background: var(--surface); height: 46px; padding: 0 8px 0 12px; gap: 2px; border-bottom: 1px solid var(--border); }
.home { display: grid; place-items: center; width: 30px; }
.appico { width: 22px; height: 22px; border-radius: 4px; display: grid; place-items: center; font-size: 12px; color: #fff; }
.brand { font-size: 18px; color: var(--text-strong); margin: 0 14px 0 6px; }
.item { position: relative; padding: 0 10px; line-height: 46px; cursor: pointer; color: var(--text); font-size: 14px; }
.item:hover, .item.active { background: var(--hover); }
.menu-drop { top: 42px; left: 0; line-height: 1.4; }
.menu-drop .indent { padding-left: 28px; }
.sp { flex: 1; }
.sys { padding: 0 8px; font-size: 15px; opacity: .85; }
.co { font-size: 14px; color: var(--text); margin: 0 8px; }
.av { position: relative; width: 28px; height: 28px; border-radius: 4px; background: #9b2fae; color: #fff; display: grid; place-items: center; font-size: 14px; }
.av i { position: absolute; right: -3px; bottom: -3px; width: 9px; height: 9px; border-radius: 50%; background: #28a745; border: 2px solid var(--surface); }
main { flex: 1; display: flex; flex-direction: column; min-height: 0; }
</style>
