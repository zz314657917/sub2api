import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import SaleForm from '../GlobalAIOPCSaleForm.vue'
import ReviewPanel from '../GlobalAIOPCReviewPanel.vue'
import VideoView from '@/views/admin/GlobalAIOPCVideoView.vue'
import type { SaleRule, VideoSKU } from '@/api/admin/globalaiopcVideo'
const api = vi.hoisted(() => ({ catalog: vi.fn(), sync: vi.fn(), save: vi.fn(), previewOfficial: vi.fn(), confirmOfficial: vi.fn(), reviews: vi.fn(), reconcile: vi.fn() }))
const accounts = vi.hoisted(() => vi.fn())
vi.mock('@/api/admin/globalaiopcVideo', () => ({ videoAdmin: api }))
vi.mock('@/api/admin/accounts', () => ({ list: accounts, default: { list: accounts } }))
const fixture: VideoSKU = { sku: 'Hd-001', model_key: 'Seedance-2.5', display_name: '', billing_unit: 'TIME_TOKEN_BASED', unit_price: '', price_display: '7 折', configured: true, official_discount_eligible: true, revision: 'a1', resolution: '720p', has_reference_video: false }
const mountRule = (patch: Partial<VideoSKU> = {}, rule?: SaleRule) => mount(SaleForm, { props: { sku: { ...fixture, ...patch }, rule, busy: false } })
const input = (id: string) => `[data-testid="${id}"]`
beforeEach(() => vi.resetAllMocks())

