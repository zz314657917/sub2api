import { flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { ModelMarketCatalog, ModelMarketGroup, ModelMarketPriceRow } from '@/api/modelMarket'
import specSource from '../../../../public/tutorial/seedance-api/openapi.json?raw'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import SeedanceApiReference from '../SeedanceApiReference.vue'
import { modelApiPath } from '../modelApiCatalog'
import { imageSeriesReferences } from '../imageSeriesReferences'
import { imageApiGuides } from '../imageApiGuides'
import { imageModelFamilies, imageModelOptions } from '@/utils/imageModelCatalog'

const modelDocLink = (docKey: string) => `${modelApiPath}/${docKey}`

const getCatalog = vi.fn()
const base = '/tutorial/seedance-video/api'
const spec = JSON.parse(specSource)
const success = (data: ModelMarketCatalog) => ({ ok: true, json: async () => ({ code: 0, data }) })
const row = (id: string, spec: string, enabled = true): ModelMarketPriceRow => ({ id, spec, enabled, sort_order: 1, our_price: '公开报价', official_price: '不得复制的采购信息' })
const catalog: ModelMarketCatalog = {
  version: 27,
  groups: [
    { id: 'doubao-seedance-video', title: 'Seedance 2.0', category: 'video', enabled: true, sort_order: 1, rows: [
      row('doubao-seedance-2-0-720p', '720P'), row('doubao-seedance-2-0-720p-input', '720P-input'), row('doubao-seedance-2-0-4k', '停用的规格', false)
    ] },
    { id: 'seedance-2-5-special', title: 'Seedance 2.5 特价', category: 'video', enabled: true, sort_order: 2, rows: [
      row('flash-720p', 'Flash 720P'), row('flash-720p-ref', 'Flash 720P 有参考视频'), row('v1-720p', 'V1 720P')
    ] },
    { id: 'gpt-image-2', title: '未公开组', category: 'image', enabled: false, sort_order: 3, rows: [row('1k', '1K')] }
  ] satisfies ModelMarketGroup[]
}
// Published IDs are a compatibility contract, independent of the current guide data.
const adaptedImageModels = [
  'gpt-image-2', 'gpt-image-2-official',
  'gemini-3-pro-image-preview', 'gemini-3-pro-image-preview-official',
  'gemini-3.1-flash-image-preview', 'gemini-3.1-flash-image-preview-official',
  'midjourney', 'grok-imagine-2.0-ext', 'grok-imagine-image-2.0', 'seedream-5-0-pro', 'seedream-5-0-lite',
]
const imageSlug = (model: string) => model.replace(/\./g, '-')
const imageLink = (slug: string) => modelDocLink(`guide-${slug}`)
function showImageCatalog() {
  getCatalog.mockResolvedValue(success({ ...catalog, groups: [{ ...catalog.groups[2], enabled: true }] }))
}
const cleanups: Array<() => void> = []

async function setup(url = modelApiPath, settings = { enabled: true, login: false, backend: false }, signedIn = false) {
  const router = createRouter({ history: createMemoryHistory(), routes: [
    { path: `${modelApiPath}/:docKey?`, name: 'ModelApiReference', component: SeedanceApiReference },
    { path: `${base}/:operationId?`, name: 'SeedanceApiReference', component: SeedanceApiReference },
    { path: '/:pathMatch(.*)*', component: { template: '<div />' } }
  ] })
  const pinia = createPinia(), app = useAppStore(pinia), auth = useAuthStore(pinia)
  app.cachedPublicSettings = { model_plaza_enabled: settings.enabled, model_plaza_require_auth: settings.login, backend_mode_enabled: settings.backend } as NonNullable<typeof app.cachedPublicSettings>
  app.publicSettingsLoaded = true
  if (signedIn) {
    auth.user = { id: 42, role: 'user' } as NonNullable<typeof auth.user>
    auth.token = 'first-token'
  }
  await router.push(url)
  const wrapper = mount({ template: '<RouterView />' }, { global: { plugins: [pinia, router], stubs: { PublicTopNav: true } } })
  cleanups.push(() => wrapper.unmount())
  await flushPromises()
  return { router, wrapper, auth }
}

describe('model call reference', () => {
  beforeEach(() => {
    getCatalog.mockReset().mockResolvedValue(success(catalog))
    vi.stubGlobal('fetch', vi.fn((url: string, options?: RequestInit) => url.includes('/model-market/catalog')
      ? getCatalog(url, options)
      : Promise.resolve({ ok: true, json: async () => spec })))
  })
  afterEach(() => {
    cleanups.splice(0).forEach(fn => fn())
    vi.unstubAllGlobals()
  })

  it('lists only shared protocol guides for inference models', async () => {
    const chat: ModelMarketGroup = { id: 'mixed', title: '聚合', platform: 'openai', category: 'chat', enabled: true, sort_order: 1,
      rows: ['gpt-example', 'kimi-example', 'deepseek-example'].map(model => ({ ...row(model, ''), model })) }
    getCatalog.mockResolvedValue(success({ version: 27, groups: [chat] }))
    const { wrapper, router } = await setup(modelDocLink('protocol-chat-stream'))
    const nav = wrapper.get('#reference-directory')
    expect(nav.find('.family-group').exists()).toBe(false)
    expect(nav.find('.model-entry').exists()).toBe(false)
    expect(nav.findAll('a[href*="/protocol-"]')).toHaveLength(5)
    expect(wrapper.get('article .examples').text()).toContain('data: [DONE]')
    await nav.get('input').setValue('Kimi')
    expect(nav.find('.model-entry').exists()).toBe(false)
    expect(nav.text()).toContain('未找到匹配的条目')
    await router.push(modelDocLink('protocol-chat'))
    await flushPromises()
    expect(wrapper.get('article .fields').text()).toContain('choices[0].message.content')
  })

  it('lists tested image protocols without implying account permissions or emitting private fields', async () => {
    showImageCatalog()
    const { wrapper } = await setup()
    const ids = Object.values(imageModelFamilies).flat().sort()
    const documented = new Set(imageApiGuides.flatMap(g => g.samples.flatMap(s => [...s.source.matchAll(/"model": "([^"]+)"/g)].slice(0, 1).map(m => m[1]))))
    expect(ids).toHaveLength(52)
    expect([...documented].sort()).toEqual(ids)
    expect(ids.every(id => imageModelOptions.includes(id))).toBe(true)
    for (const selector of ['.reference-sidebar .model-entry', '.cards a']) {
      const links = wrapper.findAll(selector)
      const listed = imageApiGuides.filter(g => ['GPT Image', 'Nano Banana', 'Midjourney', 'Grok Imagine', 'Seedream'].includes(g.family))
      expect(links).toHaveLength(25)
      expect(links.map(l => l.attributes('href')).sort()).toEqual(listed.map(g => modelDocLink(g.key)).sort())
      expect(links.every(l => l.get('.method').text() === 'POST')).toBe(true)
    }
    expect(JSON.stringify([imageApiGuides, spec])).not.toMatch(/apimart|apimark|upstream_model|upstream_cost|cost_multiplier/i)
    expect(JSON.stringify(imageApiGuides)).not.toMatch(/actual_cost|\bwebhook\b/i)
  })

  it('covers the 15 Nano Banana, GPT Image and Seedream series under their public names', async () => {
    showImageCatalog()
    const { wrapper } = await setup()
    const series = [
      ['nano-banana', 'Nano Banana（原版）'], ['gemini-3-1-flash-image-preview', 'Nano Banana 2'],
      ['nano-banana-2-1', 'Nano Banana 2.1'], ['gemini-3-pro-image-preview', 'Nano Banana Pro'],
      ['gpt-image-2', 'GPT Image 2'], ['gpt-image-2-5', 'GPT Image 2.5'], ['gpt-image-2-5-ext', 'GPT Image 2.5 Ext'],
      ['gpt-image-2-6', 'GPT Image 2.6'], ['gpt-image-2-6-ext', 'GPT Image 2.6 Ext'],
      ['seedream-4-0', 'Seedream 4.0'], ['seedream-4-5', 'Seedream 4.5'], ['seedream-5-0-pro', 'Seedream 5.0 Pro'],
      ['seedream-5-0-lite', 'Seedream 5.0 Lite'], ['seedream-5-0-flash', 'Seedream 5.0 Flash'], ['seedream-5-5', 'Seedream 5.5'],
    ]
    for (const [slug, name] of series) {
      expect(wrapper.get(`.reference-sidebar a[href="${imageLink(slug)}"]`).text()).toContain(name)
    }
  })

  it.each(adaptedImageModels)('preserves the %s deep link and documents its supported calls', async model => {
    showImageCatalog()
    const slug = imageSlug(model)
    const { wrapper } = await setup(imageLink(slug))
    const detail = wrapper.get('article')
    expect(detail.get('.api-model-id code').text()).toBe(model)
    expect(detail.find(`.intro a[href="/tutorial/${slug}"]`).exists()).toBe(true)
    if (model.startsWith('gemini-')) {
      const prefix = model.startsWith('gemini-3-pro') ? 'Nano Banana Pro' : 'Nano Banana 2'
      expect(detail.get('h1').text()).toBe(model.endsWith('-official') ? `${prefix} 官方版` : prefix)
      expect(detail.get('.crumb').text()).toContain('Nano Banana')
    }

    const syncOnly = model === 'midjourney'
    const syncPath = syncOnly ? '/v1/midjourney/generations' : '/v1/images/generations'
    const endpoints = detail.findAll('.endpoint').map(el => `${el.get('.method').text()} ${el.get('code').text()}`)
    expect(endpoints).toEqual(syncOnly ? [`POST ${syncPath}`] : [
      `POST ${syncPath}`, `POST ${syncPath}/async`, 'GET /v1/images/tasks/{task_id}',
      ...(model === 'grok-imagine-2.0-ext' ? ['POST /v1/images/tasks/{task_id}/segment', 'POST /v1/images/tasks/{task_id}/region_edit'] : []),
    ])
    const examples = detail.get('.examples')
    const source = () => examples.get('pre code').text()
    const expectPost = (path: string) => {
      expect(source()).toMatch(/\bcurl\b.*\bPOST\b/)
      expect(source().match(/https:\/\/ai\.3zapi\.cc([^\s'"]+)/)?.[1]).toBe(path)
      expect(source().match(/"model"\s*:\s*"([^"]+)"/)?.[1]).toBe(model)
    }
    expectPost(syncPath)
    const result = detail.get('.fields section').text()
    expect(result).toMatch(/(?:^|[^.\w])data\[\]\.url/)
    if (syncOnly) {
      expect(detail.text()).not.toMatch(/异步提交|查询任务|\/async|\/tasks\/|poll_url|task_id|HTTP 202/)
      return
    }
    const tab = (name: string) => examples.findAll('[role="tab"]').find(el => el.text() === name)!
    await tab('异步提交').trigger('click')
    expectPost(`${syncPath}/async`)
    await tab('查询任务').trigger('click')
    expect(source()).toContain('https://ai.3zapi.cc/v1/images/tasks/$TASK_ID')
    expect(source()).toContain('task_id')
    expect(source()).toContain('Authorization: Bearer $SUB2API_KEY')
    expect(source()).not.toMatch(/\bPOST\b|data\.(?:id|poll_url)/)
    for (const field of ['202', 'poll_url', 'completed', 'result.data[].url', 'failed', 'error']) expect(result).toContain(field)
    expect(result).not.toMatch(/data\.(?:id|poll_url|result\.images)/)
  })

  it.each(imageSeriesReferences)('upgrades $key in place to a verified call', async guide => {
    showImageCatalog()
    const { wrapper } = await setup(modelDocLink(guide.key))
    const detail = wrapper.get('article')
    expect(detail.get('h1').text()).toBe(guide.label)
    expect(detail.get('.api-model-id code').text()).toBe(guide.model)
    expect(detail.get('.intro').text()).toContain('账号权限')
    expect(detail.findAll('.endpoint')).toHaveLength(3)
    expect(detail.text()).not.toContain('待验证')
    expect(detail.get('.examples pre code').text()).toContain('https://ai.3zapi.cc/v1/images/generations')
    expect(detail.get('.fields').text()).toContain('result.data[].url')
  })

  it('provides a keyed sample for every sequential action and a read-only local task query', async () => {
    showImageCatalog()
    const { wrapper } = await setup(imageLink('midjourney-actions'))
    const paths = wrapper.findAll('article .endpoint code').map(el => el.text())
    const names = 'imagine edits blend describe video upscale variation high-variation low-variation reroll zoom pan remix-subtle remix-strong inpaint modal'.split(' ')
    expect(paths).toEqual([...names.map(n => `/v1/midjourney/generations/${n}`), '/v1/midjourney/tasks/{task_id}'])
    const samples = imageApiGuides.find(g => g.key === 'guide-midjourney-actions')!.samples
    expect(samples.filter(s => s.source.includes('Idempotency-Key:'))).toHaveLength(16)
    expect(samples.at(-1)?.source).toContain('/v1/midjourney/tasks/$TASK_ID')
    expect(wrapper.get('article').text()).toContain('child_task_id')
    const sample = (name: string) => samples.find(s => s.source.includes(`/generations/${name}'`))!.source
    for (const name of ['zoom', 'pan', 'inpaint']) expect(sample(name).split('"task_id":')[1]).toContain('upscale')
    for (const name of ['remix-subtle', 'remix-strong', 'reroll']) expect(sample(name).split('"task_id":')[1]).toContain('imagine')
    expect(imageApiGuides.filter(g => g.model !== 'midjourney').every(g => g.result.includes('不保证幂等') && g.samples.filter(s => s.source.includes("/v1/images/generations'")).every(s => !s.source.includes('Idempotency-Key')))).toBe(true)
  })

  it('keeps reference edits and parent-bound Grok actions on the original guide', async () => {
    showImageCatalog()
    const { wrapper } = await setup(imageLink('grok-imagine-2-0-ext'))
    const detail = wrapper.get('article')
    const sample = async (label: string) => {
      await detail.findAll('[role="tab"]').find(t => t.text() === label)!.trigger('click')
      return detail.get('.examples pre code').text()
    }
    const edit = await sample('参考图编辑')
    expect(edit).toContain('"image_urls"')
    expect(edit).toContain('"n": 1')
    expect(edit).not.toMatch(/resolution|Idempotency-Key/)
    for (const [tab, path] of [['异步提交', 'generations/async'], ['分割', 'GENERATION_TASK_ID/segment'], ['区域编辑', 'SEGMENT_TASK_ID/region_edit']]) {
      const command = await sample(tab)
      expect(command).toContain(path)
      expect(command).toContain('Idempotency-Key:')
      expect(command).not.toMatch(/source_task_id|image_id|credits_cost/)
      if (tab === '区域编辑') expect(command).toContain('"object_indices"')
    }
    expect(detail.text()).toContain('旧 object_indices 不继承')
    expect(detail.text()).toContain('miss 时不能继续区域编辑')
  })

  it('documents Muse creation, polling and download only for its visible catalog row', async () => {
    const muse = { ...catalog.groups[0], id: 'muse-video', rows: [row('muse-video-per-second', 'muse-video')] }
    getCatalog.mockResolvedValue(success({ ...catalog, groups: [muse] }))
    const { wrapper } = await setup(modelDocLink('muse-video'))
    expect(wrapper.get('article h1').text()).toBe('Muse 视频生成')
    expect(wrapper.findAll('article .endpoint .method').map(el => el.text())).toEqual(['POST', 'GET', 'GET'])
    expect(wrapper.get('article .fields').text()).toContain('task_id')
    expect(wrapper.findAll('article [role="tab"]').map(el => el.text())).toEqual(['创建任务', '查询状态', '下载视频'])
  })

  it('lists Seedance before Muse in both video directories', async () => {
    const muse = { ...catalog.groups[0], id: 'muse-video', rows: [row('muse-video-per-second', 'muse-video')] }
    getCatalog.mockResolvedValue(success({ ...catalog, groups: [muse, ...catalog.groups] }))
    const { wrapper } = await setup()
    for (const selector of ['.reference-sidebar .family-group > summary', '.cards details > summary']) {
      expect(wrapper.findAll(selector).map(summary => summary.text())).toEqual(['Seedance', 'Muse'])
    }
  })

  it('groups models by category and puts the base 2.5 model beside its variants', async () => {
    getCatalog.mockResolvedValue(success({ ...catalog, groups: [...catalog.groups, { ...catalog.groups[0], id: 'seedance-2-5', rows: [row('seedance-2-5-4k', '4K')] }] }))
    const { wrapper } = await setup()
    expect(wrapper.findAll('.reference-sidebar')).toHaveLength(1)
    expect(wrapper.findAll('.reference-sidebar .entry:not(.model-entry)')).toHaveLength(6)
    expect(wrapper.findAll('.reference-sidebar .model-entry')).toHaveLength(4)
    expect(wrapper.get('.cards h3').text()).toContain('视频')
    expect(wrapper.get('.reference-sidebar .family-group').element).toHaveProperty('open', true)
    expect(wrapper.get('.cards details').element).toHaveProperty('open', true)
    expect(wrapper.find('details:not([open])').exists()).toBe(false)
    expect(wrapper.findAll('.cards a')).toHaveLength(4)
    const expectedOrder = ['seedance-2-5', 'seedance-2-5-flash-special', 'seedance-2-5-v1-special', 'seedance-2-0'].map(modelDocLink)
    for (const selector of ['.cards a', '.reference-sidebar .model-entry']) {
      expect(wrapper.findAll(selector).map(a => a.attributes('href'))).toEqual(expectedOrder)
    }
    expect(wrapper.find('.reference-nav').exists()).toBe(false)
    expect(wrapper.find('a[href="/models"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('未公开组')
  })

  it('searches the category sidebar by model and specification, and can collapse it', async () => {
    const { wrapper } = await setup()
    const button = wrapper.get('.mobile-menu')
    expect(button.attributes('aria-expanded')).toBe('false')
    await button.trigger('click')
    expect(button.attributes('aria-expanded')).toBe('true')
    const nav = wrapper.get('#reference-directory')
    expect(nav.classes()).toContain('opened')
    expect(nav.findAll('.model-entry')).toHaveLength(3)
    await nav.get('input').setValue('V1 720P')
    expect(nav.findAll('.entry')).toHaveLength(1)
    expect(nav.get('.entry').attributes('href')).toBe(modelDocLink('seedance-2-5-v1-special'))
    await nav.get('input').setValue('getVideoPrices')
    expect(nav.findAll('.entry')).toHaveLength(1)
    expect(nav.get('.entry').attributes('href')).toBe(`${base}/getVideoPrices`)
    await nav.get('input').setValue('未公开组')
    expect(nav.findAll('.entry')).toHaveLength(0)
    expect(nav.get('[role="status"]').text()).toContain('未找到')
    await button.trigger('click')
    expect(button.attributes('aria-expanded')).toBe('false')
  })

  it('shows the 3zapi provider, native model, content request and nested result on a fresh deep link', async () => {
    const { wrapper } = await setup(modelDocLink('seedance-2-0'))
    const text = wrapper.text()
    expect(wrapper.get('.intro').text()).not.toMatch(/provider|doubao-seedance-2-0-260128/)
    expect(wrapper.get('.model-parameters .api-model-id code').text()).toBe('doubao-seedance-2-0-260128')
    expect(wrapper.get('.quote-parameters dd code').text()).toBe('3zapi')
    expect(text).not.toMatch(/ark|globalaiopc/i)
    expect(text).toContain('"model":"doubao-seedance-2-0-260128"')
    expect(text).toContain('"content":[{"type":"text"')
    expect(text).toContain('"video_url": "https://example.invalid/video.mp4"')
    expect(text).toContain('Idempotency-Key')
    expect(text).toContain('未开通该线路的旧版调用不保证重放')
    expect(text).not.toMatch(/result_url|停用的规格|不得复制的采购信息/)
    expect(wrapper.findAll('.fields h2').map(section => section.text())).toEqual(['创建参数', '目录规格（2）', '查价与查账字段', '完整接口参数'])
    expect(wrapper.get('.fields').text()).toContain('video_url.url')
    expect(wrapper.findAll('.protocol-links a').map(a => a.attributes('href'))).toEqual([`${base}/createDiscountVideo`, `${base}/readDiscountVideo`])
    expect(wrapper.findAll('.model-specifications li')).toHaveLength(2)
  })

  it('pairs each Seedance 2.5 command with its response inline before the visible specs', async () => {
    const pairs = [
      ['480p', 'row-1786974751489', 'row-1786974751659'], ['720p', 'row-1786974750959', 'row-1786974751152'],
      ['1080p', 'row-1786974745545', 'row-1786974750779'], ['4k', 'seedance-2-5-4k', 'seedance-2-5-4k-input']
    ]
    const rows = pairs.flatMap(([size, plain, ref]) => [row(ref, `${size.toUpperCase()}-input`), row(plain, size.toUpperCase())])
    getCatalog.mockResolvedValue(success({ ...catalog, groups: [{ ...catalog.groups[0], id: 'seedance-2-5', rows }] }))
    const { wrapper } = await setup(modelDocLink('seedance-2-5'))
    const detail = wrapper.get('article.seedance-guide')
    expect(detail.find('aside').exists()).toBe(false)
    const create = detail.get('section[aria-labelledby="sd25-create"]')
    const read = detail.get('section[aria-labelledby="sd25-read"]')
    expect(create.findAll('h3').map(el => el.text())).toEqual(['创建请求', '创建响应'])
    expect(read.findAll('h3').map(el => el.text())).toEqual(['查询请求', '查询响应'])
    expect(create.get('pre').text()).toContain('"resolution": "720p"')
    expect(read.get('pre').text()).toContain('/$TASK_ID')
    expect(detail.get('.api-model-id code').text()).toBe('doubao-seedance-2-5-260628')
    expect(detail.findAll('tbody tr')).toHaveLength(pairs.length)
  })

  it('keeps the special edition request separate and only shows verified examples', async () => {
    const { wrapper, router } = await setup(modelDocLink('seedance-2-5-flash-special'))
    expect(wrapper.get('.intro').text()).not.toMatch(/provider|sd_2\.5_flash_special/)
    expect(wrapper.get('.model-parameters').text()).not.toMatch(/provider|has_reference_video/)
    expect(wrapper.get('.quote-parameters dd code').text()).toBe('3zapi_v2')
    expect(wrapper.text()).not.toMatch(/ark|globalaiopc/i)
    expect(wrapper.text()).toContain('"model":"sd_2.5_flash_special"')
    expect(wrapper.get('.model-examples').text()).toContain('"duration":5')
    expect(wrapper.text()).toContain('"prompt":')
    expect(wrapper.text()).toContain('Idempotency-Key')
    expect(wrapper.text()).toContain('"result_url": "https://example.invalid/video.mp4"')
    expect(wrapper.get(`.intro a[href="${base}/getVideoPrices"]`).text()).toContain('规格报价')
    expect(wrapper.findAll('.protocol-links a').map(a => a.attributes('href'))).toEqual([`${base}/createV2Video`, `${base}/readV2Video`])
    expect(wrapper.text()).not.toMatch(/contents\/generations\/tasks|video_url|"content"/)
    await router.push(modelDocLink('seedance-2-5-v1-special'))
    await flushPromises()
    expect(wrapper.get('.api-model-id code').text()).toBe('sd_2.5_special_v1')
    expect(wrapper.get('.model-examples').text()).toContain('"model":"sd_2.5_special_v1"')
    expect(wrapper.text()).not.toContain('sd_2.5_flash_special')
  })

  it.each([false, true])('documents the exact relay ID and matches the example to visible specs (ref only: %s)', async refOnly => {
    const groupId = 'seedance-2-5-relay-special'
    const rows = ['720p', '1080p'].flatMap(size => [row(`sd-2-5-orelay-special-${size}`, size, !refOnly), row(`sd-2-5-orelay-special-${size}-ref`, `${size} 有参考视频`)])
    getCatalog.mockResolvedValue(success({ ...catalog, groups: [{ ...catalog.groups[0], id: groupId, rows }] }))
    const { wrapper } = await setup(modelDocLink(groupId))
    expect(wrapper.get('h1').text()).toBe('Seedance 2.5 官转特价版')
    expect(wrapper.findAll('.model-entry .method').map(el => el.text())).toEqual(['POST'])
    expect(wrapper.findAll('.protocol-links .method').map(el => el.text())).toEqual(['POST', 'GET'])
    expect(wrapper.get('.api-model-id code').text()).toBe('sd_2.5_ORelay_special')
    const curl = wrapper.get('.model-examples pre').text()
    expect(curl).toContain('/v2/model-center/tasks')
    expect(curl).toContain('"model":"sd_2.5_ORelay_special"')
    expect(curl.includes('"reference_videos":[')).toBe(refOnly)
    expect(wrapper.get('.fields').text()).toContain('has_reference_video')
    expect(wrapper.findAll('.model-specifications li')).toHaveLength(refOnly ? 2 : 4)
  })

  it('does not resolve disabled models or reuse successful data after a failed navigation', async () => {
    const { wrapper, router } = await setup(modelDocLink('gpt-image-2'))
    expect(wrapper.text()).toContain('此模型不在当前目录中')
    await router.push(modelDocLink('seedance-2-0'))
    await flushPromises()
    expect(wrapper.find('.model-examples').exists()).toBe(true)
    getCatalog.mockRejectedValueOnce({ status: 403 })
    await router.push(modelDocLink('seedance-2-5-flash-special'))
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('无法加载模型目录')
    expect(wrapper.find('.model-examples').exists()).toBe(false)
  })

  it('keeps the directory entries mounted while navigating between models', async () => {
    const { wrapper, router } = await setup(modelDocLink('seedance-2-0'))
    const firstEntry = wrapper.get('.model-entry').element
    let complete!: (value: ReturnType<typeof success>) => void
    getCatalog.mockImplementationOnce(() => new Promise(resolve => { complete = resolve }))
    await router.push(modelDocLink('seedance-2-5-flash-special'))
    await flushPromises()
    expect(wrapper.get('.model-entry').element).toBe(firstEntry)
    complete(success(catalog))
    await flushPromises()
    expect(wrapper.get('.model-entry').element).toBe(firstEntry)
    expect(wrapper.get('.api-model-id code').text()).toBe('sd_2.5_flash_special')
  })

  it('navigates between a model and an original interface inside the same shell', async () => {
    const { wrapper, router } = await setup(`${base}/createDiscountVideo`)
    const shell = wrapper.get('.reference').element
    expect(wrapper.findAll('.reference-sidebar .entry:not(.model-entry)')).toHaveLength(6)
    await wrapper.get(`.model-entry[href="${modelDocLink('seedance-2-0')}"]`).trigger('click')
    await flushPromises()
    expect(wrapper.get('.reference').element).toBe(shell)
    expect(wrapper.get('h1').text()).toContain('Seedance 2.0')
    expect(wrapper.findAll('.model-examples h3').map(el => el.text())).toEqual(['创建请求', '创建响应', '查询请求', '查询响应'])
    await wrapper.get('.mobile-menu').trigger('click')
    await router.push(`${base}/getVideoPrices`)
    await flushPromises()
    expect(wrapper.get('.reference').element).toBe(shell)
    expect(wrapper.get('h1').text()).toBe('查询模型报价')
    expect(wrapper.get('.mobile-menu').attributes('aria-expanded')).toBe('false')
    expect(wrapper.find('.model-examples').exists()).toBe(false)
  })

  it.each([401, 403, 500])('keeps the public interface available after a catalog %i response', async status => {
    getCatalog.mockResolvedValueOnce({ ok: false, status })
    const { wrapper, router } = await setup(`${base}/createDiscountVideo`)
    expect(router.currentRoute.value.path).toBe(`${base}/createDiscountVideo`)
    expect(wrapper.get('h1').text()).toBe('创建视频任务')
    expect(wrapper.findAll('.reference-sidebar .entry')).toHaveLength(6)
    expect(wrapper.find('.model-entry').exists()).toBe(false)
    expect(wrapper.find('.seedance-examples').exists()).toBe(true)
  })

  it.each([
    { enabled: false, login: false, backend: false },
    { enabled: true, login: true, backend: false },
    { enabled: true, login: false, backend: true }
  ])('does not request or reveal model names without policy access %j', async settings => {
    const { wrapper } = await setup(`${base}/createDiscountVideo`, settings)
    expect(getCatalog).not.toHaveBeenCalled()
    expect(wrapper.find('.model-entry').exists()).toBe(false)
    expect(wrapper.get('.reference-sidebar').text()).not.toContain('Seedance 2.0')
    expect(wrapper.findAll('.reference-sidebar .entry')).toHaveLength(6)
  })

  it.each([
    ['createDiscountVideo', ['Idempotency-Key', 'model', 'content', 'audio_url', 'role']],
    ['createV2Video', ['Idempotency-Key', 'model', 'prompt', 'reference_videos']],
    ['readDiscountVideo', ['id']], ['readV2Video', ['id']], ['getVideoTaskReceipt', ['provider', 'id']]
  ] as const)('renders the shared request layout for %s', async (id, expected) => {
    const { wrapper } = await setup(`${base}/${id}`)
    const request = wrapper.get('.seedance-fields')
    const names = request.findAll('.field-name').map(field => field.text())
    expect(names.filter(name => name === 'Authorization')).toHaveLength(1)
    expect(names).toEqual(expect.arrayContaining([...expected]))
    expect(request.text()).not.toMatch(/AUTHORIZATIONS|REQUEST BODY SCHEMA/)
  })

  it('distinguishes actual-credit tasks from legacy token usage and explains both 409 cases', () => {
    const create = spec.paths['/api/v3/contents/generations/tasks'].post
    expect(create.responses['409'].description).toContain('`conflict`')
    expect(create.responses['409'].description).toContain('`submission_unconfirmed`')
    const read = spec.paths['/api/v3/contents/generations/tasks/{id}'].get
    expect(read.responses['200'].content['application/json'].example).not.toHaveProperty('usage')
    const receipt = spec.paths['/v1/sub2api/video/{provider}/tasks/{id}/receipt'].get
    const { examples } = receipt.responses['200'].content['application/json']
    expect(examples.settled.value).toMatchObject({ provider: '3zapi', billing_status: 'settled', actual_cost: '2.34', usage: null })
    expect(examples.legacy.value.usage.completion_tokens).toBeGreaterThan(0)
  })

  it('renders all response statuses and nested schema fields outside Redoc', async () => {
    const { wrapper } = await setup(`${base}/getVideoPrices`)
    const request = wrapper.get('.seedance-fields')
    expect(request.findAll('.field-name').map(el => el.text())).toEqual(['Authorization'])
    expect(request.text()).toContain('此接口不需要请求体')
    const responses = wrapper.get('.responses')
    expect(responses.findAll('.response-status h3').map(heading => heading.text())).toEqual(['200', '401', '503'])
    expect(responses.text()).toContain('模型规格及报价快照')
    expect(responses.text()).toContain('array<object>')
    expect(responses.text()).toContain('has_reference_video')
    expect(responses.text()).toContain('可为 null')
    expect(responses.text()).toContain('"unquotable"')
    const fields = responses.findAll('.field')
    expect(fields.find(field => field.text().includes('has_reference_video'))?.text()).toContain('必填')
  })

  it('keeps highlighted example text identical to the source when switching tabs', async () => {
    const { wrapper } = await setup(`${base}/getVideoPrices`)
    const [request, response] = wrapper.findAll('.seedance-example-card')
    const samples = spec.paths['/v1/sub2api/video/prices'].get['x-codeSamples']
    for (const [index, tab] of request.findAll('[role="tab"]').entries()) {
      await tab.trigger('click')
      expect(request.get('pre code').element.textContent).toBe(samples[index].source)
    }
    expect(response.get('.syntax-key').text()).toMatch(/^".*"$/)
    await response.findAll('[role="tab"]').find(t => t.text() === '401')!.trigger('click')
    expect(response.text()).toContain('身份验证失败')
    expect(response.find('pre').exists()).toBe(false)
  })

  it('uses only public provider IDs throughout the downloadable OpenAPI reference', () => {
    expect(spec.components.schemas.VideoProvider.enum).toEqual(['3zapi', '3zapi_v2'])
    const prices = spec.paths['/v1/sub2api/video/prices'].get.responses['200'].content['application/json'].example
    const receipt = spec.paths['/v1/sub2api/video/{provider}/tasks/{id}/receipt'].get
    const { settled, pending } = receipt.responses['200'].content['application/json'].examples
    expect(prices.items.map((item: { provider: string }) => item.provider)).toEqual(['3zapi', '3zapi', '3zapi_v2'])
    expect(prices.items[0]).toMatchObject({ billing_unit: 'million_total_tokens', pricing_mode: 'actual_credits', unit_price: '52.92' })
    expect(specSource).not.toMatch(/44\.1|26\.46|1\.20|上游积分|Ark/i)
    expect([settled.value.provider, pending.value.provider]).toEqual(['3zapi', '3zapi_v2'])
    expect(receipt['x-codeSamples'][0].source).toContain('/video/3zapi/tasks/$TASK_ID/receipt')
    expect(specSource).not.toMatch(/ark|globalaiopc|apimart|volcengine|volces|火山|方舟/i)
  })

  it('preserves the original operation hash links', async () => {
    const { router, wrapper } = await setup(`${base}#operation/readDiscountVideo`)
    expect(router.currentRoute.value.path).toBe(`${base}/readDiscountVideo`)
    expect(wrapper.get('h1').text()).toBe('查询视频任务')
  })

  it('clears model names and examples when an authenticated catalog reload fails', async () => {
    const { wrapper, auth } = await setup(modelDocLink('seedance-2-0'), { enabled: true, login: true, backend: false }, true)
    getCatalog.mockResolvedValueOnce({ ok: false, status: 403 })
    auth.token = 'replacement-token'
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('无法加载模型目录')
    expect(wrapper.find('.model-entry').exists()).toBe(false)
    expect(wrapper.find('.model-examples').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('Seedance 2.0')
    expect(wrapper.findAll('.reference-sidebar .entry')).toHaveLength(6)
  })

  it('invalidates visible and pending catalog data when the principal changes', async () => {
    const { wrapper, auth } = await setup(modelDocLink('seedance-2-0'), { enabled: true, login: true, backend: false }, true)
    expect(wrapper.find('.model-examples').exists()).toBe(true)
    expect(getCatalog.mock.calls.at(-1)?.[1].headers.Authorization).toBe('Bearer first-token')
    let complete!: (value: ReturnType<typeof success>) => void
    getCatalog.mockImplementationOnce(() => new Promise(resolve => { complete = resolve }))
    auth.user = { id: 43, role: 'user' } as NonNullable<typeof auth.user>
    await flushPromises()
    expect(wrapper.find('.model-examples').exists()).toBe(false)
    expect(wrapper.find('.model-entry').exists()).toBe(false)
    const pending = getCatalog.mock.calls.at(-1)?.[1].signal as AbortSignal
    auth.token = null
    auth.user = null
    await flushPromises()
    expect(pending.aborted).toBe(true)
    complete(success(catalog))
    await flushPromises()
    expect(wrapper.find('.model-examples').exists()).toBe(false)
    expect(wrapper.find('.model-entry').exists()).toBe(false)
    expect(wrapper.get('[role="alert"]').text()).toContain('无法加载模型目录')
  })
})
