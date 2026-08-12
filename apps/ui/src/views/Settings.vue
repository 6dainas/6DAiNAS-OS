<script>
import { ValidationObserver, ValidationProvider } from 'vee-validate'
import '@/plugins/vee-validate'

export default {
  name: 'SettingsPage',
  components: {
    ValidationObserver,
    ValidationProvider,
  },
  data() {
    return {
      activeSection: 'password',
      isSaving: false,
      currentPassword: '',
      newPassword: '',
      confirmation: '',
      sections: [
        {
          id: 'password',
          title: 'Reset password',
          description: 'Update the administrator password for this 6DAiNAS-OS device.',
          icon: 'lock-reset',
          available: true,
        },
        {
          id: 'ai',
          title: 'AI setup',
          description: 'Configure AI providers, models, credentials, and local inference.',
          icon: 'robot-outline',
          available: false,
        },
        {
          id: 'smtp',
          title: 'Email SMTP setup',
          description: 'Configure outgoing email for alerts, reports, and account recovery.',
          icon: 'email-outline',
          available: false,
        },
        {
          id: 'domain',
          title: 'Domain control setup',
          description: 'Manage hostnames, certificates, DNS, and remote access domains.',
          icon: 'domain',
          available: false,
        },
        {
          id: 'cloudflare',
          title: 'Cloudflare setup',
          description: 'Connect DNS, tunnels, and protected external access.',
          icon: 'cloud-outline',
          available: false,
        },
      ],
    }
  },
  computed: {
    selectedSection() {
      return this.sections.find(section => section.id === this.activeSection)
    },
  },
  methods: {
    goHome() {
      this.$router.push('/')
    },
    selectSection(section) {
      this.activeSection = section.id
    },
    async changePassword() {
      this.isSaving = true
      try {
        await this.$api.users.changePassword({
          old_password: this.currentPassword,
          password: this.newPassword,
        })
        this.currentPassword = ''
        this.newPassword = ''
        this.confirmation = ''
        this.$buefy.toast.open({
          message: this.$t('Update successful'),
          type: 'is-success',
        })
      }
      catch (error) {
        const message = error.response && error.response.data && error.response.data.message
          ? error.response.data.message
          : this.$t('Update failure')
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
      <button class="back-button" type="button" aria-label="Back to dashboard" @click="goHome">
        <b-icon icon="arrow-left" />
      </button>
      <div>
        <h1>Settings</h1>
        <p>Configure and extend your 6DAiNAS-OS system.</p>
      </div>
    </header>

    <div class="settings-layout">
      <nav class="settings-navigation" aria-label="Settings sections">
        <button
          v-for="section in sections"
          :key="section.id"
          class="settings-nav-item"
          :class="{ active: activeSection === section.id }"
          type="button"
          @click="selectSection(section)"
        >
          <span class="settings-nav-icon"><b-icon :icon="section.icon" /></span>
          <span class="settings-nav-copy">
            <strong>{{ section.title }}</strong>
            <small>{{ section.description }}</small>
          </span>
          <span v-if="!section.available" class="planned-badge">Planned</span>
          <b-icon v-else icon="chevron-right" size="is-small" />
        </button>
      </nav>

      <section class="settings-content" :aria-labelledby="`${activeSection}-title`">
        <div class="section-heading">
          <span class="section-icon"><b-icon :icon="selectedSection.icon" size="is-medium" /></span>
          <div>
            <h2 :id="`${activeSection}-title`">{{ selectedSection.title }}</h2>
            <p>{{ selectedSection.description }}</p>
          </div>
        </div>

        <ValidationObserver v-if="activeSection === 'password'" v-slot="{ handleSubmit }">
          <form class="password-form" @submit.prevent="handleSubmit(changePassword)">
            <ValidationProvider v-slot="{ errors }" name="Current password" rules="required|min:5">
              <b-field label="Current password" :message="errors" :type="{ 'is-danger': errors.length }">
                <b-input v-model="currentPassword" autocomplete="current-password" password-reveal type="password" />
              </b-field>
            </ValidationProvider>
            <ValidationProvider v-slot="{ errors }" name="New password" rules="required|min:5" vid="newPassword">
              <b-field label="New password" :message="errors" :type="{ 'is-danger': errors.length }">
                <b-input v-model="newPassword" autocomplete="new-password" password-reveal type="password" />
              </b-field>
            </ValidationProvider>
            <ValidationProvider v-slot="{ errors }" name="Password confirmation" rules="required|confirmed:newPassword">
              <b-field label="Confirm new password" :message="errors" :type="{ 'is-danger': errors.length }">
                <b-input v-model="confirmation" autocomplete="new-password" password-reveal type="password" />
              </b-field>
            </ValidationProvider>
            <div class="form-actions">
              <b-button native-type="submit" rounded type="is-primary" :loading="isSaving">
                Update password
              </b-button>
            </div>
          </form>
        </ValidationObserver>

        <div v-else class="planned-panel">
          <b-icon :icon="selectedSection.icon" size="is-large" />
          <h3>Ready for the next development phase</h3>
          <p>
            This module has a reserved place in Settings. Its credentials and configuration will be
            stored through a protected backend service—not in the browser.
          </p>
          <span class="planned-badge large">Planned</span>
        </div>
      </section>
    </div>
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
  color: #f5f8ff;
  background: rgba(5, 18, 31, 0.78);
  backdrop-filter: blur(18px);
}

.settings-header {
  display: flex;
  align-items: center;
  gap: 16px;
  max-width: 1280px;
  margin: 0 auto 28px;

  h1 { margin: 0; color: #fff; font-size: 2rem; font-weight: 700; }
  p { margin: 3px 0 0; color: rgba(231, 241, 255, 0.7); }
}

.back-button {
  display: grid;
  width: 44px;
  height: 44px;
  border: 1px solid rgba(255, 255, 255, 0.16);
  border-radius: 12px;
  color: #fff;
  background: rgba(255, 255, 255, 0.09);
  cursor: pointer;
  place-items: center;
}

.settings-layout {
  display: grid;
  grid-template-columns: minmax(280px, 390px) minmax(0, 1fr);
  gap: 24px;
  max-width: 1280px;
  margin: 0 auto;
}

.settings-navigation,
.settings-content {
  border: 1px solid rgba(255, 255, 255, 0.13);
  border-radius: 18px;
  background: rgba(14, 39, 59, 0.88);
  box-shadow: 0 16px 44px rgba(0, 0, 0, 0.24);
}

.settings-navigation { align-self: start; padding: 10px; }

.settings-nav-item {
  display: flex;
  align-items: center;
  gap: 12px;
  width: 100%;
  padding: 14px;
  border: 0;
  border-radius: 12px;
  color: #eef6ff;
  text-align: left;
  background: transparent;
  cursor: pointer;

  &:hover, &.active { background: rgba(59, 151, 220, 0.22); }
  &.active { box-shadow: inset 3px 0 #4eb8ff; }
}

.settings-nav-icon,
.section-icon {
  display: grid;
  flex: 0 0 auto;
  width: 42px;
  height: 42px;
  border-radius: 11px;
  color: #72c8ff;
  background: rgba(63, 167, 239, 0.15);
  place-items: center;
}

.settings-nav-copy { flex: 1; min-width: 0; }
.settings-nav-copy strong, .settings-nav-copy small { display: block; }
.settings-nav-copy small { margin-top: 3px; color: rgba(225, 239, 251, 0.62); line-height: 1.35; }

.planned-badge {
  padding: 4px 8px;
  border-radius: 999px;
  color: #badff7;
  font-size: 0.7rem;
  font-weight: 600;
  background: rgba(69, 154, 212, 0.18);
}
.planned-badge.large { display: inline-block; padding: 6px 12px; font-size: 0.8rem; }

.settings-content { min-height: 530px; padding: 30px; }
.section-heading { display: flex; align-items: center; gap: 15px; padding-bottom: 24px; border-bottom: 1px solid rgba(255,255,255,.1); }
.section-heading h2 { margin: 0; color: #fff; font-size: 1.45rem; font-weight: 700; }
.section-heading p { margin: 4px 0 0; color: rgba(225, 239, 251, 0.66); }

.password-form { max-width: 560px; padding-top: 28px; }
.password-form ::v-deep label { color: #f2f7fc; }
.password-form ::v-deep .input { border-color: rgba(255,255,255,.14); color: #fff; background: rgba(0,0,0,.2); }
.form-actions { display: flex; justify-content: flex-end; padding-top: 10px; }

.planned-panel { max-width: 580px; margin: 72px auto 0; text-align: center; color: rgba(225, 239, 251, 0.72); }
.planned-panel h3 { margin: 18px 0 8px; color: #fff; font-size: 1.25rem; }
.planned-panel p { margin: 0 0 20px; line-height: 1.7; }

@media (max-width: 760px) {
  .settings-page { padding: 18px; }
  .settings-layout { grid-template-columns: 1fr; }
  .settings-content { min-height: 450px; padding: 22px; }
  .settings-nav-copy small { display: none; }
}
</style>