describe('V2 per-account sale contract', () => {
  it.each([['Seedance-2.5', '1080p', '0.9'], ['seedance_2_0-fast', '720p', '0.8'], ['Seedance-2.0', '4K', ''], ['HappyHorse', '720p', '']])('suggests only an eligible non-4K Seedance customer price: %s %s', (model_key, resolution, expected) => {
    const w = mountRule({ model_key, resolution })
    expect(w.get<HTMLInputElement>(input('customer-discount')).element.value).toBe(expected)
    expect(w.get<HTMLInputElement>(input('purchase-discount')).element.value).toBe('')
    expect(w.get<HTMLInputElement>(input('sale-confirmed')).element.checked).toBe(false)
  })
  it('saves exact decimals with the observed SKU revision only after confirmation', async () => {
    const w = mountRule()
    await w.get(input('credit-rate')).setValue('0.000035')
    await w.get(input('max-credits')).setValue('1200')
    await w.get(input('purchase-discount')).setValue('0.7')
    await w.get(input('sale-confirmed')).setValue(true)
    await w.get('form').trigger('submit')
    expect(w.emitted('save')?.[0][0]).toEqual({ sku: 'Hd-001', sku_revision: 'a1', mode: 'official_discount', customer_discount: '0.9', purchase_discount: '0.7', credit_rate: '0.000035', max_credits: '1200', confirmed: true })
  })
  it('locks the special-edition rate without assuming a cap or enabling sale', async () => {
    const w = mountRule({ model_key: 'sd_2.5_flash_special', billing_unit: 'TIME_BASED', fixed_cost_multiplier: '1.3' })
    expect(w.get('select').attributes('disabled')).toBeDefined()
    for (const [id, value] of [['credit-rate', '1'], ['cost-multiplier', '1.3']]) {
      expect(w.get<HTMLInputElement>(input(id)).element.value).toBe(value)
      expect(w.get(input(id)).attributes('readonly')).toBeDefined()
    }
    expect(w.get<HTMLInputElement>(input('max-credits')).element.value).toBe('')
    expect(w.get<HTMLInputElement>(input('max-credits')).element.required).toBe(true)
    await w.get('form').trigger('submit')
    expect(w.emitted('save')).toBeUndefined()
    await w.get(input('max-credits')).setValue('10')
    await w.get('form').trigger('submit')
    expect(w.emitted('save')?.[0][0]).toMatchObject({ mode: 'cost_multiplier', credit_rate: '1', cost_multiplier: '1.3', max_credits: '10', confirmed: false })
  })
  const autoSKU = { billing_unit: 'TIME_BASED', fixed_cost_multiplier: '1.3', auto_max_credits: '15.75000000' }
  it('prefills the supplied cap and lets the administrator lower or clear it', async () => {
    const w = mountRule(autoSKU)
    const cap = w.get<HTMLInputElement>(input('max-credits'))
    expect(cap.element.value).toBe(autoSKU.auto_max_credits)
    expect(cap.element.required).toBe(false)
    for (const value of [autoSKU.auto_max_credits, '7.25', '']) {
      await cap.setValue(value)
      await w.get('form').trigger('submit')
      expect(w.emitted('save')?.at(-1)?.[0]).toMatchObject({ max_credits: value, confirmed: false })
    }
  })
  it('preserves a saved safety cap instead of overwriting it with the automatic cap', async () => {
    const rule: SaleRule = { sku: fixture.sku, sku_revision: fixture.revision, mode: 'cost_multiplier', credit_rate: '1', cost_multiplier: '1.3', max_credits: '6.25000000', confirmed: true }
    const w = mountRule(autoSKU, rule)
    expect(w.get<HTMLInputElement>(input('max-credits')).element.value).toBe(rule.max_credits)
    await w.get('form').trigger('submit')
    expect(w.emitted('save')?.[0][0]).toMatchObject({ max_credits: rule.max_credits, confirmed: false })
  })
  it.each(['0', '-1', 'invalid', '999999999999.00000002'])('rejects an invalid or excessive explicit cap: %s', async (value) => {
    const w = mountRule({ ...autoSKU, auto_max_credits: '999999999999.00000001' })
    await w.get(input('max-credits')).setValue(value)
    await w.get('form').trigger('submit')
    expect(w.emitted('save')).toBeUndefined()
    expect(w.get('[role="alert"]').text()).not.toBe('')
  })
  it('uses admin-entered cost multiplier for point-priced SKUs and never guesses missing data', async () => {
    const w = mountRule({ model_key: 'MiniMax-H3', billing_unit: 'CALL_BASED', official_discount_eligible: false })
    expect(w.find('option[value="official_discount"]').exists()).toBe(false)
    await w.get(input('credit-rate')).setValue('0.1')
    await w.get(input('max-credits')).setValue('5')
    await w.get(input('cost-multiplier')).setValue('0')
    await w.get('form').trigger('submit')
    expect(w.emitted('save')).toBeUndefined()
    await w.get(input('cost-multiplier')).setValue('1.25')
    await w.get('form').trigger('submit')
    expect(w.emitted('save')?.[0][0]).toEqual({ sku: 'Hd-001', sku_revision: 'a1', mode: 'cost_multiplier', credit_rate: '0.1', max_credits: '5', cost_multiplier: '1.25', confirmed: false })
  })
  it('previews an explicit official SKU selection and confirms only against that preview snapshot', async () => {
    const account = (id: number, owner_user_id: number | null, enabled: boolean) => ({ id, name: `test-${id}`, owner_user_id, platform: 'openai', type: 'apikey', extra: { globalaiopc_v2_enabled: enabled } })
    accounts.mockResolvedValue({ items: [account(3, null, true)], pages: 1 })
    const officialSKU: VideoSKU = { ...fixture, sku: 'official-720', revision: 'sku-r1', official_public_model: 'doubao-seedance-2-5-260628', official_status: 'available', price_display: '44.1 积分 / 百万 Token', has_reference_video: false }
    const catalog = { catalog_revision: 'catalog-r1', skus: [officialSKU], rules: {} }
    api.catalog.mockResolvedValue(catalog)
    api.previewOfficial.mockResolvedValue({ catalog_revision: 'catalog-r1', preview_version: 'preview-r1', items: [{ sku: 'official-720', sku_revision: 'sku-r1', max_credits: '', public_model: officialSKU.official_public_model, resolution: '720p', has_reference_video: false, account_price_display: officialSKU.price_display, account_input_token_price: '44.1', account_output_token_price: '44.1', estimated_unit_price: '52.92', estimated_billing_unit: 'million_total_tokens', reserve_credits_per_second: '1.5', max_duration_seconds: 30, estimated_max_charge: '54.00000000', cost_multiplier: '1.20' }] })
    api.confirmOfficial.mockResolvedValue({ ...catalog, skus: [{ ...officialSKU, official_status: 'confirmed', official_enabled: true, official_rule_revision: 'sku-r1' }] })
    const w = mount(VideoView, { global: { stubs: { AppLayout: { template: '<div><slot/></div>' }, RouterLink: true } } })
    await flushPromises()
    await w.get('select').setValue('3'); await flushPromises()
    await w.get('[aria-label="开售：official-720"]').setValue(true)
    await w.get('section[aria-labelledby="official-sale-heading"] form').trigger('submit'); await flushPromises()
    expect(api.previewOfficial).toHaveBeenCalledWith(3, { catalog_revision: 'catalog-r1', items: [{ sku: 'official-720', sku_revision: 'sku-r1', max_credits: '' }] })
    expect(w.text()).toContain('52.92 本站余额单位 / 百万输入与输出 Token 合计')
    expect(w.text()).toContain('自动预留：1.5 积分/秒 × 生成秒数 × 1.20')
    expect(w.text()).toContain('最长 30 秒，最高预留 54.00000000 本站余额单位')
    await w.findAll('button').find(b => b.text() === '确认变更 1 项')!.trigger('click'); await flushPromises()
    expect(api.confirmOfficial).toHaveBeenCalledWith(3, { catalog_revision: 'catalog-r1', items: [{ sku: 'official-720', sku_revision: 'sku-r1', max_credits: '' }], preview_version: 'preview-r1' })
    expect(w.text()).toContain('已确认开售 1 个官方折扣版规格。')
    expect(w.text()).toContain('按实扣 × 官方版倍率 · 自动预留')
    expect(w.text()).not.toContain('禁止出售')
  })
  it('stops stale bindings by their old revision and defaults the new revision to automatic reservation', async () => {
    accounts.mockResolvedValue({ items: [{ id: 3, name: 'test', platform: 'openai', type: 'apikey', extra: { globalaiopc_v2_enabled: true } }], pages: 1 })
    const stale = { ...fixture, official_public_model: 'doubao-seedance-2-5-260628', official_status: 'blocked', official_enabled: true, official_rule_revision: 'old' }
    const catalog = { catalog_revision: 'current', skus: [stale], rules: {} }
    const disabled = [{ sku: fixture.sku, sku_revision: 'old' }]
    api.catalog.mockResolvedValue(catalog)
    api.previewOfficial.mockResolvedValue({ catalog_revision: 'current', preview_version: 'stop', items: null, disabled_skus: disabled })
    api.confirmOfficial.mockResolvedValue({ ...catalog, skus: [{ ...stale, official_enabled: false, official_status: 'available' }] })
    const w = mount(VideoView, { global: { stubs: { AppLayout: { template: '<div><slot/></div>' }, RouterLink: true } } })
    await flushPromises(); await w.get('select').setValue('3'); await flushPromises()
    expect(w.text()).toContain('不可开售')
    expect(w.text()).not.toContain('已确认开售')
    await w.get('[aria-label="停售：Hd-001"]').setValue(true)
    await w.get('section[aria-labelledby="official-sale-heading"] form').trigger('submit'); await flushPromises()
    await w.findAll('button').find(b => b.text() === '确认变更 1 项')!.trigger('click'); await flushPromises()
    expect(api.confirmOfficial).toHaveBeenCalledWith(3, { catalog_revision: 'current', items: [], disable_skus: disabled, preview_version: 'stop' })
    expect(w.get<HTMLInputElement>('[aria-label="单笔上限：Hd-001"]').element.value).toBe('')
    expect(w.find('[aria-label="重新开售：Hd-001"]').exists()).toBe(false)
  })
  it('invalidates an official preview when the selected cap changes', async () => {
    const account = { id: 3, name: 'test-3', owner_user_id: null, platform: 'openai', type: 'apikey', extra: { globalaiopc_v2_enabled: true } }
    accounts.mockResolvedValue({ items: [account], pages: 1 })
    api.catalog.mockResolvedValue({ catalog_revision: 'catalog-r1', skus: [{ ...fixture, official_public_model: 'doubao-seedance-2-5-260628', official_status: 'available' }], rules: {} })
    api.previewOfficial.mockResolvedValue({ catalog_revision: 'catalog-r1', preview_version: 'preview-r1', items: [{ sku: 'Hd-001', sku_revision: 'a1', max_credits: '100', public_model: 'doubao-seedance-2-5-260628', resolution: '720p', has_reference_video: false, estimated_max_charge: '10', cost_multiplier: '1.2' }] })
    const w = mount(VideoView, { global: { stubs: { AppLayout: { template: '<div><slot/></div>' }, RouterLink: true } } })
    await flushPromises(); await w.get('select').setValue('3'); await flushPromises()
    const cap = w.get('[aria-label="单笔上限：Hd-001"]')
    await cap.setValue('100')
    const form = w.get('section[aria-labelledby="official-sale-heading"] form')
    expect(form.get('button[type="submit"]').attributes('disabled')).toBeDefined()
    await w.get('[aria-label="开售：Hd-001"]').setValue(true)
    await form.trigger('submit'); await flushPromises()
    expect(w.findAll('button').some(b => b.text() === '确认变更 1 项')).toBe(true)
    await cap.setValue('110')
    expect(w.findAll('button').some(b => b.text() === '确认变更 1 项')).toBe(false)
  })
  it('lists only enabled system accounts across pages, uses exact account for sync and resets on switch', async () => {
    const account = (id: number, owner_user_id: number | null, enabled: boolean) => ({ id, name: `test-${id}`, owner_user_id, platform: 'openai', type: 'apikey', extra: { globalaiopc_v2_enabled: enabled } })
    accounts.mockResolvedValueOnce({ items: [account(1, 70, true), account(2, null, false)], pages: 2 }).mockResolvedValueOnce({ items: [account(3, null, true), account(4, null, true)], pages: 2 })
    api.catalog.mockResolvedValue({ skus: [], rules: {} }); api.sync.mockResolvedValue({ skus: [fixture], rules: {} })
    const w = mount(VideoView, { global: { stubs: { AppLayout: { template: '<div><slot/></div>' }, RouterLink: true } } })
    await flushPromises()
    expect(w.findAll('option').map(o => o.element.value)).toEqual(['0', '3', '4'])
    expect(accounts).toHaveBeenLastCalledWith(2, 100, expect.objectContaining({ owner_filter: 'system', type: 'apikey' }))
    await w.get('select').setValue('3'); await flushPromises()
    await w.findAll('button').find(b => b.text() === '同步账号价格树')!.trigger('click'); await flushPromises()
    expect(api.sync).toHaveBeenCalledWith(3); expect(w.text()).toContain('Seedance-2.5'); expect(w.text()).toContain('禁止出售')
    await w.findAll('button').find(b => b.text() === '设置售价')!.trigger('click')
    expect(w.findComponent(SaleForm).exists()).toBe(true)
    await w.get('select').setValue('4'); await flushPromises()
    expect(api.catalog).toHaveBeenCalledWith(4); expect(w.findComponent(SaleForm).exists()).toBe(false); expect(w.text()).not.toContain('Hd-001')
  })
})

