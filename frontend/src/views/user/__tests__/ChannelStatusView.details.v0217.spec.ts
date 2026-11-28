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
  useI18n: () => ({ t: (key: string, params?: { total: number; abnormal: number }) =>
    params ? `${key}: ${params.total}/${params.abnormal}` : key }),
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
      MonitorHero: {
        props: ['loading'], emits: ['update:window', 'refresh'],
        template: `<div :data-loading="loading">
          <button class="fifteen" @click="$emit('update:window', '15d')" />
          <button class="thirty" @click="$emit('update:window', '30d')" />
          <button class="seven" @click="$emit('update:window', '7d')" />
          <button class="refresh" @click="$emit('refresh')" />
        </div>`,
      },
      GroupMonitorList: { props: ['items', 'window', 'loading'], emits: ['groupClick'], template: '<output v-for="item in items" :key="item.group_id" @click="$emit(\'groupClick\', item)">{{ item.name }} {{ window }}</output>' },
      BaseDialog: { props: ['show'], template: '<section v-if="show"><slot /></section>' },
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
    expect(wrapper.find('header [aria-expanded]').exists()).toBe(false)
    expect(wrapper.get('[role="status"]').text()).toBe('channelStatus.summary: 2/1')
    expect(wrapper.getComponent(GroupMonitorList).props('items')).toHaveLength(2)
    expect(mocks.list).toHaveBeenCalledTimes(1)
    expect(mocks.capacity).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(31_000)
    expect(mocks.list).toHaveBeenCalledTimes(2)
    expect(mocks.capacity).toHaveBeenCalledTimes(2)
    expect(mocks.status).not.toHaveBeenCalled()
  })

  it('retries a failed background poll from the header without detail requests', async () => {
    const wrapper = mountView()
    await flushPromises()
    mocks.list.mockRejectedValueOnce(new Error('offline'))
    await vi.advanceTimersByTimeAsync(31_000)
    expect(wrapper.get('[role="status"]').text()).toBe('channelStatus.loadError')
    expect(mocks.showError).not.toHaveBeenCalled()
    await wrapper.get('header button[aria-label="channelStatus.retry"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[role="status"]').text()).toBe('channelStatus.summary: 1/0')
    expect(wrapper.getComponent(GroupMonitorList).props('items')).toHaveLength(1)
    expect(mocks.capacity).toHaveBeenCalledTimes(3)
    expect(mocks.status).not.toHaveBeenCalled()
  })

  it('does not show a healthy summary or hero while empty, loading, failed, or retrying', async () => {
    const pending = deferred()
    mocks.list.mockReturnValueOnce(pending.promise)
    const wrapper = mountView()
    const summary = wrapper.get('[role="status"]')
    expect(wrapper.get('header button').attributes('disabled')).toBeDefined()
    expect(summary.text()).toBe('common.loading')
    expect(wrapper.find('.fifteen').exists()).toBe(false)
    pending.resolve({ items: [item] })
    await flushPromises()
    expect(summary.text()).toBe('channelStatus.summary: 1/0')
    expect(wrapper.get('.fifteen').exists()).toBe(true)

    mocks.list.mockRejectedValueOnce(new Error('offline'))
    await wrapper.get('.refresh').trigger('click')
    await flushPromises()
    expect(summary.text()).toBe('channelStatus.loadError')
    expect(wrapper.find('.fifteen').exists()).toBe(false)
    const retry = deferred()
    mocks.list.mockReturnValueOnce(retry.promise)
    await wrapper.get('header button[aria-label="channelStatus.retry"]').trigger('click')
    expect(summary.text()).toBe('common.loading')
    expect(wrapper.find('.fifteen').exists()).toBe(false)
    retry.resolve({ items: [] })
    await flushPromises()
    expect(summary.text()).toBe('channelStatus.groups.empty')
    expect(wrapper.find('.fifteen').exists()).toBe(false)
  })

  it('switches all windows locally, refreshes the list, and opens the selected detail on demand', async () => {
    mocks.list.mockResolvedValue({ items: [{ ...item, extra_models: [{ model: 'extra' }] }] })
    const wrapper = mountView()
    await flushPromises()
    for (const [tab, window] of [['fifteen', '15d'], ['seven', '7d'], ['thirty', '30d']]) {
      await wrapper.get('.' + tab).trigger('click')
      expect(wrapper.get('output').text()).toBe(`Monitor ${window}`)
    }
    expect(mocks.list).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(61_000)
    await wrapper.get('.refresh').trigger('click')
    await flushPromises()
    expect(mocks.list).toHaveBeenCalledTimes(3)
    expect(mocks.capacity).toHaveBeenCalledTimes(3)
    expect(mocks.status).not.toHaveBeenCalled()
    await wrapper.get('output').trigger('click')
    const dialog = wrapper.getComponent(MonitorDetailDialog)
    expect(dialog.props('show')).toBe(false)
    await wrapper.get('li button').trigger('click')
    expect(dialog.props()).toMatchObject({ show: true, groupId: 101, monitorId: 1, title: 'Channel' })
    dialog.vm.$emit('close')
    await flushPromises()
    expect(dialog.props('show')).toBe(false)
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

  it('aborts superseded list/capacity requests and prevents late refresh after unmount', async () => {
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
    expect(wrapper.get('output').text()).toBe('Monitor 7d')
    await wrapper.get('.refresh').trigger('click')
    expect(listSignals[0].aborted).toBe(true)
    expect(capacitySignals[0].aborted).toBe(true)
    wrapper.unmount()
    expect(intervalStopped).toHaveBeenCalledWith(intervalStarted.mock.results[0].value)
    expect(listSignals[1].aborted).toBe(true)
    expect(capacitySignals[1].aborted).toBe(true)
    finish.forEach(resolve => resolve({ items: [item] }))
    await flushPromises()
    expect(mocks.status).not.toHaveBeenCalled()
    expect(mocks.showError).not.toHaveBeenCalled()
    vi.runAllTicks()
    expect(vi.getTimerCount()).toBe(0)
  })
})
