import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import SideNavigation from './SideNavigation.vue'
import { HOME_PREFERENCES_STORAGE_KEY, reloadHomePreferences } from '@/composables/use-home-preferences'

function render(props: Record<string, unknown> = {}) {
  return mount(SideNavigation, {
    props: { open: false, currentPath: '/', collapsed: false, userName: 'Maya', userRole: 'Admin', lanAddress: '10.0.0.6', version: '0.6.0-beta.9', ...props },
  })
}

describe('curved sidebar', () => {
  it('groups the links and marks the current page', () => {
    const nav = render({ currentPath: '/files' })
    expect(nav.findAll('.nav-group-label').map((label) => label.text())).toEqual(['Workspace', 'Monitor', '6D AI'])
    const current = nav.get('a[aria-current="page"]')
    expect(current.text()).toBe('Files')
    expect(current.attributes('href')).toBe('/ui-v2/#/files')
    expect(nav.text()).not.toContain('File Manager')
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
    expect(nav.get('.nav-notice').attributes('aria-label')).toContain('version 0.6.0-beta.9')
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
