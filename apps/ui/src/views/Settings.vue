<script>
import { ValidationObserver, ValidationProvider } from 'vee-validate'
import PortPanel from '@/components/settings/PortPanel.vue'
import UpdateModal from '@/components/settings/UpdateModal.vue'
import events from '@/events/events'
import messages from '@/assets/lang'
import { UI_V2_BASE } from '@/mixins/app/system_apps'
import { mixin } from '@/mixins/mixin'
import '@/plugins/vee-validate'

const systemConfigName = 'system'
const CONFIRM = 'Are you sure?'

// The only place for settings (#48). The top bar used to have a second
// control, also called Settings, with half of these in a popover.
export default {
  name: 'SettingsPage',
  components: {
    ValidationObserver,
    ValidationProvider,
  },
  mixins: [mixin],
  data() {
    return {
      activeSection: 'dashboard',
      sections: [
        { id: 'dashboard', title: 'Dashboard', icon: 'view-dashboard-outline' },
        { id: 'system', title: 'System', icon: 'server' },
        { id: 'password', title: 'Change Password', icon: 'lock-reset' },
      ],

      // Saved per user under "system". null until it is loaded, so that a
      // failed load can't be saved over the real settings.
      config: null,
      loadFailed: false,
      rssSwitch: false,
      languages: Object.entries(messages).map(([lang, value]) => ({ lang, name: value.lang_name })),
      searchEngines: [
        { url: 'https://duckduckgo.com/?q=', name: 'DuckDuckGo' },
        { url: 'https://www.google.com/search?q=', name: 'Google' },
        { url: 'https://www.bing.com/search?q=', name: 'Bing' },
        { url: 'https://www.startpage.com/do/search?cat=web&pl=chrome&query=', name: 'StartPage' },
        { url: 'https://search.brave.com/search?source=web&q=', name: 'Brave' },
      ],

      uiV2Base: UI_V2_BASE,
      port: '',
      autoUsbMount: false,
      deviceModel: '',
      updateInfo: { current_version: '', need_update: false, version: {} },

      restartLabel: 'Restart',
      shutdownLabel: 'Shutdown',
      powerAction: '',
      powerMessage: '',
      powerTimer: 0,

      isSaving: false,
      currentPassword: '',
      newPassword: '',
      confirmation: '',
    }
  },
  computed: {
    selectedSection() {
      return this.sections.find(section => section.id === this.activeSection)
    },
    isRaspberryPi() {
      return this.deviceModel.toLowerCase().includes('raspberry')
    },
  },
  created() {
    this.loadConfig()
    this.loadSystem()
  },
  beforeDestroy() {
    clearInterval(this.powerTimer)
  },
  methods: {
    goHome() {
      this.$router.push('/')
    },
    selectSection(id) {
      this.activeSection = id
      this.restartLabel = 'Restart'
      this.shutdownLabel = 'Shutdown'
    },

    // ── Dashboard ──────────────────────────────────────────────────────────
    async loadConfig() {
      this.loadFailed = false
      try {
        const res = await this.$api.users.getCustomStorage(systemConfigName)
        if (res.data.success !== 200)
          throw new Error(res.data.message)
        // Empty until the dashboard has been opened once.
        this.config = {
          lang: this.$i18n.locale,
          search_engine: 'https://duckduckgo.com/?q=',
          search_switch: true,
          recommend_switch: true,
          shortcuts_switch: true,
          widgets_switch: true,
          existing_apps_switch: true,
          rss_switch: false,
          ...(res.data.data || {}),
        }
        this.rssSwitch = this.config.rss_switch
      }
      catch (error) {
        console.error(error)
        this.loadFailed = true
      }
    },
    async saveConfig() {
      try {
        const res = await this.$api.users.setCustomStorage(systemConfigName, this.config)
        if (res.data.success !== 200)
          throw new Error(res.data.message)
      }
      catch (error) {
        console.error(error)
        this.$buefy.toast.open({ message: this.$t('Update failure'), type: 'is-danger' })
        // Show what is really saved.
        this.loadConfig()
      }
    },
    saveSearchSwitch(value) {
      this.$messageBus('dashboardsetting_showsearchbar', value.toString())
      this.$store.commit('SET_SEARCH_ENGINE_SWITCH', value)
      this.saveConfig()
    },
    saveSearchEngine(value) {
      this.$messageBus('dashboardsetting_searchengine', value)
      this.$store.commit('SET_SEARCH_ENGINE', value)
      this.saveConfig()
    },
    saveRecommend(value) {
      this.$store.commit('SET_RECOMMEND_SWITCH', value)
      this.saveConfig()
    },
    saveLanguage(value) {
      this.$messageBus('dashboardsetting_language', value)
      this.setLang(value)
      this.saveConfig()
    },
    changeWallpaper() {
      this.$EventBus.$emit(events.SHOW_CHANGE_WALLPAPER_MODAL)
    },
    saveRss(value) {
      const save = () => {
        this.config.rss_switch = value
        this.$messageBus('dashboardsetting_news', value.toString())
        this.$store.commit('SET_RSS_SWITCH', value)
        this.saveConfig()
      }
      if (!value) {
        save()
        return
      }
      this.$buefy.dialog.confirm({
        title: this.$t('Show news feed from 6DAiNAS-OS Blog'),
        message: this.$t('6DAiNAS-OS dashboard will get the the latest news feed of https://os-blog.6dainas.cloud via Internet, which might leave your visit records to the site. Do you accept?'),
        type: 'is-dark',
        confirmText: this.$t('Accept'),
        cancelText: this.$t('Cancel'),
        onConfirm: save,
        onCancel: () => {
          this.rssSwitch = false
        },
      })
    },

    // ── System ─────────────────────────────────────────────────────────────
    loadSystem() {
      const load = (request, use) => request.then((res) => {
        if (res.data.success === 200)
          use(res.data.data)
      }).catch(error => console.error(error))

      load(this.$api.sys.getServerPort(), (port) => {
        this.port = String(port)
      })
      load(this.$api.sys.getUsbStatus(), (state) => {
        this.autoUsbMount = state === 'True'
      })
      load(this.$api.sys.hardwareInfo(), (info) => {
        this.deviceModel = info.drive_model || ''
      })
      load(this.$api.sys.getVersion(), (info) => {
        this.updateInfo = info
      })
    },
    openModal(component, props) {
      this.$buefy.modal.open({
        parent: this,
        component,
        hasModalCard: true,
        customClass: 'account-modal',
        trapFocus: true,
        canCancel: ['escape'],
        scroll: 'keep',
        animation: 'zoom-in',
        props,
      })
    },
    changePort() {
      this.openModal(PortPanel, { initPort: this.port })
    },
    showUpdate() {
      this.$messageBus('dashboardsetting_versionupdate', true.toString())
      this.openModal(UpdateModal, { changeLog: this.updateInfo.version.change_log })
    },
    async saveUsbMount(value) {
      this.$messageBus('dashboardsetting_automountusb', value.toString())
      if (value && this.isRaspberryPi) {
        this.$buefy.snackbar.open({
          message: this.$t('Enabling this function may cause boot failures when the Raspberry Pi device is booted from USB'),
          type: 'is-warning',
          position: 'is-top',
        })
      }
      try {
        await this.$api.sys.toggleUsbAutoMount({ state: value ? 'on' : 'off' })
      }
      catch (error) {
        console.error(error)
        this.autoUsbMount = !value
        this.$buefy.toast.open({ message: this.$t('Update failure'), type: 'is-danger' })
      }
    },
    /**
     * Restart or shut down. The first press asks for a second one.
     * @param {'restart'|'shutdown'} action what to do
     */
    async power(action) {
      const label = `${action}Label`
      if (this[label] !== CONFIRM) {
        this[label] = CONFIRM
        return
      }
      this.selectSection(this.activeSection)
      this.$messageBus(action === 'restart' ? 'dashboardsetting_reboot' : 'dashboardsetting_shutdown')
      try {
        await this.$api.sys.power(action === 'restart' ? 'restart' : 'off')
      }
      catch (error) {
        // No response: the device may already be going down. A refusal is
        // different, and must not look like a restart.
        if (error.response) {
          this.$buefy.toast.open({ message: error.response.data?.message || this.$t('Update failure'), type: 'is-danger' })
          return
        }
      }
      this.powerMessage = action === 'restart'
        ? 'Please wait for about 90 seconds.'
        : 'Please wait for about 30 seconds before cutting off the power.'
      this.powerAction = action
      this.powerTimer = setInterval(() => {
        this.$api.users.getUserStatus().then((res) => {
          if (res.data.data.initialized) {
            clearInterval(this.powerTimer)
            location.reload()
          }
        }).catch(() => {}) // still down
      }, 30000)
    },

    // ── Password ───────────────────────────────────────────────────────────
    async changePassword() {
      this.isSaving = true
      try {
        const res = await this.$api.users.changePassword({
          old_password: this.currentPassword,
          password: this.newPassword,
        })
        // A password change revokes every existing token; keep this device
        // signed in with the new ones.
        const token = res.data?.data?.token
        if (token?.access_token) {
          localStorage.setItem('access_token', token.access_token)
          localStorage.setItem('refresh_token', token.refresh_token)
          localStorage.setItem('expires_at', token.expires_at)
          this.$store.commit('SET_ACCESS_TOKEN', token.access_token)
          this.$store.commit('SET_REFRESH_TOKEN', token.refresh_token)
        }
        this.currentPassword = ''
        this.newPassword = ''
        this.confirmation = ''
        this.$refs.passwordForm?.reset()
        this.$buefy.toast.open({ message: this.$t('Update successful'), type: 'is-success' })
      }
      catch (error) {
        const message = error.response?.data?.message || this.$t('Update failure')
        this.$buefy.toast.open({ message, type: 'is-danger' })
      }
      finally {
        this.isSaving = false
      }
    },
  },
}
</script>

