<script setup lang="ts">
import { computed, ref, watchEffect } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { flatMenus, menuLink, state } from '../store'
import type { Menu } from '../api'
import CommandPalette from './CommandPalette.vue'
import UserMenu from './UserMenu.vue'
import ActivityMenu from './ActivityMenu.vue'

const route = useRoute(), router = useRouter()
// opening an app goes to its first menu with an action, like Odoo's app default action
watchEffect(() => {
  if (route.path.replace(/\/$/, '') !== `/a/${encodeURIComponent(String(route.params.app))}` && route.path !== `/a/${route.params.app}`) return
  const first = flatMenus().find((h) => h.app.name === route.params.app && !h.item.res)
  if (first) router.replace(first.to)
})
const app = computed(() => state.menus.find((a) => a.name === route.params.app))
const open = ref('')
const palette = ref<InstanceType<typeof CommandPalette>>()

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
        <router-link v-if="!m.children?.length" :to="menuLink(app.name, m, [m.name])">{{ m.name }}</router-link>
        <template v-else>
          <span>{{ m.name }}</span>
          <div v-if="open === m.name" class="dropdown menu-drop">
            <template v-for="e in entries(m)" :key="e.kind + e.m.name + e.path.join()">
              <div v-if="e.kind === 'header'" class="header">{{ e.m.name }}</div>
              <router-link v-else :to="menuLink(app.name, e.m, e.path)" :class="{ indent: e.path.length > 2, soon: !!e.m.res }" @click.stop="open = ''">{{ e.m.name }}</router-link>
            </template>
          </div>
        </template>
      </div>
      <span class="sp" />
      <button class="sys" title="Search menus (Ctrl+K)" @click.stop="palette?.show()">⌕ <span class="kbd">Ctrl K</span></button>
      <span v-if="state.debug" class="sys bug" title="Developer mode is active">🐞</span>
      <router-link to="/a/Discuss" class="sys" title="Discuss">💬</router-link>
      <ActivityMenu />
      <span class="co">{{ state.company }}</span>
      <UserMenu />
    </nav>
    <main><router-view :key="route.fullPath" /></main>
    <CommandPalette ref="palette" />
  </div>
  <div v-else class="empty-state"><div class="big">🔒</div><h3>App not available</h3><p>You don't have access to “{{ route.params.app }}”.</p><router-link to="/" class="link">Back to Home</router-link></div>
</template>
<style scoped>
.shell { min-height: 100vh; display: flex; flex-direction: column; }
.nav { display: flex; align-items: center; background: var(--surface); height: 46px; padding: 0 10px 0 12px; gap: 2px; border-bottom: 1px solid var(--border); position: sticky; top: 0; z-index: 20; }
.home { display: grid; place-items: center; width: 30px; }
.appico { width: 24px; height: 24px; border-radius: 6px; display: grid; place-items: center; font-size: 12px; color: #fff; box-shadow: inset 0 0 0 1px #ffffff22; }
.brand { font-size: 18px; color: var(--text-strong); margin: 0 14px 0 6px; }
.item { position: relative; padding: 0 10px; line-height: 46px; cursor: pointer; color: var(--text); font-size: 14px; border-radius: 4px; }
.item:hover, .item.active { background: var(--hover); }
.menu-drop { top: 42px; left: 0; line-height: 1.4; max-height: 75vh; overflow: auto; }
.menu-drop .indent { padding-left: 28px; }
.menu-drop .soon { color: var(--muted); }
.sp { flex: 1; }
.sys { padding: 0 8px; font-size: 15px; opacity: .85; background: none; border: 0; color: var(--text); display: flex; align-items: center; gap: 6px; }
.sys:hover { opacity: 1; }
.bug { filter: drop-shadow(0 0 6px #f0bf4c); }
.co { font-size: 14px; color: var(--text); margin: 0 10px; }
main { flex: 1; display: flex; flex-direction: column; min-height: 0; }
</style>
