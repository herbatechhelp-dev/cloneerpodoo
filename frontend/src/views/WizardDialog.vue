<script setup lang="ts">
// Odoo-style wizard dialog: asks the fields of a transient model, then runs the button with them.
import { onMounted, provide, ref } from 'vue'
import { api, type ModelMeta, type Row } from '../api'
import FieldInput from './FieldInput'

const props = defineProps<{ wizard: string; title: string }>()
const emit = defineEmits<{ (e: 'confirm', vals: Row): void; (e: 'close'): void }>()
const meta = ref<ModelMeta>(), rec = ref<Row>({}), rel = ref<Record<string, Row[]>>({})
const editable = ref(true)
onMounted(async () => {
  meta.value = await api.meta(props.wizard)
  for (const f of meta.value.fields) if (f.type === 'many2one' && f.relation && !rel.value[f.relation]) rel.value[f.relation] = await api.list(f.relation)
})
provide('form', { rec, editable, rel, openRel: () => {} })
</script>
<template>
  <div class="wz-back" @click.self="emit('close')">
    <div class="wz">
      <div class="wz-h"><span>{{ title }}</span><button class="btn icon" @click="emit('close')">✕</button></div>
      <div v-if="meta" class="wz-b">
        <div v-for="f in meta.fields" :key="f.name" class="wz-row">
          <label>{{ f.label }}</label>
          <textarea v-if="f.type === 'text'" v-model="rec[f.name]" rows="3" :placeholder="f.label + '...'" />
          <FieldInput v-else :f="f" />
        </div>
      </div>
      <div class="wz-f"><button class="btn primary" @click="emit('confirm', rec)">{{ title }}</button><button class="btn" @click="emit('close')">Discard</button></div>
    </div>
  </div>
</template>
<style scoped>
.wz-back { position: fixed; inset: 0; background: #000b; z-index: 95; display: grid; place-items: start center; padding-top: 14vh; animation: fade .12s; }
.wz { width: min(560px, 94vw); background: var(--surface); border: 1px solid var(--border); border-radius: 10px; box-shadow: var(--shadow); animation: pop .15s; }
.wz-h { display: flex; justify-content: space-between; align-items: center; padding: 12px 16px; border-bottom: 1px solid var(--border); font-size: 17px; color: var(--text-strong); }
.wz-b { padding: 16px; display: grid; gap: 12px; }
.wz-row { display: grid; grid-template-columns: 140px 1fr; align-items: start; gap: 10px; } .wz-row label { font-weight: 600; padding-top: 3px; }
.wz-row textarea { border: 1px solid var(--border); border-radius: 6px; }
.wz-f { display: flex; gap: 8px; padding: 12px 16px; border-top: 1px solid var(--border); }
</style>
