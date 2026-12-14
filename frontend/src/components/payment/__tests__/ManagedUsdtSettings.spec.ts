import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import ManagedUsdtSettings from '../ManagedUsdtSettings.vue'
import PaymentProviderList from '../PaymentProviderList.vue'
import type { ManagedUsdtStatus } from '@/api/admin/payment'
import settings from '@/i18n/locales/zh/admin/settings'
import en from '@/i18n/locales/en/admin/settings'
import common from '@/i18n/locales/zh/common'
import payment from '@/i18n/locales/zh/payment'

const api = vi.hoisted(() => ({ get: vi.fn(), put: vi.fn() }))
vi.mock('@/api/client', () => ({ apiClient: api }))

const path = '/admin/payment/usdt-managed'
const labels = settings.payment.managedUsdt
const address = `0x${'1'.repeat(40)}`
const status: ManagedUsdtStatus = {
  available: true, configured: true, enabled: true, ready: true, reason: '', revision: 'opaque-v1',
  gateway_origin: 'https://pay.example.com', callback_origin: 'https://site.example.com', return_origins: [],
  network: 'erc20', address, provider_id: 7,
}
const global = {
  plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh: { admin: { settings }, common, payment } } })],
  stubs: { teleport: true, transition: true, Icon: true },
}
const saveButton = '[data-testid="managed-usdt-save"]'
const confirmButton = '[role="dialog"] .btn-primary'

async function mountPanel(data: Partial<ManagedUsdtStatus> = {}) {
  api.get.mockResolvedValue({ data: { ...status, ...data, token: 'never-render-or-forward' } })
  const wrapper = mount(ManagedUsdtSettings, { props: { paymentEnabled: false }, global })
  await flushPromises()
  return wrapper
}

beforeEach(() => {
  api.get.mockReset()
  api.put.mockReset().mockResolvedValue({ data: { ...status, revision: 'opaque-v2' } })
})