<template>
  <main class="settings-page">
    <header class="settings-header">
      <button class="back-button" type="button" :aria-label="$t('Back')" @click="goHome">
        <b-icon icon="arrow-left" />
      </button>
      <h1>{{ $t('Settings') }}</h1>
    </header>

    <div class="settings-layout">
      <nav class="settings-panel settings-navigation" :aria-label="$t('Settings')">
        <button
          v-for="section in sections"
          :key="section.id"
          class="settings-nav-item"
          :class="{ active: activeSection === section.id }"
          :aria-current="activeSection === section.id ? 'true' : null"
          type="button"
          @click="selectSection(section.id)"
        >
          <b-icon :icon="section.icon" />
          <span class="settings-nav-title" :class="{ 'has-update': section.id === 'system' && updateInfo.need_update }">
            {{ $t(section.title) }}
          </span>
        </button>
      </nav>

      <section class="settings-panel settings-content" aria-labelledby="settings-section-title">
        <h2 id="settings-section-title">
          {{ $t(selectedSection.title) }}
        </h2>

        <template v-if="activeSection === 'dashboard'">
          <div v-if="loadFailed" class="settings-row" role="alert">
            <span>{{ $t('There was an error loading the data, please try again!') }}</span>
            <b-button rounded size="is-small" type="is-dark" @click="loadConfig">
              {{ $t('Retry') }}
            </b-button>
          </div>
          <template v-else-if="config">
            <div class="settings-row">
              <span>{{ $t('Show Search Bar') }}</span>
              <b-switch v-model="config.search_switch" type="is-dark" @input="saveSearchSwitch">
                <span class="is-sr-only">{{ $t('Show Search Bar') }}</span>
              </b-switch>
            </div>
            <div v-if="config.search_switch" class="settings-row">
              <span id="set-search-engine">{{ $t('Search Engine') }}</span>
              <b-select aria-labelledby="set-search-engine" v-model="config.search_engine" size="is-small" @input="saveSearchEngine">
                <option v-for="item in searchEngines" :key="item.url" :value="item.url">
                  {{ item.name }}
                </option>
              </b-select>
            </div>
            <div class="settings-row">
              <span>{{ $t('Show Recommended Apps') }}</span>
              <b-switch v-model="config.recommend_switch" type="is-dark" @input="saveRecommend">
                <span class="is-sr-only">{{ $t('Show Recommended Apps') }}</span>
              </b-switch>
            </div>
            <div class="settings-row">
              <span>{{ $t('Show news feed from 6DAiNAS-OS Blog') }}</span>
              <b-switch v-model="rssSwitch" type="is-dark" @input="saveRss">
                <span class="is-sr-only">{{ $t('Show news feed from 6DAiNAS-OS Blog') }}</span>
              </b-switch>
            </div>
            <div class="settings-row">
              <span id="set-language">{{ $t('Language') }}</span>
              <b-select aria-labelledby="set-language" v-model="config.lang" size="is-small" @input="saveLanguage">
                <option v-for="item in languages" :key="item.lang" :value="item.lang">
                  {{ item.name }}
                </option>
              </b-select>
            </div>
          </template>
          <div class="settings-row">
            <span>{{ $t('Wallpaper') }}</span>
            <b-button rounded size="is-small" type="is-dark" :aria-label="`${$t('Wallpaper')}: ${$t('Change')}`" @click="changeWallpaper">
              {{ $t('Change') }}
            </b-button>
          </div>
        </template>

        <template v-else-if="activeSection === 'system'">
          <div class="settings-row">
            <span>
              {{ $t('Update') }}
              <small>
                v{{ updateInfo.current_version }} ·
                {{ $t(updateInfo.need_update ? 'A new version is available!' : 'Currently at the latest version') }}
              </small>
            </span>
            <b-button v-if="updateInfo.need_update" rounded size="is-small" type="is-dark" @click="showUpdate">
              {{ $t('Update') }}
            </b-button>
          </div>
          <div class="settings-row">
            <span>{{ $t('WebUI Port') }} <small>{{ port }}</small></span>
            <b-button rounded size="is-small" type="is-dark" :aria-label="`${$t('WebUI Port')}: ${$t('Change')}`" @click="changePort">
              {{ $t('Change') }}
            </b-button>
          </div>
          <div class="settings-row">
            <span>
              {{ $t('Automount USB Drive') }}
              <small v-if="isRaspberryPi">
                {{ $t('Enabling this function may cause boot failures when the Raspberry Pi device is booted from USB') }}
              </small>
            </span>
            <b-switch v-model="autoUsbMount" type="is-dark" @input="saveUsbMount">
                <span class="is-sr-only">{{ $t('Automount USB Drive') }}</span>
              </b-switch>
          </div>
          <div class="settings-row">
            <span>{{ $t('UI 2.0 (preview)') }} <small>{{ $t('Try the new interface. This one stays as it is.') }}</small></span>
            <b-button :href="uiV2Base" :aria-label="`${$t('UI 2.0 (preview)')}: ${$t('Open')}`" rounded size="is-small" tag="a" type="is-dark">
              {{ $t('Open') }}
            </b-button>
          </div>
          <div class="settings-power" aria-live="polite">
            <b-button rounded icon-left="restart" @click="power('restart')">
              {{ $t(restartLabel) }}
            </b-button>
            <b-button rounded icon-left="power" type="is-danger" @click="power('shutdown')">
              {{ $t(shutdownLabel) }}
            </b-button>
          </div>
        </template>

        <ValidationObserver v-else ref="passwordForm" v-slot="{ handleSubmit }">
          <form class="password-form" @submit.prevent="handleSubmit(changePassword)">
            <ValidationProvider v-slot="{ errors }" name="Original password" rules="required|min:5">
              <b-field :label="$t('Original password')" label-for="current-password" :message="errors" :type="{ 'is-danger': errors.length }">
                <b-input id="current-password" v-model="currentPassword" autocomplete="current-password" password-reveal type="password" />
              </b-field>
            </ValidationProvider>
            <ValidationProvider v-slot="{ errors }" name="New password" rules="required|min:5" vid="newPassword">
              <b-field :label="$t('New password')" label-for="new-password" :message="errors" :type="{ 'is-danger': errors.length }">
                <b-input id="new-password" v-model="newPassword" autocomplete="new-password" password-reveal type="password" />
              </b-field>
            </ValidationProvider>
            <ValidationProvider v-slot="{ errors }" name="Password confirmation" rules="required|confirmed:newPassword">
              <b-field :label="$t('Confirm the new password again')" label-for="confirm-password" :message="errors" :type="{ 'is-danger': errors.length }">
                <b-input id="confirm-password" v-model="confirmation" autocomplete="new-password" password-reveal type="password" />
              </b-field>
            </ValidationProvider>
            <b-button native-type="submit" rounded type="is-primary" :loading="isSaving">
              {{ $t('Submit') }}
            </b-button>
          </form>
        </ValidationObserver>
      </section>
    </div>

    <b-modal :active="!!powerAction" :can-cancel="false" width="22rem">
      <div class="power-message" role="alert">
        <h2>{{ $t(powerAction === 'restart' ? 'Restarting now' : 'Now shutting down') }}</h2>
        <p>{{ $t(powerMessage) }}</p>
      </div>
    </b-modal>
  </main>
