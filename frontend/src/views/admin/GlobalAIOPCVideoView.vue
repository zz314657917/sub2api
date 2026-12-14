<template>
  <AppLayout>
    <main class="space-y-4">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div><h1 class="text-xl font-semibold">GlobalAIOPC V2 视频</h1><p class="input-hint">仅管理账号价格树中的 video_gen。TTS、Suno、图像不在此目录。</p></div>
        <RouterLink to="/admin/accounts" class="btn btn-secondary">管理账号开关</RouterLink>
      </div>
      <nav class="flex flex-wrap gap-2" aria-label="视频运营">
        <button type="button" :class="['btn', tab === 'catalog' ? 'btn-primary' : 'btn-secondary']" :disabled="busy" @click="tab = 'catalog'">账号目录与售价</button>
        <button type="button" :class="['btn', tab === 'pricing' ? 'btn-primary' : 'btn-secondary']" :disabled="busy" @click="tab = 'pricing'">Seedance 定价倍率</button>
        <button type="button" :class="['btn', tab === 'review' ? 'btn-primary' : 'btn-secondary']" :disabled="busy" @click="tab = 'review'">待对账任务</button>
      </nav>
      <section v-show="tab === 'catalog'" class="space-y-4">
        <div class="card space-y-3 p-4">
          <label class="block font-medium">已启用的 V2 账号
            <select v-model="accountID" class="input mt-1 max-w-lg" :disabled="busy" @change="loadCatalog(false)">
              <option :value="0">选择账号</option>
              <option v-for="a in accounts" :key="a.id" :value="a.id">#{{ a.id }} · {{ a.name }}</option>
            </select>
          </label>
          <p v-if="!accounts.length && !busy && accountsLoaded" class="input-hint">没有已启用的账号。请在账号管理中创建或编辑 OpenAI API Key 账号，设置正确的上游地址并启用 V2 视频接口。</p>
          <div class="flex flex-wrap gap-2">
            <button type="button" class="btn btn-secondary" :disabled="busy" @click="loadAccounts">刷新账号列表</button>
            <button type="button" class="btn btn-secondary" :disabled="busy || !accountID" @click="loadCatalog(false)">读取已同步目录</button>
            <button type="button" class="btn btn-primary" :disabled="busy || !accountID" @click="loadCatalog(true)">同步账号价格树</button>
          </div>
        </div>
        <p v-if="busy" role="status">正在处理…</p>
        <p v-if="error" role="alert" class="text-red-600">{{ error }}</p>
        <p v-if="notice" role="status" class="text-sm text-green-700 dark:text-green-300">{{ notice }}</p>
        <GlobalAIOPCSaleForm v-if="editing" :key="`${accountID}/${editing.sku}/${editing.revision}`" :sku="editing" :rule="catalog?.rules[editing.sku]" :busy="busy" @cancel="editing = null" @save="saveRule" />
        <section v-if="catalog" class="card space-y-3 p-4" aria-labelledby="official-sale-heading">
          <h2 id="official-sale-heading" class="font-medium">Seedance 官方折扣版开售</h2>
          <p class="input-hint">勾选规格即可开售，无需填写上限。按对应规格每秒预扣积分 × 生成秒数 × 官方版倍率自动预留，结算按实扣退差，超出预留转待对账。可选上限用于拦截预扣积分超限的订单。</p>
          <p v-if="!catalog.catalog_revision || !officialSkus.length" class="input-hint">暂无可核验的官方规格，请检查账号权限并同步目录。</p>
          <template v-else>
            <p class="text-sm">账号 #{{ accountID }} · {{ accounts.find(a => a.id === accountID)?.name }}，目录版本 <code class="break-all">{{ catalog.catalog_revision }}</code></p>
            <form class="space-y-3" @submit.prevent="previewOfficialSale">
              <div class="overflow-x-auto"><table class="w-full text-left text-sm">
                <thead><tr><th>模型 / SKU</th><th>规格</th><th>账号报价</th><th>核验状态</th><th>自动预留 / 可选上限</th><th>操作</th></tr></thead>
                <tbody>
                  <tr v-for="sku in officialSkus" :key="sku.sku" class="border-t dark:border-dark-600">
                    <td class="py-2 pr-3">{{ sku.official_public_model }}<br /><code class="break-all text-xs">{{ sku.sku }}</code></td>
                    <td class="pr-3">{{ sku.resolution || '分辨率未指定' }} · {{ referenceVideoLabel(sku.has_reference_video) }}</td>
                    <td class="pr-3">{{ sku.price_display || '未提供' }}</td>
                    <td class="pr-3">{{ officialStatusLabel(sku) }}<p v-if="sku.official_status_reason" class="input-hint">{{ sku.official_status_reason }}</p><p v-if="sku.official_rule_revision" class="input-hint">绑定修订：{{ sku.official_rule_revision }}</p></td>
                    <td>
                      <p v-if="sku.unit_price">{{ sku.unit_price }} 积分/秒</p>
                      <span v-if="sku.official_max_credits">上限 {{ sku.official_max_credits }} 积分</span>
                      <details v-else-if="isFreshOfficialCandidate(sku) && !canReenableOfficial(sku)">
                        <summary class="cursor-pointer input-hint">可选风控上限</summary>
                        <input v-model.trim="officialCaps[sku.sku]" type="text" inputmode="decimal" class="input w-32" :aria-label="`单笔上限：${sku.sku}`" placeholder="留空自动预留" :disabled="busy" @input="invalidateOfficialPreview" />
                      </details>
                    </td>
                    <td class="whitespace-nowrap">
                      <label v-if="isFreshOfficialCandidate(sku)" class="inline-flex items-center gap-2">
                        <input v-model="officialEnables[sku.sku]" type="checkbox" :aria-label="`${canReenableOfficial(sku) ? '重新开售' : '开售'}：${sku.sku}`" :disabled="busy" @change="invalidateOfficialPreview" />
                        <span>{{ canReenableOfficial(sku) ? '重新开售' : '开售' }}</span>
                      </label>
                      <label v-else-if="canDisableOfficial(sku)" class="inline-flex items-center gap-2">
                        <input v-model="officialDisables[sku.sku]" type="checkbox" :aria-label="`停售：${sku.sku}`" :disabled="busy" @change="invalidateOfficialPreview" />
                        <span>停售</span>
                      </label>
                      <span v-else class="input-hint">—</span>
                    </td>
                  </tr>
                </tbody>
              </table></div>
              <p class="input-hint">变价或修订过期的已开售规格，请先勾选“停售”提交一次；目录刷新后再对新修订预览开售。手工规则不会由此处覆盖或停售。</p>
              <button type="submit" class="btn btn-secondary" :disabled="busy || !officialOperationCount">预览变更</button>
            </form>
          </template>
          <div v-if="officialPreview" class="space-y-3 border-t pt-3 dark:border-dark-600">
            <h3 class="font-medium">确认清单（{{ officialPreviewOperationCount }} 项）</h3>
            <ul v-if="officialPreviewItems.length" class="space-y-2 text-sm">
              <li v-for="item in officialPreviewItems" :key="item.sku">
                <strong>{{ item.public_model }} · {{ item.resolution }} · {{ referenceVideoLabel(item.has_reference_video) }}</strong>
                <p class="break-all">SKU：{{ item.sku }} · 修订：{{ item.sku_revision }}</p>
                <p>账号报价：{{ item.account_price_display || '未提供' }}<span v-if="item.account_input_token_price || item.account_output_token_price">（输入 {{ item.account_input_token_price || '—' }} / 输出 {{ item.account_output_token_price || '—' }}）</span></p>
                <p>预计售价：{{ item.estimated_unit_price && item.estimated_billing_unit === 'million_total_tokens' ? `${item.estimated_unit_price} 本站余额单位 / 百万输入与输出 Token 合计` : '暂无可靠单位估价' }}</p>
                <p>自动预留：{{ item.reserve_credits_per_second }} 积分/秒 × 生成秒数 × {{ item.cost_multiplier }}。<span v-if="item.max_credits">风控上限 {{ item.max_credits }} 积分。</span>最长 {{ item.max_duration_seconds }} 秒，最高预留 {{ item.estimated_max_charge }} 本站余额单位。</p>
              </li>
            </ul>
            <div v-if="officialPreviewDisabled.length" class="space-y-1 text-sm">
              <p class="font-medium">停售规格</p>
              <ul><li v-for="item in officialPreviewDisabled" :key="`${item.sku}/${item.sku_revision}`" class="break-all">SKU：{{ item.sku }} · 绑定修订：{{ item.sku_revision }}</li></ul>
            </div>
            <p v-if="!officialPreviewMatchesDraft" role="alert" class="text-red-600">预览返回的操作集合与当前选择不一致，请重新读取目录后再预览。</p>
            <p class="input-hint">实际扣费以任务结算为准。如果目录、账号身份或倍率已改变，须重新预览。</p>
            <button type="button" class="btn btn-primary" :disabled="busy || !officialPreviewMatchesDraft" @click="confirmOfficialSale">确认变更 {{ officialPreviewOperationCount }} 项</button>
          </div>
        </section>
        <div v-if="catalog" class="card space-y-4 p-4">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <h2 class="font-medium">已同步目录（{{ catalog.skus.length }} 个 SKU）</h2>
            <input v-model="search" type="search" aria-label="筛选 SKU" placeholder="搜索模型、SKU 或分辨率" class="input max-w-xs" />
          </div>
          <p v-if="!catalog.skus.length" class="input-hint">尚无视频目录。同步只导入账号价格，不会自动开售。</p>
          <p v-else-if="!filtered.length" class="input-hint">未找到匹配的 SKU。</p>
          <div v-else class="overflow-x-auto"><table class="w-full text-left text-sm">
            <thead><tr><th>模型 / SKU</th><th>规格</th><th>账号价格 / 单位</th><th>对客定价</th><th>状态</th><th>操作</th></tr></thead>
            <tbody><tr v-for="sku in filtered" :key="sku.sku" class="border-t dark:border-dark-600">
              <td class="py-2 pr-3"><b>{{ sku.display_name || sku.model_key }}</b><br />{{ sku.model_key }}<span v-if="sku.child_model_key && sku.child_model_key !== sku.model_key"> / {{ sku.child_model_key }}</span><br /><code class="break-all text-xs">{{ sku.sku }}</code></td>
              <td class="pr-3">{{ sku.resolution || '分辨率未指定' }}<br />{{ sku.has_reference_video == null ? '参考视频未指定' : sku.has_reference_video ? '有参考视频' : '无参考视频' }}</td>
              <td class="pr-3">{{ sku.price_display || sku.billing_unit || '未提供' }}<br v-if="sku.price_display" /><span v-if="sku.price_display">{{ sku.billing_unit || '未知' }}</span>
                <p v-if="sku.unit_price" class="input-hint">上游预扣单价：{{ sku.unit_price }}（非最终价）</p>
                <p v-if="sku.input_token_price || sku.output_token_price" class="input-hint">输入 {{ sku.input_token_price || '—' }} / 输出 {{ sku.output_token_price || '—' }}</p>
              </td>
              <template v-if="sku.official_rule_revision">
                <td class="pr-3">按实扣 × 官方版倍率 · 自动预留<span v-if="sku.official_max_credits"> · 上限 {{ sku.official_max_credits }} 积分</span></td>
                <td class="pr-3">{{ officialStatusLabel(sku) }}</td>
              </template>
              <template v-else>
                <td class="pr-3">{{ pricingLabel(catalog.rules[sku.sku]) }}</td>
                <td class="pr-3">{{ sku.configured && catalog.rules[sku.sku]?.confirmed ? '已确认开售' : '禁止出售' }}</td>
              </template>
              <td><span v-if="sku.official_rule_revision" class="input-hint">官方折扣版</span><button v-else type="button" class="btn btn-secondary" :disabled="busy" @click="editSKU(sku)">设置售价</button></td>
            </tr></tbody>
          </table></div>
        </div>
      </section>
      <SeedancePricingForm v-if="tab === 'pricing'" @busy="busy = $event" @saved="invalidatePricingCatalog" />
      <GlobalAIOPCReviewPanel v-if="tab === 'review'" @busy="busy = $event" />
    </main>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import GlobalAIOPCSaleForm from '@/components/account/GlobalAIOPCSaleForm.vue'