describe('managed USDT settings', () => {
  it('has matching translated labels and separates readiness from actual payment', async () => {
    expect(Object.keys(en.payment.managedUsdt).sort()).toEqual(Object.keys(labels).sort())
    const wrapper = await mountPanel()
    expect(api.get).toHaveBeenCalledWith(path)
    expect(wrapper.text()).toContain(labels.ready)
    expect(wrapper.text()).toContain(labels.globalHint)
    expect(wrapper.find('input[type="password"]').exists()).toBe(false)
    expect(wrapper.html()).not.toContain('never-render-or-forward')
  })

  it('requires review of public settings and sends only the confirmed snapshot', async () => {
    const wrapper = await mountPanel({ configured: false, enabled: false, ready: false, address: '' })
    expect(wrapper.get(saveButton).attributes('disabled')).toBeDefined()
    await wrapper.get('[role=switch]').trigger('click')
    await wrapper.get('#managed-usdt-gateway').setValue('https://PAY.example.com/')
    await wrapper.get('#managed-usdt-returns').setValue('https://site.example.com/\nhttps://app.example.com:8443\nhttps://app.example.com:8443/')
    await wrapper.get('#managed-usdt-address').setValue(address)
    await wrapper.get(saveButton).trigger('click')
    const dialog = wrapper.get('[role=dialog]')
    for (const value of [address, 'ERC20', status.callback_origin, status.gateway_origin, 'https://app.example.com:8443']) {
      expect(dialog.text()).toContain(value)
    }
    expect(dialog.findAll('input')).toHaveLength(1)
    expect(wrapper.get(confirmButton).attributes('disabled')).toBeDefined()
    expect(api.put).not.toHaveBeenCalled()
    await dialog.get('input').setValue(true)
    await wrapper.get(confirmButton).trigger('click')
    await flushPromises()
    expect(api.put).toHaveBeenCalledWith(path, {
      revision: status.revision, enabled: true, network: 'erc20', address, usdt_only_confirmed: true,
      gateway_origin: status.gateway_origin, callback_origin: status.callback_origin, return_origins: ['https://app.example.com:8443'],
    })
    expect(wrapper.emitted('saved')).toHaveLength(1)
    await wrapper.get('[role=switch]').trigger('click')
    await wrapper.get(saveButton).trigger('click')
    expect(api.put).toHaveBeenLastCalledWith(path, { revision: 'opaque-v2', enabled: false })
  })

  it.each(['address', 'network'])('requires separate confirmation for a changed %s and invalidates it on any edit', async field => {
    const wrapper = await mountPanel()
    const newAddress = field === 'address' ? `0x${'2'.repeat(40)}` : address
    const network = field === 'network' ? 'bep20' : 'erc20'
    await wrapper.get('#managed-usdt-network').setValue(network)
    await wrapper.get('#managed-usdt-address').setValue(newAddress)
    await wrapper.get(saveButton).trigger('click')
    const dialog = wrapper.get('[role=dialog]')
    expect(dialog.findAll('code').map(node => node.text())).toEqual([address, newAddress])
    expect(dialog.text()).toContain('ERC20')
    expect(dialog.text()).toContain(network.toUpperCase())
    await dialog.findAll('input')[0].setValue(true)
    expect(wrapper.get(confirmButton).attributes('disabled')).toBeDefined()
    await dialog.findAll('input')[1].setValue(true)
    await wrapper.get('#managed-usdt-callback').setValue('https://new.example.com')
    expect(wrapper.find('[role=dialog]').exists()).toBe(false)
    await wrapper.get(saveButton).trigger('click')
    const checks = wrapper.findAll<HTMLInputElement>('[role=dialog] input')
    expect(checks.map(check => check.element.checked)).toEqual([false, false])
    expect(api.put).not.toHaveBeenCalled()
    for (const check of checks) await check.setValue(true)
    await wrapper.get(confirmButton).trigger('click')
    expect(api.put).toHaveBeenCalledWith(path, {
      revision: status.revision, enabled: true, network, address: newAddress, usdt_only_confirmed: true,
      address_change_confirmed: true, gateway_origin: status.gateway_origin, callback_origin: 'https://new.example.com', return_origins: [],
    })
  })

  it('allows disabling with no other fields even when the gateway is offline', async () => {
    const wrapper = await mountPanel({ available: false, ready: false, reason: '网关失联', gateway_origin: '', address: '' })
    expect(wrapper.text()).toContain('网关失联')
    expect(wrapper.text()).toContain(labels.notReady)
    expect(wrapper.get(saveButton).attributes('disabled')).toBeDefined()
    await wrapper.get('[role=switch]').trigger('click')
    await wrapper.get(saveButton).trigger('click')
    expect(api.put).toHaveBeenCalledWith(path, { revision: status.revision, enabled: false })
  })

  it('allows at most 32 additional return sites', async () => {
    const wrapper = await mountPanel()
    const origins = Array.from({ length: 33 }, (_, i) => `https://app${i}.example.com`)
    await wrapper.get('#managed-usdt-returns').setValue(origins.join('\n'))
    await wrapper.get(saveButton).trigger('click')
    expect(wrapper.get('[role=alert]').text()).toBe(labels.tooManyReturns)
    await wrapper.get('#managed-usdt-returns').setValue(origins.slice(0, 32).join('\n'))
    await wrapper.get(saveButton).trigger('click')
    expect(wrapper.get('[role=dialog]').text()).toContain(origins[31])
    wrapper.unmount()
  })

  it('does not enable an unavailable gateway and can retry a failed load', async () => {
    api.get.mockRejectedValueOnce(new Error('do-not-display'))
    const wrapper = await mountPanel({ available: false, enabled: false, ready: false })
    expect(wrapper.get('[role=alert]').text()).toBe(labels.loadError)
    await wrapper.get('button').trigger('click')
    await flushPromises()
    expect(wrapper.get('[role=switch]').attributes('disabled')).toBeDefined()
    expect(wrapper.find(saveButton).exists()).toBe(false)
    expect(wrapper.text()).toContain(labels.unavailable)
  })

  it.each([
    ['gateway', status.callback_origin], ['gateway', 'http://pay.example.com'], ['callback', 'https://127.0.0.1'],
    ['returns', 'https://*.example.com'], ['returns', 'https://app.example.com/redirect'],
    ['returns', 'https://user:password@app.example.com'], ['returns', 'https://app.example.com?x=1'],
    ['address', `0x${'0'.repeat(40)}`], ['address', 'not-a-wallet'],
  ])('rejects invalid %s input %s before opening confirmation', async (field, value) => {
    const wrapper = await mountPanel()
    await wrapper.get(`#managed-usdt-${field}`).setValue(value)
    await wrapper.get(saveButton).trigger('click')
    expect(wrapper.get('[role=alert]').text()).toBe(field === 'address' ? labels.invalidAddress : labels.invalidOrigin)
    expect(wrapper.find('[role=dialog]').exists()).toBe(false)
    expect(api.put).not.toHaveBeenCalled()
  })

  it.each([
    ['USDT_MANAGED_MODE_CONFLICT', labels.disableManualFirst],
    ['USDT_MANAGED_PENDING', labels.pendingOrders], ['USDT_MANAGED_CONFLICT', labels.conflict],
    ['USDT_MANAGED_UNAVAILABLE', labels.unavailable], ['USDT_MANAGED_INVALID', labels.invalid], ['UNKNOWN', labels.saveError],
  ])('gives safe actionable feedback for %s', async (reason, message) => {
    const wrapper = await mountPanel()
    const status = ['USDT_MANAGED_MODE_CONFLICT', 'USDT_MANAGED_PENDING', 'USDT_MANAGED_CONFLICT'].includes(reason) ? 409 : 0
    api.put.mockRejectedValueOnce({ reason, status, message: 'do-not-display' })
    await wrapper.get(saveButton).trigger('click')
    expect(wrapper.get('[role=dialog]').text()).toContain(labels.mainOnly)
    await wrapper.get('[role=dialog] input').setValue(true)
    await wrapper.get(confirmButton).trigger('click')
    await flushPromises()
    expect(wrapper.get('[role=alert]').text()).toBe(message)
    expect(wrapper.emitted('saved')).toBeUndefined()
    await wrapper.get(saveButton).trigger('click')
    expect(wrapper.get(confirmButton).attributes('disabled')).toBeDefined()
    wrapper.unmount()
  })

  it('keeps managed instances out of manual cards and sort updates', async () => {
    const provider = {
      id: 8, name: 'manual', provider_key: 'bepusdt', config: {}, enabled: true, supported_types: ['usdt'],
      payment_mode: 'redirect', refund_enabled: false, allow_user_refund: false, limits: '', sort_order: 1,
    }
    const wrapper = mount(PaymentProviderList, {
      props: {
        providers: [{ ...provider, id: 7, name: 'managed', managed: true }, provider],
        enabledPaymentTypes: ['bepusdt'], allPaymentTypes: [], redirectLabel: '', loading: false, canCreate: true,
      },
      global: { ...global, stubs: { Icon: true, ProviderCard: true, VueDraggable: { name: 'VueDraggable', template: '<div><slot /></div>' } } },
    })
    expect(wrapper.text()).toContain(labels.readOnly)
    expect(wrapper.findAllComponents({ name: 'ProviderCard' })).toHaveLength(1)
    expect(wrapper.getComponent({ name: 'ProviderCard' }).props('provider')).toEqual(provider)
    wrapper.getComponent({ name: 'VueDraggable' }).vm.$emit('end')
    expect(wrapper.emitted('reorder')).toEqual([[[{ id: 8, sort_order: 0 }]]])
  })
})
