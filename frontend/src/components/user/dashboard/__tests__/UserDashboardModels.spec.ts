import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import UserDashboardModels from '../UserDashboardModels.vue'
import type { ModelStat } from '@/types'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ locale: { value: 'en' }, t: (key: string) => key }) }))
vi.mock('@/i18n', () => ({
  i18n: { global: { locale: { value: 'en' }, t: (key: string) => key } }
}))
const model = (name: string, requests: number, actualCost: number): ModelStat => ({
  model: name, requests, actual_cost: actualCost, cost: 50, total_tokens: 100, input_tokens: 50,
  output_tokens: 50, cache_creation_tokens: 0, cache_read_tokens: 0, account_cost: 99
})
const render = (models: ModelStat[]) => mount(UserDashboardModels, {
  props: { models, loading: false, error: false }, global: { stubs: { LoadingSpinner: true } }
})
describe('model spending ranking', () => {
  it('orders all models by tokens and reports their share and actual amounts', () => {
    const wrapper = render([model('first', 2, 3), { ...model('cheap', 500, 1), total_tokens: 300 }, model('expensive', 1, 10), model('free', 7, 0)])
    const rows = wrapper.findAll('tbody tr')
    expect(rows.map(row => row.get('th').attributes('title'))).toEqual(['cheap', 'expensive', 'first', 'free'])
    expect(rows[0].get('.share').text()).toBe('50%')
    expect(rows.map(row => row.get('td:last-child').text())).toEqual(['✪ 1.00', '✪ 10.00', '✪ 3.00', '✪ 0.00'])
    wrapper.unmount()
  })
  it('retains models with zero actual cost', () => {
    const wrapper = render([model('free', 2, 0)])
    expect(wrapper.get('tbody td:last-child').text()).toBe('✪ 0.00')
    wrapper.unmount()
  })
  it('keeps the snapshot rows and dates during refresh and failure, then hides an empty success', async () => {
    const wrapper = render([model('previous', 4, 3)])
    await wrapper.setProps({
      snapshotLoaded: true, loading: true, startDate: '2026-10-24', endDate: '2026-10-30'
    })
    const expectSnapshot = () => {
      expect(wrapper.get('header').text()).toContain('2026-10-24')
      expect(wrapper.get('header').text()).toContain('2026-10-30')
      expect(wrapper.get('tbody th').attributes('title')).toBe('previous')
      expect(wrapper.get('tbody td:last-child').text()).toBe('✪ 3.00')
    }
    expectSnapshot()
    await wrapper.setProps({ loading: false, error: true })
    expectSnapshot()
    expect(wrapper.get('[role="status"]').text()).toContain('dashboard.console.refreshFailed')
    await wrapper.get('[role="status"] button').trigger('click')
    expect(wrapper.emitted('retry')).toHaveLength(1)
    await wrapper.setProps({ error: false, models: [], snapshotLoaded: true })
    expect(wrapper.find('section').exists()).toBe(false)
    wrapper.unmount()
  })
  it('takes no space on empty success but retains independent loading and retry states', async () => {
    const wrapper = render([])
    expect(wrapper.find('section').exists()).toBe(false)
    await wrapper.setProps({ error: true })
    await wrapper.get('[role="alert"] button').trigger('click')
    expect(wrapper.emitted('retry')).toHaveLength(1)
    await wrapper.setProps({ error: false, loading: true })
    expect(wrapper.find('[role="status"]').exists()).toBe(true)
    await wrapper.setProps({ loading: false })
    expect(wrapper.find('section').exists()).toBe(false)
    wrapper.unmount()
  })
})
