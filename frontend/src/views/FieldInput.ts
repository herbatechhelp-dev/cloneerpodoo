import { defineComponent, h, inject, type PropType } from 'vue'
import type { Field, Row } from '../api'
import { badge, display, fromLocal, toLocal } from '../format'
// Single field editor/viewer used by the header groups and the pages.
export default defineComponent({
  name: 'FieldInput',
  props: { f: { type: Object as PropType<Field>, required: true } },
  setup(props) {
    const ctx = inject<any>('form')
    return () => {
      const f = props.f, rec = ctx.rec.value, ro = f.readonly || f.computed || !ctx.editable.value
      const set = (v: unknown) => { rec[f.name] = v }
      if (f.type === 'many2one' && ro) return h('a', { class: 'link ro', onClick: () => ctx.openRel(f) }, rec[f.name + '_name'] ?? '')
      if (f.widget === 'badge' && ro) return h('span', { class: ['badge', badge(rec[f.name])] }, display(f, rec))
      if (f.widget === 'priority3') { // Odoo priority widget: click a star to set, click it again to clear
        const cur = Number(rec[f.name]) || 0
        return h('span', { class: 'stars3' }, [1, 2, 3].map((n) => h('span', {
          class: ['st', { on: n <= cur, ro }], title: f.options?.[n]?.label,
          onClick: () => { if (!ro) set(String(cur === n ? 0 : n)) },
        }, n <= cur ? '★' : '☆')))
      }
      if (f.widget === 'tags') {
        const tags = String(rec[f.name] ?? '').split(',').map((t) => t.trim()).filter(Boolean)
        if (ro) return h('span', { class: 'tags' }, tags.map((t) => h('span', { class: 'tag c' + (t.length % 8) }, t)))
        return h('input', { type: 'text', value: rec[f.name] ?? '', placeholder: 'Tags, separated by commas', onInput: (e: any) => set(e.target.value) })
      }
      if (f.widget === 'password') {
        if (ro) return h('span', { class: 'ro' }, '••••••••')
        return h('input', { type: 'password', autocomplete: 'new-password', placeholder: 'Leave empty to keep the current password', value: rec[f.name] ?? '', onInput: (e: any) => set(e.target.value) })
      }
      if (ro) return h('span', { class: 'ro' }, display(f, rec))
      switch (f.type) {
        case 'many2one':
          return h('select', { value: rec[f.name] ?? '', class: 'm2o', onChange: (e: any) => set(e.target.value ? Number(e.target.value) : null) },
            [h('option', { value: '' }, ''), ...(ctx.rel.value[f.relation!] ?? []).map((o: Row) => h('option', { value: o.id, selected: o.id === rec[f.name] }, o.display_name ?? o.name))])
        case 'select':
          return h('select', { value: rec[f.name] ?? '', onChange: (e: any) => set(e.target.value) },
            [h('option', { value: '' }, ''), ...(f.options ?? []).map((o) => h('option', { value: o.value, selected: o.value === rec[f.name] }, o.label))])
        case 'bool':
          return h('input', { type: 'checkbox', class: 'chk', checked: !!rec[f.name], onChange: (e: any) => set(e.target.checked ? 1 : 0) })
        case 'float': case 'int':
          return h('input', { type: 'number', step: 'any', value: rec[f.name] ?? '', onInput: (e: any) => set(e.target.value === '' ? null : Number(e.target.value)) })
        case 'date':
          return h('input', { type: 'date', value: (rec[f.name] ?? '').slice(0, 10), onInput: (e: any) => set(e.target.value) })
        case 'datetime':
          return h('input', { type: 'datetime-local', value: toLocal(rec[f.name]), onInput: (e: any) => set(fromLocal(e.target.value)) })
        default:
          return h('input', { type: 'text', value: rec[f.name] ?? '', onInput: (e: any) => set(e.target.value) })
      }
    }
  },
})
