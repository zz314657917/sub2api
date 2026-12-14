import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import Form from '../SeedancePricingForm.vue'
import VideoView from '@/views/admin/GlobalAIOPCVideoView.vue'

const api = vi.hoisted(() => ({ seedancePolicy: vi.fn(), updateSeedancePolicy: vi.fn() }))
vi.mock('@/api/admin/globalaiopcVideo', () => ({ videoAdmin: api }))
vi.mock('@/api/admin/accounts', () => {
  const list = async () => ({ items: [], pages: 0 })
  return { list, default: { list } }
})
const initial = { default_multiplier: '1.15', official_multiplier: '', special_multiplier: '2' }
beforeEach(() => { vi.resetAllMocks(); api.seedancePolicy.mockResolvedValue(initial) })

describe('V2 Seedance pricing controls', () => {
  it('opens from the V2 page without selecting an account', async () => {
    const w = mount(VideoView, { global: { stubs: { RouterLink: true, AppLayout: { template: '<div><slot /></div>' } } } })
    await flushPromises()
    expect(api.seedancePolicy).not.toHaveBeenCalled()
    await w.findAll('button').find(b => b.text() === 'Seedance 定价倍率')!.trigger('click')
    await flushPromises()
    expect(w.get('[aria-label="官方折扣版结算倍率"]').attributes('placeholder')).toBe('1.15')
    expect(w.text()).toContain('当前生效：2 倍')
  })
  it('sends only the changed override, including an explicit clear', async () => {
    const w = mount(Form); await flushPromises()
    const fields = w.findAll('input')
    await fields[0].setValue('1.23456789')
    api.updateSeedancePolicy.mockResolvedValueOnce({ ...initial, official_multiplier: '1.23456789' })
    await w.get('form').trigger('submit'); await flushPromises()
    expect(api.updateSeedancePolicy).toHaveBeenLastCalledWith({ official_multiplier: '1.23456789' })
    await fields[1].setValue('')
    api.updateSeedancePolicy.mockResolvedValueOnce({ ...initial, official_multiplier: '1.23456789', special_multiplier: '' })
    await w.get('form').trigger('submit'); await flushPromises()
    expect(api.updateSeedancePolicy).toHaveBeenLastCalledWith({ special_multiplier: '' })
    expect(w.text()).toContain('当前生效：1.15 倍')
  })
  it('rejects invalid decimal input without writing either field', async () => {
    const w = mount(Form); await flushPromises()
    for (const bad of ['0', '-2', '2e8', '1000000000000', '0.000000001']) {
      await w.get('input').setValue(bad); await w.get('form').trigger('submit')
      expect(w.get('[role="alert"]').text()).toContain('须为正数')
    }
    expect(api.updateSeedancePolicy).not.toHaveBeenCalled()
  })
  it('does not present defaults as saved values after a read failure', async () => {
    api.seedancePolicy.mockRejectedValueOnce(new Error('offline'))
    const w = mount(Form); await flushPromises()
    expect(w.find('form').exists()).toBe(false)
    await w.get('button').trigger('click'); await flushPromises()
    expect(w.find('form').exists()).toBe(true)
  })
})
