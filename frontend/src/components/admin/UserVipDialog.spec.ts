import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import UserVipDialog from './UserVipDialog.vue'
import type { VipGrant } from '@/types/membership'

const mocks = vi.hoisted(() => ({ getUserStatus: vi.fn(), grant: vi.fn(), revoke: vi.fn(), showSuccess: vi.fn() }))
vi.mock('@/api/membership', () => ({ membershipAPI: mocks }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showSuccess: mocks.showSuccess }) }))
const tier = { level: 2, usage_threshold: 100, recharge_threshold: 200, concurrency: 100, rpm: 240, discount_factor: .95 }
const serverStatus = (active_grants: VipGrant[] = []) => ({ enabled: true, effective_level: 2, tiers: [tier], active_grants })

async function render() {
  const wrapper = mount(UserVipDialog, { props: { userId: 17, userLabel: 'test@example.invalid' }, global: {
    stubs: { teleport: true },
    plugins: [createI18n({ legacy: false, locale: 'en', messages: { en: { common: { loading: 'Loading', cancel: 'Cancel' } } } })]
  } })
  await flushPromises()
  return wrapper
}

beforeEach(() => {
  vi.resetAllMocks()
  mocks.getUserStatus.mockResolvedValue(serverStatus())
  mocks.grant.mockResolvedValue({ grant_id: 42 })
  mocks.revoke.mockResolvedValue(undefined)
})

describe('UserVipDialog', () => {
  it('defaults to a specified date and keeps the existing dated request shape', async () => {
    const wrapper = await render()
    expect((wrapper.findAll('select')[1].element as HTMLSelectElement).value).toBe('dated')
    const date = wrapper.get('input[type=datetime-local]')
    expect(date.attributes('required')).toBeDefined()
    await date.setValue('2099-01-02T12:30')
    await wrapper.get('input[maxlength]').setValue('date test')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(mocks.grant).toHaveBeenCalledWith(17, {
      level: 2, reason: 'date test', expires_at: new Date('2099-01-02T12:30').toISOString(), request_id: expect.any(String)
    })
    wrapper.unmount()
  })

  it('explicitly grants and revokes long-term VIP only on the selected account', async () => {
    const wrapper = await render()
    await wrapper.findAll('select')[1].setValue('permanent')
    expect(wrapper.find('input[type=datetime-local]').exists()).toBe(false)
    await wrapper.get('input[maxlength]').setValue('long-term test')
    mocks.getUserStatus.mockResolvedValue(serverStatus([{ grant_id: 42, level: 2, permanent: true, expires_at: null, reason: 'long-term test' }]))
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(mocks.grant).toHaveBeenCalledWith(17, { level: 2, reason: 'long-term test', permanent: true, expires_at: null, request_id: expect.any(String) })
    expect(wrapper.get('section').text()).toMatch(/VIP 2\s+· Valid until revoked/)
    expect(wrapper.get('section').text()).not.toContain('1970')
    expect(wrapper.find('input[type=datetime-local]').exists()).toBe(true)
    await wrapper.get('section button').trigger('click')
    await wrapper.get('section input').setValue('revoke test')
    mocks.getUserStatus.mockResolvedValue(serverStatus())
    await wrapper.get('section form').trigger('submit')
    await flushPromises()
    expect(mocks.revoke).toHaveBeenCalledWith(17, 42, { reason: 'revoke test', request_id: expect.any(String) })
    expect(wrapper.get('section').text()).toContain('No active grants')
    wrapper.unmount()
  })
})
