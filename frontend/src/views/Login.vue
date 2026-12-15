<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { doLogin } from '../store'
const router = useRouter()
const login = ref(''), password = ref(''), error = ref('')
async function submit() {
  try { await doLogin(login.value, password.value); router.push('/') }
  catch (e: any) { error.value = e.message }
}
</script>
<template>
  <div class="wrap">
    <form class="card" @submit.prevent="submit">
      <h2>HERBATECH</h2>
      <label>Email</label><input v-model="login" placeholder="Enter your email" autofocus />
      <label>Password</label><input v-model="password" type="password" placeholder="Enter your password" />
      <p v-if="error" class="err">{{ error }}</p>
      <button class="btn primary" style="width:100%;margin-top:16px;padding:8px">Log in</button>
      <p class="foot">Powered by Odoo-style UI</p>
    </form>
  </div>
</template>
<style scoped>
.wrap { min-height: 100vh; display: grid; place-items: start center; padding-top: 40px; background: linear-gradient(135deg,#d7d5e8,#ecebf3); }
.card { background: #fff; width: 235px; padding: 24px 12px; border-radius: 6px; box-shadow: 0 2px 10px #0002; }
.card { width: 340px; padding: 24px 28px; }
h2 { text-align: center; color: #2f7d32; letter-spacing: 2px; margin: 0 0 20px; }
label { display: block; margin-top: 12px; font-weight: 500; }
.err { color: #dc3545; font-size: 13px; }
.foot { text-align: center; color: var(--muted); font-size: 12px; margin: 20px 0 0; }
</style>
