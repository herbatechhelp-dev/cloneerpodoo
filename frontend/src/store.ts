import { reactive } from 'vue'
import { api, type Menu } from './api'

export const state = reactive({ user: '', company: '', menus: [] as Menu[] })

export async function loadSession() {
  state.menus = await api.menus()
}

export async function boot() {
  try {
    await loadSession()
    state.user = 'Administrator'
    state.company = 'PT Herbatech Innopharma Industry'
  } catch { /* not logged in */ }
}

export async function doLogin(login: string, password: string) {
  const r = await api.login(login, password)
  state.user = r.user
  state.company = r.company
  await loadSession()
}
