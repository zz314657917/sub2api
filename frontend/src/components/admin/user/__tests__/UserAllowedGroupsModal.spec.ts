import { flushPromises, mount } from '@vue/test-utils'
import type { AdminUser } from '@/types'
import UserAllowedGroupsModal from '../UserAllowedGroupsModal.vue'

const { getById, update, list } = vi.hoisted(() => ({ getById: vi.fn(), update: vi.fn(), list: vi.fn() }))
vi.mock('@/api/admin', () => ({ adminAPI: { users: { getById, update }, groups: { list } } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showSuccess: vi.fn() }) }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

const user = { id: 42, email: 'vip@example.com' } as AdminUser
const detail = { ...user, group_rates: { 2: 0.5 }, allowed_groups: [9] }
const open = () => mount(UserAllowedGroupsModal, {
  props: { show: true, user }, global: { stubs: {
    BaseDialog: { template: '<div><slot /><slot name="footer" /></div>' }, PlatformIcon: true
  } }
})
const checkbox = 'input[aria-describedby="final-price-hint"]'

beforeEach(() => {
  vi.resetAllMocks()
  list.mockResolvedValue({ items: [{ id: 2, name: 'Public', is_exclusive: false, rate_multiplier: 1, subscription_type: 'standard', status: 'active' }] })
  getById.mockResolvedValue(detail)
})

it('saves only the changed flag, reads the detail on reopen and sends explicit false to disable', async () => {
  const wrapper = open()
  await flushPromises()
  expect(wrapper.get<HTMLInputElement>(checkbox).element.checked).toBe(false)
  await wrapper.get(checkbox).setValue(true)
  await wrapper.get('.btn-primary').trigger('click')
  await flushPromises()
  expect(update).toHaveBeenCalledWith(42, { vip_group_override_final_price: true })
  getById.mockResolvedValue({ ...detail, vip_group_override_final_price: true })
  await wrapper.setProps({ show: false })
  await wrapper.setProps({ show: true })
  await flushPromises()
  expect(getById).toHaveBeenCalledTimes(2)
  expect(wrapper.get<HTMLInputElement>(checkbox).element.checked).toBe(true)
  await wrapper.get(checkbox).setValue(false)
  await wrapper.get('.btn-primary').trigger('click')
  await flushPromises()
  expect(update).toHaveBeenLastCalledWith(42, { vip_group_override_final_price: false })
})

it('discards a cancelled draft; changing only a rate omits the flag', async () => {
  const wrapper = open()
  await flushPromises()
  await wrapper.get(checkbox).setValue(true)
  await wrapper.get('.btn-secondary').trigger('click')
  expect(wrapper.emitted('close')).toHaveLength(1)
  expect(update).not.toHaveBeenCalled()
  await wrapper.setProps({ show: false })
  await wrapper.setProps({ show: true })
  await flushPromises()
  expect(wrapper.get<HTMLInputElement>(checkbox).element.checked).toBe(false)
  await wrapper.get('input[type="number"]').setValue('')
  await wrapper.get('.btn-primary').trigger('click')
  await flushPromises()
  expect(update).toHaveBeenCalledWith(42, { group_rates: { 2: null } })
})
