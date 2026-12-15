<script setup lang="ts">
// Avatar dropdown like Odoo's: user, preferences, developer mode, log out.
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { doLogout, setDebug, state } from '../store'

const router = useRouter()
const open = ref(false)
const initial = computed(() => (state.user || '?').trim().charAt(0).toUpperCase())
const hue = computed(() => [...state.user].reduce((h, c) => (h * 31 + c.charCodeAt(0)) % 360, 7))
function prefs() { open.value = false; router.push(`/a/Settings/m/res.users/${state.uid}?t=Users`) }
async function toggleDebug() { open.value = false; await setDebug(!state.debug); router.go(0) }
async function logout() { await doLogout(); router.push('/login') }
</script>
<template>
  <div class="um" @click.stop="open = !open">
    <span class="av" :style="{ background: `hsl(${hue} 55% 42%)` }">{{ initial }}<i /></span>
    <div v-if="open" class="dropdown um-drop" @click.stop>
      <div class="header">{{ state.user }}</div>
      <div class="meta">{{ state.company }}<template v-if="state.isAdmin"> · Administrator</template></div>
      <div class="sep" />
      <a @click="prefs">My Preferences</a>
      <a v-if="state.canDebug" @click="toggleDebug">{{ state.debug ? 'Deactivate the developer mode' : 'Activate the developer mode' }}</a>
      <div class="sep" />
      <a @click="logout">Log out</a>
    </div>
  </div>
</template>
<style scoped>
.um { position: relative; cursor: pointer; }
.av { position: relative; width: 28px; height: 28px; border-radius: 6px; color: #fff; display: grid; place-items: center; font-size: 14px; font-weight: 600; }
.av i { position: absolute; right: -3px; bottom: -3px; width: 9px; height: 9px; border-radius: 50%; background: var(--success); border: 2px solid var(--surface); }
.um-drop { right: 0; top: 36px; min-width: 240px; }
</style>
