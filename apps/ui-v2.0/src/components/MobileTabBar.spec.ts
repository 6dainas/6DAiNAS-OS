import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import MobileTabBar from './MobileTabBar.vue'

describe('MobileTabBar', () => {
  it('links the four primary pages and marks the current one', () => {
    const bar = mount(MobileTabBar, { props: { currentPath: '/files', alertCount: 0, moreOpen: false } })
    const links = bar.findAll('a.mobile-tab')
    expect(links.map((link) => link.attributes('href'))).toEqual(['/ui-v2/#/', '/ui-v2/#/files', '/ui-v2/#/apps', '/ui-v2/#/alerts'])
    expect(bar.get('a[aria-current="page"]').text()).toContain('Files')
    expect(bar.get('button[aria-label="More pages"]').classes()).not.toContain('active')
  })

  it('keeps Apps lit on the App Store, which is the second page of Apps', () => {
    const bar = mount(MobileTabBar, { props: { currentPath: '/store', alertCount: 0, moreOpen: false } })
    expect(bar.get('a[href="/ui-v2/#/apps"]').classes()).toContain('active')
    expect(bar.get('button[aria-label="More pages"]').classes()).not.toContain('active')
  })

  it('opens the full navigation from More and marks More active on other pages', async () => {
    const bar = mount(MobileTabBar, { props: { currentPath: '/security', alertCount: 0, moreOpen: false } })
    const more = bar.get('button[aria-label="More pages"]')
    expect(more.classes()).toContain('active')
    await more.trigger('click')
    expect(bar.emitted('more')).toHaveLength(1)
  })

  it('shows an alert badge with an accessible count', () => {
    const bar = mount(MobileTabBar, { props: { currentPath: '/', alertCount: 12, moreOpen: false } })
    expect(bar.get('.mobile-tab-badge').text()).toBe('9+')
    expect(bar.get('a[href="/ui-v2/#/alerts"]').text()).toContain('12 new')
  })
})
