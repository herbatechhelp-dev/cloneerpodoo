export interface Option { value: string; label: string }
export interface Field {
  name: string; label: string; type: string; relation?: string
  options?: Option[]; required?: boolean; inList?: boolean; inverse?: string; readonly?: boolean; computed?: boolean; priceFrom?: string
  page?: string; widget?: string; columns?: string[]; right?: boolean; listOnly?: boolean; if?: string; default?: string; section?: string
}
export interface GroupRow { keys: (string | number | null)[]; labels: string[]; sums: Record<string, number>; count: number }
export interface Button { name: string; label: string; states: string[]; primary?: boolean; if?: string; wizard?: string }
export interface ModelMeta {
  name: string; label: string; nameField: string; fields: Field[]
  stateField?: string; steps?: string[]; lockStates?: string[]; buttons?: Button[]; subtotal?: [string, string]; clickable?: boolean
  readonly?: boolean; inlineEdit?: string[]; rowButtons?: Button[]; listButtons?: Button[]
  access?: { read: boolean; write: boolean; create: boolean; unlink: boolean }
  stage?: string; ribbon?: string; stageScope?: string
  calendar?: { start: string; stop?: string; duration?: string; allDay?: string; color?: string; mode?: 'month' | 'week' | 'day' }
}
export interface Menu { name: string; model?: string; filter?: string; view?: string; mode?: string; ctx?: string; res?: string; icon?: string; color?: string; children?: Menu[] }
export interface Session { uid: number; user: string; company: string; isAdmin: boolean; isPortal: boolean; debug: boolean; canDebug: boolean }
export type Row = Record<string, any>

export const debugMode = () => localStorage.getItem('debug') === '1'

async function req<T>(method: string, url: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = {}
  if (body) headers['Content-Type'] = 'application/json'
  if (debugMode()) headers['X-Debug'] = '1' // developer mode: shows "Technical Features" menus/fields
  const r = await fetch(url, { method, credentials: 'same-origin', headers, body: body ? JSON.stringify(body) : undefined })
  const data = await r.json().catch(() => ({}))
  if (r.status === 401 && !url.endsWith('/login') && location.pathname !== '/login') location.href = '/login'
  if (!r.ok) throw Object.assign(new Error(data.error || r.statusText), { status: r.status })
  return data as T
}