describe('V2 manual reconciliation', () => {
  const task = { id: 21, account_id: 41, user_id: 9, api_key_id: 4, group_id: 12, task_id: '', state: 'unknown', reserved_cost: '3.50000000', snapshot: { max_credits: '10' }, amount: null }
  async function open(action: string, task_id = '', amount: string | null = null) {
    api.reviews.mockResolvedValue({ items: [{ ...task, task_id, amount }], next_after_id: 0 }); api.reconcile.mockResolvedValue(undefined)
    const w = mount(ReviewPanel, { global: { stubs: { TotpStepUpDialog: true } } })
    await flushPromises(); await w.findAll('button').find(b => b.text() === '处理')!.trigger('click')
    await w.get('select').setValue(action); return w
  }
  it('requires evidence, explicit amount and action confirmation; distinguishes zero from absent', async () => {
    const w = await open('settle')
    expect(w.text()).toContain('上游积分：未提供'); expect(w.text()).toContain('原账号 #41')
    await w.get(input('evidence-ref')).setValue('BILL-01'); await w.get(input('review-amount')).setValue('0')
    await w.get('form').trigger('submit'); expect(api.reconcile).not.toHaveBeenCalled()
    await w.get(input('review-confirm')).setValue(true); await w.get('form').trigger('submit'); await flushPromises()
    expect(api.reconcile).toHaveBeenCalledWith(21, { action: 'settle', evidence_ref: 'BILL-01', amount: '0' })
  })
  it('requires explicit platform absorption and preserves all numbers in the receipt', async () => {
    const w = await open('absorb_overage', 'original', '10.00000001')
    expect(w.get('option[value="settle"]').attributes('disabled')).toBeDefined()
    expect(w.get(input('review-amount')).attributes('readonly')).toBeDefined()
    await w.get(input('review-confirm')).setValue(true); await w.get(input('evidence-ref')).setValue('BILL-4')
    await w.get(input('review-amount')).setValue('9'); await w.get('form').trigger('submit')
    expect(api.reconcile).not.toHaveBeenCalled()
    await w.get(input('review-amount')).setValue('10.00000001')
    api.reconcile.mockResolvedValue({ ...task, amount: '10.00000001', settled_amount: '10.00000001', charged_cost: '3.5', absorbed_cost: '0.00000001' })
    await w.get('form').trigger('submit'); await flushPromises()
    expect(api.reconcile).toHaveBeenCalledWith(21, { action: 'absorb_overage', amount: '10.00000001', evidence_ref: 'BILL-4' })
    expect(w.text()).toContain('账单结算积分：10.00000001'); expect(w.text()).toContain('平台承担零售价差：0.00000001')
  })
  it('allows a verified bill for invalid negative evidence without letting ordinary settlement exceed the cap', async () => {
    const w = await open('settle', 'original', '-2')
    expect(w.get(input('review-amount')).attributes('readonly')).toBeUndefined()
    await w.get(input('evidence-ref')).setValue('BILL-3'); await w.get(input('review-confirm')).setValue(true)
    await w.get(input('review-amount')).setValue('10.00000001'); await w.get('form').trigger('submit')
    expect(api.reconcile).not.toHaveBeenCalled()
    await w.get(input('review-amount')).setValue('10'); await w.get('form').trigger('submit'); await flushPromises()
    expect(api.reconcile).toHaveBeenCalledWith(21, { action: 'settle', amount: '10', evidence_ref: 'BILL-3' })
  })
  it('rejects a link as refund evidence and hides bind for an existing native task', async () => {
    const w = await open('refund', 'upstream-12')
    expect(w.find('option[value="bind"]').exists()).toBe(false)
    await w.get(input('evidence-ref')).setValue('https://upstream/bill'); await w.get(input('review-confirm')).setValue(true)
    await w.get('form').trigger('submit'); expect(api.reconcile).not.toHaveBeenCalled()
    await w.get(input('evidence-ref')).setValue('RF-002'); await w.get('form').trigger('submit'); await flushPromises()
    expect(api.reconcile).toHaveBeenCalledWith(21, { action: 'refund', evidence_ref: 'RF-002' })
  })
  it('binds only the native task identified by an external receipt', async () => {
    const w = await open('bind')
    await w.get(input('evidence-ref')).setValue('UP:009'); await w.get(input('review-confirm')).setValue(true)
    for (const invalid of ['...', 'task:17', 'a'.repeat(129)]) {
      await w.get(input('review-bind-id')).setValue(invalid); await w.get('form').trigger('submit')
      expect(api.reconcile).not.toHaveBeenCalled()
    }
    await w.get(input('review-bind-id')).setValue('_task-17.A'); await w.get('form').trigger('submit'); await flushPromises()
    expect(api.reconcile).toHaveBeenCalledWith(21, { action: 'bind', evidence_ref: 'UP:009', task_id: '_task-17.A' })
  })
})
