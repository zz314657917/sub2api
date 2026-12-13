import { flushPromises, mount } from '@vue/test-utils'
import { ref } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import ModelObservatory from '../components/home/landing/ModelObservatory.vue'

const locale = ref('zh')
vi.mock('vue-i18n', () => ({ useI18n: () => ({ locale }) }))
const endpoint = '/api/v1/public/model-observatory'
const image = (char: string) => `${endpoint}/images/${char.repeat(64)}.png`
const result = (model: string, char: string, round = 1) => ({ model: `gpt-6.2-${model}`, round, latency_ms: 1234, tested_at: '2026-11-28T04:00:00Z', image_url: image(char) })
const manifest = (groups: unknown[], enabled = true, etag = '"v1"') => new Response(JSON.stringify({ code: 0, data: { enabled, groups } }), { headers: { ETag: etag } })
const request = vi.fn<typeof fetch>()
let intersect: (visible: boolean) => void
let disconnect: ReturnType<typeof vi.fn>
let visibility: DocumentVisibilityState
async function minute() { await vi.advanceTimersByTimeAsync(60_000); await flushPromises() }
function tab(state: DocumentVisibilityState) { visibility = state; document.dispatchEvent(new Event('visibilitychange')) }

beforeEach(() => {
  vi.useFakeTimers(); locale.value = 'zh'; request.mockReset(); visibility = 'visible'; disconnect = vi.fn()
  vi.spyOn(document, 'visibilityState', 'get').mockImplementation(() => visibility)
  vi.stubGlobal('fetch', request)
  vi.stubGlobal('matchMedia', () => ({ matches: true })) // Skip unrelated reveal animations.
  vi.stubGlobal('IntersectionObserver', class {
    constructor(callback: (entries: { isIntersecting: boolean }[]) => void) { intersect = state => callback([{ isIntersecting: state }]) }
    observe() {} disconnect() { disconnect() }
  })
})
afterEach(() => { vi.useRealTimers(); vi.restoreAllMocks(); vi.unstubAllGlobals() })