export const api = {
  login: (login: string, password: string) => req<Session>('POST', '/api/login', { login, password }),
  session: () => req<Session>('GET', '/api/session'),
  logout: () => req('POST', '/api/logout'),
  menus: () => req<Menu[]>('GET', '/api/menus'),
  meta: (m: string) => req<ModelMeta>('GET', `/api/meta/${m}`),
  list: (m: string, q = '', filters: string | string[] = [], params: Record<string, string> = {}) => {
    const fs = (Array.isArray(filters) ? filters : [filters]).filter(Boolean)
    const extra = fs.map((f) => { const i = f.indexOf('='); return `&f_${f.slice(0, i)}=${encodeURIComponent(f.slice(i + 1))}` }).join('')
      + Object.entries(params).map(([k, v]) => `&${k}=${encodeURIComponent(v)}`).join('')
    return req<Row[]>('GET', `/api/models/${m}?q=${encodeURIComponent(q)}${extra}`)
  },
  action: (m: string, id: string | number, name: string, body?: Row) => req<{ ok: boolean; open?: { model: string; id: number } }>('POST', `/api/models/${m}/${id}/action/${name}`, body),
  report: (name: string, from: string, to: string) => req<{ title: string; columns: string[]; rows: { label: string; values: number[]; level: number; bold?: boolean; link?: string }[] }>('GET', `/api/report/${name}?date_from=${from}&date_to=${to}`),
  get: (m: string, id: string | number) => req<Row>('GET', `/api/models/${m}/${id}`),
  create: (m: string, v: Row) => req<{ id: number }>('POST', `/api/models/${m}`, v),
  update: (m: string, id: string | number, v: Row) => req('PUT', `/api/models/${m}/${id}`, v),
  remove: (m: string, id: string | number) => req('DELETE', `/api/models/${m}/${id}`),
  chatter: (m: string, id: string | number) => req<Row[]>('GET', `/api/chatter/${m}/${id}`),
  post: (m: string, id: string | number, body: string, kind: 'message' | 'note') => req('POST', `/api/chatter/${m}/${id}`, { body, kind }),
  stockClosing: (date: string) => req<{ date: string; initial: { account: string; value: number }[]; initialTotal: number; inventoryLoss: number; productionCost: number;
    lossLines: { account: string; debit?: number; credit?: number }[]; productionLines: { account: string; debit?: number; credit?: number }[];
    variation: { account: string; debit?: number; credit?: number }[]; variationTotal: number; ending: { account: string; value: number }[]; endingTotal: number; posted?: string }>('GET', `/api/stock-closing?date=${date}`),
  postStockClosing: (date: string) => req<{ entry: string }>('POST', '/api/stock-closing', { date }),
  collectionAction: (m: string, name: string) => req<{ ok: boolean }>('POST', `/api/models/${m}/action/${name}`),
  group: (m: string, groupby: string[], measures: string[], fs: string[] = [], q = '') => {
    const extra = fs.map((f) => { const i = f.indexOf('='); return `&f_${f.slice(0, i)}=${encodeURIComponent(f.slice(i + 1))}` }).join('')
    return req<GroupRow[]>('GET', `/api/group/${m}?groupby=${encodeURIComponent(groupby.join(','))}&measures=${encodeURIComponent(measures.join(','))}&q=${encodeURIComponent(q)}${extra}`)
  },
  activities: (m: string, id: string | number) => req<Row[]>('GET', `/api/activities/${m}/${id}`),
  schedule: (m: string, id: string | number, v: Row) => req<{ id: number }>('POST', `/api/activities/${m}/${id}`, v),
  activityDone: (aid: number, feedback = '') => req('POST', `/api/activity/${aid}/done`, { feedback }),
  activityUpdate: (aid: number, v: Row) => req('PUT', `/api/activity/${aid}`, v),
  activityCancel: (aid: number) => req('DELETE', `/api/activity/${aid}`),
  mps: (period: string) => req<MpsData>('GET', `/api/mps?period=${period}`),
  mpsCell: (id: number, body: { key: string; period: string; field: string; value: number }) => req<{ ok: boolean }>('POST', `/api/mps/${id}/cell`, body),
  mpsReplenish: (ids: number[], period: string, n: number) => req<{ created: CreatedDoc[] }>('POST', '/api/mps/replenish', { ids, period, n }),
  replenishment: () => req<ReplenishmentData>('GET', '/api/replenishment'),
  replenishmentOrder: (ids: number[]) => req<{ created: CreatedDoc[] }>('POST', '/api/replenishment/order', { ids }),
  replenishmentScheduler: () => req<{ created: CreatedDoc[] }>('POST', '/api/replenishment/scheduler'),
  replenishmentSnooze: (id: number, days: number) => req<{ ok: boolean }>('POST', `/api/replenishment/${id}/snooze`, { days }),
  timeOffDashboard: (employee?: number) => req<TimeOffDashboard>('GET', `/api/time-off-dashboard${employee ? `?employee=${employee}` : ''}`),
  leaveBalance: () => req<LeaveBalance>('GET', '/api/leave-balance'),
  shopFloor: () => req<ShopFloorData>('GET', '/api/shop-floor'),
  shopFloorOp: (id: number, op: string, employee: number) => req<{ ok: boolean }>('POST', `/api/shop-floor/${id}/${op}`, { employee_id: employee }),
  mrpOverview: () => req<MrpCard[]>('GET', '/api/mrp-overview'),
  teamDashboard: () => req<TeamCard[]>('GET', '/api/team-dashboard'),
  activitySystray: () => req<{ model: string; name: string; overdue: number; today: number; planned: number; total: number }[]>('GET', '/api/activity-systray'),
  activityList: (model = '', all = false) => req<Row[]>('GET', `/api/activity-list?model=${encodeURIComponent(model)}${all ? '&all=1' : ''}`),
  smart: (m: string, id: string | number) => req<{ label: string; icon: string; count: number; model: string; filter: string }[]>('GET', `/api/smart/${m}/${id}`),
}

