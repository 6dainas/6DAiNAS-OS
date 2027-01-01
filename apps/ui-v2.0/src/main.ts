import { createApp } from 'vue'
import { loadLanguage } from './i18n'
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
import './styles/audit.css'
import './styles/admin.css'
import './styles/analytics.css'
import './styles/network.css'
import './styles/security.css'
import './styles/connect.css'
import './styles/settings.css'
import './styles/marketplace.css'

// The language comes first, because the modules below already use it for their texts.
await loadLanguage()
const [{ default: App }, { default: router }, { initAppearance }] = await Promise.all([
  import('./App.vue'),
  import('./router'),
  import('./composables/use-appearance'),
])

// Theme, background and glass are applied before the app mounts, so the first paint is already right.
initAppearance()
createApp(App).use(router).mount('#app')
