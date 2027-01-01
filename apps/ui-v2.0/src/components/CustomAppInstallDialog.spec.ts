import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import CustomAppInstallDialog from './CustomAppInstallDialog.vue'
import { ComposeValidationError } from '@/services/apps'

const service = vi.hoisted(() => ({
  validateCompose: vi.fn(),
  installCompose: vi.fn(),
}))

const appsState = vi.hoisted(() => ({
  refreshApps: vi.fn(),
  snapshot: null as unknown as { value: { apps: { id: string; name: string; status: string }[] } | null },
}))

vi.mock('@/services/apps', async (importOriginal) => ({
  ...await importOriginal<typeof import('@/services/apps')>(),
  appsService: service,
}))

vi.mock('@/composables/use-apps', async () => {
  const { ref } = await import('vue')
  appsState.snapshot = ref<{ apps: { id: string; name: string; status: string }[] } | null>({ apps: [] })
  return {
    useApps: () => ({ snapshot: appsState.snapshot, refreshApps: appsState.refreshApps }),
  }
})

const YAML = [
  'name: whoami',
  'services:',
  '  whoami:',
  '    image: traefik/whoami',
  '    ports:',
  '      - "8085:80"',
  'x-casaos:',
  '  title:',
  '    en_us: Who Am I',
].join('\n')

