import { createRouter, createWebHistory } from 'vue-router'

export default createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/login', component: () => import('./views/Login.vue') },
    { path: '/', component: () => import('./views/Home.vue') },
    {
      path: '/a/:app', component: () => import('./views/Shell.vue'),
      children: [
        { path: '', component: () => import('./views/Placeholder.vue') },
        { path: 'p/:path(.*)', component: () => import('./views/Placeholder.vue') },
        { path: 'v/employees', component: () => import('./views/EmployeeKanban.vue') },
        { path: 'v/departments', component: () => import('./views/DepartmentKanban.vue') },
        { path: 'v/mps', component: () => import('./views/Mps.vue') },
        { path: 'v/replenishment', component: () => import('./views/Replenishment.vue') },
        { path: 'v/time-off', component: () => import('./views/TimeOffDashboard.vue') },
        { path: 'v/leave-balance', component: () => import('./views/LeaveBalance.vue') },
        { path: 'v/shop-floor', component: () => import('./views/ShopFloor.vue') },
        { path: 'v/mrp-overview', component: () => import('./views/MrpOverview.vue') },
        { path: 'v/sales-teams', component: () => import('./views/SalesTeams.vue') },
        { path: 'v/projects', component: () => import('./views/ProjectKanban.vue') },
        { path: 'v/tasks', component: () => import('./views/TaskKanban.vue') },
        { path: 'v/activities', component: () => import('./views/ActivityView.vue') },
        { path: 'v/crm-pipeline', component: () => import('./views/CrmPipeline.vue') },
        { path: 'v/inventory-overview', component: () => import('./views/InventoryOverview.vue') },
        { path: 'v/stock-valuation-closing', component: () => import('./views/StockClosing.vue') },
        { path: 'v/accounting-dashboard', component: () => import('./views/AccountingDashboard.vue') },
        { path: 'v/report/:name', component: () => import('./views/ReportView.vue') },
        { path: 'm/:model', component: () => import('./views/ListView.vue') },
        { path: 'm/:model/:id', component: () => import('./views/FormView.vue') },
      ],
    },
  ],
})
