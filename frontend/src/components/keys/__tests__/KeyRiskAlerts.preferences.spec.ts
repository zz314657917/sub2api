import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import KeyRiskAlerts from '../KeyRiskAlerts.vue'

const { listRiskAlerts } = vi.hoisted(() => ({ listRiskAlerts: vi.fn() }))
vi.mock('@/api', () => ({ keysAPI: { listRiskAlerts } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError: vi.fn() }) }))
vi.mock('vue-i18n', async (importOriginal) => ({ ...await importOriginal<typeof import('vue-i18n')>(), useI18n: () => ({ t: (key: string) => key }) }))

describe('key risk alert preferences', () => {
  it('discards an older response after a key is muted', async () => {
    let resolveOld!: (value: { items: unknown[] }) => void
    listRiskAlerts.mockReset()
    listRiskAlerts.mockReturnValueOnce(new Promise(resolve => { resolveOld = resolve }))
    listRiskAlerts.mockResolvedValueOnce({ items: [] })
    const wrapper = mount(KeyRiskAlerts, { global: { stubs: { Icon: true, RouterLink: true } } })
    await wrapper.vm.refresh(1)
    resolveOld({ items: [{ id: 1, api_key_id: 1, key_name: 'old', detected_at: '', source_count: 2 }] })
    await flushPromises()
    expect(wrapper.text()).not.toContain('keys.riskAlerts.summary')
    wrapper.unmount()
  })
})
