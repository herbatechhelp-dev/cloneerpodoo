import { reactive } from 'vue'
import { api, debugMode, type Menu, type Session } from './api'

export const state = reactive({
  user: '', company: '', uid: 0, isAdmin: false, canDebug: false, debug: debugMode(),
  menus: [] as Menu[],
})

function apply(s: Session) {
  Object.assign(state, { user: s.user, company: s.company, uid: s.uid, isAdmin: s.isAdmin, canDebug: s.canDebug, debug: s.debug })
}

export async function loadSession() {
  apply(await api.session())
  state.menus = await api.menus()
}

export async function boot() {
  try { await loadSession() } catch { /* not logged in */ }
}

export async function doLogin(login: string, password: string) {
  apply(await api.login(login, password))
  await loadSession()
}

export async function doLogout() {
  await api.logout().catch(() => {})
  Object.assign(state, { user: '', uid: 0, menus: [] })
}

export async function setDebug(on: boolean) {
  if (on) localStorage.setItem('debug', '1')
  else localStorage.removeItem('debug')
  await loadSession()
}

// flat index of every reachable menu item: used by the command palette and home search
export interface MenuHit { app: Menu; item: Menu; path: string[]; to: string }
export function menuLink(app: string, item: Menu, path: string[]) {
  const a = encodeURIComponent(app)
  if (item.view) return `/a/${a}/v/${item.view}`
  if (item.model) return `/a/${a}/m/${item.model}?t=${encodeURIComponent(item.name)}` + (item.filter ? `&f=${encodeURIComponent(item.filter)}` : '')
    + (item.mode ? `&view=${item.mode}&ctx=${encodeURIComponent(item.ctx ?? '')}` : '')
  return `/a/${a}/p/${encodeURIComponent(path.join(' / '))}` + (item.res ? `?res=${encodeURIComponent(item.res)}` : '')
}
export function flatMenus(): MenuHit[] {
  const out: MenuHit[] = []
  const walk = (app: Menu, ms: Menu[], path: string[]) => {
    for (const m of ms) {
      const p = [...path, m.name]
      if (m.children?.length) walk(app, m.children, p)
      else out.push({ app, item: m, path: p, to: menuLink(app.name, m, p) })
    }
  }
  for (const a of state.menus) walk(a, a.children ?? [], [])
  return out
}
