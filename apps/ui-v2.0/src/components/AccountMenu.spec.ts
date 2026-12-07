import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import AppHeader from './AppHeader.vue'
import ProfileDialog from './ProfileDialog.vue'
import { updateProfile, uploadAvatar, imageFileToAvatarPng } from '@/services/account'

vi.mock('@/services/account', () => ({
  updateProfile: vi.fn(),
  uploadAvatar: vi.fn(),
  imageFileToAvatarPng: vi.fn(),
}))

const headerProps = {
  copilotOpen: true,
  notificationCount: 0,
  searchEnabled: false,
  searchPlaceholder: '',
  searchQuery: '',
  userName: 'Nas Owner',
  accountUsername: 'owner',
}

const profile = { id: 1, username: 'owner', nickname: 'Nas Owner', email: '', role: 'admin', hasAvatar: false }

describe('account menu', () => {
  it('shows the initial without an avatar and the image when one is set', async () => {
    const header = mount(AppHeader, { props: headerProps })
    expect(header.get('.avatar-button').text()).toContain('N')
    expect(header.find('.avatar-button img').exists()).toBe(false)

    await header.setProps({ avatarUrl: 'blob:avatar' })
    expect(header.get('.avatar-button img').attributes('src')).toBe('blob:avatar')
    header.unmount()
  })

  it('opens with the name and emits each account action', async () => {
    const header = mount(AppHeader, { props: headerProps, attachTo: document.body })
    const button = header.get('button[aria-label="Account menu for Nas Owner"]')
    expect(button.attributes('aria-expanded')).toBe('false')

    await button.trigger('click')
    await flushPromises()
    expect(button.attributes('aria-expanded')).toBe('true')
    expect(header.get('.account-menu-identity').text()).toContain('Nas Owner')
    expect(header.get('.account-menu-identity').text()).toContain('@owner')

    const actions = header.findAll('.account-menu-panel li button')
    expect(actions.map((action) => action.text())).toEqual(['Edit profile', 'Change password', 'Sign out'])
    expect(document.activeElement).toBe(actions[0].element)

    await actions[0].trigger('click')
    expect(header.emitted('editProfile')).toHaveLength(1)
    expect(button.attributes('aria-expanded')).toBe('false')

    await button.trigger('click')
    await header.findAll('.account-menu-panel li button')[1].trigger('click')
    expect(header.emitted('changePassword')).toHaveLength(1)

    await button.trigger('click')
    await header.findAll('.account-menu-panel li button')[2].trigger('click')
    expect(header.emitted('logout')).toHaveLength(1)
    header.unmount()
  })

  it('closes on Escape and returns focus to the avatar button', async () => {
    const header = mount(AppHeader, { props: headerProps, attachTo: document.body })
    const button = header.get('.avatar-button')
    await button.trigger('click')
    await flushPromises()
    await header.get('.account-menu-panel button').trigger('keydown', { key: 'Escape' })
    expect(button.attributes('aria-expanded')).toBe('false')
    expect(document.activeElement).toBe(button.element)
    header.unmount()
  })
})

describe('ProfileDialog', () => {
  beforeEach(() => {
    vi.mocked(updateProfile).mockReset()
    vi.mocked(uploadAvatar).mockReset()
    vi.mocked(imageFileToAvatarPng).mockReset()
  })

  it('saves only changed profile fields and closes', async () => {
    vi.mocked(updateProfile).mockResolvedValue({ ...profile, nickname: 'New Name' })
    const dialog = mount(ProfileDialog, { props: { open: true, profile, avatarUrl: null }, attachTo: document.body })
    await flushPromises()

    expect(dialog.get('[role="dialog"]').attributes('aria-labelledby')).toBe('profile-dialog-title')
    await dialog.get('input[autocomplete="nickname"]').setValue('New Name')
    await dialog.get('form').trigger('submit')
    await flushPromises()

    expect(updateProfile).toHaveBeenCalledWith({ nickname: 'New Name', username: undefined })
    expect(uploadAvatar).not.toHaveBeenCalled()
    expect(dialog.emitted('updated')?.[0]).toEqual([{ ...profile, nickname: 'New Name' }, false])
    expect(dialog.emitted('close')).toHaveLength(1)
    dialog.unmount()
  })

  it('previews a chosen avatar and uploads it on save', async () => {
    const png = 'data:image/png;base64,iVBORw0KGgo='
    vi.mocked(imageFileToAvatarPng).mockResolvedValue(png)
    vi.mocked(uploadAvatar).mockResolvedValue({ ...profile, hasAvatar: true })
    const dialog = mount(ProfileDialog, { props: { open: true, profile, avatarUrl: null }, attachTo: document.body })
    await flushPromises()

    const input = dialog.get('input[type="file"]')
    Object.defineProperty(input.element, 'files', { value: [new File(['x'], 'me.png', { type: 'image/png' })] })
    await input.trigger('change')
    await flushPromises()
    expect(dialog.get('.profile-avatar-preview img').attributes('src')).toBe(png)

    await dialog.get('form').trigger('submit')
    await flushPromises()
    expect(uploadAvatar).toHaveBeenCalledWith(png)
    expect(updateProfile).not.toHaveBeenCalled()
    expect(dialog.emitted('updated')?.[0]).toEqual([{ ...profile, hasAvatar: true }, true])
    dialog.unmount()
  })

  it('announces a rejected image and a failed save', async () => {
    vi.mocked(imageFileToAvatarPng).mockRejectedValue(new Error('Choose an image smaller than 5 MB.'))
    vi.mocked(updateProfile).mockRejectedValue(new Error('That username is already taken.'))
    const dialog = mount(ProfileDialog, { props: { open: true, profile, avatarUrl: null }, attachTo: document.body })
    await flushPromises()

    const input = dialog.get('input[type="file"]')
    Object.defineProperty(input.element, 'files', { value: [new File(['x'], 'big.png', { type: 'image/png' })] })
    await input.trigger('change')
    await flushPromises()
    expect(dialog.findAll('[role="alert"]').map((alert) => alert.text())).toContain('Choose an image smaller than 5 MB.')

    await dialog.get('input[autocomplete="username"]').setValue('taken')
    await dialog.get('form').trigger('submit')
    await flushPromises()
    expect(dialog.findAll('[role="alert"]').map((alert) => alert.text())).toContain('That username is already taken.')
    expect(dialog.emitted('close')).toBeUndefined()
    dialog.unmount()
  })

  it('closes with Escape', async () => {
    const dialog = mount(ProfileDialog, { props: { open: false, profile, avatarUrl: null }, attachTo: document.body })
    await dialog.setProps({ open: true })
    await flushPromises()
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    expect(dialog.emitted('close')).toHaveLength(1)
    dialog.unmount()
  })
})
