import { createApp } from 'vue'
import App from './App.vue'
import router from './router'
import { initAppearance } from './composables/use-appearance'
import './styles/main.css'
import './styles/shell.css'

// Theme, background and glass are applied before the app mounts, so the first paint is already right.
initAppearance()
createApp(App).use(router).mount('#app')
