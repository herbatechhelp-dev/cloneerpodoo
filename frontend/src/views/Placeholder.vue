<script setup lang="ts">
import { useRoute } from 'vue-router'
const route = useRoute()
const title = String(route.params.path || route.params.app).split(' / ').pop()
const res = route.query.res as string | undefined
</script>
<template>
  <div class="cp"><div class="crumbs"><span class="current big">{{ title }}</span></div></div>
  <div class="empty-state">
    <div class="big">🧩</div>
    <h3>{{ title }}</h3>
    <p v-if="res">In Odoo this menu opens <code>{{ res }}</code>. The menu, its position and its access groups are mirrored from the live instance; the screen itself is not built in this clone yet.</p>
    <p v-else>Choose a menu above to start.</p>
    <p class="path">{{ route.params.app }}<template v-if="route.params.path"> / {{ route.params.path }}</template></p>
  </div>
</template>
<style scoped>.path { font-size: 12px; margin-top: 18px; }</style>
