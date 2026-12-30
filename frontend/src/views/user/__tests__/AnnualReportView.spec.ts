import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { reactive, ref } from 'vue'
import en from '@/i18n/locales/en/usage'
import zh from '@/i18n/locales/zh/usage'
import type { UserAnnualReport } from '@/api/usage'
import AnnualReportView from '../AnnualReportView.vue'
import { drawAnnualReportPoster, loadPosterGroupQr, type PosterContent } from '../annualReportPoster'

const stubs = vi.hoisted(() => ({ getAnnualReport: vi.fn(), getAffiliateDetail: vi.fn() }))
vi.mock('@/api/usage', () => ({ getAnnualReport: stubs.getAnnualReport }))
vi.mock('@/api/user', () => ({ default: { getAffiliateDetail: stubs.getAffiliateDetail } }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<div><slot /></div>' } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => store }))
vi.mock('vue-i18n', async (load) => ({
  ...(await load<typeof import('vue-i18n')>()), useI18n: () => ({ t, locale })
}))
vi.mock('../annualReportPoster', async (load) => ({
  ...(await load<typeof import('../annualReportPoster')>()), drawAnnualReportPoster: vi.fn(), loadPosterGroupQr: vi.fn()
}))

const store = reactive({ siteName: '本站 QA', cachedPublicSettings: { affiliate_enabled: false } })
const locale = ref<'zh' | 'en'>('zh')
const messages = { zh, en }

function t(key: string, params: Record<string, string | number> = {}): string {
  const message = key.split('.').slice(1).reduce<unknown>((value, name) => (value as Record<string, unknown>)?.[name], messages[locale.value])
  return typeof message === 'string' ? message.replace(/\{(\w+)\}/g, (match, name) => String(params[name] ?? match)) : key
}

const available: UserAnnualReport = {
  year: 2026,
  timezone: 'Asia/Shanghai',
  generated_at: '2026-12-23T19:00:00Z',
  masked_username: '星***',
  days_since_registration: 56,
  favorite_model: 'test-model',
  top_models: [{ model: 'test-model', requests: 10, tokens: 3_010_000 }],
  last_call_at: '2026-12-22T16:43:00Z',
  coverage: { start_date: '2026-12-01', end_date_exclusive: '2026-12-24', complete: false, status: 'partial' },
  summary: { requests: 1234, tokens: 3_010_000, input_tokens: 3_000_000, output_tokens: 10_000, cache_creation_tokens: 0, cache_read_tokens: 0, actual_cost: 137.58, active_days: 21, night_requests: 11 },
  monthly_trend: [
    { month: '2026-11', available: false, requests: 0, tokens: 0, actual_cost: 0 },
    { month: '2026-12', available: true, requests: 1234, tokens: 3_010_000, actual_cost: 137.58 }
  ],
  peak_days: [{ date: '2026-12-21', requests: 309, tokens: 200000, actual_cost: 89 }]
}
const empty: UserAnnualReport = {
  ...available, masked_username: null, days_since_registration: null, favorite_model: null, top_models: [], last_call_at: null,
  coverage: { start_date: '', end_date_exclusive: '', complete: false, status: 'partial' },
  summary: { requests: 0, tokens: 0, input_tokens: 0, output_tokens: 0, cache_creation_tokens: 0, cache_read_tokens: 0, actual_cost: 0, active_days: 0, night_requests: 0 },
  monthly_trend: [], peak_days: []
}
const wrappers: ReturnType<typeof mount>[] = []
const canvasMock = vi.mocked(drawAnnualReportPoster)
const groupQrMock = vi.mocked(loadPosterGroupQr)

async function view(data = available) {
  stubs.getAnnualReport.mockResolvedValue(data)
  const wrapper = mount(AnnualReportView, { attachTo: document.body })
  wrappers.push(wrapper)
  await flushPromises()
  return wrapper
}

function rendered(): PosterContent {
  const call = canvasMock.mock.lastCall
  if (!call) throw new Error('expected the poster to draw')
  return call[1]
}

beforeEach(() => {
  vi.clearAllMocks()
  groupQrMock.mockResolvedValue(null)
  locale.value = 'zh'
  store.cachedPublicSettings.affiliate_enabled = false
  stubs.getAffiliateDetail.mockResolvedValue({ aff_code: 'QA_CODE-2026' })
})

afterEach(() => {
  wrappers.splice(0).forEach((wrapper) => wrapper.unmount())
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

function readerLayout(wrapper: Awaited<ReturnType<typeof view>>, heights = Array(8).fill(500)) {
  const reader = wrapper.get('.annual-reader')
  const scrollTo = vi.fn()
  Object.defineProperties(reader.element, { clientHeight: { value: 500 }, scrollTo: { value: scrollTo } })
  const pages = reader.findAll('section')
  let top = 0
  pages.forEach((page, i) => {
    Object.defineProperties(page.element, { offsetTop: { value: top }, offsetHeight: { value: heights[i] } })
    top += heights[i]
  })
  return { reader, pages, scrollTo }
}

describe('AnnualReportView', () => {
  it('navigates eight labelled chapters without another request or canvas draw, and disconnects observers', async () => {
    const observe = vi.fn()
    const disconnect = vi.fn()
    const resizeDisconnect = vi.fn()
    let intersect!: () => void
    const Observer = vi.fn((callback) => {
      intersect = callback
      return { observe, disconnect }
    })
    vi.stubGlobal('IntersectionObserver', Observer)
    vi.stubGlobal('ResizeObserver', vi.fn(() => ({ observe: vi.fn(), disconnect: resizeDisconnect })))
    vi.stubGlobal('matchMedia', vi.fn(() => ({ matches: false })))
    const wrapper = await view()
    const { reader, pages, scrollTo } = readerLayout(wrapper)
    expect(pages.map(page => page.attributes('aria-labelledby'))).toEqual([
      'annual-cover', 'annual-meeting', 'annual-footprint', 'annual-compute',
      'annual-model', 'annual-highlights', 'annual-identity', 'annual-save'
    ])
    pages.forEach(page => expect(page.get('h1,h2').attributes('id')).toBe(page.attributes('aria-labelledby')))
    expect(wrapper.findAll('.pixel-scene')).toHaveLength(8)
    expect(wrapper.get('.scene-active').attributes('data-scene')).toBe('cover')
    expect(Observer).toHaveBeenCalledWith(expect.any(Function), expect.objectContaining({ root: reader.element }))
    expect(observe).toHaveBeenCalledTimes(8)
    expect(wrapper.findAll('canvas')).toHaveLength(1)
    expect(pages[7].get('figcaption').text()).toContain('@星***')
    const dots = wrapper.findAll('.page-dot')
    expect(dots).toHaveLength(8)
    expect(dots[0].attributes('aria-current')).toBe('page')
    expect(wrapper.get('[aria-label="上一页"]').attributes('disabled')).toBeDefined()
    await reader.trigger('keydown', { key: 'ArrowUp' })
    await reader.trigger('keydown', { key: 'PageDown', ctrlKey: true })
    await wrapper.get('.cover button').trigger('keydown', { key: 'ArrowDown' })
    expect(scrollTo).not.toHaveBeenCalled()
    await wrapper.get('.cover button').trigger('click')
    expect(scrollTo).toHaveBeenLastCalledWith({ top: 500, behavior: 'smooth' })
    await dots[4].trigger('click')
    expect(scrollTo).toHaveBeenLastCalledWith({ top: 2000, behavior: 'smooth' })
    reader.element.scrollTop = 2000
    intersect()
    await flushPromises()
    expect(dots[4].attributes('aria-current')).toBe('page')
    expect(wrapper.get('.scene-active').attributes('data-scene')).toBe('model')
    expect(wrapper.findAll('.scene-active')).toHaveLength(1)
    expect(dots[4].attributes('aria-label')).toContain('本命模型')
    await wrapper.get('[aria-label="上一页"]').trigger('click')
    expect(scrollTo).toHaveBeenLastCalledWith({ top: 1500, behavior: 'smooth' })
    await wrapper.get('[aria-label="下一页"]').trigger('click')
    expect(scrollTo).toHaveBeenLastCalledWith({ top: 2500, behavior: 'smooth' })
    await reader.trigger('keydown', { key: 'End' })
    expect(scrollTo).toHaveBeenLastCalledWith({ top: 3500, behavior: 'smooth' })
    reader.element.scrollTop = 3500
    intersect()
    await flushPromises()
    expect(wrapper.get('[aria-label="下一页"]').attributes('disabled')).toBeDefined()
    scrollTo.mockClear()
    await reader.trigger('keydown', { key: 'PageDown' })
    expect(scrollTo).not.toHaveBeenCalled()
    await wrapper.get('.back-to-start').trigger('click')
    expect(scrollTo).toHaveBeenLastCalledWith({ top: 0, behavior: 'smooth' })
    expect(stubs.getAnnualReport).toHaveBeenCalledTimes(1)
    expect(canvasMock).toHaveBeenCalledTimes(1)
    wrappers.pop()?.unmount()
    expect(disconnect).toHaveBeenCalled()
    expect(resizeDisconnect).toHaveBeenCalled()
  })

  it('tracks native scroll without observers, honors reduced motion, and lets long pages scroll', async () => {
    vi.stubGlobal('IntersectionObserver', undefined)
    vi.stubGlobal('ResizeObserver', undefined)
    vi.stubGlobal('matchMedia', vi.fn(() => ({ matches: true })))
    const wrapper = await view()
    const { reader, pages, scrollTo } = readerLayout(wrapper, [500, 1800, 500, 500, 500, 500, 500, 500])
    const removeScroll = vi.spyOn(reader.element, 'removeEventListener')
    const removeResize = vi.spyOn(window, 'removeEventListener')
    await reader.trigger('keydown', { key: 'ArrowDown' })
    expect(scrollTo).toHaveBeenCalledWith({ top: 500, behavior: 'instant' })
    reader.element.scrollTop = 1100
    await reader.trigger('scroll')
    expect(pages[1].classes()).toContain('is-active')
    await reader.trigger('keydown', { key: 'PageDown' })
    await reader.trigger('keydown', { key: 'ArrowUp' })
    expect(scrollTo).toHaveBeenCalledTimes(1)
    reader.element.scrollTop = 1800
    await reader.trigger('keydown', { key: 'PageDown' })
    expect(scrollTo).toHaveBeenLastCalledWith({ top: 2300, behavior: 'instant' })
    reader.element.scrollTop = 2300
    await reader.trigger('scroll')
    await reader.trigger('keydown', { key: 'PageUp' })
    expect(scrollTo).toHaveBeenLastCalledWith({ top: 500, behavior: 'instant' })
    await reader.trigger('keydown', { key: 'Home' })
    expect(scrollTo).toHaveBeenLastCalledWith({ top: 0, behavior: 'instant' })
    wrappers.pop()?.unmount()
    expect(removeScroll).toHaveBeenCalledWith('scroll', expect.any(Function))
    expect(removeResize).toHaveBeenCalledWith('resize', expect.any(Function))
  })

  it('ranks the three available peaks by tokens and separates retained model and time', async () => {
    const wrapper = await view({
      ...available, favorite_model: null, top_models: [],
      peak_days: [40, 80, 20, 90].map((tokens, i) => ({ ...available.peak_days[0], date: `2026-11-0${i + 1}`, tokens }))
    })
    expect(wrapper.findAll('.annual-report-peaks strong').map(el => el.text().trim())).toEqual(['90 Tokens', '80 Tokens', '40 Tokens'])
    expect(wrapper.get('.highlights').text()).toContain('夜间请求')
    expect(wrapper.get('.highlights').text()).not.toMatch(/00:00–05:59|Asia\/Shanghai/)
    expect(wrapper.get('.model').text()).toContain('暂无可用的模型 Token 数据。')
    expect(wrapper.get('.last-call').text()).toContain('00:43')
    expect(wrapper.get('.meeting').text()).toContain('56 天')
    expect(wrapper.get('.annual-tags').text()).toContain('夜猫子')
  })

  it('uses descending exact Token counts rather than calls and shares only the Token leader', async () => {
    const leader = 'synthetic-provider/' + 'longmodelname'.repeat(10)
    const top_models = [
      { model: 'zero-excluded', requests: 99_999_999, tokens: 0 },
      { model: 'zulu', requests: 12_345, tokens: 200_000 },
      { model: 'alpha', requests: 54_321, tokens: 200_000 },
      { model: 'fourth', requests: 1_234, tokens: 120_001 },
      { model: 'fifth', requests: 100, tokens: 120_000 },
      { model: leader, requests: 12, tokens: 12_345_678 }
    ]
    const wrapper = await view({ ...available, favorite_model: 'zero-excluded', top_models })
    const chapter = wrapper.get('.model')
    const rows = chapter.findAll('ol li')
    expect(rows.map(row => row.get('.rank').text())).toEqual(['01', '02', '03', '04', '05'])
    expect(rows.map(row => row.get('.ranked-model-name').text())).toEqual([leader, 'zulu', 'alpha', 'fourth', 'fifth'])
    expect(rows.map(row => row.get('.model-tokens').text())).toEqual([
      '12,345,678 Token', '200,000 Token', '200,000 Token', '120,001 Token', '120,000 Token'
    ])
    expect(chapter.get('#annual-model-ranking').text()).toBe('模型 Token 用量排行')
    expect(chapter.text().split(leader)).toHaveLength(2)
    expect(chapter.text()).not.toContain('zero-excluded')
    expect(chapter.text()).toContain('按 2026 年留存的调用明细统计，可能不覆盖全年。')
    expect(chapter.get('.last-call').text()).toContain('00:43')
    expect(rows[0].get('.sr-only').text()).toBe('第 1 名')
    expect(rendered().favoriteModel).toEqual({ label: '本命模型', value: leader })
    const payload = JSON.stringify(rendered())
    const caption = wrapper.get('.save figcaption').text()
    expect(caption).toContain(leader)
    for (const { model } of top_models.filter((entry) => entry.model !== leader)) {
      expect(payload).not.toContain(model)
      expect(caption).not.toContain(model)
    }
    expect(payload).not.toContain('12,345,678')
    locale.value = 'en'
    await flushPromises()
    expect(chapter.get('#annual-model-ranking').text()).toBe('Models ranked by Token usage')
    expect(rows[0].get('.model-tokens').text()).toBe('12,345,678 Token')
    expect(rows[0].get('.sr-only').text()).toBe('Rank 1')
  })

  it('distinguishes genuine zero Tokens from omitted or invalid counts', async () => {
    const wrapper = await view({ ...available, top_models: [
      { model: 'request-only', requests: 9001 },
      { model: 'broken-count', requests: 12, tokens: -1 },
      { model: 'zero-model', requests: 1, tokens: 0 }
    ] })
    const rows = wrapper.findAll('.annual-report-models li')
    expect(rows).toHaveLength(1)
    expect(rows[0].get('.ranked-model-name').text()).toBe('zero-model')
    expect(rows[0].get('.model-tokens').text()).toBe('0 Token')
    expect(rendered().favoriteModel.value).toBe('zero-model')
  })

  it.each([
    { case: 'absent', top_models: undefined },
    { case: 'request-only', top_models: [{ model: 'legacy-leader', requests: 500 }] }
  ])('does not use a request-based favorite when the ranking is $case', async ({ top_models }) => {
    const chapter = (await view({ ...available, top_models })).get('.model')
    expect(chapter.text()).toContain('暂无可用的模型 Token 数据。')
    expect(chapter.text()).not.toMatch(/test-model|legacy-leader|500 Token/)
    expect(chapter.find('ol').exists()).toBe(false)
    expect(rendered().favoriteModel.value).toBe('无数据')
  })

  it('shows no ranking for a known empty list without hiding the latest request or using a stale favorite', async () => {
    const chapter = (await view({ ...available, top_models: [] })).get('.model')
    expect(chapter.find('ol').exists()).toBe(false)
    expect(chapter.text()).toContain('暂无可用的模型 Token 数据。')
    expect(chapter.text()).not.toContain('test-model')
    expect(chapter.text()).not.toContain('0 次调用')
    expect(chapter.get('.last-call').text()).toContain('00:43')
    expect(rendered().favoriteModel.value).toBe('无数据')
  })

  it('does not use a stale favorite for an unexpected null ranking', async () => {
    const response = { ...available }
    Reflect.set(response, 'top_models', null)
    const chapter = (await view(response)).get('.model')
    expect(chapter.text()).toContain('暂无可用的模型 Token 数据。')
    expect(chapter.text()).not.toContain('test-model')
    expect(rendered().favoriteModel.value).toBe('无数据')
  })

  it('does not invent zero usage for unavailable months, nights, or dates', async () => {
    const wrapper = await view({ ...empty, monthly_trend: [available.monthly_trend[0]] })
    expect(wrapper.get('.footprint').text()).toContain('暂无可用的月度记录')
    expect(wrapper.find('.annual-report-chart').exists()).toBe(false)
    expect(wrapper.get('.highlights .inline-number').text()).toBe('无数据')
    expect(wrapper.get('.meeting .hero-number').text()).toBe('无数据')
    expect(wrapper.get('.identity').text()).toContain('未知')
    expect(wrapper.get('.identity').text()).toContain('暂无称号')
    expect(wrapper.get('.annual-report-metrics').text()).not.toContain('0')
  })

  it('defaults to the daily calendar when present, keeps the old trend one click away, and excludes daily details from the poster', async () => {
    const wrapper = await view({ ...available, daily_usage: [{ date: '2026-12-24', requests: 57_123, tokens: 341_672 }] })
    const footprint = wrapper.get('.footprint')
    expect(footprint.findAll('.month-button')).toHaveLength(12)
    expect(footprint.find('.annual-report-chart').exists()).toBe(false)
    const tabs = footprint.findAll('.footprint-switch button')
    await tabs[1].trigger('click')
    expect(tabs[1].attributes('aria-pressed')).toBe('true')
    expect(footprint.find('.annual-report-chart').exists()).toBe(true)
    await tabs[0].trigger('click')
    expect(footprint.find('.year-grid').exists()).toBe(true)
    const poster = JSON.stringify(rendered())
    const caption = wrapper.get('.save figcaption').text()
    for (const output of [poster, caption]) {
      expect(output).not.toContain('57,123')
      expect(output).not.toContain('341,672')
      expect(output).not.toContain('2026-12-24')
    }
    expect(canvasMock).toHaveBeenCalledTimes(1)
  })

  it('keeps all eight chapters with an explicitly empty daily response and never replaces missing daily records with monthly totals', async () => {
    const wrapper = await view({ ...available, daily_usage: [] })
    expect(wrapper.findAll('.annual-chapter')).toHaveLength(8)
    const footprint = wrapper.get('.footprint')
    expect(footprint.get('.calendar-empty').text()).toContain('暂无可用的逐日记录')
    expect(footprint.findAll('.month-overview [data-state="active"]')).toHaveLength(0)
    expect(footprint.findAll('.month-overview [data-state="zero"]')).toHaveLength(0)
    expect(footprint.findAll('.month-overview [data-state="future"]')).toHaveLength(7)
  })

  it('moves within a zoomed month using arrow keys and restores focus to its opener on Escape', async () => {
    const wrapper = await view({ ...available, daily_usage: [
      { date: '2026-12-17', requests: 0, tokens: 0 }, { date: '2026-12-24', requests: 159, tokens: 789 }
    ] })
    // jsdom 24 exposes <dialog>, but not its native modal methods.
    const native = wrapper.get('dialog').element
    Object.defineProperties(native, {
      showModal: { value: () => native.setAttribute('open', '') },
      close: { value: () => {
        native.removeAttribute('open')
        native.dispatchEvent(new Event('close'))
      } }
    })
    const { scrollTo } = readerLayout(wrapper)
    const month = wrapper.findAll('.month-button')[11]
    await month.trigger('click')
    await flushPromises()
    const dialog = wrapper.get('dialog[open]')
    const current = dialog.get('[data-date="2026-12-24"]')
    expect(document.activeElement).toBe(current.element)
    expect(dialog.get('.day-detail dl').text()).toContain('159')
    await current.trigger('keydown', { key: 'ArrowUp' })
    const zero = dialog.get('[data-date="2026-12-17"]')
    expect(document.activeElement).toBe(zero.element)
    expect(dialog.findAll('.day-detail dd').map(el => el.text())).toEqual(['0', '0'])
    await dialog.get('[data-date="2026-12-25"]').trigger('click')
    expect(dialog.get('.day-detail').text()).toContain('按站点日期，这一天尚未到来。')
    await dialog.get('[data-date="2026-12-23"]').trigger('click')
    expect(dialog.get('.day-detail').text()).toContain('这一天没有可用记录，不计为零。')
    await dialog.trigger('cancel')
    expect(wrapper.find('dialog[open]').exists()).toBe(false)
    expect(document.activeElement).toBe(month.element)
    expect(scrollTo).not.toHaveBeenCalled()
  })

  it('retries a failed report load and leaves reading available if poster drawing fails', async () => {
    stubs.getAnnualReport.mockRejectedValueOnce(new Error('offline'))
    const wrapper = await view()
    expect(wrapper.get('[role="alert"]').text()).toContain('加载失败')
    expect(wrapper.find('.annual-reader').exists()).toBe(false)
    canvasMock.mockImplementationOnce(() => { throw new Error('no canvas context') })
    await wrapper.get('[role="alert"] button').trigger('click')
    await flushPromises()
    expect(wrapper.findAll('.annual-chapter')).toHaveLength(8)
    expect(wrapper.get('.save [role="alert"]').text()).toContain('海报暂时无法绘制')
    expect(wrapper.get('.save .annual-action').attributes('disabled')).toBeDefined()
    expect(stubs.getAnnualReport).toHaveBeenCalledTimes(2)
  })

  it('keeps private costs, monthly bars, and peaks outside the 1080 × 1920 poster', async () => {
    const wrapper = await view()
    const canvas = wrapper.get('canvas').element as HTMLCanvasElement
    expect([canvas.width, canvas.height]).toEqual([1080, 1920])
    expect(canvasMock.mock.lastCall?.[0]).toBe(canvas)
    expect(wrapper.findAll('.annual-report-metrics dt').map(label => label.text())).toEqual(['Token 总量', '请求次数'])
    expect(wrapper.get('.compute').text()).not.toMatch(/消费|137\.58/)
    expect(wrapper.text()).toContain('年度高峰日')
    expect(wrapper.findAll('.annual-report-chart-bar')).toHaveLength(1)
    expect(wrapper.findAll('.annual-report-chart-unavailable')).toHaveLength(1)
    expect(wrapper.get('.annual-report-coverage').text()).toContain('2026-12-01 — 2026-12-23')
    expect(rendered()).toMatchObject({
      brand: '本站 QA', nickname: '@星***', title: '高频调用者', tags: ['千次调用', '夜猫子'],
      scope: '统计期：2026-12-01 — 2026-12-23',
      favoriteModel: { value: 'test-model' }
    })
    expect(wrapper.get('.last-call').text()).toContain('00:43')
    expect(wrapper.get('.save figcaption').text()).not.toMatch(/最近调用|00:43|仅统计留存|数据不全/)
    for (const key of ['lastCall', 'logsBasis', 'partialNote']) expect(rendered()).not.toHaveProperty(key)
    expect(JSON.stringify(rendered())).not.toContain('137.58')
    expect(stubs.getAffiliateDetail).not.toHaveBeenCalled()
  })

  it('preserves unknown history as a partial poster with no fabricated zeros or title', async () => {
    const wrapper = await view({ ...empty, masked_username: 'private@example.test' })
    expect(wrapper.text()).toContain('部分数据可用')
    expect(wrapper.text()).not.toContain('还没有年度数据')
    expect(rendered()).toMatchObject({ nickname: '匿名用户', title: '暂无称号', tags: [] })
    expect(rendered().metrics.map((metric) => metric.value)).toEqual(['—', '—', '—', '—'])
    expect(wrapper.get('.annual-report-metrics').text()).not.toContain('0')
    expect(wrapper.text()).not.toContain('private@example.test')
  })

  it('uses the empty state only when the API confirms complete coverage and zero requests', async () => {
    store.cachedPublicSettings.affiliate_enabled = true
    const wrapper = await view({ ...empty, coverage: { ...empty.coverage, complete: true } })
    expect(wrapper.text()).toContain('还没有年度数据')
    expect(wrapper.find('canvas').exists()).toBe(false)
    expect(stubs.getAffiliateDetail).not.toHaveBeenCalled()
  })

  it('keeps the QQ image and caption when invites are removed, while hiding the private code', async () => {
    const image = document.createElement('img')
    groupQrMock.mockResolvedValue(image)
    store.cachedPublicSettings.affiliate_enabled = true
    const wrapper = await view()
    expect(stubs.getAffiliateDetail).toHaveBeenCalledTimes(1)
    expect(rendered().footer.invite?.code).toBe('QA_CODE-2026')
    expect(canvasMock.mock.lastCall?.[2]).toBe(image)
    expect(wrapper.get('.save figcaption').text()).toContain('扫码加入 QQ 群')
    expect(wrapper.get('.save figcaption').text()).toContain('扫码注册')
    expect(wrapper.text()).toContain('保存的图片含你的邀请码')
    store.cachedPublicSettings.affiliate_enabled = false
    locale.value = 'en'
    await flushPromises()
    expect(rendered().footer.invite).toBeNull()
    expect(wrapper.text()).not.toContain('QA_CODE-2026')
    expect(canvasMock.mock.lastCall?.[2]).toBe(image)
    expect(wrapper.get('.save figcaption').text()).toContain('Scan to join the QQ group')
  })

  it('waits for the QQ image before allowing PNG download and falls back if the image fails', async () => {
    let failImage!: (reason: Error) => void
    groupQrMock.mockReturnValue(new Promise((_, reject) => { failImage = reject }))
    store.cachedPublicSettings.affiliate_enabled = true
    const wrapper = await view()
    const action = wrapper.get('.save .annual-action')
    expect(action.attributes('disabled')).toBeDefined()
    expect(canvasMock).not.toHaveBeenCalled()
    expect(wrapper.get('.save figcaption').text()).not.toContain('扫码加入 QQ 群')
    failImage(new Error('Image unavailable'))
    await flushPromises()
    expect(canvasMock.mock.lastCall?.[2]).toBeNull()
    expect(rendered().footer.invite?.code).toBe('QA_CODE-2026')
    expect(wrapper.get('.save figcaption').text()).not.toContain('扫码加入 QQ 群')
    expect(action.attributes('disabled')).toBeUndefined()
  })

  it.each(['rejected', 'invalid'])('allows PNG download without an invite when the invite data is %s', async (failure) => {
    store.cachedPublicSettings.affiliate_enabled = true
    if (failure === 'rejected') stubs.getAffiliateDetail.mockRejectedValue(new Error('unavailable'))
    else stubs.getAffiliateDetail.mockResolvedValue({ aff_code: 'invalid code!' })
    const wrapper = await view()
    expect(rendered().footer.invite).toBeNull()
    expect(wrapper.get('.save .annual-action').attributes('disabled')).toBeUndefined()
    expect(wrapper.find('.annual-report-share-note').exists()).toBe(false)
  })

  it('retries a failed PNG encoding and downloads the exact preview canvas', async () => {
    const wrapper = await view()
    const canvas = wrapper.get('canvas').element as HTMLCanvasElement
    const toBlob = vi.spyOn(canvas, 'toBlob').mockImplementationOnce((callback) => callback(null))
    const createObjectURL = vi.fn(() => 'blob:poster')
    const revokeObjectURL = vi.fn()
    const url = { createObjectURL, revokeObjectURL }
    vi.stubGlobal('URL', url)
    const clicks = vi.fn()
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
      clicks(this.download, this.href)
    })
    const button = wrapper.get('.save .annual-action')
    await button.trigger('click')
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('图片未能保存')
    expect(button.attributes('disabled')).toBeUndefined()
    const blob = new Blob(['poster'], { type: 'image/png' })
    toBlob.mockImplementationOnce((callback) => callback(blob))
    await button.trigger('click')
    await flushPromises()
    expect(toBlob).toHaveBeenCalledTimes(2)
    expect(toBlob).toHaveBeenLastCalledWith(expect.any(Function), 'image/png')
    expect(createObjectURL).toHaveBeenCalledWith(blob)
    expect(clicks).toHaveBeenCalledWith('ai-annual-report-2026.png', 'blob:poster')
    expect(wrapper.find('.annual-report-download-error').exists()).toBe(false)
  })
})
