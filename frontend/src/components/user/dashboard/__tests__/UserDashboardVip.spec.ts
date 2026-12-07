import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { describe, expect, it, vi } from 'vitest'
import UserDashboardVip from '../UserDashboardVip.vue'
import type { VipStatus } from '@/types/membership'

const getStatus = vi.hoisted(() => vi.fn())
vi.mock('@/api/membership', () => ({ membershipAPI: { getStatus } }))

const status: VipStatus = {
  enabled: true, effective_level: 4, usage_level: 2, recharge_level: 4, admin_level: null,
  recharge_expires_at: '2026-12-10T00:00:00Z', admin_expires_at: null, admin_permanent: false, timezone: 'Asia/Shanghai',
  window_start: '2026-11-28T00:00:00+08:00', window_end: '2026-12-05T00:00:00+08:00',
  usage_points_7d: 150, next_usage_level: 3, next_usage_threshold: 250, remaining_usage_points: 100,
  effective_concurrency: 101, effective_rpm: 84, rate_policy_enabled: false,
  tiers: [{ level: 2, usage_threshold: 100, recharge_threshold: 200, concurrency: 100, rpm: 240, discount_factor: .95 },
    { level: 4, usage_threshold: 500, recharge_threshold: 1000, concurrency: 400, rpm: 960, discount_factor: .85 }],
  groups: [{ group_id: 11, name: 'Chat', base_multiplier: 1, effective_multiplier: 1, tier_multipliers: [{ level: 2, effective_multiplier: 0.97 }, { level: 4, effective_multiplier: 1 }], discount_eligible: false, exclusion_reason: 'rate_policy_disabled' },
    { group_id: 12, name: 'Video', base_multiplier: 0, effective_multiplier: 0, discount_eligible: false, exclusion_reason: 'video' }]
}
const render = (locale = 'en') => mount(UserDashboardVip, { global: { stubs: { teleport: true }, plugins: [createI18n({ legacy: false, locale, messages: { en: { common: { loading: 'Loading' }, dashboard: { console: { retry: 'Retry' } } } } })] } })

describe('UserDashboardVip', () => {
  it('uses usage tier for its single progress bar, highlights the effective tier and filters actual groups', async () => {
    getStatus.mockReset().mockResolvedValue(status)
    const wrapper = render()
    await flushPromises()
    expect(wrapper.findAll('progress')).toHaveLength(1)
    expect(wrapper.get('progress').attributes('value')).toBe('60')
    expect(wrapper.get('#dashboard-vip-progress').text()).toContain('VIP 2')
    expect(wrapper.find('table').exists()).toBe(false)
    const [discounts, benefits] = wrapper.findAll('button[aria-haspopup=dialog]')
    expect(discounts.text()).toBe('View group discounts')
    expect(benefits.text()).toBe('View VIP benefits')
    await discounts.trigger('click')
    expect(wrapper.findAll('[role=dialog]')).toHaveLength(1)
    expect(wrapper.get('[role=tab][aria-selected=true]').text()).toBe('Group discounts')
    expect(wrapper.get('th.bg-primary-50').text()).toContain('VIP 4')
    expect(wrapper.get('tbody tr').text()).toContain('0.97×')
    expect(wrapper.findAll('tbody tr')[1].text()).toContain('—')
    await wrapper.get('[role=tab][aria-selected=true]').trigger('keydown', { key: 'ArrowRight' })
    expect(wrapper.get('[role=tab][aria-selected=true]').text()).toBe('VIP benefits')
    expect(wrapper.get('th.bg-primary-50').text()).toContain('VIP 4')
    expect(wrapper.get('[role=tabpanel]').text()).toContain('Benefits and thresholds')
    await wrapper.get('button[aria-label="Close modal"]').trigger('click')
    await benefits.trigger('click')
    expect(wrapper.findAll('[role=dialog]')).toHaveLength(1)
    expect(wrapper.get('[role=tab][aria-selected=true]').text()).toBe('VIP benefits')
    await wrapper.get('#vip-discounts-tab').trigger('click')
    expect(wrapper.text()).toContain('101')
    expect(wrapper.text()).toContain('84')
    expect(wrapper.text()).toContain('Earns points · discounts are off')
    await wrapper.get('input[type=search]').setValue('#12')
    expect(wrapper.text()).not.toContain('Chat')
    expect(wrapper.text()).toContain('Video · no points or discount')
    expect(wrapper.text()).toContain('0×')
    wrapper.unmount()
  })

  it('explains that a final customer price still participates in scoring', async () => {
    getStatus.mockReset().mockResolvedValue({ ...status, groups: [{ ...status.groups[0], exclusion_reason: 'group_override_final_price' }] })
    const wrapper = render('zh')
    await flushPromises()
    await wrapper.get('button[aria-haspopup=dialog]').trigger('click')
    expect(wrapper.text()).toContain('参与计分 · 专属价不叠加 VIP 折扣')
    wrapper.unmount()
  })

  it('uses the approved Chinese labels for the entries and discount tab', async () => {
    getStatus.mockReset().mockResolvedValue(status)
    const wrapper = render('zh')
    await flushPromises()
    const [discounts, benefits] = wrapper.findAll('button[aria-haspopup=dialog]')
    expect(discounts.text()).toBe('查看分组折扣')
    expect(benefits.text()).toBe('查看 VIP 权益')
    expect(wrapper.get('header').text()).toContain('VIP 4 · 有效至')
    expect(wrapper.text()).not.toContain('充值直升')
    expect(wrapper.text().match(/有效至/g)).toHaveLength(1)
    await discounts.trigger('click')
    expect(wrapper.get('[role=tab][aria-selected=true]').text()).toBe('分组折扣')
    wrapper.unmount()
  })

  it.each([{ usage_level: 4 }, { admin_level: 4 }])('does not show recharge expiry when another source preserves the tier (%j)', async (source) => {
    getStatus.mockReset().mockResolvedValue({ ...status, ...source })
    const wrapper = render()
    await flushPromises()
    expect(wrapper.get('header').text()).toContain('VIP 4 · Current tier')
    expect(wrapper.text()).not.toContain('Valid until')
    expect(wrapper.text()).not.toContain('Recharge boost')
    wrapper.unmount()
  })

  it('retries loading and shows no progress for a disabled membership plan', async () => {
    getStatus.mockReset().mockRejectedValueOnce(new Error('Service down')).mockResolvedValue({ ...status, enabled: false })
    const wrapper = render()
    await flushPromises()
    expect(wrapper.get('[role=alert]').text()).toContain('Could not load')
    await wrapper.get('button').trigger('click')
    await flushPromises()
    expect(wrapper.find('progress').exists()).toBe(false)
    expect(wrapper.text()).toContain('Membership is off')
    wrapper.unmount()
  })

  it('does not fabricate a next tier when usage is maxed out', async () => {
    getStatus.mockReset().mockResolvedValue({ ...status, usage_level: 5, next_usage_level: null, next_usage_threshold: null, remaining_usage_points: null })
    const wrapper = render()
    await flushPromises()
    expect(wrapper.get('progress').attributes('value')).toBe('100')
    expect(wrapper.text()).toContain('Highest usage tier reached')
    expect(wrapper.text()).not.toContain('more points for')
    wrapper.unmount()
  })
})
