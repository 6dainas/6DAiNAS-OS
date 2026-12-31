<script>
import { nanoid } from 'nanoid'
import SearchBar from '@/components/SearchBar.vue'
import SideBar from '@/components/SideBar.vue'
import TopBar from '@/components/TopBar.vue'
import ErrorCard from '@/components/ErrorCard.vue'
import CoreService from '@/components/CoreService.vue'
import AppSection from '@/components/Apps/AppSection.vue'
import FilePanel from '@/components/filebrowser/FilePanel.vue'
import UpdateCompleteModal from '@/components/settings/UpdateCompleteModal.vue'
import { mixin } from '@/mixins/mixin'
import events from '@/events/events'

const wallpaperConfig = 'wallpaper'

export default {
  name: 'HomePage',
  components: {
    SideBar,
    SearchBar,
    AppSection,
    TopBar,
    CoreService,
    ErrorCard,
    FilePanel,
  },
  mixins: [mixin],
  provide() {
    return {
      homeShowFiles: this.showFiles,
    }
  },
  data() {
    return {
      isLoading: true,
      loadFailed: false,
      hardwareInfoLoading: true,
      hardwareInfoFailed: false,
      isRetrying: false,
      user_id: localStorage.getItem('user_id') ? localStorage.getItem('user_id') : 1,
      isFileActive: false,
      barData: {},
      topBarAni: {
        classes: 'fadeInDown',
        duration: 800,
      },
    }
  },

  computed: {
    sidebarOpen() {
      return this.$store.state.sidebarOpen
    },
    searchbarShow() {
      return this.$store.state.searchEngineSwitch
    },
  },
  created() {
    this.getHardwareInfo()
    this.getWallpaperConfig()
    this.getConfig()

    this.$store.commit('SET_ACCESS_ID', nanoid())
  },
  mounted() {
    window.addEventListener('resize', this.onResize)
    this.onResize()
    if (localStorage.getItem('is_update') === 'true') {
      this.showUpdateCompleteModal()
      localStorage.removeItem('is_update')
    }
    if (sessionStorage.getItem('fromWelcome')) {
      this.$messageBus('global_newvisit')
      this.rssConfirm()
      // one-off consumption
      sessionStorage.removeItem('fromWelcome')
    }
    this.$messageBus('global_visit')

    this.$EventBus.$on('casaUI:openStorageManager', () => {
      this.showStorageManagerPanelModal()
    })
  },
  beforeUnmount() {
    window.removeEventListener('resize', this.onResize)
    this.$EventBus.$off('casaUI:openStorageManager')
  },
  methods: {

    /**
     * @description: Get CasaOS Configs
     * @param {*}
     * @return {*}
     */
    async getConfig() {
      try {
        const res = await this.$api.users.getCustomStorage('system')
        if (res.data.success !== 200)
          throw new Error(res.data.message)
        let config = res.data.data
        // Empty until the dashboard has been opened once.
        if (!config) {
          config = {
            lang: this.getLangFromBrowser(),
            search_engine: 'https://duckduckgo.com/?q=',
            search_switch: true,
            recommend_switch: true,
            shortcuts_switch: true,
            widgets_switch: true,
            existing_apps_switch: true,
            rss_switch: this.barData.rss_switch,
          }
          await this.$api.users.setCustomStorage('system', config)
        }

        this.$store.commit('SET_SEARCH_ENGINE_SWITCH', config.search_switch)
        this.$store.commit('SET_RECOMMEND_SWITCH', config.recommend_switch)
        this.$store.commit('SET_RSS_SWITCH', !!config.rss_switch)
        this.$store.commit('SET_SEARCH_ENGINE', config.search_engine)
        const lang = config.lang || ''
        this.setLang(lang.includes('_') ? lang : 'en_us')
        this.barData = config
        this.loadFailed = false
        this.isLoading = false
      }
      catch (error) {
        console.error(error)
        this.loadFailed = true
      }
    },

    async retry() {
      this.isRetrying = true
      this.getWallpaperConfig()
      await Promise.all([this.getConfig(), this.getHardwareInfo()])
      this.isRetrying = false
    },

    /**
     * @description: Show SideBar
     * @param {*}
     * @return {*} void
     */
    showSideBar() {
      console.log('showSidebar')
    },

    /**
     * @description: Show Files
     * @param {*}
     * @return {*} void
     */
    showFiles(path) {
      this.isFileActive = true
      this.$nextTick(() => {
        this.$refs.filePanel.init(path)
      })
    },

    afterFileEnter() {
      this.$EventBus.$emit(events.AFTER_FILES_ENTER)
    },

    /**
     * @description: Window Resize Handler
     * @param {*}
     * @return {*} void
     */
    onResize() {
      if (window.innerWidth > 480 && this.sidebarOpen) {
        this.$store.commit('SET_SIDEBAR_CLOSE')
      }
    },

    /**
     * @description: Get Hardware info and save to store
     * @param {*}
     * @return {*} void
     */

    async getHardwareInfo() {
      try {
        const res = await this.$api.sys.getUtilization()
        if (res.data.success !== 200)
          throw new Error(res.data.message)
        this.$store.commit('SET_HARDWARE_INFO', res.data.data)
        this.hardwareInfoLoading = false
        this.hardwareInfoFailed = false
      }
      catch (error) {
        console.error(error)
        this.hardwareInfoFailed = true
      }
    },

    openHomeContaxtMenu(e) {
      // console.log(e.target);
      this.$EventBus.$emit(events.SHOW_HOME_CONTEXT_MENU, e)
    },

    getWallpaperConfig() {
      this.$api.users.getCustomStorage(wallpaperConfig).then((res) => {
        if (res.data.success === 200 && res.data.data != '') {
          this.$store.commit('SET_WALLPAPER', {
            path: res.data.data.path,
            from: res.data.data.from,
          })
        }
      }).catch(error => console.error(error)) // keep the default one
    },

    async showUpdateCompleteModal() {
      await this.$api.users.getLinkAppDetail()
      const versionRes = await this.$api.sys.getVersion()
      if (versionRes.data.success == 200) {
        this.$buefy.modal.open({
          parent: this,
          component: UpdateCompleteModal,
          hasModalCard: true,
          customClass: 'network-storage-modal',
          trapFocus: true,
          canCancel: [],
          scroll: 'keep',
          animation: 'zoom-in',
          props: {
            changeLog: versionRes.data.data.version.change_log,
          },
        })
      }
    },

    // one-off
    rssConfirm() {
      this.$buefy.dialog.confirm({
        title: this.$t('Show news feed from 6DAiNAS-OS Blog'),
        message: this.$t('6DAiNAS-OS dashboard will get the the latest news feed of https://os-blog.6dainas.cloud via Internet, which might leave your visit records to the site. Do you accept?'),
        type: 'is-dark',
        confirmText: this.$t('Accept'),
        cancelText: this.$t('Cancel'),
        onConfirm: async () => {
          const systemConfig = await this.$api.users.getCustomStorage('system')
          const barData = systemConfig.data.data
          barData.rss_switch = true
          const saveRes = await this.$api.users.setCustomStorage('system', barData)
          this.barData = saveRes.data.data
          this.$store.commit('SET_RSS_SWITCH', this.barData.rss_switch)
        },
        onCancel: () => {
          this.barData.rss_switch = false
        },
      })
    },

    // show storage settings modal
    async showStorageManagerPanelModal() {
      this.$messageBus('widget_storagemanager')
      this.$buefy.modal.open({
        parent: this,
        component: () => import('@/components/Storage/StorageManagerPanel.vue'),
        hasModalCard: true,
        customClass: 'storage-modal',
        trapFocus: true,
        canCancel: [],
        scroll: 'keep',
        animation: 'zoom-in',
      })
    },

  },

}
</script>

