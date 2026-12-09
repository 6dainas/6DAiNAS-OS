import { createApp } from 'vue'
import App from './App.vue'
import router from './router'
import { initAppearance } from './composables/use-appearance'
import './styles/main.css'
import './styles/shell.css'
import './styles/kit.css'
import './styles/dashboard.css'
import './styles/files.css'
import './styles/apps.css'
import './styles/store.css'
import './styles/storage.css'
import './styles/alerts.css'
import './styles/logs.css'
import './styles/analytics.css'
import './styles/network.css'
import './styles/security.css'
import './styles/connect.css'
import './styles/settings.css'
import './styles/marketplace.css'

// Theme, background and glass are applied before the app mounts, so the first paint is already right.
initAppearance()
createApp(App).use(router).mount('#app')
