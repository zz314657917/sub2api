<template>
  <section v-if="status?.enabled" class="card min-w-0 space-y-5 p-4 sm:p-6" aria-labelledby="dashboard-vip-heading">
    <header class="flex flex-wrap items-start justify-between gap-3">
      <div>
        <h2 id="dashboard-vip-heading" class="text-lg font-semibold text-gray-900 dark:text-white">
          <span class="mr-1 text-primary-600 dark:text-primary-400" aria-hidden="true">✪</span>
          {{ text('会员权益', 'Membership benefits') }}
        </h2>
        <p v-if="status" class="mt-1 text-sm text-gray-500 dark:text-gray-400">
          {{ status.enabled ? text('按站点时区统计最近七个完整自然日。', 'Based on the last seven complete days in the site time zone.') : text('会员计划尚未启用。以下等级权益为配置参考。', 'Membership is off. Tier benefits below are shown for reference.') }}
        </p>
      </div>
      <span v-if="status?.enabled" class="rounded-full bg-primary-50 px-3 py-1 text-sm font-semibold text-primary-700 dark:bg-primary-500/15 dark:text-primary-300">
        VIP {{ status.effective_level }} · {{ rechargeTierExpiry ? `${text('有效至', 'Valid until')} ${dateTime(rechargeTierExpiry)}` : text('当前等级', 'Current tier') }}
      </span>
    </header>
    <p v-if="loading" class="text-sm text-gray-500" role="status">{{ t('common.loading') }}</p>
    <div v-else-if="failed" class="flex flex-wrap items-center gap-3" role="alert">
      <p class="text-sm">{{ text('暂时无法加载会员权益。', 'Could not load membership benefits.') }}</p>
      <button class="btn btn-secondary btn-sm" type="button" @click="load">{{ t('dashboard.console.retry') }}</button>
    </div>
    <template v-else-if="status">
      <dl class="grid grid-cols-1 gap-3 sm:grid-cols-3">
        <div v-for="metric in metrics" :key="metric.label" class="rounded-xl bg-gray-50 px-4 py-3 dark:bg-dark-800">
          <dt class="text-sm text-gray-500 dark:text-gray-400">{{ metric.label }}</dt>
          <dd class="mt-1 text-xl font-semibold tabular-nums">{{ metric.value }}</dd>
        </div>
      </dl>
      <div v-if="status.enabled" class="space-y-2 rounded-xl border border-gray-200 p-4 dark:border-dark-600">
        <div class="flex flex-wrap items-baseline justify-between gap-2 text-sm">
          <h3 id="dashboard-vip-progress" class="font-semibold">{{ text('七日用量升级进度', 'Seven-day usage progress') }} · VIP {{ status.usage_level }}</h3>
          <span v-if="status.next_usage_level !== null && status.next_usage_threshold !== null && status.remaining_usage_points !== null" class="text-gray-500 dark:text-gray-400">
            {{ number(status.usage_points_7d) }} / {{ number(status.next_usage_threshold) }} · {{ text('再使用', 'Need') }} {{ number(status.remaining_usage_points) }} {{ text('积分升至', 'more points for') }} VIP {{ status.next_usage_level }}
          </span>
          <span v-else>{{ text('用量已达到最高档', 'Highest usage tier reached') }}</span>
        </div>
        <progress class="vip-progress block h-2 w-full" max="100" :value="progress" aria-labelledby="dashboard-vip-progress" />
        <p class="text-xs text-gray-500 dark:text-gray-400">
          {{ windowLabel }} · {{ status.timezone }}
          <span v-if="status.admin_level !== null && status.admin_expires_at"> · {{ text('管理员授予', 'Admin grant') }} VIP {{ status.admin_level }} ({{ text('到期', 'expires') }} {{ dateTime(status.admin_expires_at) }})</span>
        </p>
      </div>
      <div class="flex flex-wrap gap-2">
        <button type="button" class="btn btn-secondary" aria-haspopup="dialog" @click="openDetails('discounts')">{{ text('查看分组折扣', 'View group discounts') }}</button>
        <button type="button" class="btn btn-secondary" aria-haspopup="dialog" @click="openDetails('benefits')">{{ text('查看 VIP 权益', 'View VIP benefits') }}</button>
      </div>
      <BaseDialog :show="detailsOpen" :title="text('会员权益', 'Membership benefits')" width="extra-wide" @close="detailsOpen = false">
        <div role="tablist" :aria-label="text('会员权益详情', 'Membership details')" class="mb-4 flex flex-wrap gap-2" @keydown="onTabKey">
          <button v-for="tab in tabs" :id="`vip-${tab}-tab`" :key="tab" type="button" role="tab" :aria-selected="activeTab === tab" :aria-controls="`vip-${tab}-panel`" :tabindex="activeTab === tab ? 0 : -1" class="btn btn-sm" :class="activeTab === tab ? 'btn-primary' : 'btn-secondary'" @click="activeTab = tab">
            {{ tab === 'discounts' ? text('分组折扣', 'Group discounts') : text('VIP 权益', 'VIP benefits') }}
          </button>
        </div>
        <div v-if="activeTab === 'benefits'" id="vip-benefits-panel" role="tabpanel" aria-labelledby="vip-benefits-tab" tabindex="0">
          <h3 class="font-semibold">{{ text('等级权益对照', 'Tier comparison') }}</h3>
          <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
            {{ status.enabled && status.rate_policy_enabled ? text('分组折扣已开启。表中为等级配置，实际计费以分组折扣页的生效倍率为准。', 'Group discounts are on. This table shows tier settings; see the effective multiplier in the Group discounts tab.') : text('分组折扣未生效。表中的折扣系数仅供参考。', 'Group discounts are not in effect. The factors shown are for reference only.') }}
          </p>
          <div class="mt-3 overflow-x-auto rounded-xl border border-gray-200 dark:border-dark-600">
            <table class="w-full min-w-[38rem] text-left text-sm tabular-nums">
              <thead class="bg-gray-50 dark:bg-dark-800"><tr>
                <th scope="col" class="p-3">{{ text('权益与门槛', 'Benefits and thresholds') }}</th>
                <th v-for="tier in status.tiers" :key="tier.level" scope="col" class="p-3" :class="columnClass(tier.level)">
                  VIP {{ tier.level }} <small v-if="isCurrent(tier.level)" class="block">{{ text('当前', 'Current') }}</small>
                </th>
              </tr></thead>
              <tbody><tr v-for="row in matrix" :key="row.label" class="border-t border-gray-100 dark:border-dark-700">
                <th scope="row" class="p-3 font-medium">{{ row.label }}</th>
                <td v-for="tier in status.tiers" :key="tier.level" class="p-3" :class="columnClass(tier.level)">{{ row.value(tier) }}</td>
              </tr></tbody>
            </table>
          </div>
        </div>
        <div v-else id="vip-discounts-panel" role="tabpanel" aria-labelledby="vip-discounts-tab" tabindex="0">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <h3 class="font-semibold">{{ text('我的计费分组', 'My billing groups') }}</h3>
            <input v-model="query" type="search" class="input w-full sm:w-60" :aria-label="text('搜索分组名称或 ID', 'Search group name or ID')" :placeholder="text('搜索分组名称或 ID', 'Search group name or ID')" />
          </div>
          <p v-if="!filteredGroups.length" class="mt-3 text-sm text-gray-500 dark:text-gray-400">
            {{ status.groups.length ? text('没有匹配的分组。', 'No groups match your search.') : text('暂无可用计费分组。', 'No billing groups are available to your account.') }}
          </p>
          <div v-else class="mt-3 max-h-80 overflow-auto rounded-xl border border-gray-200 dark:border-dark-600">
            <table class="w-full min-w-[48rem] text-left text-sm tabular-nums">
              <thead class="sticky top-0 bg-gray-50 dark:bg-dark-800"><tr>
                <th scope="col" class="p-3">{{ text('分组', 'Group') }}</th>
                <th scope="col" class="p-3">{{ text('基础倍率', 'Base multiplier') }}</th>
                <th scope="col" class="p-3">{{ text('生效倍率', 'Effective multiplier') }}</th>
                <th v-for="tier in status.tiers" :key="tier.level" scope="col" class="p-3" :class="columnClass(tier.level)">
                  VIP {{ tier.level }} <small v-if="isCurrent(tier.level)" class="block">{{ text('当前', 'Current') }}</small>
                </th>
                <th scope="col" class="p-3">{{ text('会员政策', 'Membership treatment') }}</th>
              </tr></thead>
              <tbody><tr v-for="group in filteredGroups" :key="group.group_id" class="border-t border-gray-100 dark:border-dark-700">
                <th scope="row" class="break-words p-3 font-medium">{{ group.name }} <small class="text-gray-500">#{{ group.group_id }}</small></th>
                <td class="p-3">{{ number(group.base_multiplier) }}×</td>
                <td class="p-3 font-semibold">{{ number(group.effective_multiplier) }}×</td>
                <td v-for="tier in status.tiers" :key="tier.level" class="p-3" :class="columnClass(tier.level)">{{ tierMultiplier(group, tier.level) }}</td>
                <td class="p-3 text-gray-500 dark:text-gray-400">{{ groupTreatment(group) }}</td>
              </tr></tbody>
            </table>
          </div>
        </div>
      </BaseDialog>
    </template>
  </section>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { membershipAPI } from '@/api/membership'
