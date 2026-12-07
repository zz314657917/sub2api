<template>
  <section class="card" aria-labelledby="vip-settings-heading">
    <header class="border-b border-gray-100 px-6 py-4 dark:border-dark-700">
      <h2 id="vip-settings-heading" class="text-lg font-semibold text-gray-900 dark:text-white">✪ {{ text('会员等级与分组规则', 'Membership tiers and group rules') }}</h2>
      <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ text('配置七日用量、当日净充值直升、并发、RPM 和分组折扣。此处单独保存。', 'Configure seven-day usage, same-day net recharge boosts, concurrency, RPM, and group discounts. Save these settings separately.') }}</p>
    </header>
    <div class="space-y-4 p-6">
      <p v-if="loading" role="status">{{ t('common.loading') }}</p>
      <template v-else>
        <p v-if="error" class="text-sm text-red-600 dark:text-red-400" role="alert">{{ error }}</p>
        <button v-if="!settings || conflict" :disabled="saving" type="button" class="btn btn-secondary btn-sm" @click="load">{{ conflict ? text('放弃本次修改并载入最新配置', 'Discard edits and load latest settings') : t('common.refresh') }}</button>
        <template v-if="settings">
          <fieldset :disabled="saving || conflict" class="min-w-0 space-y-5">
            <div class="flex items-center justify-between gap-4">
              <div id="vip-enabled-label">
                <p class="font-medium">{{ text('启用会员计划', 'Enable membership') }}</p>
                <p class="text-sm text-gray-500 dark:text-gray-400">{{ text('关闭时使用非会员定价与限流规则。', 'When off, non-member billing and rate limits apply.') }}</p>
              </div>
              <Toggle v-model="settings.enabled" aria-labelledby="vip-enabled-label" />
            </div>
            <div class="flex items-center justify-between gap-4">
              <div id="vip-rates-label">
                <p class="font-medium">{{ text('启用分组折扣', 'Enable group discounts') }}</p>
                <p class="text-sm text-gray-500 dark:text-gray-400">{{ text('仅会员已启用且分组明确参与时生效；关闭折扣不停止参与分组计量。', 'Applies to participating groups when membership is on. Turning discounts off does not stop points for participating groups.') }}</p>
              </div>
              <Toggle v-model="settings.rate_policy_enabled" aria-labelledby="vip-rates-label" />
            </div>
            <div class="overflow-x-auto rounded-lg border border-gray-200 dark:border-dark-600">
              <table class="w-full min-w-[42rem] text-left text-sm">
                <thead class="bg-gray-50 dark:bg-dark-800"><tr>
                  <th scope="col" class="p-3">{{ text('等级', 'Tier') }}</th>
                  <th v-for="field in tierFields" :key="field.key" scope="col" class="p-3">{{ field.label }}</th>
                </tr></thead>
                <tbody><tr v-for="tier in settings.tiers" :key="tier.level" class="border-t border-gray-100 dark:border-dark-700">
                  <th scope="row" class="whitespace-nowrap p-3">VIP {{ tier.level }}</th>
                  <td v-for="field in tierFields" :key="field.key" class="p-2">
                    <span v-if="tier[field.key] === null && tier.level === 1 && field.key === 'recharge_threshold'" class="px-2">—</span>
                    <input v-else type="number" class="input min-w-20" :aria-label="`VIP ${tier.level} · ${field.label}`" :value="tier[field.key]" :min="field.min" :max="field.max" :step="field.step" :disabled="tier.level === 1 && (field.key === 'usage_threshold' || field.key === 'discount_factor')" @input="setTier(tier, field.key, $event)" />
                  </td>
                </tr></tbody>
              </table>
            </div>
            <div class="space-y-3">
              <div>
                <h3 class="font-semibold">{{ text('分组规则', 'Group rules') }}</h3>
                <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ text('未配置或明确排除的分组不计积分、不享优惠；视频分组始终排除。', 'Groups without a rule and explicitly excluded groups do not earn points or discounts. Video groups are always excluded.') }}</p>
              </div>
              <div class="flex flex-wrap items-end gap-2">
                <label class="block min-w-[12rem] flex-1"><span class="input-label">{{ text('选择计费分组', 'Choose billing group') }}</span>
                  <Select v-model="selectedGroup" :options="groupOptions" searchable :search-placeholder="text('搜索分组', 'Search groups')" />
                </label>
                <button type="button" class="btn btn-secondary" :disabled="!selectedGroup" @click="addRule">{{ text('添加规则', 'Add rule') }}</button>
              </div>
              <p v-if="!settings.group_rules.length" class="text-sm text-gray-500">{{ text('尚未配置分组规则。', 'No group rules configured.') }}</p>
              <article v-for="rule in settings.group_rules" :key="rule.group_id" class="space-y-3 rounded-lg border border-gray-200 p-3 dark:border-dark-600">
                <div class="flex flex-wrap items-center justify-between gap-3">
                  <h4 class="font-medium">{{ groupNames.get(rule.group_id) || text('分组', 'Group') }} #{{ rule.group_id }}</h4>
                  <button type="button" class="btn btn-secondary btn-sm" @click="removeRule(rule.group_id)">{{ text('移除规则', 'Remove rule') }}</button>
                </div>
                <div class="grid items-end gap-3 sm:grid-cols-3">
                  <label class="flex items-center gap-2 py-2 text-sm"><input v-model="rule.excluded" type="checkbox" class="rounded" />{{ text('明确排除', 'Explicitly exclude') }}</label>
                  <label class="block"><span class="input-label">{{ text('最低折扣系数', 'Minimum factor') }}</span>
                    <input type="number" class="input" min="0" max="1" step="any" placeholder="0.80" :value="rule.min_factor" :disabled="rule.excluded" @input="rule.min_factor = readNumber($event)" />
                  </label>
                  <label class="block"><span class="input-label">{{ text('最高折扣系数', 'Maximum factor') }}</span>
                    <input type="number" class="input" min="0" max="1" step="any" placeholder="1.00" :value="rule.max_factor" :disabled="rule.excluded" @input="rule.max_factor = readNumber($event)" />
                  </label>
                </div>
              </article>
            </div>
            <button type="button" class="btn btn-primary" :disabled="saving || conflict || !dirty" @click="save">{{ saving ? t('common.saving') : text('保存会员配置', 'Save membership settings') }}</button>
          </fieldset>
        </template>
      </template>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
