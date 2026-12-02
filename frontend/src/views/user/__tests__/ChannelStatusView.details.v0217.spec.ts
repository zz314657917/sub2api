import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, shallowMount } from '@vue/test-utils'
import UserDashboardChannelStatus from '@/components/user/dashboard/UserDashboardChannelStatus.vue'
import GroupMonitorList from '@/components/user/monitor/GroupMonitorList.vue'
import MonitorDetailDialog from '@/components/user/MonitorDetailDialog.vue'

const mocks = vi.hoisted(() => ({ list: vi.fn(), status: vi.fn(), capacity: vi.fn(), showError: vi.fn() }))
vi.mock('@/api/channelMonitor', () => ({ listGroups: mocks.list, groupMonitorStatus: mocks.status }))
vi.mock('@/api/user', () => ({ getAccountCapacityPools: mocks.capacity }))
vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ cachedPublicSettings: { channel_monitor_enabled: true }, showError: mocks.showError }),
}))
vi.mock('vue-i18n', async () => ({
  ...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'),
  useI18n: () => ({ t: (key: string) => key }),
}))
enableAutoUnmount(afterEach)
afterEach(() => {
  vi.restoreAllMocks()
  vi.useRealTimers()
  localStorage.clear()
})
const item = { group_id: 101, name: 'Monitor', platform: 'openai', status: 'operational', timeline: [], monitors: [{ monitor_id: 1, name: 'Channel', traffic_channel_id: 12 }] }
beforeEach(async () => {
  vi.useFakeTimers()
  vi.resetAllMocks()
  vi.spyOn(document, 'hidden', 'get').mockReturnValue(false)
  localStorage.clear()
  localStorage.setItem('channel-status-auto-refresh', JSON.stringify({ enabled: true, interval_seconds: 30 }))
  // jsdom dispatches storage events through a zero-delay timeout.
  await vi.advanceTimersByTimeAsync(0)
  mocks.list.mockImplementation(async () => ({ items: [{ ...item }] }))
  mocks.capacity.mockResolvedValue({ mine: null, shared: null, external: null })
})
function mountView() {
  return shallowMount(UserDashboardChannelStatus, {
    global: { stubs: {
      GroupMonitorList: { props: ['items', 'window', 'loading'], template: '<output v-for="item in items" :key="item.group_id">{{ item.name }}</output>' },
    } },
  })
}

function deferred() {
  let resolve!: (value: unknown) => void
  const promise = new Promise(res => { resolve = res })
  return { promise, resolve }
}