import BaseDialog from '@/components/common/BaseDialog.vue'
import type { VipGroup, VipLevel, VipStatus, VipTier } from '@/types/membership'

const { locale, t } = useI18n()
const text = (zh: string, en: string) => locale.value.startsWith('zh') ? zh : en
const status = ref<VipStatus | null>(null)
const loading = ref(true)
const failed = ref(false)
const query = ref('')
const tabs = ['discounts', 'benefits'] as const
type DetailsTab = typeof tabs[number]
const activeTab = ref<DetailsTab>('discounts')
const detailsOpen = ref(false)
function openDetails(tab: DetailsTab) {
  activeTab.value = tab
  query.value = ''
  detailsOpen.value = true
}
async function onTabKey(event: KeyboardEvent) {
  if (!['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) return
  event.preventDefault()
  activeTab.value = event.key === 'Home' ? tabs[0] : event.key === 'End' ? tabs[1] : activeTab.value === tabs[0] ? tabs[1] : tabs[0]
  await nextTick()
  document.getElementById(`vip-${activeTab.value}-tab`)?.focus()
}
let controller: AbortController | undefined

async function load() {
  controller?.abort()
  const request = new AbortController()
  controller = request
  loading.value = true
  failed.value = false
  try {
    const result = await membershipAPI.getStatus(request.signal)
    if (!request.signal.aborted) status.value = result
  } catch {
    if (!request.signal.aborted) failed.value = true
  } finally {
    if (!request.signal.aborted) loading.value = false
  }
}
onMounted(load)
onBeforeUnmount(() => controller?.abort())

const number = (value: number) => new Intl.NumberFormat(locale.value, { maximumFractionDigits: 8 }).format(value)
const dateTime = (value: string) => new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short', timeZone: status.value?.timezone }).format(new Date(value))
const rechargeTierExpiry = computed(() => {
  const s = status.value
  if (!s?.enabled || s.recharge_level !== s.effective_level) return null
  // Do not imply a level will end if usage or an admin grant already preserves it.
  return s.effective_level > Math.max(s.usage_level, s.admin_level ?? 0) ? s.recharge_expires_at : null
})
const windowLabel = computed(() => {
  if (!status.value) return ''
  const { window_start, window_end } = status.value
  return `${dateTime(window_start)} – ${dateTime(window_end)} (${text('不含结束时间', 'end exclusive')})`
})
const progress = computed(() => {
  const s = status.value
  if (!s) return 0
  if (s.next_usage_level === null) return 100
  if (!s.next_usage_threshold) return 0
  return Math.max(0, Math.min(100, s.usage_points_7d / s.next_usage_threshold * 100))
})
const metrics = computed(() => status.value ? [
  { label: text('七日用量积分', 'Seven-day usage points'), value: number(status.value.usage_points_7d) },
  { label: text('实际并发', 'Effective concurrency'), value: number(status.value.effective_concurrency) },
  { label: text('实际 RPM', 'Effective RPM'), value: status.value.effective_rpm === 0 ? text('不限', 'Unlimited') : number(status.value.effective_rpm) }
] : [])
const matrix = computed(() => [
  { label: text('七日用量门槛', 'Seven-day usage threshold'), value: (tier: VipTier) => number(tier.usage_threshold) },
  { label: text('当日净充值门槛', 'Same-day net recharge threshold'), value: (tier: VipTier) => tier.recharge_threshold === null ? '—' : number(tier.recharge_threshold) },
  { label: text('等级并发', 'Tier concurrency'), value: (tier: VipTier) => number(tier.concurrency) },
  { label: text('等级 RPM', 'Tier RPM'), value: (tier: VipTier) => number(tier.rpm) },
  { label: text('等级折扣系数', 'Tier discount factor'), value: (tier: VipTier) => `${number(tier.discount_factor)}×` }
])
const filteredGroups = computed(() => {
  const term = query.value.trim().toLowerCase().replace(/^#/, '')
  return (status.value?.groups ?? []).filter(group => group.name.toLowerCase().includes(term) || String(group.group_id).includes(term))
})
const isCurrent = (level: number) => status.value?.enabled && level === status.value.effective_level
const columnClass = (level: number) => isCurrent(level) ? 'bg-primary-50 font-semibold text-primary-800 dark:bg-primary-500/15 dark:text-primary-200' : ''
function tierMultiplier(group: VipGroup, level: VipLevel) {
  const multiplier = group.tier_multipliers?.find(tier => tier.level === level)?.effective_multiplier
    ?? (level === status.value?.effective_level ? group.effective_multiplier : null)
  return multiplier === null ? '—' : `${number(multiplier)}×`
}
function groupTreatment(group: VipGroup) {
  if (group.exclusion_reason === 'video') return text('视频 · 不计积分、不享优惠', 'Video · no points or discount')
  if (!status.value?.enabled) return text('会员计划未启用', 'Membership is off')
  if (group.exclusion_reason === 'excluded_by_admin') return text('已排除 · 不计积分、不享优惠', 'Excluded · no points or discount')
  if (group.exclusion_reason === 'rate_policy_disabled') return text('参与计量 · 折扣未启用', 'Earns points · discounts are off')
  if (group.exclusion_reason === 'group_override_final_price') return text('参与计分 · 专属价不叠加 VIP 折扣', 'Earns points · final account price, no VIP discount')
  if (!group.discount_eligible) return text('未参与 · 不计积分、不享优惠', 'Not participating · no points or discount')
  return text('参与计量与优惠', 'Eligible for points and discounts')
}
</script>

<style scoped>
.vip-progress { accent-color: #7f9d8a; }
</style>
