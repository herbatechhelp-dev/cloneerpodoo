<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { doLogin } from '../store'
const router = useRouter()
const login = ref(''), password = ref(''), error = ref(''), busy = ref(false)
const dev = import.meta.env.DEV
// demo accounts seeded by the backend (password "demo"), one per role
const demos = [['admin', 'Administrator'], ['sales', 'Sales: Own Documents'], ['salesmgr', 'Sales: Administrator'], ['purchase', 'Purchase: User'],
  ['gudang', 'Inventory: User'], ['produksi', 'Manufacturing: User'], ['qc', 'Quality: Administrator'], ['finance', 'Accounting: Administrator']]
function pick(l: string) { login.value = l; password.value = l === 'admin' ? '' : 'demo' }
async function submit() {
  busy.value = true; error.value = ''
  try { await doLogin(login.value, password.value); router.push('/') }
  catch (e: any) { error.value = e.message }
  finally { busy.value = false }
}
</script>
<template>
  <div class="wrap">
    <form class="card" @submit.prevent="submit">
      <div class="logo"><span>🌿</span>HERBATECH</div>
      <label>Email</label><input v-model="login" placeholder="Enter your email" autofocus autocomplete="username" />
      <label>Password</label><input v-model="password" type="password" placeholder="Enter your password" autocomplete="current-password" />
      <p v-if="error" class="err">{{ error }}</p>
      <button class="btn primary go" :disabled="busy">{{ busy ? 'Logging in…' : 'Log in' }}</button>
      <div v-if="dev" class="demo"><div class="dh">Demo accounts (dev only)</div>
        <button v-for="d in demos" :key="d[0]" type="button" class="chip" :class="{ on: login === d[0] }" :title="d[1]" @click="pick(d[0])">{{ d[0] }}<small>{{ d[1] }}</small></button>
      </div>
      <p class="foot">Powered by Odoo-style UI</p>
    </form>
  </div>
</template>
<style scoped>
.wrap { min-height: 100vh; display: grid; place-items: start center; padding-top: 8vh;
  background: radial-gradient(700px 420px at 50% 0%, #8a568226, transparent 70%), #000; }
.card { width: 360px; padding: 28px; background: var(--surface); border: 1px solid var(--border); border-radius: 12px; box-shadow: var(--shadow); animation: pop .2s; }
.logo { text-align: center; color: #5fd07a; letter-spacing: 3px; font-weight: 700; font-size: 20px; margin-bottom: 18px; } .logo span { margin-right: 6px; }
label { display: block; margin-top: 14px; font-weight: 500; font-size: 13px; color: var(--muted); }
input { border: 1px solid var(--border); border-radius: 6px; padding: 8px 10px; margin-top: 4px; background: #000; }
input:focus { border-color: var(--link); box-shadow: var(--ring); }
.go { width: 100%; margin-top: 18px; padding: 9px; font-size: 15px; }
.err { color: var(--danger); font-size: 13px; margin: 10px 0 0; }
.demo { margin-top: 18px; display: grid; grid-template-columns: 1fr 1fr; gap: 6px; } .dh { grid-column: 1 / -1; font-size: 12px; color: var(--muted); }
.chip { text-align: left; background: #0d0d10; border: 1px solid var(--border); color: var(--text); border-radius: 6px; padding: 4px 8px; display: flex; flex-direction: column; }
.chip small { color: var(--muted); font-size: 11px; } .chip:hover, .chip.on { border-color: var(--primary); }
.foot { text-align: center; color: var(--muted); font-size: 12px; margin: 20px 0 0; }
</style>
