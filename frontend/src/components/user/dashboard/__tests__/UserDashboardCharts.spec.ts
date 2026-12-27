import { afterEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, mount, RouterLinkStub } from '@vue/test-utils'
import UserDashboardCharts from '../UserDashboardCharts.vue'
import type { TrendDataPoint } from '@/types'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('vue-chartjs', () => ({
  Bar: { name: 'Bar', props: ['data', 'options'], template: '<div />' }
}))
enableAutoUnmount(afterEach)
afterEach(() => { vi.useRealTimers(); document.documentElement.classList.remove('dark') })
const props = {
  loading: false, startDate: '2026-10-24', endDate: '2026-10-30', granularity: 'day', trend: [] as TrendDataPoint[]
}
const global = { stubs: { Icon: true, RouterLink: RouterLinkStub, LoadingSpinner: true } }
function point(overrides: Partial<TrendDataPoint> = {}): TrendDataPoint {
  return { date: '2026-10-30', requests: 2, input_tokens: 100, output_tokens: 15,
    cache_read_tokens: 27, cache_creation_tokens: 3, total_tokens: 145,
    cost: 7, actual_cost: 2, ...overrides }
}
const render = (trend: TrendDataPoint[] = []) => mount(UserDashboardCharts, {
  props: { ...props, trend }, global, slots: { default: '<aside>Models</aside>' }
})

