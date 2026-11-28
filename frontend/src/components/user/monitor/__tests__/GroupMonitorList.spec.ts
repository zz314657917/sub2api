import { describe, expect, it, vi } from 'vitest'
import { shallowMount } from '@vue/test-utils'
import GroupMonitorList from '../GroupMonitorList.vue'
import GroupBadge from '@/components/common/GroupBadge.vue'
import type { UserGroupMonitorView } from '@/api/channelMonitor'

vi.mock('vue-i18n', async () => ({ ...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'), useI18n: () => ({ t: (key: string, params?: Record<string, unknown>) => `${key}${params ? JSON.stringify(params) : ''}` }) }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ cachedPublicSettings: {} }) }))
const group = (id: number, overrides: Partial<UserGroupMonitorView> = {}): UserGroupMonitorView => ({
  group_id: id, name: 'Same real name', platform: 'openai', subscription_type: 'standard',
  rate_multiplier: 1.2, user_rate_multiplier: 0, peak_rate_enabled: true, peak_start: '10:00', peak_end: '12:00', peak_rate_multiplier: 2,
  status: 'partial', monitors: [{ monitor_id: 3, name: 'Channel', traffic_channel_id: 4 }],
  timeline: [
    { checked_at: '2026-11-25T10:01:00Z', status: 'operational' },
    { checked_at: '2026-11-25T10:01:00Z', status: 'degraded' },
    { checked_at: '2026-11-25T10:04:00Z', status: 'error' },
  ],
  cache_read_pct_24h: 0,
  probe_metrics: { '7d': { avg_first_token_ms: 0 }, '15d': { avg_first_token_ms: 1230 }, '30d': { avg_first_token_ms: null } },
  traffic_metrics: { '7d': { avg_first_token_ms: 9990, cache_read_pct: 92 } }, ...overrides,
})
function mountList() {
  return shallowMount(GroupMonitorList, { props: { items: [group(101), group(202, { status: 'unmonitored', timeline: [], monitors: [] })], window: '7d', loading: false } })
}
describe('GroupMonitorList', () => {
  it('preserves real IDs, zero rates, peak fields, no samples and cache zero', () => {
    const wrapper = mountList()
    expect(wrapper.findAll('[data-group-id]')).toHaveLength(2)
    expect(wrapper.getComponent(GroupBadge).props()).toMatchObject({ name: 'Same real name', userRateMultiplier: 0, peakRateMultiplier: 2, alwaysShowRate: true })
    expect(wrapper.text()).toContain('0%')
    expect(wrapper.text()).toContain('—')
    expect(wrapper.text()).not.toContain('channelStatus.groups.status.')
    expect(wrapper.find('[data-group-id="202"] [title="channelStatus.groups.status.unmonitored"]').exists()).toBe(true)
    expect(wrapper.findAll('.bg-amber-400')).toHaveLength(1)
    const cells = wrapper.findAll('.h-5')
    expect(cells.map(cell => cell.attributes('title'))).toEqual([
      `${new Date('2026-11-25T10:01:00Z').toLocaleString()}: channelStatus.groups.probeStatus.operational`,
      `${new Date('2026-11-25T10:01:00Z').toLocaleString()}: channelStatus.groups.probeStatus.degraded`,
      `${new Date('2026-11-25T10:04:00Z').toLocaleString()}: channelStatus.groups.probeStatus.error`,
    ])
    expect(wrapper.findAll('.bg-emerald-500')).toHaveLength(1)
  })
  it('uses only probe TTFT and fixed 24h cache, including zeros and missing new fields', async () => {
    const wrapper = mountList()
    const firstToken = () => wrapper.get('[data-group-id="101"] [title^="channelStatus.groups.firstTokenHint"]')
    const cache = () => wrapper.get('[data-group-id="101"] [title^="channelStatus.groups.cacheHint"]')
    expect(firstToken().text()).toContain('0.00')
    const cacheTitle = cache().attributes('title')
    expect(cache().text()).toBe('0%')
    await wrapper.setProps({ window: '15d' })
    expect(firstToken().text()).toContain('1.23')
    expect(cache().attributes('title')).toBe(cacheTitle)
    await wrapper.setProps({ window: '30d' })
    expect(firstToken().text()).toBe('—')
    await wrapper.setProps({ window: '7d', items: [group(101, {
      probe_metrics: undefined, cache_read_pct_24h: undefined,
      timeline: [{ start_at: '2026-11-25T10:00:00Z', end_at: '2026-11-25T10:05:00Z', status: 'operational' }],
    })] })
    expect(firstToken().text()).toBe('—')
    expect(cache().text()).toBe('—')
    expect(wrapper.findAll('.h-5')).toHaveLength(0)
  })
  it('keeps rows read-only and preserves the independent create-key links', async () => {
    const wrapper = mountList()
    const links = wrapper.findAllComponents({ name: 'RouterLink' })
    expect(links[0].props('to')).toEqual({ path: '/keys', query: { create: '1', group_id: '101' } })
    expect(links[1].props('to')).toEqual({ path: '/keys', query: { create: '1', group_id: '202' } })
    expect(wrapper.find('[data-group-id] button, [data-group-id] [role="button"], [data-group-id] [tabindex="0"]').exists()).toBe(false)
    await wrapper.getComponent(GroupBadge).trigger('click')
    expect(wrapper.emitted('groupClick')).toBeUndefined()
  })
})