import GlobalAIOPCReviewPanel from '@/components/account/GlobalAIOPCReviewPanel.vue'
import SeedancePricingForm from '@/components/account/SeedancePricingForm.vue'
import { list as listAccounts } from '@/api/admin/accounts'
import { videoAdmin, type OfficialDisableSelection, type OfficialSalePreview, type OfficialSaleRequest, type SaleRule, type VideoCatalog, type VideoSKU } from '@/api/admin/globalaiopcVideo'
import { extractApiErrorMessage } from '@/utils/apiError'
const tab = ref<'catalog' | 'review' | 'pricing'>('catalog')
const accounts = ref<{ id: number; name: string }[]>([])
const accountID = ref(0)
const accountsLoaded = ref(false)
const catalog = ref<VideoCatalog | null>(null)
const editing = ref<VideoSKU | null>(null)
const busy = ref(false)
const error = ref(''), notice = ref(''), search = ref('')
const officialCaps = ref<Record<string, string>>({})
const officialDisables = ref<Record<string, boolean>>({})
const officialEnables = ref<Record<string, boolean>>({})
const officialPreview = ref<OfficialSalePreview | null>(null)
const officialDraft = ref<OfficialSaleRequest | null>(null)
const officialSkus = computed(() => catalog.value?.skus.filter(s => s.official_status && s.official_public_model) ?? [])
const officialSelection = computed(() => officialSkus.value.flatMap(s => {
  if (!isFreshOfficialCandidate(s) || !officialEnables.value[s.sku]) return []
  const cap = canReenableOfficial(s) ? s.official_max_credits : officialCaps.value[s.sku]
  return [{ sku: s.sku, sku_revision: s.revision, max_credits: cap?.trim() ?? '' }]
}))
const officialDisableSelection = computed<OfficialDisableSelection[]>(() => officialSkus.value.flatMap(s => (
  canDisableOfficial(s) && officialDisables.value[s.sku] && s.official_rule_revision
    ? [{ sku: s.sku, sku_revision: s.official_rule_revision }]
    : []
)))
const officialOperationCount = computed(() => officialSelection.value.length + officialDisableSelection.value.length)
const officialPreviewItems = computed(() => officialPreview.value?.items ?? [])
const officialPreviewDisabled = computed(() => officialPreview.value?.disabled_skus ?? [])
const officialPreviewOperationCount = computed(() => officialDraft.value ? officialDraft.value.items.length + (officialDraft.value.disable_skus?.length ?? 0) : 0)
const officialPreviewMatchesDraft = computed(() => {
  const preview = officialPreview.value
  const draft = officialDraft.value
  if (!preview || !draft || preview.catalog_revision !== catalog.value?.catalog_revision) return false
  return sameSelections(draft.items, officialPreviewItems.value, item => JSON.stringify([item.sku, item.sku_revision, item.max_credits]))
    && sameSelections(draft.disable_skus ?? [], officialPreviewDisabled.value, item => JSON.stringify([item.sku, item.sku_revision]))
})
const filtered = computed(() => {
  const term = search.value.trim().toLowerCase()
  return catalog.value?.skus.filter(s => `${s.display_name} ${s.model_key} ${s.child_model_key || ''} ${s.sku} ${s.resolution || ''}`.toLowerCase().includes(term)) ?? []
})
function pricingLabel(rule?: SaleRule) {
  if (!rule) return '未配置'
  return `${rule.mode === 'official_discount' ? `对客折扣 ${rule.customer_discount}` : `成本倍率 ${rule.cost_multiplier}`} · 每积分 ${rule.credit_rate} · 上限 ${rule.max_credits} 积分`
}
function referenceVideoLabel(value?: boolean | null) {
  return value == null ? '参考视频未指定' : value ? '有参考视频' : '无参考视频'
}
function officialStatusLabel(sku: VideoSKU) {
  if (sku.official_status === 'blocked') return '不可开售'
  if (sku.official_status === 'confirmed') return '已确认开售'
  if (sku.official_rule_revision) return '已停售，可重新确认'
  return sku.official_status === 'available' ? '已核验，待确认' : '不可开售'
}
function hasManagedOfficialBinding(sku: VideoSKU): boolean {
  return !!sku.official_rule_revision
}
function isFreshOfficialCandidate(sku: VideoSKU): boolean {
  return sku.official_status === 'available' && sku.official_enabled !== true
}
function canReenableOfficial(sku: VideoSKU): boolean {
  return isFreshOfficialCandidate(sku) && sku.official_can_reenable === true && sku.official_rule_revision === sku.revision
}
function canDisableOfficial(sku: VideoSKU): boolean {
  return hasManagedOfficialBinding(sku) && sku.official_enabled === true
}
function invalidateOfficialPreview() { officialPreview.value = null; officialDraft.value = null }
function resetCatalog() {
  invalidateOfficialPreview(); officialCaps.value = {}; officialDisables.value = {}; officialEnables.value = {}
  editing.value = null; catalog.value = null; search.value = ''; error.value = ''; notice.value = ''
}
async function previewOfficialSale() {
  const revision = catalog.value?.catalog_revision
  if (busy.value || !accountID.value || !revision || !officialOperationCount.value) return
  invalidateOfficialPreview(); error.value = ''; notice.value = ''
  const items = officialSelection.value
  const disable_skus = officialDisableSelection.value
  if (items.some(({ max_credits }) => max_credits !== '' && (!/^(0|[1-9][0-9]{0,11})(\.[0-9]{1,8})?$/.test(max_credits) || !/[1-9]/.test(max_credits)))) {
    error.value = '单笔积分上限须为正数，最多 12 位整数、8 位小数。'; return
  }
  const draft: OfficialSaleRequest = { catalog_revision: revision, items, ...(disable_skus.length ? { disable_skus } : {}) }
  busy.value = true; editing.value = null
  try {
    officialPreview.value = await videoAdmin.previewOfficial(accountID.value, draft)
    officialDraft.value = draft
  } catch (err) { error.value = extractApiErrorMessage(err, '无法预览变更。请重新读取目录并核对规格。') }
  finally { busy.value = false }
}
async function confirmOfficialSale() {
  const preview = officialPreview.value
  const draft = officialDraft.value
  if (busy.value || !accountID.value || !preview?.preview_version || !draft || !officialPreviewMatchesDraft.value || preview.catalog_revision !== catalog.value?.catalog_revision) return
  busy.value = true; error.value = ''; notice.value = ''
  try {
    catalog.value = await videoAdmin.confirmOfficial(accountID.value, { ...draft, preview_version: preview.preview_version })
    officialCaps.value = {}
    officialDisables.value = {}
    officialEnables.value = {}
    const enabledCount = draft.items.length
    const disabledCount = draft.disable_skus?.length ?? 0
    notice.value = disabledCount
      ? `已确认官方折扣版变更 ${enabledCount + disabledCount} 项（开售 ${enabledCount}，停售 ${disabledCount}）。`
      : `已确认开售 ${enabledCount} 个官方折扣版规格。`
  } catch (err) { error.value = extractApiErrorMessage(err, '确认变更失败。请重新读取目录并预览。') }
  finally { invalidateOfficialPreview(); busy.value = false }
}
function sameSelections<T>(expected: readonly T[], actual: readonly T[], key: (value: T) => string): boolean {
  if (expected.length !== actual.length) return false
  const expectedKeys = expected.map(key).sort()
  const actualKeys = actual.map(key).sort()
  return expectedKeys.every((value, index) => value === actualKeys[index])
}
function invalidatePricingCatalog() {
  resetCatalog()
  if (accountID.value) notice.value = '倍率已更新，请重新读取已同步目录以查看当前售价。'
}
async function loadAccounts() {
  if (busy.value) return
  busy.value = true; resetCatalog(); accountID.value = 0; accounts.value = []; accountsLoaded.value = false
  try {
    const eligible: { id: number; name: string }[] = []
    for (let page = 1; ; page++) {
      const result = await listAccounts(page, 100, { platform: 'openai', type: 'apikey', owner_filter: 'system', lite: 'true', sort_by: 'id', sort_order: 'asc' })
      eligible.push(...result.items.filter(a => a.owner_user_id == null && a.platform === 'openai' && a.type === 'apikey' && a.extra?.globalaiopc_v2_enabled === true).map(({ id, name }) => ({ id, name })))
      if (!result.items.length || page >= result.pages) break
    }
    accounts.value = eligible; accountsLoaded.value = true
  } catch (err) { error.value = extractApiErrorMessage(err, '读取 V2 账号失败') }
  finally { busy.value = false }
}
async function loadCatalog(sync: boolean) {
  if (busy.value) return
  resetCatalog()
  if (!accountID.value) return
  busy.value = true
  try {
    catalog.value = sync ? await videoAdmin.sync(accountID.value) : await videoAdmin.catalog(accountID.value)
    if (sync) notice.value = '已同步此账号视频价格树。新增或已变价的 SKU 须重新核价确认。'
  } catch (err) { error.value = extractApiErrorMessage(err, '读取目录失败') }
  finally { busy.value = false }
}
function editSKU(sku: VideoSKU) { editing.value = sku; error.value = ''; notice.value = '' }
async function saveRule(rule: SaleRule) {
  if (busy.value || !editing.value || !accountID.value || !catalog.value) return
  busy.value = true; error.value = ''; notice.value = ''
  try {
    const saved = await videoAdmin.save(accountID.value, rule)
    invalidateOfficialPreview()
    officialCaps.value = {}
    editing.value = null
    catalog.value = await videoAdmin.catalog(accountID.value)
    notice.value = saved.confirmed ? '此 SKU 已确认开售。' : '已保存，此 SKU 禁止出售。'
  } catch (err) { error.value = extractApiErrorMessage(err, '保存失败。若目录发生变化，请重新读取并核价。') }
  finally { busy.value = false }
}
onMounted(loadAccounts)
</script>
