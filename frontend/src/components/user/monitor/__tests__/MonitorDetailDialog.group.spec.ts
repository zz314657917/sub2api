import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, shallowMount } from '@vue/test-utils'
import MonitorDetailDialog from '@/components/user/MonitorDetailDialog.vue'
const mocks = vi.hoisted(() => ({ status: vi.fn(), groupStatus: vi.fn(), error: vi.fn() }))
vi.mock('@/api/channelMonitor', () => ({ status: mocks.status, groupMonitorStatus: mocks.groupStatus }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError: mocks.error }) }))
vi.mock('vue-i18n', async () => ({ ...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'), useI18n: () => ({ t: (key: string) => key }) }))
enableAutoUnmount(afterEach)
beforeEach(() => { vi.resetAllMocks(); mocks.status.mockResolvedValue({ models: [] }); mocks.groupStatus.mockResolvedValue({ models: [] }) })
function mountDialog(groupId?: number) {
  return shallowMount(MonitorDetailDialog, { props: { show: true, monitorId: 3, groupId, title: 'Channel' }, global: { stubs: { BaseDialog: { template: '<div><slot /></div>' } } } })
}
describe('MonitorDetailDialog group permission scope', () => {
  it('uses group-scoped detail and never falls back to the old public directory on 404', async () => {
    mocks.groupStatus.mockRejectedValue({ response: { status: 404 } })
    const wrapper = mountDialog(101)
    await flushPromises()
    expect(mocks.groupStatus).toHaveBeenCalledWith(101, 3)
    expect(mocks.status).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('channelStatus.detailLoadError')
  })
  it('preserves legacy directory detail when no group is supplied', async () => {
    mountDialog()
    await flushPromises()
    expect(mocks.status).toHaveBeenCalledWith(3)
    expect(mocks.groupStatus).not.toHaveBeenCalled()
  })
  it('does not let an older request replace a newer group detail', async () => {
    let resolve!: (result: unknown) => void
    mocks.groupStatus.mockReturnValueOnce(new Promise(done => { resolve = done }))
    const wrapper = mountDialog(101)
    await wrapper.setProps({ groupId: 202 })
    await flushPromises()
    resolve({ models: [{ model: 'stale-model' }] })
    await flushPromises()
    expect(wrapper.text()).not.toContain('stale-model')
    expect(mocks.groupStatus).toHaveBeenLastCalledWith(202, 3)
  })
})
