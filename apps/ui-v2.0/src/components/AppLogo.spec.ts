import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import AppLogo from './AppLogo.vue'

describe('AppLogo', () => {
  it('shows the icon, and the initials when there is none', () => {
    const withIcon = mount(AppLogo, { props: { src: 'https://icons.example/jellyfin.png', fallback: 'J' } })
    expect(withIcon.get('img').attributes()).toMatchObject({ src: 'https://icons.example/jellyfin.png', alt: '', referrerpolicy: 'no-referrer' })
    expect(withIcon.find('strong').exists()).toBe(false)

    const without = mount(AppLogo, { props: { fallback: 'J' } })
    expect(without.find('img').exists()).toBe(false)
    expect(without.get('strong').text()).toBe('J')
  })

  it('falls back to the initials when the icon does not load, and tries again for a new address', async () => {
    const wrapper = mount(AppLogo, { props: { src: 'https://icons.example/gone.png', fallback: 'IM' } })
    await wrapper.get('img').trigger('error')
    expect(wrapper.find('img').exists()).toBe(false)
    expect(wrapper.get('strong').text()).toBe('IM')

    await wrapper.setProps({ src: 'https://icons.example/immich.png' })
    expect(wrapper.get('img').attributes('src')).toBe('https://icons.example/immich.png')
  })
})