describe('UserDashboardCharts', () => {
  it('switches the same chart and dates from actual spend to four reported token series without requesting a range change', async () => {
    const wrapper = render([point({ date: '2026-10-29' }), point({ actual_cost: 4, input_tokens: 5, output_tokens: 0, cache_read_tokens: 0, cache_creation_tokens: 1 })])
    const bar = wrapper.getComponent({ name: 'Bar' })
    const metricButtons = wrapper.findAll('[aria-label="dashboard.console.usageAnalysis"] button')
    expect(metricButtons[0].attributes('aria-pressed')).toBe('true')
    expect(bar.props('data').datasets[0].data).toEqual([2, 4])
    await metricButtons[1].trigger('click')
    expect(metricButtons[1].attributes('aria-pressed')).toBe('true')
    expect(wrapper.findAllComponents({ name: 'Bar' })).toHaveLength(1)
    expect(bar.props('data').labels).toEqual(['2026-10-29', '2026-10-30'])
    expect(bar.props('data').datasets.map((d: { data: number[] }) => d.data)).toEqual([[100, 5], [15, 0], [27, 0], [3, 1]])
    expect(wrapper.emitted('dateRangeChange')).toBeUndefined()
    await wrapper.setProps({ trend: [point({ date: '2026-10-01', input_tokens: 9 })], startDate: '2026-10-01' })
    expect(bar.props('data').datasets[0].data).toEqual([9])
    expect(wrapper.getComponent(RouterLinkStub).props('to')).toEqual({ path: '/usage', query: { start_date: '2026-10-01', end_date: '2026-10-30' } })
    await metricButtons[0].trigger('click')
    expect(bar.props('data').datasets).toHaveLength(1)
  })
  it('stacks reconciled model amounts by day and uses the reported total only when detail is unavailable', async () => {
    const first = point({ date: '2026-10-28', model_spend: [{ model: 'b', actual_cost: 1.25 }, { model: 'a', actual_cost: 0.75 }] })
    const second = point({ date: '2026-10-29', model_spend: [{ model: 'b', actual_cost: 2 }] })
    const fallback = point({ actual_cost: 5, model_spend: [{ model: 'a', actual_cost: 1 }] })
    const wrapper = render([first, second, fallback])
    const bar = wrapper.getComponent({ name: 'Bar' })
    const series = bar.props('data').datasets
    expect(series.map((item: { label: string; data: unknown[] }) => [item.label, item.data])).toEqual([
      ['a', [0.75, null, null]], ['b', [1.25, 2, null]], ['dashboard.actual', [null, null, 5]]
    ])
    const options = bar.props('options')
    expect(options.scales.x.stacked).toBe(true)
    expect(options.scales.y.stacked).toBe(true)
    expect(options.plugins.tooltip.filter({ raw: null })).toBe(false)
    expect(options.plugins.tooltip.filter({ raw: 0 })).toBe(true)
    const callbacks = options.plugins.tooltip.callbacks
    const modelItem = { dataIndex: 0, dataset: series[0], raw: 0.75 }
    const fallbackItem = { dataIndex: 2, dataset: series[2], raw: 5 }
    expect(callbacks.label(modelItem)).toBe('a: ✪ 0.75')
    expect(callbacks.footer([modelItem])).toBe('dashboard.console.dailySpendTotal')
    expect(callbacks.label(fallbackItem)).toBe('dashboard.console.modelSpendUnavailable')
    expect(callbacks.footer([fallbackItem])).toBe('dashboard.console.dailySpendTotal')
    await wrapper.setProps({ trend: [second] })
    expect(bar.props('data').datasets[0].backgroundColor).toBe(series[1].backgroundColor)
  })
  it('distinguishes empty range, first use, failure and loading, leaving the model slot independent', async () => {
    const wrapper = render()
    expect(wrapper.findAll('[role="status"]')).toHaveLength(1)
    expect(wrapper.text()).toContain('dashboard.console.rangeEmptyTitle')
    expect(wrapper.get('.dashboard-range-summary').text()).toContain('—')
    expect(wrapper.findAll('[data-category]')).toHaveLength(4)
    expect(wrapper.get('[data-category="input"]').text()).toContain('0%')
    await wrapper.setProps({ firstUse: true })
    expect(wrapper.text()).toContain('dashboard.console.firstUseTitle')
    expect(wrapper.findAllComponents(RouterLinkStub).map(link => link.props('to'))).toContain('/tutorial/getting-started')
    await wrapper.setProps({ error: true })
    expect(wrapper.text()).not.toContain('dashboard.console.firstUseTitle')
    await wrapper.get('[role="alert"] button').trigger('click')
    expect(wrapper.emitted('retry')).toHaveLength(1)
    expect(wrapper.get('aside').text()).toBe('Models')
    await wrapper.setProps({ loading: true })
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(wrapper.findComponent({ name: 'Bar' }).exists()).toBe(false)
  })
  it('keeps the plotted snapshot, visible dates and usage link together until retry succeeds', async () => {
    const wrapper = render([point({ date: '2026-10-27', actual_cost: 3 })])
    const next = { startDate: '2026-11-01', endDate: '2026-11-30' }
    await wrapper.setProps({
      ...next, snapshotLoaded: true, loading: true,
      displayStartDate: props.startDate, displayEndDate: props.endDate
    })
    const expectPreviousSnapshot = () => {
      const status = wrapper.get('[role="status"]').text()
      expect(status).toContain(props.startDate)
      expect(status).toContain(props.endDate)
      expect(wrapper.getComponent({ name: 'Bar' }).props('data').datasets[0].data).toEqual([3])
      expect(wrapper.getComponent(RouterLinkStub).props('to')).toEqual({
        path: '/usage', query: { start_date: props.startDate, end_date: props.endDate }
      })
    }
    expectPreviousSnapshot()
    await wrapper.setProps({ loading: false, error: true })
    expectPreviousSnapshot()
    expect(wrapper.get('[role="status"]').text()).toContain('dashboard.console.refreshFailed')
    await wrapper.get('[role="status"] button').trigger('click')
    expect(wrapper.emitted('retry')).toHaveLength(1)
    expect(wrapper.emitted('dateRangeChange')).toBeUndefined()
    await wrapper.setProps({
      error: false, displayStartDate: next.startDate, displayEndDate: next.endDate,
      trend: [point({ date: '2026-11-12', actual_cost: 8 })]
    })
    expect(wrapper.getComponent({ name: 'Bar' }).props('data').datasets[0].data).toEqual([8])
    expect(wrapper.getComponent(RouterLinkStub).props('to')).toEqual({
      path: '/usage', query: { start_date: next.startDate, end_date: next.endDate }
    })
    expect(wrapper.text()).not.toContain('dashboard.console.refreshFailed')
  })
  it('emits the same inclusive 30-day range from the empty action and preset', async () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date(2026, 9, 30, 23, 30))
    const wrapper = render()
    await wrapper.get('[role="status"] button').trigger('click')
    await wrapper.findAll('[aria-label="dashboard.timeRange"] button')[1].trigger('click')
    const range = { startDate: '2026-10-01', endDate: '2026-10-30', preset: '30d' }
    expect(wrapper.emitted('dateRangeChange')).toEqual([[range], [range]])
    expect(wrapper.emitted('update:startDate')?.[0]).toEqual([range.startDate])
    expect(wrapper.emitted('update:endDate')?.[0]).toEqual([range.endDate])
    expect(wrapper.emitted('update:granularity')?.[0]).toEqual(['day'])
  })
  it('keeps zero-cost requests distinct from empty dates and from standard charges', () => {
    const wrapper = render([point({ actual_cost: 0 })])
    expect(wrapper.text()).toContain('dashboard.console.zeroCost')
    expect(wrapper.getComponent({ name: 'Bar' }).props('data').datasets[0].data).toEqual([0])
    expect(wrapper.text()).toContain('✪ 0.00')
    expect(wrapper.text()).toContain('✪ 7.00')
    expect(wrapper.find('[role="status"]').exists()).toBe(false)
  })
  it('calculates cache reuse over the whole range and distinguishes zero from unavailable', async () => {
    const wrapper = render([point({ input_tokens: 10, cache_read_tokens: 90 }), point({ input_tokens: 890, cache_read_tokens: 10 })])
    const summary = wrapper.get('[title="dashboard.console.cacheRateFormula"]')
    expect(summary.text()).toContain('10.0%')
    await wrapper.setProps({ trend: [point({ cache_read_tokens: 0 })] })
    expect(summary.text()).toContain('0.0%')
    await wrapper.setProps({ trend: [point({ input_tokens: 0, cache_read_tokens: 0 })] })
    expect(summary.text()).toContain('—')
  })
  it('shows reported category spend including other, without estimating missing or inconsistent charges', async () => {
    const breakdown = { input: 0.5, output: 0.75, cache_read: 0.25, cache_creation: 0, other: 0.5 }
    const wrapper = render([point({ actual_cost_breakdown: breakdown })])
    expect(wrapper.get('[data-category="input"]').text()).toContain('25%')
    expect(wrapper.get('[data-category="output"]').text()).toContain('37.5%')
    expect(wrapper.get('[data-category="other"]').text()).toContain('✪ 0.50')
    for (const invalid of [undefined, { ...breakdown, input: 9 }]) {
      await wrapper.setProps({ trend: [point({ actual_cost_breakdown: invalid })] })
      expect(wrapper.get('[data-category="input"]').text()).toContain('100 Token')
      expect(wrapper.get('[data-category="input"]').text()).toContain('dashboard.console.spendUnavailable')
      expect(wrapper.find('[data-category="other"]').exists()).toBe(false)
    }
  })
  it('updates the palette when the theme changes', async () => {
    const bar = render([point()]).getComponent({ name: 'Bar' })
    const before = bar.props('data').datasets[0].backgroundColor
    document.documentElement.classList.add('dark')
    await vi.waitFor(() => expect(bar.props('data').datasets[0].backgroundColor).not.toBe(before))
  })
})