describe('CustomAppInstallDialog', () => {
  beforeEach(() => {
    service.validateCompose.mockReset()
    service.installCompose.mockReset()
    appsState.refreshApps.mockReset().mockResolvedValue(undefined)
    appsState.snapshot.value = { apps: [] }
  })

  it('validates with a dry run before enabling install, then tracks the app until it appears', async () => {
    service.validateCompose.mockResolvedValue('only validation has been done')
    service.installCompose.mockResolvedValue('installing')
    appsState.refreshApps.mockImplementation(async () => {
      appsState.snapshot.value = { apps: [{ id: 'whoami', name: 'Who Am I', status: 'running' }] }
    })
    const wrapper = mount(CustomAppInstallDialog, { props: { open: false } })
    await wrapper.setProps({ open: true })

    const install = () => wrapper.get('.custom-install-submit')
    expect(install().attributes('disabled')).toBeDefined()

    await wrapper.get('textarea').setValue(YAML)
    expect(wrapper.text()).toContain('app whoami')
    expect(wrapper.text()).toContain('ports 8085')

    await wrapper.get('.custom-install-validate').trigger('click')
    await vi.waitFor(() => expect(wrapper.text()).toContain('Validation passed'))

    expect(service.validateCompose).toHaveBeenCalledWith(YAML)
    expect(wrapper.text()).toContain('Validation passed')
    expect(install().attributes('disabled')).toBeUndefined()

    await install().trigger('click')
    await flushPromises()

    expect(service.installCompose).toHaveBeenCalledWith(YAML)
    expect(wrapper.emitted('installed')).toEqual([['whoami']])
    expect(appsState.refreshApps).toHaveBeenCalled()
    expect(wrapper.get('[role="status"]').text()).toContain('Who Am I is installed')
  })

  it('names the extra access a risky file asks for', async () => {
    service.validateCompose.mockResolvedValue('')
    const wrapper = mount(CustomAppInstallDialog, { props: { open: false } })
    await wrapper.setProps({ open: true })
    await wrapper.get('textarea').setValue('name: x\nservices:\n  x:\n    image: x\n    volumes:\n      - /var/run/docker.sock:/var/run/docker.sock\n')
    await wrapper.get('.custom-install-validate').trigger('click')
    await vi.waitFor(() => expect(wrapper.find('.app-risks').exists()).toBe(true))
    expect(wrapper.get('.app-risks').text()).toContain('Control of Docker')
    expect(wrapper.get('.custom-install-submit').text()).toContain('Install anyway')
  })

  it('requires a fresh validation when the YAML changes', async () => {
    service.validateCompose.mockResolvedValue('')
    const wrapper = mount(CustomAppInstallDialog, { props: { open: false } })
    await wrapper.setProps({ open: true })
    await wrapper.get('textarea').setValue(YAML)
    await wrapper.get('.custom-install-validate').trigger('click')
    await vi.waitFor(() => expect(wrapper.get('.custom-install-submit').attributes('disabled')).toBeUndefined())

    await wrapper.get('textarea').setValue(`${YAML}\n# edited`)

    expect(wrapper.get('.custom-install-submit').attributes('disabled')).toBeDefined()
  })

  it('shows port conflicts returned by the backend validation', async () => {
    service.validateCompose.mockRejectedValue(new ComposeValidationError('there are ports in use', 400, {
      portsInUse: { tcp: ['8085'], udp: [] },
      portsOutOfRange: ['70000'],
    }))
    const wrapper = mount(CustomAppInstallDialog, { props: { open: false } })
    await wrapper.setProps({ open: true })
    await wrapper.get('textarea').setValue(YAML)
    await wrapper.get('.custom-install-validate').trigger('click')
    await flushPromises()

    const alert = wrapper.get('.custom-install-error')
    expect(alert.attributes('role')).toBe('alert')
    expect(alert.text()).toContain('there are ports in use')
    expect(alert.text()).toContain('TCP ports already in use: 8085')
    expect(alert.text()).toContain('Ports out of range: 70000')
    expect(wrapper.get('.custom-install-submit').attributes('disabled')).toBeDefined()
  })

  it('flags files without services and keeps Validate disabled', async () => {
    const wrapper = mount(CustomAppInstallDialog, { props: { open: false } })
    await wrapper.setProps({ open: true })
    await wrapper.get('textarea').setValue('name: broken\nimage: nginx\n')

    expect(wrapper.text()).toContain('no top-level `services:` section')
    expect(wrapper.get('.custom-install-validate').attributes('disabled')).toBeDefined()
  })

  it('surfaces install failures and returns to editing', async () => {
    service.validateCompose.mockResolvedValue('')
    service.installCompose.mockRejectedValue(new Error('compose app `whoami` is already being installed'))
    const wrapper = mount(CustomAppInstallDialog, { props: { open: false } })
    await wrapper.setProps({ open: true })
    await wrapper.get('textarea').setValue(YAML)
    await wrapper.get('.custom-install-validate').trigger('click')
    await flushPromises()
    await wrapper.get('.custom-install-submit').trigger('click')
    await flushPromises()

    expect(wrapper.get('.custom-install-error').text()).toContain('already being installed')
    expect(wrapper.emitted('installed')).toBeUndefined()
    expect(wrapper.get('.custom-install-submit').attributes('disabled')).toBeDefined()
  })

  it('turns a docker run command into a Compose file to review first', async () => {
    const wrapper = mount(CustomAppInstallDialog, { props: { open: false } })
    await wrapper.setProps({ open: true })
    const press = (label: string) => wrapper.findAll('button').find((item) => item.text().trim() === label)!.trigger('click')
    await press('docker run command')
    await wrapper.get('#custom-install-command').setValue('docker run $X nginx')
    await press('Make a Compose file')
    await vi.waitFor(() => expect(wrapper.get('[role="alert"]').text()).toContain('does not know the value of $X'))

    await wrapper.get('#custom-install-command').setValue('docker run -d -P --name web -p 8085:80 nginx')
    await press('Make a Compose file')
    await vi.waitFor(() => expect(wrapper.find('#custom-install-yaml').exists()).toBe(true))
    expect((wrapper.get('#custom-install-yaml').element as HTMLTextAreaElement).value).toContain('name: web')
    expect(wrapper.text()).toContain('were left out: -P')
    expect(service.installCompose).not.toHaveBeenCalled()
    expect(wrapper.get('.custom-install-submit').attributes('disabled')).toBeDefined()
  })
})
