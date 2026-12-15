<script setup lang="ts">
import { useRoute } from 'vue-router'
const route = useRoute()
</script>
<template>
  <div class="ph">
    <h3>{{ route.params.path || route.params.app }}</h3>
    <p>This screen is not implemented yet.</p>
  </div>
</template>
<style scoped>.ph { padding: 40px; color: var(--muted); }</style>