describe('UserDashboardChannelStatus', () => {
  it('shows channels on entry and polls list and capacity without prefetching details', async () => {
    const extra = { ...item, extra_models: [{ model: 'extra' }] }
    mocks.list.mockImplementation(async () => ({ items: [extra, { ...item, group_id: 102, status: 'partial' }] }))
    const wrapper = mountView()
    await flushPromises()
    expect(wrapper.get('header').text()).toBe('channelStatus.title')
    expect(wrapper.findAll('header button')).toHaveLength(0)
    const list = wrapper.getComponent(GroupMonitorList)
    expect(list.props('items')).toHaveLength(2)
    expect(list.props('window')).toBe('7d')
    expect(mocks.list).toHaveBeenCalledTimes(1)
    expect(mocks.capacity).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(31_000)
    expect(mocks.list).toHaveBeenCalledTimes(2)
    expect(mocks.capacity).toHaveBeenCalledTimes(2)
    expect(mocks.status).not.toHaveBeenCalled()
  })

  it('keeps channels after a failed background poll and retries on the next tick without detail requests', async () => {
    const wrapper = mountView()
    await flushPromises()
    mocks.list.mockRejectedValueOnce(new Error('offline'))
    await vi.advanceTimersByTimeAsync(31_000)
    expect(mocks.list).toHaveBeenCalledTimes(2)
    expect(wrapper.get('output').text()).toBe('Monitor')
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(mocks.showError).not.toHaveBeenCalled()

    mocks.list.mockResolvedValueOnce({ items: [{ ...item, name: 'Updated Monitor' }] })
    await vi.advanceTimersByTimeAsync(31_000)
    expect(mocks.list).toHaveBeenCalledTimes(3)
    expect(wrapper.get('output').text()).toBe('Updated Monitor')
    expect(mocks.capacity).toHaveBeenCalledTimes(3)
    expect(mocks.status).not.toHaveBeenCalled()
  })

  it('keeps loading, failure and empty states out of the title', async () => {
    mocks.list.mockRejectedValueOnce(new Error('offline'))
    const wrapper = mountView()
    expect(wrapper.get('header').text()).toBe('channelStatus.title')
    expect(wrapper.getComponent(GroupMonitorList).props('loading')).toBe(true)
    await flushPromises()
    expect(wrapper.findComponent(GroupMonitorList).exists()).toBe(false)
    const retry = deferred()
    mocks.list.mockReturnValueOnce(retry.promise)
    await wrapper.get('[role="alert"] button').trigger('click')
    expect(wrapper.getComponent(GroupMonitorList).props('loading')).toBe(true)
    retry.resolve({ items: [] })
    await flushPromises()
    const list = wrapper.getComponent(GroupMonitorList)
    expect(list.props('loading')).toBe(false)
    expect(list.props('items')).toEqual([])
    expect(wrapper.get('header').text()).toBe('channelStatus.title')
  })

  it('keeps the group list read-only', async () => {
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('output').trigger('click')
    expect(wrapper.findComponent(MonitorDetailDialog).exists()).toBe(false)
    expect(mocks.status).not.toHaveBeenCalled()
  })

  it.each(['list', 'capacity'])('pauses while the initial %s load is pending', async (pending) => {
    const response = deferred()
    if (pending === 'list') mocks.list.mockReturnValueOnce(response.promise)
    else mocks.capacity.mockReturnValueOnce(response.promise)
    mountView()
    await flushPromises()
    await vi.advanceTimersByTimeAsync(61_000)
    expect(mocks.list).toHaveBeenCalledTimes(1)
    expect(mocks.capacity).toHaveBeenCalledTimes(1)
    response.resolve(pending === 'list' ? { items: [item] } : { mine: null, shared: null, external: null })
    await flushPromises()
    await vi.advanceTimersByTimeAsync(61_000)
    expect(mocks.list).toHaveBeenCalledTimes(2)
    expect(mocks.capacity).toHaveBeenCalledTimes(2)
  })

  it('pauses automatic reload while hidden and resumes after visibility returns', async () => {
    mountView()
    await flushPromises()
    vi.spyOn(document, 'hidden', 'get').mockReturnValue(true)
    await vi.advanceTimersByTimeAsync(60_000)
    expect(mocks.list).toHaveBeenCalledTimes(1)
    expect(mocks.capacity).toHaveBeenCalledTimes(1)
    vi.spyOn(document, 'hidden', 'get').mockReturnValue(false)
    await vi.advanceTimersByTimeAsync(61_000)
    expect(mocks.list).toHaveBeenCalledTimes(2)
    expect(mocks.capacity).toHaveBeenCalledTimes(2)
  })

  it('aborts pending list and capacity refreshes on unmount', async () => {
    const intervalStarted = vi.spyOn(globalThis, 'setInterval')
    const intervalStopped = vi.spyOn(globalThis, 'clearInterval')
    const wrapper = mountView()
    await flushPromises()
    const listSignals: AbortSignal[] = []
    const capacitySignals: AbortSignal[] = []
    const finish: Array<(value: unknown) => void> = []
    mocks.list.mockImplementation(({ signal }: { signal: AbortSignal }) => {
      listSignals.push(signal)
      return new Promise(resolve => finish.push(resolve))
    })
    mocks.capacity.mockImplementation(({ signal }: { signal: AbortSignal }) => {
      capacitySignals.push(signal)
      return new Promise(resolve => finish.push(resolve))
    })
    await vi.advanceTimersByTimeAsync(31_000)
    expect(wrapper.get('output').text()).toBe('Monitor')
    expect(listSignals).toHaveLength(1)
    expect(capacitySignals).toHaveLength(1)
    wrapper.unmount()
    expect(intervalStopped).toHaveBeenCalledWith(intervalStarted.mock.results[0].value)
    expect(listSignals[0].aborted).toBe(true)
    expect(capacitySignals[0].aborted).toBe(true)
    finish.forEach(resolve => resolve({ items: [item] }))
    await flushPromises()
    expect(mocks.status).not.toHaveBeenCalled()
    expect(mocks.showError).not.toHaveBeenCalled()
    vi.runAllTicks()
    expect(vi.getTimerCount()).toBe(0)
  })
})
