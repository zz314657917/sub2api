import { DOMWrapper, flushPromises, mount } from '@vue/test-utils'
import { nextTick, reactive } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import PelicanTestsView from '@/views/user/PelicanTestsView.vue'
import PelicanPlansPanel from '../PelicanPlansPanel.vue'

const api = vi.hoisted(() => ({
  list: vi.fn(), history: vi.fn(), result: vi.fn(), plans: vi.fn(), groups: vi.fn(), models: vi.fn(), accounts: vi.fn(), create: vi.fn(), update: vi.fn(), remove: vi.fn(), run: vi.fn(), resume: vi.fn(), cleanup: vi.fn(), settings: vi.fn(), saveSettings: vi.fn(), reference: vi.fn(), catalog: vi.fn()
}))
const auth = reactive({ isAdmin: true, user: { id: 1 } })
const metadata = reactive({ displayName: '鹈鹕测试', load: vi.fn(() => Promise.resolve()), applySavedName: vi.fn((name: string) => { metadata.displayName = name }) })
const app = reactive({ siteName: 'Sub2API' })
vi.mock('@/api/pelicanTests', () => ({
  buildPelicanListParams: (group: number | '', account: string, page: number, pageSize: number) => ({ group_id: group || undefined, account_id: account ? Number(account) : undefined, page, page_size: pageSize }),
  listPelicanTests: api.list, listPelicanHistory: api.history, getPelicanResult: api.result,
  listPelicanPlans: api.plans, listPelicanPlanModels: api.models, listPelicanPlanAccounts: api.accounts, createPelicanPlan: api.create, updatePelicanPlan: api.update, deletePelicanPlan: api.remove, runPelicanPlan: api.run, resumePelicanPlan: api.resume, cleanupPelicanPlan: api.cleanup,
  getPelicanTestSettings: api.settings, updatePelicanTestSettings: api.saveSettings,
  getPelicanReferenceScores: api.reference, getPelicanReferenceCatalog: api.catalog
}))
vi.mock('@/api/admin/groups', () => ({ default: { getAll: api.groups }, getAll: api.groups }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => auth }))
vi.mock('@/stores/pelicanMetadata', () => ({ usePelicanMetadataStore: () => metadata }))
vi.mock('@/stores/app', () => ({ useAppStore: () => app }))

const item = (id: number, resultID = id) => ({ plan_id: 1, group_id: 3, group_name: '授权组', account_id: id, model_id: 'gpt-test', status: 'success', latency_ms: 100, char_count: 10000, min_chars: 9366, finished_at: '2026-09-15T00:00:00Z', result_id: resultID, artwork_result_id: resultID })
const result = (id: number) => ({ id, plan_id: 1, group_id: 3, account_id: 27131, model_id: 'gpt-test', prompt_version: 'pelican-v1', status: 'success', latency_ms: 100, char_count: 10000, min_chars: 9366, started_at: '', finished_at: '', html: '<p>safe</p>' })
const stubs = { AppLayout: { template: '<div><slot /></div>' }, Icon: true, PelicanSandboxFrame: true, BaseDialog: { props: ['show'], template: '<div v-if="show" role="dialog"><button aria-label="close" @click="$emit(\'close\')">close</button><slot /></div>' } }