import Toggle from '@/components/common/Toggle.vue'
import Select from '@/components/common/Select.vue'
import type { AdminGroup } from '@/types'
import type { VipSettings, VipTier } from '@/types/membership'

type TierField = Exclude<keyof VipTier, 'level'>
const { locale, t } = useI18n()
const text = (zh: string, en: string) => locale.value.startsWith('zh') ? zh : en
const app = useAppStore()
const settings = ref<VipSettings | null>(null)
const groups = ref<AdminGroup[]>([])
const selectedGroup = ref<number | null>(null)
const error = ref('')
const loading = ref(true)
const saving = ref(false)
const conflict = ref(false)
const saved = ref('')
const dirty = computed(() => JSON.stringify(settings.value) !== saved.value)
const groupNames = computed(() => new Map(groups.value.map(group => [group.id, group.name])))
const groupOptions = computed(() => {
  const used = new Set(settings.value?.group_rules.map(rule => rule.group_id))
  return groups.value.filter(group => group.routing_scope !== 'video' && !used.has(group.id)).map(group => ({ value: group.id, label: `${group.name} #${group.id}` }))
})
const tierFields = computed<{ key: TierField; label: string; min: number; max?: number; step: number | string }[]>(() => [
  { key: 'usage_threshold', label: text('七日用量门槛', 'Seven-day usage'), min: 0, step: 'any' },
  { key: 'recharge_threshold', label: text('当日净充值门槛', 'Same-day net recharge'), min: 0, step: 'any' },
  { key: 'concurrency', label: text('并发', 'Concurrency'), min: 1, step: 1 },
  { key: 'rpm', label: 'RPM', min: 1, step: 1 },
  { key: 'discount_factor', label: text('折扣系数', 'Discount factor'), min: 0, max: 1, step: 'any' }
])
function readNumber(event: Event) {
  const value = (event.target as HTMLInputElement).valueAsNumber
  return Number.isFinite(value) ? value : null
}
function setTier(tier: VipTier, key: TierField, event: Event) {
  const value = readNumber(event)
  if (key === 'recharge_threshold') tier[key] = value
  else tier[key] = value ?? Number.NaN
}
function addRule() {
  if (!settings.value || !groupOptions.value.some(group => group.value === selectedGroup.value) || selectedGroup.value === null) return
  settings.value.group_rules.push({ group_id: selectedGroup.value, excluded: false, min_factor: 0.8, max_factor: 1 })
  selectedGroup.value = null
}
function removeRule(groupId: number) {
  if (settings.value) settings.value.group_rules = settings.value.group_rules.filter(rule => rule.group_id !== groupId)
}
function useSettings(result: VipSettings) {
  settings.value = { ...result, tiers: [...result.tiers].sort((a, b) => a.level - b.level), group_rules: result.group_rules ?? [] }
  saved.value = JSON.stringify(settings.value)
  selectedGroup.value = null
}
async function load() {
  loading.value = true
  error.value = ''
  try {
    const [result, allGroups] = await Promise.all([adminAPI.settings.getVipSettings(), adminAPI.groups.getAllIncludingInactive()])
    useSettings(result)
    groups.value = allGroups
    conflict.value = false
  } catch (err) {
    error.value = extractApiErrorMessage(err, text('会员设置加载失败。', 'Could not load membership settings.'))
  } finally {
    loading.value = false
  }
}
onMounted(load)
const validFactor = (n: number) => Number.isFinite(n) && n > 0 && n <= 1
function validate(candidate: VipSettings) {
  const { tiers, group_rules: rules } = candidate
  if (tiers.length !== 5 || tiers.some((tier, i) => tier.level !== i + 1 || !Number.isFinite(tier.usage_threshold) || (i === 0 ? tier.usage_threshold !== 0 || tier.recharge_threshold !== null : tier.usage_threshold <= tiers[i - 1].usage_threshold || tier.recharge_threshold === null || !Number.isFinite(tier.recharge_threshold) || tier.recharge_threshold <= (tiers[i - 1].recharge_threshold ?? 0)))) {
    return text('需配置 VIP 1–5；VIP 1 用量为 0、无充值门槛，其余档位的两类门槛必须严格递增。', 'Configure VIP 1–5. VIP 1 starts at zero usage with no recharge threshold. Both thresholds must increase at every higher tier.')
  }
  if (tiers.some(tier => !Number.isSafeInteger(tier.concurrency) || tier.concurrency <= 0 || !Number.isSafeInteger(tier.rpm) || tier.rpm <= 0 || !validFactor(tier.discount_factor))) {
    return text('并发和 RPM 必须为正整数，折扣系数须大于 0 且不超过 1。', 'Concurrency and RPM must be positive integers. Discount factors must be greater than 0 and at most 1.')
  }
  if (tiers[0].discount_factor !== 1 || tiers.some((tier, i) => i > 0 && tier.discount_factor > tiers[i - 1].discount_factor)) {
    return text('VIP 1 使用原价；更高档的折扣系数不能高于上一档。', 'VIP 1 uses the original price. Higher tiers cannot have a higher factor than the preceding tier.')
  }
  if (rules.some(rule => {
    const min = rule.min_factor ?? 0.8
    const max = rule.max_factor ?? 1
    return !validFactor(min) || !validFactor(max) || min > max
  })) return text('每个分组的折扣系数须满足 0 < 最低 ≤ 最高 ≤ 1。', 'Every group must satisfy 0 < minimum factor ≤ maximum factor ≤ 1.')
  return ''
}
async function save() {
  if (!settings.value || saving.value || conflict.value || !dirty.value) return
  error.value = validate(settings.value)
  if (error.value) return
  saving.value = true
  try {
    useSettings(await adminAPI.settings.updateVipSettings(settings.value))
    app.showSuccess(t('common.saved'))
  } catch (err) {
    conflict.value = (err as { status?: number } | null)?.status === 409
    error.value = conflict.value ? text('配置已被其他管理员修改，请载入最新版本后再保存。', 'Another administrator changed these settings. Load the latest version before saving.') : extractApiErrorMessage(err, text('会员设置保存失败。', 'Could not save membership settings.'))
  } finally {
    saving.value = false
  }
}
</script>
