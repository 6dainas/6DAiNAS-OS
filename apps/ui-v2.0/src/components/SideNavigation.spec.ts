import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { describe, expect, it } from 'vitest'
import SideNavigation from './SideNavigation.vue'
import { HOME_PREFERENCES_STORAGE_KEY, reloadHomePreferences } from '@/composables/use-home-preferences'

function render(props: Record<string, unknown> = {}) {
  return mount(SideNavigation, {
    props: { open: false, currentPath: '/', collapsed: false, userName: 'Maya', userRole: 'Admin', lanAddress: '10.0.0.6', version: '0.6.0-beta.9', ...props },
  })
}

describe('curved sidebar', () => {
  it('is inert as a closed phone drawer, and only then', async () => {
    const nav = render({ drawer: true })
    expect(nav.get('aside').attributes('inert')).toBeDefined()
    await nav.setProps({ open: true })
    expect(nav.get('aside').attributes('inert')).toBeUndefined()
    await nav.setProps({ open: false, drawer: false })
    expect(nav.get('aside').attributes('inert')).toBeUndefined()
  })

  it('closes the open phone drawer with Esc, but leaves Esc alone in the desktop sidebar', async () => {
    const nav = render({ drawer: true })
    await nav.setProps({ open: true })
    await nextTick()
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    expect(nav.emitted('close')).toHaveLength(1)
    nav.unmount()

    const desktop = render()
    await desktop.setProps({ open: true })
    await nextTick()
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    expect(desktop.emitted('close')).toBeUndefined()
  })

  it('takes you to the dashboard from the logo', () => {
    const home = render({ currentPath: '/storage' }).get('.curved-nav-top a.nav-home')
    expect(home.attributes('href')).toBe('/ui-v2/#/')
    expect(home.attributes('aria-label')).toBe('6DAINAS dashboard')
    expect(home.find('.nav-logo img').exists()).toBe(true)
  })

  it('groups the links and marks the current page', () => {
    const nav = render({ currentPath: '/files' })
    expect(nav.findAll('.nav-group-label').map((label) => label.text())).toEqual(['Workspace', 'Monitor', '6D AI', 'Admin'])
    const current = nav.get('a[aria-current="page"]')
    expect(current.text()).toBe('Files')
    expect(current.attributes('href')).toBe('/ui-v2/#/files')
    expect(nav.text()).not.toContain('File Manager')
  })

  it('gives an administrator an Admin group that reaches updates, power, port, USB, the terminal and the admin pages', async () => {
    const nav = render({ currentPath: '/' })
    const system = nav.findAll('button').find((button) => button.text() === 'System')!
    expect(system.attributes('aria-expanded')).toBe('false')
    expect(system.classes()).not.toContain('active')
    await system.trigger('click')
    expect(nav.findAll('.nav-tree a').map((link) => [link.text(), link.attributes('href')])).toEqual([
      ['Updates and power', '/ui-v2/#/settings?tab=system'],
      ['Port and USB', '/ui-v2/#/settings?tab=general'],
      ['Terminal', '/ui-v2/#/system?tab=terminal'],
    ])
    await system.trigger('click')
    await nav.findAll('button').find((button) => button.text() === 'Users and access')!.trigger('click')
    expect(nav.findAll('.nav-tree a').map((link) => link.text())).toEqual(['Overview', 'Users', 'Invitations', 'Roles', 'Sessions', 'Audit log'])
  })

  it('gives an owner or admin everything, and a member or guest only the dashboard', () => {
    const labels = (userRole?: string) => render({ userRole }).findAll('.nav-group-label').map((label) => label.text())
    for (const role of ['Owner', 'ADMIN']) expect(labels(role)).toEqual(['Workspace', 'Monitor', '6D AI', 'Admin'])
    for (const role of ['Member', 'Guest', 'User']) {
      expect(labels(role)).toEqual(['Workspace'])
      expect(render({ userRole: role }).text()).not.toContain('Files')
    }
    // Until the NAS has said who this is.
    expect(labels(undefined)).toEqual(['Workspace', 'Monitor', '6D AI'])
  })

  it('lights the Admin tree only for the tabs it links to', () => {
    const updates = render({ currentPath: '/settings', currentTab: 'system' })
    expect(updates.findAll('button').find((button) => button.text() === 'System')!.classes()).toContain('active')
    expect(updates.get('.nav-tree a[aria-current="page"]').text()).toBe('Updates and power')

    // Settings opens on Profile and sign-in; the Admin tree stays dark there and on the plain Logs page.
    for (const props of [{ currentPath: '/settings' }, { currentPath: '/settings', currentTab: 'profile' }, { currentPath: '/system' }]) {
      const nav = render(props)
      expect(nav.findAll('button').find((button) => button.text() === 'System')!.classes()).not.toContain('active')
      expect(nav.find('.nav-tree').exists()).toBe(false)
    }
    const logs = render({ currentPath: '/system' })
    expect(logs.get('a[aria-current="page"]').text()).toBe('Logs')

    const terminal = render({ currentPath: '/system', currentTab: 'terminal' })
    expect(terminal.get('.nav-tree a[aria-current="page"]').text()).toBe('Terminal')
  })

  it('shows the profile, and asks to edit it or sign out', async () => {
    const nav = render()
    expect(nav.get('.nav-name-text').text()).toBe('Maya')
    expect(nav.get('.nav-badge').text()).toBe('Admin')
    expect(nav.get('.nav-identity small').text()).toBe('10.0.0.6')

    await nav.get('.nav-profile').trigger('click')
    await nav.findAll('button').find((button) => button.text() === 'Sign out')!.trigger('click')
    expect(nav.emitted('editProfile')).toHaveLength(1)
    expect(nav.emitted('logout')).toHaveLength(1)
  })

  it('opens the Apps tree on its pages and lets it be closed', async () => {
    const nav = render({ currentPath: '/store' })
    const parent = nav.findAll('button').find((button) => button.text() === 'Apps')!
    expect(parent.attributes('aria-expanded')).toBe('true')
    expect(parent.classes()).toContain('active')
    expect(nav.get('.nav-tree a[aria-current="page"]').text()).toBe('App Store')

    await parent.trigger('click')
    expect(parent.attributes('aria-expanded')).toBe('false')
    expect(nav.find('.nav-tree').exists()).toBe(false)
  })

  it('opens the Storage tree on the Storage page and lights the tab that is open', () => {
    const plain = render({ currentPath: '/storage' })
    expect(plain.findAll('.nav-tree a').map((link) => [link.text(), link.attributes('href')])).toEqual([
      ['Storage pools', '/ui-v2/#/storage?tab=pools'], ['Drives and health', '/ui-v2/#/storage?tab=drives'],
    ])
    // No tab in the address is the first tab.
    expect(plain.get('.nav-tree a[aria-current="page"]').text()).toBe('Storage pools')

    const drives = render({ currentPath: '/storage', currentTab: 'drives' })
    expect(drives.get('.nav-tree a[aria-current="page"]').text()).toBe('Drives and health')
    expect(drives.findAll('button').find((button) => button.text() === 'Storage')!.classes()).toContain('active')
  })

  it('keeps the Apps tree closed on other pages until asked', async () => {
    const nav = render({ currentPath: '/' })
    expect(nav.find('.nav-tree').exists()).toBe(false)
    await nav.findAll('button').find((button) => button.text() === 'Apps')!.trigger('click')
    expect(nav.findAll('.nav-tree a').map((link) => link.text())).toEqual(['Installed apps', 'App Store'])
  })

  it('collapses to named icons that still link to every page', async () => {
    const nav = render({ collapsed: true, currentPath: '/apps' })
    expect(nav.get('aside').classes()).toContain('collapsed')
    expect(nav.find('.nav-tree').exists()).toBe(false)
    const apps = nav.get('a[aria-label="Apps"]')
    expect(apps.attributes('data-tip')).toBe('Apps')
    expect(apps.attributes('aria-current')).toBe('page')
    expect(nav.get('a[aria-label="Settings"]').attributes('href')).toBe('/ui-v2/#/settings')

    const toggle = nav.get('button[aria-label="Expand sidebar"]')
    expect(toggle.attributes('aria-expanded')).toBe('false')
    await toggle.trigger('click')
    expect(nav.emitted('toggleCollapse')).toHaveLength(1)
  })

  it('names the notice with the running version', () => {
    const nav = render()
    expect(nav.get('.nav-notice').text()).toContain('0.6.0-beta.9')
    expect(render({ collapsed: true }).get('.nav-notice').attributes('aria-label')).toContain('UI 2.0 is in preview')
    // The notice opens Settings > System, where the version and updates are.
    expect(nav.get('.nav-notice').attributes('href')).toBe('/ui-v2/#/settings?tab=system')
  })

  it('leaves the notice out when Settings > General > Home switches it off', () => {
    localStorage.setItem(HOME_PREFERENCES_STORAGE_KEY, JSON.stringify({ recommendedApps: true, sidebarNotice: false }))
    reloadHomePreferences()
    expect(render().find('.nav-notice').exists()).toBe(false)
    localStorage.removeItem(HOME_PREFERENCES_STORAGE_KEY)
    reloadHomePreferences()
    expect(render().find('.nav-notice').exists()).toBe(true)
  })
})