</template>

<style lang="scss" scoped>
.settings-page {
  position: relative;
  z-index: 20;
  width: 100%;
  height: 100dvh;
  overflow: auto;
  padding: 32px;
}

.settings-header {
  display: flex;
  align-items: center;
  gap: 16px;
  max-width: 1080px;
  margin: 0 auto 24px;

  h1 {
    margin: 0;
    color: #fff;
    font-size: 1.75rem;
    font-weight: 700;
    text-shadow: 0 1px 6px rgba(0, 0, 0, 0.6);
  }
}

.back-button {
  display: grid;
  width: 44px;
  height: 44px;
  border: 0;
  border-radius: 10px;
  color: hsl(208, 20%, 20%);
  background: #fff;
  cursor: pointer;
  place-items: center;
}

.settings-layout {
  display: grid;
  grid-template-columns: 260px minmax(0, 1fr);
  gap: 24px;
  align-items: start;
  max-width: 1080px;
  margin: 0 auto;
}

/* White, like every other panel and popover of this UI. */
.settings-panel {
  border-radius: 10px;
  color: hsl(208, 20%, 20%);
  background: #fff;
}

.settings-navigation { padding: 8px; }

.settings-nav-item {
  display: flex;
  align-items: center;
  gap: 12px;
  width: 100%;
  min-height: 44px;
  padding: 8px 12px;
  border: 0;
  border-radius: 8px;
  color: inherit;
  font: inherit;
  text-align: left;
  background: transparent;
  cursor: pointer;

  &:hover { background: hsl(208, 16%, 96%); }
  &.active { font-weight: 600; background: hsl(208, 16%, 92%); }
}

.has-update::after {
  display: inline-block;
  width: 8px;
  height: 8px;
  margin-left: 6px;
  border-radius: 50%;
  background: $danger;
  content: "";
}

.settings-content {
  padding: 24px;

  h2 { margin: 0 0 8px; font-size: 1.25rem; font-weight: 600; }
}

.settings-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  min-height: 56px;
  padding: 8px 0;
  border-bottom: 1px solid hsl(208, 16%, 94%);

  small { display: block; color: hsl(208, 14%, 40%); }
  ::v-deep .switch { margin-right: 0; }
}

.settings-power { display: flex; flex-wrap: wrap; gap: 12px; padding-top: 24px; }

.password-form {
  max-width: 480px;
  padding-top: 12px;

  .button[type="submit"] { margin-top: 20px; }
}

.power-message {
  padding: 24px;
  border-radius: 10px;
  color: hsl(208, 20%, 20%);
  background: #fff;

  h2 { margin-bottom: 8px; font-size: 1.1rem; font-weight: 600; }
}

@media (max-width: 760px) {
  .settings-page { padding: 16px; }
  .settings-layout { grid-template-columns: minmax(0, 1fr); gap: 16px; }
  .settings-content { padding: 16px; }
}
</style>
