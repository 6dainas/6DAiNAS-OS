<script setup lang="ts">
import { t } from '@/i18n'
import { ref } from 'vue'
import AdminPage from '@/components/AdminPage.vue'
import { useAdminPage } from '@/composables/use-admin-page'
import { adminService, type Role, type RoleArea } from '@/services/admin'

const roles = ref<Role[]>([])
const areas = ref<RoleArea[]>([])
const page = useAdminPage(async () => {
  const answer = await adminService.roles()
  roles.value = answer.data
  areas.value = answer.areas
})
</script>

<template>
  <AdminPage :title="t('Roles')" :about="t('What each role can do. The roles are fixed; change who has which under Users.')" path="/admin/roles" :loaded="page.loaded.value" :loading="page.loading.value" :error="page.error.value" @refresh="page.load()">
    <div class="admin-cards">
      <article v-for="role in roles" :key="role.id" class="ui-card"><h2 class="admin-role">{{ role.name }}</h2><p class="ui-hint">{{ role.about }}</p></article>
    </div>
    <div class="ui-card admin-table-card">
      <table class="ui-table">
        <caption class="sr-only">{{ t('What each role can do') }}</caption>
        <thead><tr><th scope="col">{{ t('What') }}</th><th v-for="role in roles" :key="role.id" scope="col">{{ role.name }}</th></tr></thead>
        <tbody>
          <tr v-for="area in areas" :key="area.id">
            <th scope="row" :data-label="t('What')">{{ area.name }}</th>
            <td v-for="role in roles" :key="role.id" :data-label="role.name"><span class="ui-pill" :class="role.can.includes(area.id) ? 'ok' : 'muted'">{{ role.can.includes(area.id) ? t('✓ Yes') : t('– No') }}</span></td>
          </tr>
        </tbody>
      </table>
    </div>
    <p class="ui-hint">{{ t('Apps have their own sign-in. Someone who can reach an app’s address on your network can open it whatever their role here.') }}</p>
  </AdminPage>
</template>
