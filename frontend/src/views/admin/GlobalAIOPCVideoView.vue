<template>
  <AppLayout>
    <main class="space-y-4">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div><h1 class="text-xl font-semibold">GlobalAIOPC V2 视频</h1><p class="input-hint">仅管理账号价格树中的 video_gen。TTS、Suno、图像及 Ark 不在此目录。</p></div>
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
              <td class="pr-3">{{ pricingLabel(catalog.rules[sku.sku]) }}</td>
              <td class="pr-3">{{ sku.configured && catalog.rules[sku.sku]?.confirmed ? '已确认开售' : '禁止出售' }}</td>
              <td><button type="button" class="btn btn-secondary" :disabled="busy" @click="editSKU(sku)">设置售价</button></td>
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
import { videoAdmin, type SaleRule, type VideoCatalog, type VideoSKU } from '@/api/admin/globalaiopcVideo'
import { extractApiErrorMessage } from '@/utils/apiError'
const tab = ref<'catalog' | 'review' | 'pricing'>('catalog')
const accounts = ref<{ id: number; name: string }[]>([])
const accountID = ref(0)
const accountsLoaded = ref(false)
const catalog = ref<VideoCatalog | null>(null)
const editing = ref<VideoSKU | null>(null)
const busy = ref(false)
const error = ref(''), notice = ref(''), search = ref('')
const filtered = computed(() => {
  const term = search.value.trim().toLowerCase()
  return catalog.value?.skus.filter(s => `${s.display_name} ${s.model_key} ${s.child_model_key || ''} ${s.sku} ${s.resolution || ''}`.toLowerCase().includes(term)) ?? []
})
function pricingLabel(rule?: SaleRule) {
  if (!rule) return '未配置'
  return `${rule.mode === 'official_discount' ? `对客折扣 ${rule.customer_discount}` : `成本倍率 ${rule.cost_multiplier}`} · 每积分 ${rule.credit_rate} · 上限 ${rule.max_credits} 积分`
}
function resetCatalog() { editing.value = null; catalog.value = null; search.value = ''; error.value = ''; notice.value = '' }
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
    catalog.value.rules[rule.sku] = saved; editing.value = null
    notice.value = saved.confirmed ? '此 SKU 已确认开售。' : '已保存，此 SKU 禁止出售。'
  } catch (err) { error.value = extractApiErrorMessage(err, '保存失败。若目录发生变化，请重新读取并核价。') }
  finally { busy.value = false }
}
onMounted(loadAccounts)
</script>