describe('public model observatory', () => {
  it('only polls while visible, sends ETag, and leaves unchanged tiles and lazy images in place', async () => {
    const group = { label: 'First', results: [result('sol', 'b'), result('astra', 'a')] }
    const next = { ...group, results: [result('sol', 'c', 2), result('astra', 'a')] }
    const other = { label: 'Second', results: [result('astra', 'd')] }
    request.mockResolvedValueOnce(manifest([group, other])).mockResolvedValueOnce(new Response(null, { status: 304 })).mockResolvedValueOnce(manifest([next, other], true, '"v2"'))
    const w = mount(ModelObservatory)
    try {
      await minute(); expect(request).not.toHaveBeenCalled()
      tab('hidden'); intersect(true); await minute(); expect(request).not.toHaveBeenCalled()
      tab('visible'); await flushPromises()
      expect(request).toHaveBeenCalledOnce()
      expect(request).toHaveBeenCalledWith(endpoint, expect.objectContaining({ credentials: 'omit', headers: {} }))
      expect(w.findAll('option').map(n => n.text())).toEqual(['全部分组', 'First', 'Second'])
      expect(w.findAll('.name').map(n => n.text())).toEqual(['gpt-6.2-solFirst', 'gpt-6.2-astraFirst', 'gpt-6.2-astraSecond'])
      expect(w.findAll('img').every(i => i.attributes('loading') === 'lazy')).toBe(true)
      const original = w.findAll('img').map(i => i.element)
      intersect(false); intersect(true); await vi.advanceTimersByTimeAsync(59_999); expect(request).toHaveBeenCalledTimes(1)
      await vi.advanceTimersByTimeAsync(1); await flushPromises()
      expect(request.mock.calls[1]?.[1]?.headers).toEqual({ 'If-None-Match': '"v1"' })
      expect(w.findAll('img').every((i, n) => i.element === original[n])).toBe(true)
      intersect(false); await minute(); expect(request).toHaveBeenCalledTimes(2)
      tab('hidden'); intersect(true); await minute(); expect(request).toHaveBeenCalledTimes(2)
      tab('visible'); await flushPromises()
      const images = w.findAll('img')
      expect(images[2]!.element).toBe(original[2]); expect(images[3]!.element).toBe(original[3])
      expect(images[0]!.attributes('src')).toBe(image('c'))
      expect(images[0]!.attributes('alt')).toContain('第 2 轮')
    } finally { w.unmount() }
    await minute(); expect(request).toHaveBeenCalledTimes(3); expect(disconnect).toHaveBeenCalledOnce()
  })

  it('keeps network failures dated, handles local image errors, and drops revoked groups and image links', async () => {
    const first = { label: 'A', results: [result('astra', 'a'), result('sol', 'b')] }
    const second = { label: 'B', results: [result('astra', 'c')] }
    request.mockResolvedValueOnce(manifest([first, second])).mockRejectedValueOnce(new Error('offline')).mockResolvedValueOnce(manifest([second])).mockResolvedValueOnce(manifest([second], false))
    const w = mount(ModelObservatory)
    try {
      intersect(true); await flushPromises()
      await w.findAll('img')[1]!.trigger('error'); expect(w.findAll('img')).toHaveLength(2); expect(w.findAll('.placeholder')).toHaveLength(1)
      await minute(); expect(w.text()).toContain('上次读取'); expect(w.get('time').attributes('datetime')).toBe(first.results[0]!.tested_at)
      await minute(); expect(w.findAll('option').map(n => n.text())).toEqual(['全部分组','B']); expect(w.find(`a[href="${image('a')}"]`).exists()).toBe(false)
      await minute(); expect(w.findAll('img')).toHaveLength(0); expect(w.findAll('a')).toHaveLength(0); expect(w.text()).not.toContain('gpt-6.2')
    } finally { w.unmount() }
  })

  it('uses actual model names, separates failures from older artwork and filters by group', async () => {
    const success = { ...result('astra', 'a'), model: 'gpt-6.3-astra' }
    const failed = { ...success, failed: true, image_url: '', tested_at: '2026-12-02T12:00:00Z' }
    request.mockResolvedValueOnce(manifest([{label:'A',results:[success,failed]},{label:'B',results:[{...result('sol','b'),model:'claude-fable-5-2'}]}]))
    const w = mount(ModelObservatory)
    try {
      intersect(true); await flushPromises()
      expect(w.get('article').text()).toContain('生成失败')
      expect(w.find('article img').exists()).toBe(false)
      await w.findAll('.item')[1]!.trigger('click')
      expect(w.get('.shot').attributes('href')).toBe(image('a'))
      await w.get('select').setValue(w.findAll('option')[2]!.attributes('value'))
      expect(w.get('article').text()).toContain('claude-fable-5-2')
      expect(w.findAll('.item')).toHaveLength(1)
    } finally { w.unmount() }
  })

  it('does not fall back to legacy, private or third-party images', async () => {
    const group = { label: 'Public', results: [{ ...result('astra', 'a'), image_url: '/api/v1/pelican-tests/results/5' }, { ...result('sol', 'b'), image_url: 'https://example.org/p.png' }] }
    request.mockResolvedValueOnce(new Response('{}')).mockResolvedValueOnce(manifest([group]))
    const w = mount(ModelObservatory)
    try {
      intersect(true); await flushPromises(); expect(w.findAll('article')).toHaveLength(0)
      await minute(); expect(w.findAll('img')).toHaveLength(0); expect(w.findAll('a')).toHaveLength(0)
      expect(w.find('.wrap').exists()).toBe(false)
      expect(request.mock.calls.every(([url]) => url === endpoint)).toBe(true)
    } finally { w.unmount() }
  })
})