export interface TeamStat { count: number; amount: number }
export interface TeamCard {
  id: number; name: string; leader: string; alias: string; color: number; use_leads: boolean; use_opportunities: boolean; invoiced_target: number
  members: string[]; open_opportunities?: TeamStat; overdue_opportunities?: TeamStat; unassigned_leads?: TeamStat; quotations?: TeamStat; to_invoice?: TeamStat
  invoiced?: number; graph?: { label: string; from: string; to: string; value: number }[]
}
export interface MrpCard {
  id: number; name: string; warehouse: string
  todo: number[]; waiting: number[]; late: number[]; in_progress: number[]; to_close: number[]; draft: number[]
  graph: { label: string; late?: boolean; ids: number[] }[]
}
export interface SfOrder {
  id: number; name: string; state: string; workcenter_id: number; workcenter: string
  production_id: number; production: string; mo_state: string; product: string; qty: number; uom: string; planned_at: string
  step: number; steps: number; duration_expected: number; duration: number; running_from?: string
  employee?: string; employee_id?: number; components: string; lot?: string; tracked?: boolean
}
export interface ShopFloorData {
  centers: { id: number; name: string; count: number }[]
  orders: SfOrder[]
  employees: { id: number; name: string; job: string; department: string; mine?: boolean }[]
  server_now: string
}
export interface TimeOffDashboard {
  employee: { id: number; name: string }
  employees: { id: number; name: string }[]
  officer: boolean
  cards: { type_id: number; name: string; color: number; requires_allocation: boolean; allocated: number; taken: number; planned: number; available: number; valid_until?: string; accrual?: boolean }[]
  holidays: { name: string; date_from: string; date_to: string }[]
  mandatory: { name: string; date_from: string; date_to: string }[]
  to_approve: number
  allocations_to_approve: number
}
export interface LeaveBalance {
  types: { id: number; name: string }[]
  lines: { id: number; name: string; department: string; cells: Record<string, { allocated: number; taken: number; planned: number; left: number }> }[]
}
export interface OpRow {
  id: number; name: string; product_id: number; product: string; default_code: string; location_id: number; location: string; warehouse: string
  route: string; supplier_id: number; supplier: string; product_min_qty: number; product_max_qty: number; qty_multiple: number
  trigger: string; snoozed_until?: string; qty_to_order_manual: number; qty_on_hand: number; qty_incoming: number; qty_demand: number
  qty_forecast: number; qty_to_order: number; qty_suggested: number; uom: string; vendor_min_qty: number; price: number; lead_days: number; has_bom: boolean
}
export interface ReplenishmentData { rows: OpRow[]; vendors: { id: number; name: string; product_id: number }[]; today: string }
export interface CreatedDoc { model: string; id: number; name: string; rule?: string }
export interface MpsCell {
  key: string; starting: number; forecast: number; actual_demand: number; indirect: number; replenish: number
  replenish_manual: boolean; incoming: number; safety: number; state: string; in_lead_time: boolean
}
export interface MpsRow {
  id: number; product_id: number; product: string; default_code: string; uom: string; warehouse: string; warehouse_id: number
  route: string; supplier_id: number; supplier: string; forecast_target_qty: number; min_to_replenish_qty: number; max_to_replenish_qty: number
  replenish_trigger: string; lead_days: number; on_hand: number; parents: string[]; to_replenish: boolean; cells: MpsCell[]
}
export interface MpsData { period: string; periods: { key: string; label: string; sub?: string }[]; rows: MpsRow[]; today: string; can_write: boolean }