<template>
  <div v-if="isLoading && loadFailed" class="load-failed">
    <ErrorCard
      :message="$t('The dashboard could not be loaded. Your device may be starting up or not connected.')"
      :loading="isRetrying"
      @retry="retry"
    />
  </div>
  <div v-else-if="!isLoading" class="out-container">
    <!-- NavBar Start -->
    <TopBar v-animate-css="topBarAni" @showSideBar="showSideBar" />
    <!-- NavBar End -->

    <!-- Content Start -->
    <div class="contents  pt-55 contextmenu-canvas" @contextmenu.prevent="openHomeContaxtMenu">
      <div class="container">
        <div class="columns is-variable is-2">
          <div class="column is-one-quarter slider-content">
            <!-- SideBar Start -->
            <SideBar v-if="!hardwareInfoLoading" />
            <!-- SideBar End -->
          </div>
          <div :class="{ open: sidebarOpen }" class="column is-three-quarters main-content">
            <!-- MainContent Start -->
            <div class=" contextmenu-canvas">
              <ErrorCard
                v-if="hardwareInfoFailed"
                class="mb-4"
                :message="$t('The system information could not be loaded. A service on your device is not responding.')"
                :loading="isRetrying"
                @retry="retry"
              />
              <!-- SearchBar Start -->
              <section>
                <transition name="fade">
                  <SearchBar v-if="searchbarShow" />
                </transition>
              </section>
              <!-- SearchBar End -->

              <!-- core-service Start -->
              <section>
                <transition name="fade">
                  <CoreService />
                </transition>
              </section>
              <!-- core-service End -->

              <!-- Apps Start -->
              <section>
                <AppSection ref="apps" />
              </section>
              <!-- Apps End -->

              <!-- Shortcuts Start -->
              <!-- <section>
								<shortcuts></shortcuts>
							</section> -->
              <!-- Shortcuts End -->
            </div>
            <!-- MainContent End -->
          </div>
        </div>
      </div>
    </div>
    <!-- Content End -->

    <!-- File Panel Start -->
    <b-modal
      v-model="isFileActive" :can-cancel="[]" :destroy-on-hide="false" animation="zoom-in" aria-modal
      custom-class="file-panel" full-screen has-modal-card @after-enter="afterFileEnter"
    >
      <template #default="props">
        <FilePanel ref="filePanel" @close="props.close" />
      </template>
    </b-modal>
    <!-- File Panel End -->
  </div>