describe('PelicanTestsView', () => {
  const layoutStorageKey = 'pelican-gallery-layout'
  const frames = new Map<number, FrameRequestCallback>()
  let frameId = 0
  async function flushFrame() {
    await flushPromises()
    const callbacks = [...frames.values()]
    frames.clear()
    callbacks.forEach(callback => callback(16))
    await flushPromises()
  }
  async function chooseLayout(wrapper: ReturnType<typeof mount>, label: string) {
    await wrapper.get('.layout-choice').findAll('button').find(button => button.text() === label)!.trigger('click')
    await flushFrame()
  }
  beforeEach(() => {
    localStorage.clear(); frames.clear(); frameId = 0
    vi.stubGlobal('requestAnimationFrame', vi.fn((callback: FrameRequestCallback) => { frames.set(++frameId, callback); return frameId }))
    vi.stubGlobal('cancelAnimationFrame', vi.fn((id: number) => frames.delete(id)))
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockReturnValue({ top: 100, bottom: 600, left: 0, right: 700, width: 700, height: 500, x: 0, y: 100, toJSON: () => ({}) })
    vi.clearAllMocks(); auth.isAdmin = true; auth.user = { id: 1 }
    api.accounts.mockResolvedValue([])
    api.reference.mockResolvedValue({ enabled: false, status: 'disabled', items: [] })
    api.catalog.mockResolvedValue({ models: [], status: 'unavailable', synced_at: null })
    api.list.mockResolvedValue({ items: [item(27131)], total: 7, page: 1, page_size: 6, groups: [{ id: 3, name: '授权组' }] })
    api.result.mockResolvedValue(result(27131))
    api.plans.mockResolvedValue([]); api.groups.mockResolvedValue([{ id: 3, name: '授权组', status: 'active' }]); api.models.mockResolvedValue(['gpt-kept']); api.create.mockResolvedValue({}); api.update.mockResolvedValue({}); api.remove.mockResolvedValue(undefined); api.run.mockResolvedValue({ queued: true }); api.resume.mockResolvedValue({}); api.cleanup.mockResolvedValue({ deleted_count: 2 }); api.settings.mockResolvedValue({ display_name: '鹈鹕测试', prompt: '默认提示词' }); api.saveSettings.mockResolvedValue({ display_name: '新页面名', prompt: '自定义提示词' }); metadata.displayName = '鹈鹕测试'
  })
  afterEach(() => { vi.restoreAllMocks(); vi.unstubAllGlobals() })
  async function view() { const wrapper = mount(PelicanTestsView, { attachTo: document.body, global: { stubs } }); await flushPromises(); return wrapper }

  it.each([null, '', 'invalid', 'vertical'])('defaults to responsive vertical groups for preference %s', async preference => {
    if (preference !== null) localStorage.setItem(layoutStorageKey, preference)
    const wrapper = await view()
    try {
      expect(wrapper.get('.results-region').classes()).toContain('layout-vertical')
      expect(wrapper.get('.layout-choice button[aria-pressed="true"]').text()).toBe('上下排列')
      expect(wrapper.findAll('.gallery')).toHaveLength(1)
      expect(wrapper.find('.row-navigation').exists()).toBe(false)
      expect(wrapper.get('.group-heading .history-count').attributes('aria-label')).toBe('授权组生成历史')
      expect(wrapper.find('.result-card .history-count').exists()).toBe(false)
      expect(api.history).not.toHaveBeenCalled()
      expect(wrapper.get('.scroll-tip').text()).toContain('每个模型仅展示最新作品')
    } finally { wrapper.unmount() }
  })

  it('opens one group clock and previews at most its six newest successful works across models', async () => {
    api.list.mockResolvedValue({ items: [item(1), { ...item(2), model_id: 'second' }], total: 1, page: 1, page_size: 24, groups: [] })
    const pending = deferred<object[]>()
    api.history.mockReturnValueOnce(pending.promise)
    const wrapper = await view()
    try {
      const opener = wrapper.get('.history-count')
      await opener.trigger('click')
      expect(wrapper.get('.dialog-content').text()).toContain('正在加载生成历史')
      expect(document.activeElement).toBe(wrapper.get('.dialog-content').element)
      expect(wrapper.findAll('.history-count')).toHaveLength(1)
      expect(api.history).toHaveBeenCalledWith({ plan_id: 1 }, expect.any(AbortSignal))
      const works = Array.from({ length: 8 }, (_, i) => ({ ...result(91 - i), model_id: i % 2 ? 'second' : 'gpt-test', finished_at: `2026-09-15T00:0${i}:00Z` }))
      pending.resolve([...works, { ...works[7], id: 99, status: 'failed' }, { ...works[7], id: 98, group_id: 4 }])
      await flushFrame()
      const previews = wrapper.get('.history-list').findAllComponents({ name: 'PelicanLazyArtwork' })
      expect(previews.map(preview => preview.props('resultId'))).toEqual([84, 85, 86, 87, 88, 89])
      await wrapper.get('.history-list .artwork-preview').trigger('click')
      expect(wrapper.get('[role="dialog"]').findComponent({ name: 'PelicanLazyArtwork' }).props('resultId')).toBe(84)
      await wrapper.get('.dialog-content > .text-button').trigger('click')
      expect(wrapper.findAll('.history-list li')).toHaveLength(6)
      expect(api.history).toHaveBeenCalledTimes(1)
      await wrapper.get('[aria-label="close"]').trigger('click')
      expect(document.activeElement).toBe(opener.element)
    } finally { wrapper.unmount() }
  })

  it('moves keyboard focus into the real history dialog and restores it on Escape', async () => {
    api.history.mockResolvedValueOnce([])
    const host = document.createElement('div')
    document.body.append(host)
    const wrapper = mount(PelicanTestsView, { attachTo: host, global: { stubs: { ...stubs, BaseDialog: false, teleport: false } } })
    try {
      await flushPromises()
      const opener = wrapper.get('.history-count')
      opener.element.focus()
      await opener.trigger('click'); await flushPromises()
      const dialog = new DOMWrapper(document.body).get('[role="dialog"]')
      expect(dialog.element.contains(document.activeElement)).toBe(true)
      document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
      await flushPromises()
      expect(document.activeElement).toBe(opener.element)
      expect(dialog.element.isConnected).toBe(false)
    } finally { wrapper.unmount(); host.remove() }
  })

  it('persists the personal choice across remounts without reading or updating shared settings', async () => {
    const wrapper = await view()
    await chooseLayout(wrapper, '横向浏览')
    expect(localStorage.getItem(layoutStorageKey)).toBe('horizontal')
    expect(wrapper.get('.layout-choice button[aria-pressed="true"]').text()).toBe('横向浏览')
    expect(api.settings).not.toHaveBeenCalled()
    expect(api.saveSettings).not.toHaveBeenCalled()
    wrapper.unmount()
    const restored = await view()
    try {
      expect(restored.get('.results-region').classes()).toContain('layout-horizontal')
      expect(restored.findAll('.gallery')).toHaveLength(1)
      await chooseLayout(restored, '上下排列')
      expect(localStorage.getItem(layoutStorageKey)).toBe('vertical')
    } finally { restored.unmount() }
  })

  it('renders and switches when storage reads and writes throw', async () => {
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => { throw new Error('blocked') })
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => { throw new Error('quota') })
    const wrapper = await view()
    try {
      expect(wrapper.get('.results-region').classes()).toContain('layout-vertical')
      const lists = api.list.mock.calls.length
      await chooseLayout(wrapper, '横向浏览')
      expect(wrapper.get('.results-region').classes()).toContain('layout-horizontal')
      await chooseLayout(wrapper, '上下排列')
      expect(wrapper.get('.results-region').classes()).toContain('layout-vertical')
      expect(api.list).toHaveBeenCalledTimes(lists)
    } finally { wrapper.unmount() }
  })

  it('retains filters, pagination and exact artwork when switching between model summaries and all rounds', async () => {
    api.list.mockImplementation(async (params: { page: number; page_size: number }) => ({
      items: [
        ...[103, 102, 101].map((id, index) => ({ ...item(1, id), round_number: 3 - index })),
        { ...item(2, 201), model_id: 'gpt-other' }
      ],
      total: 12, page: params.page, page_size: params.page_size, groups: [{ id: 3, name: '授权组' }]
    }))
    api.result.mockImplementation(async (id: number) => result(id))
    const wrapper = await view()
    try {
      await wrapper.get('select[aria-label="每页条数"]').setValue('6'); await flushPromises()
      await wrapper.findAll('button').find(button => button.text() === '下一页')!.trigger('click'); await flushPromises()
      await wrapper.get('input[aria-label="搜索分组或模型"]').setValue('gpt')
      await wrapper.get('select[aria-label="筛选状态"]').setValue('success')
      await flushFrame()
      expect(wrapper.find('.model-filters').exists()).toBe(false)
      expect(wrapper.findAll('.result-card')).toHaveLength(2)
      const card = wrapper.get('.result-card').element
      const preview = wrapper.findComponent({ name: 'PelicanLazyArtwork' }).vm
      const requests = api.result.mock.calls.length
      const lists = api.list.mock.calls.length
      const pageLabel = wrapper.get('.page-controls').text()
      await wrapper.get('.result-card button[aria-label="重新播放"]').trigger('click')
      await chooseLayout(wrapper, '横向浏览')
      await wrapper.get('.model-filters').findAll('button').find(button => button.text() === 'gpt-test')!.trigger('click')
      expect(wrapper.findAll('.gallery')).toHaveLength(1)
      expect(wrapper.findAll('.result-card')).toHaveLength(3)
      expect(wrapper.findAll('.result-card')[0]!.element).toBe(card)
      const remounted = wrapper.findAllComponents({ name: 'PelicanLazyArtwork' })
      expect(remounted[0]!.vm).not.toBe(preview)
      expect(remounted.map(preview => preview.props('replayKey'))).toEqual([1, 0, 0])
      expect(wrapper.get('.model-filter.active').text()).toBe('gpt-test')
      expect(wrapper.get('input[aria-label="搜索分组或模型"]').element).toHaveProperty('value', 'gpt')
      expect(wrapper.get('select[aria-label="筛选状态"]').element).toHaveProperty('value', 'success')
      expect(wrapper.get('.page-controls').text()).toBe(pageLabel)
      expect(api.list).toHaveBeenCalledTimes(lists)
      expect(api.settings).not.toHaveBeenCalled()
      expect(api.saveSettings).not.toHaveBeenCalled()
      expect(api.result.mock.calls.slice(requests).map(call => call[0])).toEqual(expect.arrayContaining([102, 101]))
      await wrapper.findAll('.result-card')[2]!.get('.artwork-preview').trigger('click')
      await flushPromises()
      expect(wrapper.get('[role="dialog"]').findComponent({ name: 'PelicanLazyArtwork' }).props('resultId')).toBe(101)
      await chooseLayout(wrapper, '上下排列')
      expect(wrapper.get('[role="dialog"]').findComponent({ name: 'PelicanLazyArtwork' }).props('resultId')).toBe(101)
      expect(wrapper.findAll('.result-card')).toHaveLength(2)
      expect(wrapper.find('.model-filters').exists()).toBe(false)
      expect(wrapper.find('.row-navigation').exists()).toBe(false)
      await chooseLayout(wrapper, '横向浏览')
      expect(wrapper.get('.model-filter.active').text()).toBe('gpt-test')
      expect(api.list).toHaveBeenCalledTimes(lists)
    } finally { wrapper.unmount() }
  })

  it('shows one current artwork per model inside each group and leaves retained rounds to horizontal browsing', async () => {
    api.list.mockResolvedValue({
      items: [
        { ...item(1, 105), group_id: 4, group_name: '优先组', round_number: 5 },
        { ...item(1, 104), group_id: 4, group_name: '优先组', round_number: 4 },
        { ...item(2, 201), group_id: 4, group_name: '优先组', model_id: 'gpt-other' },
        { ...item(3, 301), round_number: 3 },
        { ...item(3, 300), round_number: 2 },
        { ...item(4, 299), plan_id: 2 },
      ],
      total: 2, page: 1, page_size: 24, groups: []
    })
    api.result.mockImplementation(async (id: number) => result(id))
    const wrapper = await view()
    try {
      await flushFrame()
      const groups = wrapper.findAll('.pelican-card')
      expect(groups.map(group => group.attributes('data-group'))).toEqual(['4', '3'])
      expect(groups.map(group => group.findAll('.result-card').length)).toEqual([2, 1])
      expect(wrapper.get('.list-summary').text()).toContain('3 个模型结果')
      expect(groups[0]!.get('.group-title').text()).toBe('优先组')
      expect(wrapper.find('.group-count').exists()).toBe(false)
      expect(wrapper.findAllComponents({ name: 'PelicanLazyArtwork' }).map(preview => preview.props('resultId'))).toEqual([105, 201, 301])
      expect(api.result.mock.calls.map(call => call[0])).not.toContain(104)
      expect(api.result.mock.calls.map(call => call[0])).not.toContain(300)
      const lists = api.list.mock.calls.length
      await groups[0]!.findAll('.result-card')[0]!.get('.artwork-preview').trigger('click')
      await flushPromises()
      expect(wrapper.get('[role="dialog"]').findComponent({ name: 'PelicanLazyArtwork' }).props('resultId')).toBe(105)
      await wrapper.get('[aria-label="close"]').trigger('click')
      await chooseLayout(wrapper, '横向浏览')
      expect(wrapper.findAll('.result-card')).toHaveLength(6)
      expect(wrapper.get('.list-summary').text()).toContain('6 条测试结果')
      await chooseLayout(wrapper, '上下排列')
      expect(wrapper.findAll('.result-card')).toHaveLength(3)
      expect(api.list).toHaveBeenCalledTimes(lists)
    } finally { wrapper.unmount() }
  })

  it.each(['running', 'failed', 'skipped'] as const)('keeps the latest %s status with one previous successful artwork per model', async status => {
    const entries = [
      { ...item(0, status === 'running' ? 0 : 106), status, latency_ms: status === 'running' ? 0 : 100, artwork_result_id: null, finished_at: '2026-11-03T12:00:00Z', round_number: 6 },
      { ...item(1, 105), finished_at: '2026-11-03T11:00:00Z', round_number: 5 },
      { ...item(1, 104), finished_at: '2026-11-03T10:00:00Z', round_number: 4 }
    ]
    api.list.mockResolvedValue({ items: entries, total: 1, page: 1, page_size: 24, groups: [] })
    api.result.mockImplementation(async (id: number) => result(id))
    const wrapper = await view()
    try {
      expect(wrapper.findAll('.result-card')).toHaveLength(1)
      expect(wrapper.get('.result-card .status').classes()).toContain(status)
      expect(wrapper.get('.generation-time').attributes('title')).toBe('2026-11-03T11:00:00.000Z (UTC)')
      expect(wrapper.find('.card-footer .duration').exists()).toBe(status !== 'running')
      expect(wrapper.findComponent({ name: 'PelicanLazyArtwork' }).props('resultId')).toBe(105)
      await wrapper.get('.artwork-preview').trigger('click'); await flushPromises()
      expect(wrapper.get('[role="dialog"]').findComponent({ name: 'PelicanLazyArtwork' }).props('resultId')).toBe(105)
      await wrapper.get('.refresh-button').trigger('click'); await flushPromises()
      expect(wrapper.find('[role="dialog"]').exists()).toBe(true)
      await wrapper.get('[aria-label="close"]').trigger('click')
      await wrapper.get('select[aria-label="筛选状态"]').setValue('success')
      expect(wrapper.findAll('.result-card')).toHaveLength(0)
      expect(entries[0]!.artwork_result_id).toBeNull()
      await chooseLayout(wrapper, '横向浏览')
      expect(wrapper.findAll('.result-card')).toHaveLength(2)
    } finally { wrapper.unmount() }
  })

  it('keeps the latest plan even when only an older plan has a successful artwork', async () => {
    api.list.mockResolvedValue({
      items: [
        { ...item(0, 0), plan_id: 2, status: 'running', latency_ms: 0, artwork_result_id: null, round_number: 1 },
        { ...item(1, 105), plan_id: 1, round_number: 5 },
      ], total: 1, page: 1, page_size: 24, groups: []
    })
    api.history.mockResolvedValueOnce([])
    const wrapper = await view()
    try {
      expect(wrapper.findAll('.result-card')).toHaveLength(1)
      const card = wrapper.get('.result-card')
      expect(card.attributes('aria-label')).toContain('计划 2')
      expect(card.find('.art-placeholder.running').exists()).toBe(true)
      expect(card.find('.card-footer').exists()).toBe(false)
      expect(api.result).not.toHaveBeenCalled()
      api.history.mockResolvedValue([])
      await wrapper.get('.group-heading .history-count').trigger('click')
      expect(api.history).toHaveBeenCalledWith({ plan_id: 2 }, expect.any(AbortSignal))
      expect(api.history).toHaveBeenCalledWith({ plan_id: 1 }, expect.any(AbortSignal))
    } finally { wrapper.unmount() }
  })

  it('reuses route metadata on mount and refreshes at most once on returning visible without overlapping a pending list', async () => {
    vi.useFakeTimers()
    let hidden = false
    vi.spyOn(document, 'hidden', 'get').mockImplementation(() => hidden)
    const wrapper = await view()
    try {
      expect(metadata.load).toHaveBeenCalledWith()
      await wrapper.get('select[aria-label="自动刷新间隔"]').setValue('15')
      const calls = api.list.mock.calls.length
      hidden = true; document.dispatchEvent(new Event('visibilitychange'))
      await vi.advanceTimersByTimeAsync(60_000)
      expect(api.list).toHaveBeenCalledTimes(calls)
      let finish!: (value: unknown) => void
      api.list.mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
      hidden = false; document.dispatchEvent(new Event('visibilitychange'))
      await flushPromises()
      expect(api.list).toHaveBeenCalledTimes(calls + 1)
      hidden = true; document.dispatchEvent(new Event('visibilitychange'))
      hidden = false; document.dispatchEvent(new Event('visibilitychange'))
      await vi.advanceTimersByTimeAsync(30_000)
      expect(api.list).toHaveBeenCalledTimes(calls + 1)
      finish({ items: [item(27131)], total: 1, page: 1, groups: [] })
      await flushPromises()
    } finally { wrapper.unmount(); vi.useRealTimers() }
  })

  it('does not request offscreen results and releases a removed result before reusing a newly authorized list', async () => {
    const geometry = vi.mocked(HTMLElement.prototype.getBoundingClientRect)
    geometry.mockImplementation(function () {
      return { top: this.classList.contains('lazy-artwork') ? 1400 : 100, bottom: this.classList.contains('lazy-artwork') ? 1620 : 600, left: 0, right: 700, width: 700, height: 500, x: 0, y: 100, toJSON: () => ({}) }
    })
    const wrapper = await view()
    try {
      expect(wrapper.text()).toContain('gpt-test')
      expect(api.result).not.toHaveBeenCalled()
      geometry.mockReturnValue({ top: 100, bottom: 600, left: 0, right: 700, width: 700, height: 500, x: 0, y: 100, toJSON: () => ({}) })
      await wrapper.get('.results-region').trigger('scroll'); await flushFrame()
      expect(api.result).toHaveBeenCalledTimes(1)
      api.list.mockResolvedValueOnce({ items: [], total: 0, page: 1, groups: [] })
      await wrapper.get('.refresh-button').trigger('click'); await flushPromises()
      expect(wrapper.find('.artwork-preview').exists()).toBe(false)
      await wrapper.get('.refresh-button').trigger('click'); await flushPromises()
      expect(api.result).toHaveBeenCalledTimes(2)
    } finally { wrapper.unmount() }
  })

  it('shows complete generation timestamps with seconds and timezone for success and fallback artwork', async () => {
    api.list.mockResolvedValue({
      items: [
        { ...item(1), finished_at: '2026-10-07T10:00:37+08:00' },
        { ...item(2), status: 'failed', finished_at: '2026-10-07T11:00:59+08:00', artwork_finished_at: '2026-10-07T10:00:12+08:00' },
        { ...item(3), status: 'skipped', artwork_result_id: null, finished_at: 'invalid' }
      ],
      total: 1, page: 1, page_size: 24, groups: []
    })
    const wrapper = await view()
    try {
      await chooseLayout(wrapper, '横向浏览')
      const timestamps = wrapper.findAll('.generation-time')
      expect(timestamps.map(node => node.attributes('title'))).toEqual([
        '2026-10-07T02:00:37.000Z (UTC)',
        '2026-10-07T02:00:12.000Z (UTC)',
        '时间未知'
      ])
      expect(timestamps[0]!.text()).not.toContain('(UTC)')
      expect(timestamps[1]!.attributes('title')).not.toContain('03:00:59')
    } finally { wrapper.unmount() }
  })

  it('renders each group as one horizontal model rail', async () => {
    const entries = [
      { ...item(1), model_id: 'gpt-a' },
      { ...item(2), model_id: 'gpt-b' }
    ]
    api.list.mockResolvedValue({ items: entries, total: 1, page: 1, page_size: 24, groups: [] })
    const wrapper = await view()
    try {
      await chooseLayout(wrapper, '横向浏览')
      const group = wrapper.get('.pelican-card')
      expect(group.find('.group-heading').exists()).toBe(true)
      expect(group.findAll('.model-artwork')).toHaveLength(2)
      expect(wrapper.find('.history-count').exists()).toBe(false)
      expect(wrapper.find('.gallery-column').exists()).toBe(false)
    } finally { wrapper.unmount() }
  })

  it('saves shared group priority, keeps the draft on failure and reloads the first gallery page', async () => {
    api.groups.mockResolvedValue([{ id: 3, name: '授权组' }, { id: 4, name: '优先组' }])
    api.settings.mockResolvedValue({ display_name: '鹈鹕测试', prompt: 'x', enabled: true, group_order: [3] })
    api.saveSettings.mockImplementation(async input => ({ ...input }))
    const wrapper = await view()
    try {
      await wrapper.get('select[aria-label="每页条数"]').setValue('6'); await flushPromises()
      await wrapper.findAll('button').find(button => button.text() === '下一页')!.trigger('click'); await flushPromises()
      await wrapper.findAll('.admin-toggle')[0]!.trigger('click'); await flushPromises()
      await wrapper.get('select[aria-label="添加优先分组"]').setValue('4')
      await wrapper.get('.group-order-settings').findAll('button').find(button => button.text() === '添加')!.trigger('click')
      await wrapper.get('button[aria-label="上移 优先组"]').trigger('click')
      api.saveSettings.mockRejectedValueOnce(new Error('保存失败'))
      await wrapper.findAll('button').find(button => button.text() === '保存设置')!.trigger('click'); await flushPromises()
      expect(wrapper.findAll('.group-order-list li').map(row => row.text())).toEqual([expect.stringContaining('优先组'), expect.stringContaining('授权组')])
      await wrapper.findAll('button').find(button => button.text() === '恢复默认')!.trigger('click')
      expect(wrapper.findAll('.group-order-list li')).toHaveLength(2)
      const before = api.list.mock.calls.length
      await wrapper.findAll('button').find(button => button.text() === '保存设置')!.trigger('click'); await flushPromises()
      expect(api.saveSettings).toHaveBeenLastCalledWith(expect.objectContaining({ group_order: [4, 3] }))
      expect(api.list.mock.calls.length).toBe(before + 1)
      expect(api.list.mock.lastCall?.[0]).toEqual(expect.objectContaining({ page: 1 }))
      await wrapper.get('.group-order-settings').findAll('button').find(button => button.text() === '恢复默认排序')!.trigger('click')
      await wrapper.findAll('button').find(button => button.text() === '保存设置')!.trigger('click'); await flushPromises()
      expect(api.saveSettings).toHaveBeenLastCalledWith(expect.objectContaining({ group_order: [] }))
    } finally { wrapper.unmount() }
  })

  it('controls homepage publication globally without granting access to a whole group', async () => {
    api.saveSettings.mockImplementation(async input => ({ ...input }))
    const w = await view()
    try {
      await w.findAll('.admin-toggle')[0]!.trigger('click'); await flushPromises()
      const picker = w.get('.home-publication')
      expect(picker.find('select').exists()).toBe(false)
      const toggle = picker.get('input')
      expect(toggle.element.checked).toBe(false)
      const save = w.findAll('button').find(b => b.text() === '保存设置')!
      for (const value of [true, false]) {
        await toggle.setValue(value)
        await save.trigger('click'); await flushPromises()
        expect(api.saveSettings).toHaveBeenLastCalledWith(expect.objectContaining({ home_public_enabled: value, home_public_group_ids: [] }))
      }
    } finally { w.unmount() }
  })

  it('preserves unavailable priorities and ignores a late admin group directory after role change', async () => {
    let finish!: (value: unknown) => void
    api.groups.mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
    api.settings.mockResolvedValue({ display_name: '鹈鹕测试', prompt: 'x', enabled: true, group_order: [99] })
    const wrapper = await view()
    try {
      await wrapper.findAll('.admin-toggle')[0]!.trigger('click'); await flushPromises()
      expect(wrapper.get('.group-order-list').text()).toContain('分组 #99（暂不可用）')
      auth.isAdmin = false; await flushPromises()
      finish([{ id: 99, name: '管理员私有分组' }]); await flushPromises()
      expect(wrapper.find('.group-order-settings').exists()).toBe(false)
      expect(wrapper.text()).not.toContain('管理员私有分组')
    } finally { wrapper.unmount() }
  })

  it('keeps distinct rounds of one model stable when a new round arrives and opens the exact older artwork', async () => {
    const rounds = Array.from({ length: 5 }, (_, i) => ({
      ...item(1, 105 - i), round_number: 5 - i, history_count: 5
    }))
    api.list.mockResolvedValue({ items: [...rounds, { ...item(2, 201), model_id: 'gpt-other', round_number: 1 }], total: 1, page: 1, page_size: 24, groups: [] })
    api.result.mockImplementation(async (id: number) => result(id))
    const warning = vi.spyOn(console, 'warn').mockImplementation(() => {})
    const wrapper = await view()
    try {
      await chooseLayout(wrapper, '横向浏览')
      expect(wrapper.findAll('.model-artwork')).toHaveLength(6)
      expect(wrapper.findAll('.round-label').slice(0, 5).map(label => label.text())).toEqual(['第 5 轮', '第 4 轮', '第 3 轮', '第 2 轮', '第 1 轮'])
      const keptCard = wrapper.findAll('.model-artwork')[0]!.element
      await wrapper.findAll('.model-artwork')[4]!.get('.artwork-preview').trigger('click')
      await flushPromises()
      expect(wrapper.get('[role="dialog"]').findComponent({ name: 'PelicanLazyArtwork' }).props('resultId')).toBe(101)
      // The same model remains, but round one's removal must close its dialog.
      api.list.mockResolvedValueOnce({ items: [{ ...item(1, 106), round_number: 6, history_count: 5 }, ...rounds.slice(0, 4)], total: 1, page: 1, page_size: 24, groups: [] })
      await wrapper.get('.refresh-button').trigger('click'); await flushPromises()
      expect(wrapper.findAll('.model-artwork')).toHaveLength(5)
      expect(wrapper.findAll('.model-artwork')[1]!.element).toBe(keptCard)
      expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
      expect(warning.mock.calls.flat().join(' ')).not.toContain('Duplicate keys')
    } finally { wrapper.unmount() }
  })

  it('filters all retained rounds of a model and keeps the running round separate from its successes', async () => {
    api.list.mockResolvedValue({
      items: [
        { ...item(0, 0), status: 'running', artwork_result_id: null, round_number: 6 },
        ...Array.from({ length: 5 }, (_, i) => ({ ...item(1, 105 - i), round_number: 5 - i })),
        { ...item(2, 201), model_id: 'gpt-other', round_number: 1 }
      ], total: 1, page: 1, page_size: 24, groups: []
    })
    const wrapper = await view()
    try {
      await chooseLayout(wrapper, '横向浏览')
      await wrapper.findAll('.model-filter').find(button => button.text().includes('gpt-test'))!.trigger('click')
      expect(wrapper.findAll('.model-artwork')).toHaveLength(6)
      expect(wrapper.findAll('.status.running')).toHaveLength(1)
      expect(wrapper.findAll('.status.success')).toHaveLength(5)
      await wrapper.get('select[aria-label="筛选状态"]').setValue('running')
      expect(wrapper.findAll('.model-artwork')).toHaveLength(1)
      expect(wrapper.get('.round-label').text()).toBe('第 6 轮')
    } finally { wrapper.unmount() }
  })

  it('replays running placeholders independently even though their result IDs are both zero', async () => {
    api.list.mockResolvedValue({
      items: [
        { ...item(1, 0), status: 'running', artwork_result_id: 105, round_number: 6 },
        { ...item(2, 0), status: 'running', model_id: 'gpt-other', artwork_result_id: 201, round_number: 8 }
      ], total: 1, page: 1, page_size: 24, groups: []
    })
    api.result.mockImplementation(async (id: number) => result(id))
    const wrapper = await view()
    try {
      await wrapper.findAll('.model-artwork')[0]!.get('button[aria-label="重新播放"]').trigger('click')
      const previews = wrapper.findAllComponents({ name: 'PelicanLazyArtwork' })
      expect(previews[0]!.props('replayKey')).toBe(1)
      expect(previews[1]!.props('replayKey')).toBe(0)
    } finally { wrapper.unmount() }
  })

  it('updates multi-round rail navigation after the click event has finished', async () => {
    vi.useFakeTimers()
    const wrapper = await view()
    try {
      await chooseLayout(wrapper, '横向浏览')
      const rail = wrapper.get('.rail').element as HTMLElement
      Object.defineProperties(rail, {
        clientWidth: { configurable: true, value: 500 },
        scrollWidth: { configurable: true, value: 1500 },
        scrollBy: { configurable: true, value: ({ left }: ScrollToOptions) => { rail.scrollLeft += left || 0 } }
      })
      await wrapper.get('.rail').trigger('scroll')
      await flushFrame()
      await wrapper.get('button[aria-label="向后浏览授权组"]').trigger('click')
      await vi.advanceTimersByTimeAsync(180)
      await flushFrame()
      expect(rail.scrollLeft).toBe(425)
      expect(wrapper.get('button[aria-label="向前浏览授权组"]').attributes('disabled')).toBeUndefined()
    } finally { wrapper.unmount(); vi.useRealTimers() }
  })

  it('coalesces rail scroll and resize work and cancels the queued frame and navigation timer on unmount', async () => {
    vi.useFakeTimers()
    api.list.mockResolvedValue({ items: [item(1), { ...item(2), group_id: 4, group_name: '另一组' }], total: 2, page: 1, groups: [] })
    const wrapper = await view()
    try {
      await chooseLayout(wrapper, '横向浏览')
      await flushFrame()
      const rail = wrapper.get('.rail').element as HTMLElement
      const width = vi.fn(() => 500)
      const otherWidth = vi.fn(() => 500)
      Object.defineProperty(wrapper.findAll('.rail')[1]!.element, 'clientWidth', { configurable: true, get: otherWidth })
      Object.defineProperties(rail, {
        clientWidth: { configurable: true, get: width },
        scrollWidth: { configurable: true, value: 1500 },
        scrollBy: { configurable: true, value: ({ left }: ScrollToOptions) => { rail.scrollLeft += left || 0 } }
      })
      for (let i = 0; i < 12; i++) rail.dispatchEvent(new Event('scroll'))
      await flushFrame()
      expect(width).toHaveBeenCalledTimes(1)
      expect(otherWidth).not.toHaveBeenCalled()
      width.mockClear()
      for (let i = 0; i < 12; i++) {
        rail.dispatchEvent(new Event('scroll'))
        window.dispatchEvent(new Event('resize'))
      }
      expect(width).not.toHaveBeenCalled()
      await flushFrame()
      expect(width).toHaveBeenCalledTimes(1)
      expect(otherWidth).toHaveBeenCalledTimes(1)
      await wrapper.get('button[aria-label="向后浏览授权组"]').trigger('click')
      window.dispatchEvent(new Event('resize'))
      const queued = [...frames.values()]
      expect(queued.length).toBeGreaterThan(0)
      wrapper.unmount()
      width.mockClear()
      expect(frames.size).toBe(0)
      queued.forEach(callback => callback(32))
      await vi.advanceTimersByTimeAsync(200)
      await flushFrame()
      expect(width).not.toHaveBeenCalled()
    } finally { if (wrapper.exists()) wrapper.unmount(); vi.useRealTimers() }
  })

  it('shows running rounds and focuses search with slash', async () => {
    api.list.mockResolvedValue({
      items: [{ ...item(1), status: 'running', artwork_result_id: null, round_number: 4 }],
      total: 1, page: 1, page_size: 24, groups: []
    })
    const wrapper = await view()
    try {
      expect(wrapper.get('.status.running').text()).toContain('生成中')
      expect(wrapper.get('.art-placeholder.running').text()).toContain('正在生成本轮作品')
      expect(wrapper.get('.round-label').text()).toBe('第 4 轮')
      expect(wrapper.get('.artwork-shell .round-label').text()).toBe('第 4 轮')
      expect(wrapper.find('.card-copy .round-label').exists()).toBe(false)
      document.dispatchEvent(new KeyboardEvent('keydown', { key: '/', bubbles: true }))
      expect(document.activeElement).toBe(wrapper.get('.search-box input').element)
    } finally { wrapper.unmount() }
  })

  it('keeps unsaved plans during profile refresh and pauses polling', async () => {
    vi.useFakeTimers()
    const wrapper = await view()
    try {
      await wrapper.get('select[aria-label="自动刷新间隔"]').setValue('15')
      await wrapper.findAll('button').find(button => button.text() === '管理测试计划')!.trigger('click'); await flushPromises()
      await wrapper.findAll('button').find(button => button.text() === '新建计划')!.trigger('click')
      await wrapper.get('input[aria-label="间隔分钟"]').setValue('123')
      const calls = api.list.mock.calls.length
      auth.user = { id: 1 }; await flushPromises()
      await vi.advanceTimersByTimeAsync(30_000); await flushPromises()
      expect(wrapper.get('input[aria-label="间隔分钟"]').element).toHaveProperty('value', '123')
      expect(api.list).toHaveBeenCalledTimes(calls)
    } finally { wrapper.unmount(); vi.useRealTimers() }
  })

  it('preserves previews after network failures and new failed attempts', async () => {
    const wrapper = await view()
    const preview = wrapper.get('.artwork-preview').element
    const requests = api.result.mock.calls.length
    api.list.mockRejectedValueOnce(new Error('Network Error'))
    await wrapper.get('.refresh-button').trigger('click'); await flushPromises()
    expect(wrapper.get('.artwork-preview').element).toBe(preview)
    api.list.mockResolvedValueOnce({ items: [{ ...item(27131, 999), status: 'failed', artwork_result_id: 27131 }], total: 1, page: 1, page_size: 24, groups: [] })
    await wrapper.get('.refresh-button').trigger('click'); await flushPromises()
    expect(wrapper.get('.artwork-preview').exists()).toBe(true)
    expect(wrapper.get('.status.failed').text()).toContain('生成失败')
    expect(api.result).toHaveBeenCalledTimes(requests)
    wrapper.unmount()
  })

  it('requests page two and resets to page one when filtering', async () => {
    api.list.mockImplementation(async (params: { page: number; page_size: number }) => ({ items: [item(27130 + params.page)], total: 12, page: params.page, page_size: params.page_size, groups: [{ id: 3, name: '授权组' }] }))
    const wrapper = await view()
    await wrapper.get('select[aria-label="每页条数"]').setValue('6')
    await wrapper.findAll('button').find(button => button.text() === '下一页')!.trigger('click')
    await flushPromises()
    expect(api.list).toHaveBeenLastCalledWith(expect.objectContaining({ page: 2, page_size: 6 }), expect.any(AbortSignal))
    await wrapper.get('select[aria-label="筛选分组"]').setValue('3')
    await flushPromises()
    expect(api.list).toHaveBeenLastCalledWith(expect.objectContaining({ group_id: 3, account_id: undefined, page: 1, page_size: 6 }), expect.any(AbortSignal))
  })

  it('preserves cards and scroll position on automatic refresh, but resets both when the query changes', async () => {
    vi.useFakeTimers()
    const wrapper = await view()
    try {
      const region = wrapper.get('.results-region').element as HTMLElement
      Object.defineProperty(region, 'scrollTop', { configurable: true, writable: true, value: 84 })
      expect(wrapper.find('.artwork-preview').exists()).toBe(true)
      const artworkRequestsBeforeRefresh = api.result.mock.calls.length

      await wrapper.get('select[aria-label="自动刷新间隔"]').setValue('15')
      await vi.advanceTimersByTimeAsync(15_000); await flushPromises()
      expect(region.scrollTop).toBe(84)
      expect(wrapper.find('.artwork-preview').exists()).toBe(true)
      expect(api.result).toHaveBeenCalledTimes(artworkRequestsBeforeRefresh)

      api.list.mockResolvedValue({ items: [{ ...item(27131, 999), artwork_result_id: 888 }], total: 1, page: 1, page_size: 24, groups: [{ id: 3, name: '授权组' }] })
      await vi.advanceTimersByTimeAsync(15_000); await flushPromises()
      expect(region.scrollTop).toBe(84)
      expect(api.result).toHaveBeenLastCalledWith(888, expect.any(AbortSignal))

      await wrapper.get('select[aria-label="筛选分组"]').setValue('3'); await flushPromises()
      expect(region.scrollTop).toBe(0)
    } finally {
      wrapper.unmount()
      vi.useRealTimers()
    }
  })

  it('clears previously accessible artwork when a refresh fails', async () => {
    const wrapper = await view()
    expect(wrapper.find('.artwork-preview').exists()).toBe(true)
    api.list.mockRejectedValueOnce(Object.assign(new Error('权限已变更'), { status: 403 }))
    await wrapper.get('.refresh-button').trigger('click'); await flushPromises()
    expect(wrapper.find('.artwork-preview').exists()).toBe(false)
    expect(wrapper.text()).toContain('权限已变更')
  })

  it('drops an old list response after the authenticated user changes', async () => {
    let resolveOld!: (value: { items: ReturnType<typeof item>[]; total: number; page: number; page_size: number; groups: { id: number; name: string }[] }) => void
    const wrapper = await view()
    api.list.mockImplementationOnce(() => new Promise(inner => { resolveOld = inner }))
    await wrapper.get('.refresh-button').trigger('click')
    auth.user = { id: 2 }; await nextTick(); await flushPromises()
    resolveOld({ items: [item(99999)], total: 1, page: 1, page_size: 24, groups: [{ id: 3, name: '授权组' }] }); await flushPromises()
    expect(wrapper.text()).not.toContain('#99999')
  })

  it('keeps a failed admin form submission editable', async () => {
    api.create.mockRejectedValueOnce(new Error('保存失败'))
    const wrapper = await view()
    await wrapper.findAll('.admin-toggle')[1].trigger('click'); await flushPromises()
    await wrapper.findAll('button').find(button => button.text() === '新建计划')!.trigger('click')
    await wrapper.get('select[aria-label="分组"]').setValue('3')
    await flushPromises()
    await wrapper.get('input[aria-label="gpt-kept"]').setValue(true)
    await wrapper.get('form').trigger('submit'); await flushPromises()
    expect(wrapper.text()).toContain('保存失败')
    expect((wrapper.get('input[aria-label="gpt-kept"]').element as HTMLInputElement).checked).toBe(true)
    await wrapper.get('.editor-panel').findAll('button').find(button => button.text() === '取消')!.trigger('click'); await flushPromises()
    await wrapper.get('[role="dialog"] button[aria-label="close"]').trigger('click'); await flushPromises()
  })

  it('opens settings inside a separate dialog, closes it and reloads saved settings on reopen', async () => {
    const wrapper = await view()
    try {
      expect(wrapper.find('.settings-editor').exists()).toBe(false)
      await wrapper.findAll('.admin-toggle')[0]!.trigger('click'); await flushPromises()
      expect(wrapper.get('.settings-editor').element.closest('[role="dialog"]')).not.toBeNull()
      expect(wrapper.findAll('.admin-toggle')[0]!.text()).toBe('管理页面设置')
      await wrapper.get('input[aria-label="页面名称"]').setValue('未保存草稿')
      await wrapper.get('[role="dialog"] button[aria-label="close"]').trigger('click'); await flushPromises()
      expect(wrapper.find('.settings-editor').exists()).toBe(false)
      expect(api.saveSettings).not.toHaveBeenCalled()
      await wrapper.findAll('.admin-toggle')[0]!.trigger('click'); await flushPromises()
      expect(wrapper.get('input[aria-label="页面名称"]').element).toHaveProperty('value', '鹈鹕测试')
      expect(wrapper.findAll('.pelican-card')).toHaveLength(1)
    } finally { wrapper.unmount() }
  })

  it('blocks closing settings during save and keeps a failed draft in the dialog', async () => {
    let rejectSave!: (reason: Error) => void
    api.saveSettings.mockReturnValueOnce(new Promise((_, reject) => { rejectSave = reject }))
    const wrapper = await view()
    try {
      await wrapper.findAll('.admin-toggle')[0]!.trigger('click'); await flushPromises()
      await wrapper.get('input[aria-label="页面名称"]').setValue('保留草稿')
      await wrapper.findAll('button').find(button => button.text() === '保存设置')!.trigger('click')
      await wrapper.get('[role="dialog"] button[aria-label="close"]').trigger('click')
      expect(wrapper.find('.settings-editor').exists()).toBe(true)
      rejectSave(new Error('设置保存失败')); await flushPromises()
      expect(wrapper.get('.settings-editor').text()).toContain('设置保存失败')
      expect(wrapper.get('input[aria-label="页面名称"]').element).toHaveProperty('value', '保留草稿')
      await wrapper.get('[role="dialog"] button[aria-label="close"]').trigger('click')
      expect(wrapper.find('.settings-editor').exists()).toBe(false)
    } finally { wrapper.unmount() }
  })

  it('keeps the settings draft after a failed save and propagates a successful name', async () => {
    const wrapper = await view()
    await wrapper.findAll('.admin-toggle')[0].trigger('click'); await flushPromises()
    await wrapper.get('input[aria-label="页面名称"]').setValue('保留名称')
    api.saveSettings.mockRejectedValueOnce(new Error('设置保存失败'))
    await wrapper.findAll('button').find(button => button.text() === '保存设置')!.trigger('click'); await flushPromises()
    expect((wrapper.get('input[aria-label="页面名称"]').element as HTMLInputElement).value).toBe('保留名称')
    expect(wrapper.text()).toContain('设置保存失败')
    await wrapper.findAll('button').find(button => button.text() === '保存设置')!.trigger('click'); await flushPromises()
    expect(metadata.displayName).toBe('新页面名')
  })

  it('defaults old settings without radar to off and keeps the original toolbar and gallery', async () => {
    const wrapper = await view()
    try {
      expect(wrapper.find('.reference-scores').exists()).toBe(false)
      expect(wrapper.find('.toolbar').exists()).toBe(true)
      expect(wrapper.findAll('.pelican-card')).toHaveLength(1)
      expect(api.catalog).not.toHaveBeenCalled()
      await wrapper.findAll('.admin-toggle')[0]!.trigger('click'); await flushPromises()
      expect(wrapper.get('input[aria-label="启用第三方参考评分"]').element).toHaveProperty('checked', false)
      expect(wrapper.findAll('.reference-selection-list li')).toHaveLength(0)
      expect(api.catalog).toHaveBeenCalledOnce()
    } finally { wrapper.unmount() }
  })

  it('edits multiline prompts, reloads the pool and removes the first prompt without losing the next one', async () => {
    const original = { display_name: '测试', enabled: true, prompt: '第一题' }
    const second = '第二题\n保留换行'
    const saved = { ...original, extra_prompts: [second] }
    api.settings.mockResolvedValueOnce(original).mockResolvedValueOnce(saved)
    api.saveSettings.mockResolvedValueOnce(saved).mockResolvedValueOnce({ ...original, prompt: second })
    const wrapper = await view()
    const button = (label: string) => wrapper.findAll('button').find(item => item.text() === label)!
    const open = async () => { await wrapper.findAll('.admin-toggle')[0]!.trigger('click'); await flushPromises() }
    try {
      await open()
      await button('添加提示词').trigger('click')
      await wrapper.get('textarea[aria-label="测试提示词 2"]').setValue('  ')
      expect(button('保存设置').attributes('disabled')).toBeDefined()
      await wrapper.get('textarea[aria-label="测试提示词 2"]').setValue(second)
      await button('保存设置').trigger('click'); await flushPromises()
      expect(api.saveSettings).toHaveBeenLastCalledWith(expect.objectContaining(saved))
      await open()
      await wrapper.get('button[aria-label="删除提示词 1"]').trigger('click')
      expect(wrapper.get('textarea[aria-label="测试提示词 1"]').element).toHaveProperty('value', second)
      expect(saved.extra_prompts).toEqual([second])
      await button('保存设置').trigger('click'); await flushPromises()
      expect(api.saveSettings).toHaveBeenLastCalledWith(expect.objectContaining({ prompt: second, extra_prompts: [] }))
    } finally { wrapper.unmount() }
  })

  it('preserves radar draft on save failure, preserves radar on restore defaults, and refreshes scores only after save succeeds', async () => {
    const radar = { enabled: true, selections: [{ model: 'unknown-custom-model', effort: 'ultra' }] }
    api.settings.mockResolvedValue({ display_name: '原页面', prompt: '原提示词', enabled: false, radar })
    api.saveSettings.mockResolvedValue({ display_name: '鹈鹕测试', prompt: '默认提示词', enabled: true, radar })
    api.reference.mockResolvedValue({ enabled: true, status: 'ready', items: [{ model: 'unknown-custom-model', display_name: 'unknown-custom-model', effort: 'ultra', status: 'not_recorded', score: null }] })
    const wrapper = await view()
    try {
      const section = wrapper.get('.reference-scores').element
      expect(section.compareDocumentPosition(wrapper.get('.toolbar').element) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
      await wrapper.findAll('.admin-toggle')[0]!.trigger('click'); await flushPromises()
      await wrapper.get('input[aria-label="参考模型 1"]').setValue('new-custom-model')
      const referenceCalls = api.reference.mock.calls.length
      api.saveSettings.mockRejectedValueOnce(new Error('设置保存失败'))
      await wrapper.findAll('button').find(button => button.text() === '保存设置')!.trigger('click'); await flushPromises()
      expect(wrapper.get('input[aria-label="参考模型 1"]').element).toHaveProperty('value', 'new-custom-model')
      expect(api.reference).toHaveBeenCalledTimes(referenceCalls)
      await wrapper.findAll('button').find(button => button.text() === '恢复默认')!.trigger('click')
      expect(wrapper.get('input[aria-label="页面名称"]').element).toHaveProperty('value', '鹈鹕测试')
      expect(wrapper.get('input[aria-label="参考模型 1"]').element).toHaveProperty('value', 'new-custom-model')
      expect(wrapper.get('input[aria-label="启用第三方参考评分"]').element).toHaveProperty('checked', true)
      await wrapper.findAll('button').find(button => button.text() === '保存设置')!.trigger('click'); await flushPromises()
      expect(api.saveSettings).toHaveBeenLastCalledWith(expect.objectContaining({ enabled: true, radar: { enabled: true, selections: [{ model: 'new-custom-model', effort: 'ultra' }] } }))
      expect(api.reference).toHaveBeenCalledTimes(referenceCalls + 1)
    } finally { wrapper.unmount() }
  })

  it('keeps ordinary results usable when reference requests fail and blocks late scores after role change', async () => {
    let resolveReference!: (value: unknown) => void
    api.reference.mockReturnValueOnce(new Promise(resolve => { resolveReference = resolve }))
    const wrapper = await view()
    try {
      auth.isAdmin = false
      await flushPromises()
      resolveReference({ enabled: true, status: 'ready', items: [{ model: 'late-private', effort: 'high', display_name: 'late-private', status: 'available', score: 100 }] })
      await flushPromises()
      expect(wrapper.text()).not.toContain('late-private')
      expect(api.catalog).not.toHaveBeenCalled()
      auth.isAdmin = true
      api.reference.mockRejectedValue(new Error('internal origin error'))
      await flushPromises()
      expect(wrapper.findAll('.pelican-card')).toHaveLength(1)
      expect(wrapper.text()).toContain('参考评分暂时不可用')
      expect(wrapper.text()).not.toContain('internal origin error')
    } finally { wrapper.unmount() }
  })

  it('keeps cards compact and shows the current skipped status', async () => {
    api.list.mockResolvedValue({ items: [{ ...item(27131), status: 'skipped', error_message: 'account_scheduling_disabled' }, { ...item(27132), status: 'skipped', error_message: 'account unavailable' }, { ...item(27133), status: 'skipped', error_message: 'daily_call_limit_reached' }, { ...item(27134), status: 'skipped', error_message: 'quota_reservation_failed' }, { ...item(27135), status: 'skipped', error_message: 'model_unsupported' }, { ...item(27136), status: 'skipped', error_message: 'account_model_not_allowed' }, { ...item(27137), status: 'skipped', error_message: 'model_not_html_capable' }], total: 7, page: 1, page_size: 24, groups: [{ id: 3, name: '授权组' }] })
    const wrapper = await view()
    const card = wrapper.get('.pelican-card')
    expect(card.text()).toContain('gpt-test')
    expect(card.text()).not.toContain('测试于')
    expect(card.text()).not.toContain('本次耗时')
    expect(card.find('.result-row').exists()).toBe(false)
    expect(card.text()).not.toContain('阈值')
    expect(card.text()).not.toContain('账号已关闭调度')
    expect(card.text()).toContain('本轮已跳过')
    expect(card.get('.group-heading .history-count').text()).toBe('')
  })

  it('opens retained artwork without an extra previous-success caption', async () => {
    api.list.mockResolvedValue({ items: [{ ...item(27131), status: 'skipped', result_id: 101, artwork_result_id: 88 }], total: 1, page: 1, page_size: 24, groups: [{ id: 3, name: '授权组' }] })
    api.result.mockResolvedValue(result(88))
    const wrapper = await view()
    expect(wrapper.text()).not.toContain('上次成功作品')
    expect(wrapper.get('.result-card .status').text()).toBe('本轮已跳过')
    const preview = wrapper.get('.artwork-preview')
    await preview.trigger('click'); await flushPromises()
    expect(api.result).toHaveBeenLastCalledWith(88, expect.any(AbortSignal))
    expect(wrapper.text()).toContain('成功作品')
  })

  it('keeps plan controls hidden for ordinary users', async () => {
    auth.isAdmin = false
    const wrapper = await view()
    expect(wrapper.text()).not.toContain('管理测试计划')
    expect(api.plans).not.toHaveBeenCalled()
  })

  const editablePlan = { id: 7, group_id: 3, group_name: '授权组', model_id: 'gpt-kept', preferred_account_ids: [22, 11], interval_minutes: 30, enabled: false, max_results: 20, min_chars: 9366, daily_call_limit: 0, failure_pause_threshold: 0, retention_days: 0, daily_calls_used: 0, usage_day: '', consecutive_failed_runs: 0, pause_reason: '', estimated_calls_per_run: 1, last_run_calls: 0, created_at: '', updated_at: '' }
  function deferred<T>() {
    let resolve!: (value: T) => void
    let reject!: (reason: Error) => void
    const promise = new Promise<T>((yes, no) => { resolve = yes; reject = no })
    return { promise, resolve, reject }
  }
  async function openPlanEditor(wrapper: ReturnType<typeof mount>) {
    await wrapper.findAll('button').find(button => button.text() === '管理测试计划')!.trigger('click')
    await flushPromises()
    expect(wrapper.find('.editor-panel').exists()).toBe(false)
    await wrapper.findAll('button').find(button => button.text() === '编辑')!.trigger('click')
    await flushPromises()
    expect(wrapper.find('.editor-panel').exists()).toBe(true)
  }
  function configureEditablePlan() {
    api.plans.mockResolvedValue([editablePlan])
    api.accounts.mockResolvedValue([{ id: 11, name: '账号甲' }, { id: 22, name: '账号乙' }])
  }

  it('opens the plan list on every visit and only creates or edits after an explicit action', async () => {
    const pending = deferred<object[]>()
    api.plans.mockReturnValueOnce(pending.promise)
    const wrapper = await view()
    try {
      const open = async () => {
        await wrapper.findAll('button').find(button => button.text() === '管理测试计划')!.trigger('click')
        await flushPromises()
      }
      await open()
      expect(wrapper.find('.editor-panel').exists()).toBe(false)
      expect(wrapper.text()).toContain('加载中')
      pending.resolve([]); await flushPromises()
      expect(wrapper.find('.editor-panel').exists()).toBe(false)
      expect(wrapper.text()).toContain('还没有测试计划')
      await wrapper.findAll('button').find(button => button.text() === '新建计划')!.trigger('click')
      expect(wrapper.get('button[type="submit"]').text()).toBe('新建计划')
      await wrapper.findAll('button').find(button => button.text() === '返回计划列表')!.trigger('click')
      await wrapper.get('[role="dialog"] > button[aria-label="close"]').trigger('click')
      configureEditablePlan()
      await open()
      expect(wrapper.find('.editor-panel').exists()).toBe(false)
      expect(wrapper.get('.plan-card').text()).toContain('授权组')
      await wrapper.findAll('button').find(button => button.text() === '编辑')!.trigger('click')
      await flushPromises()
      expect((wrapper.get('select[aria-label="当前计划"]').element as HTMLSelectElement).value).toBe('7')
      expect(wrapper.get('button[type="submit"]').text()).toBe('保存计划')
      expect(api.create).not.toHaveBeenCalled()
      expect(api.update).not.toHaveBeenCalled()
    } finally { wrapper.unmount() }
  })

  it('blocks duplicate submits and every close path during save, retaining the failed draft inside the editor', async () => {
    configureEditablePlan()
    const pending = deferred<object>()
    api.update.mockReturnValueOnce(pending.promise)
    const wrapper = await view()
    try {
      await openPlanEditor(wrapper)
      await wrapper.get('input[aria-label="间隔分钟"]').setValue('123')
      const panel = wrapper.getComponent(PelicanPlansPanel)
      // Two events before Vue propagates the busy prop exercise the parent's synchronous guard.
      panel.vm.$emit('save', 7, { ...editablePlan, preferred_account_ids: [22, 11] })
      panel.vm.$emit('save', 7, { ...editablePlan, preferred_account_ids: [11] })
      await nextTick()
      expect(api.update).toHaveBeenCalledTimes(1)
      expect(api.update).toHaveBeenCalledWith(7, expect.objectContaining({ preferred_account_ids: [22, 11] }))
      for (const close of wrapper.findAll('[role="dialog"] > button[aria-label="close"]')) await close.trigger('click')
      await wrapper.get('.editor-panel').findAll('button').find(button => button.text() === '取消')!.trigger('click')
      expect(wrapper.findAll('[role="dialog"]')).toHaveLength(2)
      expect(wrapper.get('.form-fields').attributes('disabled')).toBeDefined()
      pending.reject(new Error('计划保存失败'))
      await flushPromises()
      expect(wrapper.get('.editor-panel [role="alert"]').text()).toContain('计划保存失败')
      expect((wrapper.get('input[aria-label="间隔分钟"]').element as HTMLInputElement).value).toBe('123')
      expect(wrapper.findAll('.preferred-accounts li span').map(row => row.text())).toEqual(['1. 账号乙 · #22', '2. 账号甲 · #11'])
      expect(wrapper.get('button[type="submit"]').attributes('disabled')).toBeUndefined()
      await wrapper.get('form').trigger('submit'); await flushPromises()
      expect(api.update).toHaveBeenCalledTimes(2)
      expect(wrapper.find('.editor-panel').exists()).toBe(false)
    } finally { wrapper.unmount() }
  })

  it('closes the matching editor after save even if list refresh fails and shows refresh failure separately', async () => {
    configureEditablePlan()
    const wrapper = await view()
    try {
      await openPlanEditor(wrapper)
      api.plans.mockRejectedValueOnce(new Error('列表断线'))
      await wrapper.get('form').trigger('submit'); await flushPromises()
      expect(wrapper.find('.editor-panel').exists()).toBe(false)
      expect(wrapper.get('.pelican-plans [role="alert"]').text()).toBe('计划已保存，但列表刷新失败：列表断线')
      expect(wrapper.findAll('[role="dialog"]')).toHaveLength(1)
      await wrapper.findAll('button').find(button => button.text() === '编辑')!.trigger('click'); await flushPromises()
      expect(wrapper.find('.editor-panel [role="alert"]').exists()).toBe(false)
    } finally { wrapper.unmount() }
  })

  it.each(['success', 'failure'])('ignores old mutation callbacks after identity change and same-group reopen (%s)', async outcome => {
    configureEditablePlan()
    const pending = deferred<object>()
    api.update.mockReturnValueOnce(pending.promise)
    const wrapper = await view()
    try {
      await openPlanEditor(wrapper)
      await wrapper.get('form').trigger('submit')
      auth.user = { id: 2 }; await flushPromises()
      await openPlanEditor(wrapper)
      await wrapper.get('input[aria-label="间隔分钟"]').setValue('345')
      const requests = api.plans.mock.calls.length
      if (outcome === 'success') pending.resolve({})
      else pending.reject(new Error('旧保存失败'))
      await flushPromises()
      expect(api.plans).toHaveBeenCalledTimes(requests)
      expect(wrapper.find('.editor-panel').exists()).toBe(true)
      expect((wrapper.get('input[aria-label="间隔分钟"]').element as HTMLInputElement).value).toBe('345')
      expect(wrapper.text()).not.toContain('旧保存失败')
      expect(wrapper.get('button[type="submit"]').attributes('disabled')).toBeUndefined()
    } finally { wrapper.unmount() }
  })

  it.each(['success', 'failure'])('ignores stale plan-list callbacks after closing and reopening (%s)', async outcome => {
    const pending = deferred<object[]>()
    api.plans.mockReturnValueOnce(pending.promise)
    const wrapper = await view()
    try {
      await wrapper.findAll('button').find(button => button.text() === '管理测试计划')!.trigger('click')
      await flushPromises()
      await wrapper.get('[role="dialog"] > button[aria-label="close"]').trigger('click')
      configureEditablePlan()
      await openPlanEditor(wrapper)
      if (outcome === 'success') pending.resolve([{ ...editablePlan, group_name: '旧列表' }])
      else pending.reject(new Error('旧列表失败'))
      await flushPromises()
      expect(wrapper.text()).not.toContain('旧列表')
      expect(wrapper.get('.plan-card').text()).toContain('授权组')
      expect(wrapper.find('.editor-panel').exists()).toBe(true)
    } finally { wrapper.unmount() }
  })

  it('ignores a mutation that resolves after view unmount', async () => {
    configureEditablePlan()
    const pending = deferred<object>()
    api.update.mockReturnValueOnce(pending.promise)
    const wrapper = await view()
    await openPlanEditor(wrapper)
    await wrapper.get('form').trigger('submit')
    const requests = api.plans.mock.calls.length
    wrapper.unmount()
    pending.resolve({}); await flushPromises()
    expect(api.plans).toHaveBeenCalledTimes(requests)
  })

  it('does not let an old failed save clear the busy state or error of a newer session', async () => {
    configureEditablePlan()
    const oldSave = deferred<object>()
    const newSave = deferred<object>()
    api.update.mockReturnValueOnce(oldSave.promise).mockReturnValueOnce(newSave.promise)
    const wrapper = await view()
    try {
      await openPlanEditor(wrapper)
      await wrapper.get('form').trigger('submit')
      auth.user = { id: 2 }; await flushPromises()
      await openPlanEditor(wrapper)
      await wrapper.get('input[aria-label="间隔分钟"]').setValue('234')
      await wrapper.get('form').trigger('submit')
      oldSave.reject(new Error('旧会话失败')); await flushPromises()
      expect(wrapper.get('button[type="submit"]').attributes('disabled')).toBeDefined()
      expect(wrapper.find('.editor-panel [role="alert"]').exists()).toBe(false)
      await wrapper.get('[role="dialog"] > button[aria-label="close"]').trigger('click')
      expect(wrapper.findAll('[role="dialog"]')).toHaveLength(2)
      newSave.reject(new Error('本次保存失败')); await flushPromises()
      expect(wrapper.get('.editor-panel [role="alert"]').text()).toBe('本次保存失败')
      expect((wrapper.get('input[aria-label="间隔分钟"]').element as HTMLInputElement).value).toBe('234')
      expect(wrapper.get('button[type="submit"]').attributes('disabled')).toBeUndefined()
    } finally { wrapper.unmount() }
  })

  it('uses real nested BaseDialogs for Escape, z-index, focus return and the surviving body scroll lock', async () => {
    configureEditablePlan()
    const pending = deferred<object>()
    api.update.mockReturnValueOnce(pending.promise)
    const host = document.createElement('div')
    document.body.append(host)
    const wrapper = mount(PelicanTestsView, { attachTo: host, global: { stubs: { ...stubs, BaseDialog: false, teleport: false } } })
    try {
      await flushPromises()
      const outerOpener = wrapper.findAll('button').find(button => button.text() === '管理测试计划')!
      outerOpener.element.focus()
      await outerOpener.trigger('click'); await flushPromises()
      const body = new DOMWrapper(document.body)
      expect(body.findAll('.modal-overlay')).toHaveLength(1)
      expect(body.find('.editor-panel').exists()).toBe(false)
      const outerBody = body.get('.modal-body').element
      Object.defineProperty(outerBody, 'scrollTop', { configurable: true, writable: true, value: 160 })
      const editButton = body.findAll('button').find(button => button.text() === '编辑')!
      editButton.element.focus()
      await editButton.trigger('click'); await flushPromises()
      expect(body.findAll('.modal-overlay')).toHaveLength(2)
      expect((body.get('select[aria-label="当前计划"]').element as HTMLSelectElement).value).toBe('7')
      expect(body.findAll('.modal-overlay')[1]!.attributes('style')).toContain('z-index: 60')
      expect(body.get('.editor-panel').classes()).toContain('pelican-plans')
      expect(outerBody.scrollTop).toBe(160)
      await body.findAll('.modal-header button')[0]!.trigger('click')
      expect(body.findAll('.modal-overlay')).toHaveLength(2)
      await body.get('form').trigger('submit')
      document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
      await body.findAll('.modal-header button')[1]!.trigger('click')
      await flushPromises()
      expect(body.findAll('.modal-overlay')).toHaveLength(2)
      pending.reject(new Error('保存被拒绝')); await flushPromises()
      expect(body.get('.editor-panel [role="alert"]').text()).toContain('保存被拒绝')
      document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
      await flushPromises()
      expect(body.findAll('.modal-overlay')).toHaveLength(1)
      expect(body.find('.editor-panel').exists()).toBe(false)
      expect(document.body.classList.contains('modal-open')).toBe(true)
      expect(document.activeElement).toBe(editButton.element)
      expect(outerBody.scrollTop).toBe(160)
      document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
      await flushPromises()
      expect(body.findAll('.modal-overlay')).toHaveLength(0)
      expect(document.body.classList.contains('modal-open')).toBe(false)
      expect(document.activeElement).toBe(outerOpener.element)
    } finally { wrapper.unmount(); host.remove() }
  })

  it('resumes only a paused plan and makes cleanup cancellable before confirming it', async () => {
    api.plans.mockResolvedValue([{ id: 7, group_id: 3, group_name: '授权组', model_id: 'gpt-kept', interval_minutes: 30, enabled: false, max_results: 20, min_chars: 9366, daily_call_limit: 5, failure_pause_threshold: 2, retention_days: 7, daily_calls_used: 2, usage_day: '2026-09-17', consecutive_failed_runs: 2, pause_reason: 'consecutive_failures', estimated_calls_per_run: 1, last_run_calls: 1, created_at: '', updated_at: '' }])
    const wrapper = await view()
    await wrapper.findAll('.admin-toggle')[1].trigger('click'); await flushPromises()
    await wrapper.findAll('button').find(button => button.text() === '恢复计划')!.trigger('click'); await flushPromises()
    expect(api.resume).toHaveBeenCalledWith(7)
    await wrapper.findAll('button').find(button => button.text() === '清理失败/跳过记录')!.trigger('click'); await flushPromises()
    expect(wrapper.text()).toContain('将永久删除该计划的失败和已跳过记录')
    await wrapper.findAll('button').find(button => button.text() === '取消')!.trigger('click'); await flushPromises()
    expect(api.cleanup).not.toHaveBeenCalled()
    await wrapper.findAll('button').find(button => button.text() === '按保留规则清理')!.trigger('click'); await flushPromises()
    await wrapper.findAll('button').find(button => button.text() === '确认清理')!.trigger('click'); await flushPromises()
    expect(api.cleanup).toHaveBeenCalledWith(7, 'expired')
    expect(wrapper.text()).toContain('已删除 2 条过期记录')
  })
})
