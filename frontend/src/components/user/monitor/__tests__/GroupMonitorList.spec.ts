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
  timeline: Array.from({ length: 20 }, (_, index) => ({ start_at: `2026-11-25T10:${String(index).padStart(2, '0')}:00Z`, end_at: `2026-11-25T11:${String(index).padStart(2, '0')}:00Z`, status: index === 19 ? 'partial' : 'unknown' })),
  traffic_metrics: { '7d': { avg_first_token_ms: null, cache_read_pct: 0 } }, ...overrides,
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
    expect(wrapper.findAll('.h-5')).toHaveLength(40)
    expect(wrapper.findAll('.bg-emerald-500')).toHaveLength(0)
  })
  it('keeps key links independent from the accessible row action', async () => {
    const wrapper = mountList()
    const links = wrapper.findAllComponents({ name: 'RouterLink' })
    expect(links[0].props('to')).toEqual({ path: '/keys', query: { create: '1', group_id: '101' } })
    expect(links[1].props('to')).toEqual({ path: '/keys', query: { create: '1', group_id: '202' } })
    expect(wrapper.find('button router-link-stub').exists()).toBe(false)
    await wrapper.get('button[aria-label]').trigger('click')
    expect(wrapper.emitted('groupClick')?.[0]?.[0]).toMatchObject({ group_id: 101 })
  })
})