</template>

<style lang="scss" scoped>
.load-failed {
    position: relative;
    z-index: 10;
    width: min(32rem, calc(100% - 2rem));
    margin: auto;
}

.out-container {
    position: relative;
    height: 100%;
}

.contents {
    flex: 1;
    overflow-y: auto;
    overflow-x: hidden;
    height: calc(100% - 7rem);
}

.main-content {
    z-index: 10;

    @include until-widescreen {
        width: calc(100% - 18rem);
    }
}

.dark-bg {
    position: fixed;
    transition: all 0.3s ease;
    left: 0;
    top: 0;
    width: 100%;
    height: 100%;
    background-color: rgba(0, 0, 0, 1);
    z-index: 19;
    opacity: 0;
    visibility: hidden;

    &.open {
        opacity: 1;
        visibility: visible;
    }
}

.slider-content {
    min-width: 18rem;
    position: relative;
    // height: calc(100vh - 6rem);
}

@media screen and (max-width: 480px) {
    .slider-content {
        position: absolute;
        width: 100%;
    }

    .contents {
        height: calc(100dvh - 44px) !important;
        padding-bottom: 1rem;
    }

    .container {
        padding-bottom: 1rem;
    }

    .columns {
        height: 100%;
    }

    .column {
        padding: 0;
        width: 100%;
        right: 0;
    }

    .main-content {
        margin-left: 0;
        transition: all 0.3s;

        &.open {
            transform: scale(0.9);
            opacity: 0;
        }
    }
}

@media screen and (max-width: $tablet) {
    .columns {
        display: flex;
    }
}
</style>
