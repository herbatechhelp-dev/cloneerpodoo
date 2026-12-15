import { createApp } from 'vue'
import './style.css'
import App from './App.vue'
import router from './router'
import { state, boot } from './store'

boot().then(() => {
  router.beforeEach((to) => {
    if (!state.user && to.path !== '/login') return '/login'
  })
  createApp(App).use(router).mount('#app')
})
