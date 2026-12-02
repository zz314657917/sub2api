<template>
  <div v-if="eligible" class="flex min-w-[7rem] items-center gap-1">
    <div class="min-w-0">
      <div class="flex h-6 items-center gap-1">
        <HelpTooltip class="-ml-1" width-class="w-max max-w-[calc(100vw-2rem)]" data-testid="upstream-billing-details">
          <template #trigger>
            <span
              class="cursor-help border-b border-dotted border-gray-300 text-sm font-medium dark:border-gray-600"
              :class="hasEffectiveRate ? 'font-mono text-gray-800 dark:text-gray-200' : statusClass || 'text-gray-400 dark:text-gray-500'"
              data-testid="upstream-billing-rate"
            >
              {{ primaryValue }}
            </span>
          </template>
          <div class="space-y-1">
            <template v-if="apimart">
              <p>{{ t('admin.accounts.upstreamBilling.apimartKey', { value: apimartKeyBalance }) }} · {{ formatDate(apimart.key_observed_at) }}</p>
              <p>{{ t('admin.accounts.upstreamBilling.apimartAccount', { value: credits(apimart.account_balance_credits) }) }} · {{ formatDate(apimart.account_observed_at) }}</p>
              <p>{{ t('admin.accounts.upstreamBilling.apimartUsage', { value: usd(apimart.usage_usd) }) }}</p>
              <p v-if="apimart.usage_start && apimart.usage_end">{{ apimart.usage_start }} – {{ apimart.usage_end }}</p>
              <p>{{ t('admin.accounts.upstreamBilling.updatedAt', { value: formatDate(snapshot?.received_at) }) }}</p>
            </template>
            <template v-else-if="hasEffectiveRate && data">
              <p>{{ t('admin.accounts.upstreamBilling.groupRate', { value: data.group_rate_multiplier }) }}</p>
              <p v-if="data.user_rate_multiplier != null">
                {{ t('admin.accounts.upstreamBilling.userRate', { value: data.user_rate_multiplier }) }}
              </p>
              <p>
                {{
                  data.peak_rate_enabled
                    ? t('admin.accounts.upstreamBilling.peakRate', {
                        start: data.peak_start,
                        end: data.peak_end,
                        value: data.peak_rate_multiplier,
                        timezone: data.timezone
                      })
                    : t('admin.accounts.upstreamBilling.noPeakRate')
                }}
              </p>
              <p>{{ t('admin.accounts.upstreamBilling.effectiveRate', { value: currentEffectiveRate ?? '-' }) }}</p>
              <p v-if="upstreamBalanceText" data-testid="upstream-billing-balance">
                {{ t('admin.accounts.upstreamBilling.upstreamBalance', { kind: upstreamBalanceKindLabel, value: upstreamBalanceText, unit: upstreamBalance?.unit }) }}
              </p>
              <p v-else-if="upstreamBalance?.status === 'ok' && upstreamBalance.unlimited" data-testid="upstream-billing-balance">
                {{ t('admin.accounts.upstreamBilling.upstreamBalanceUnlimited', { kind: upstreamBalanceKindLabel }) }}
              </p>
              <p v-else-if="upstreamBalance?.status === 'unsupported'" data-testid="upstream-billing-balance">
                {{ t('admin.accounts.upstreamBilling.upstreamBalanceUnsupported') }}
              </p>
              <p v-else-if="upstreamBalance?.status === 'failed'" data-testid="upstream-billing-balance">
                {{ t('admin.accounts.upstreamBilling.upstreamBalanceUnavailable') }}
              </p>
              <p>{{ t('admin.accounts.upstreamBilling.updatedAt', { value: formatDate(snapshot?.received_at) }) }}</p>
            </template>
            <template v-else-if="stale && lastDetectedRate != null">
              <p data-testid="upstream-billing-last-rate">
                {{ t('admin.accounts.upstreamBilling.lastDetectedRate', { value: lastDetectedRate }) }}
              </p>
              <p data-testid="upstream-billing-last-time">
                {{ t('admin.accounts.upstreamBilling.lastDetectedAt', { value: formatDate(snapshot?.received_at) }) }}
              </p>
              <p data-testid="upstream-billing-elapsed">
                {{ t('admin.accounts.upstreamBilling.elapsedSince', { value: elapsedSinceLastSuccess }) }}
              </p>
            </template>
            <p v-else>{{ statusLabel || '-' }}</p>
            <p
              v-if="probeEnabled && globalProbeEnabled !== false && nextProbeAt"
              data-testid="upstream-billing-next-probe"
            >
              {{ t('admin.accounts.upstreamBilling.nextProbeAt', { value: formatDate(nextProbeAt) }) }}
            </p>
            <p class="mt-2 border-t border-white/15 pt-2" data-testid="upstream-billing-probe-state">
              {{ t('admin.accounts.upstreamBilling.accountProbeState') }}
              <span :class="probeEnabled ? 'text-emerald-400' : 'text-red-400'">
                {{ probeEnabled ? t('admin.accounts.upstreamBilling.enabled') : t('admin.accounts.upstreamBilling.disabled') }}
              </span>
            </p>
            <p
              v-if="globalProbeEnabled === false"
              class="mt-1"
              data-testid="upstream-billing-global-probe-state"
            >
              {{ t('admin.accounts.upstreamBilling.globalProbeState') }}
              <span class="text-red-400">{{ t('admin.accounts.upstreamBilling.disabled') }}</span>
            </p>
          </div>
        </HelpTooltip>
        <span v-if="hasEffectiveRate && statusLabel" :class="statusClass" class="whitespace-nowrap text-[10px] font-medium">
          {{ statusLabel }}
        </span>
      </div>
      <span v-if="upstreamBalanceInlineText" class="block whitespace-nowrap text-[10px] leading-tight text-gray-500 dark:text-gray-400" data-testid="upstream-billing-balance-inline">
        {{ upstreamBalanceInlineText }}
      </span>
    </div>
    <button v-if="hasAPIMartAccount" type="button" class="text-xs text-blue-600 hover:underline" @click="showAudit = true">{{ t('admin.accounts.upstreamBilling.apimartAudit') }}</button>
    <APIMartAuditDialog v-if="hasAPIMartAccount && showAudit" :account-id="account.id" @close="showAudit = false" />
    <button
      type="button"
      class="inline-flex h-6 w-6 flex-shrink-0 items-center justify-center rounded text-blue-600 transition-colors hover:bg-blue-50 disabled:cursor-not-allowed disabled:opacity-50 dark:text-blue-400 dark:hover:bg-blue-900/30"
      :disabled="probing"
      :aria-label="t(apimart ? 'admin.accounts.upstreamBilling.apimartRefresh' : 'admin.accounts.upstreamBilling.manualProbe')"
      :title="t(apimart ? 'admin.accounts.upstreamBilling.apimartRefresh' : 'admin.accounts.upstreamBilling.manualProbe')"
      data-testid="upstream-billing-probe"
      @click="$emit('probe')"
    >
      <Icon name="refresh" size="xs" :class="{ 'animate-spin': probing }" />
    </button>
  </div>
  <span v-else class="text-sm text-gray-400 dark:text-dark-500">-</span>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import APIMartAuditDialog from './APIMartAuditDialog.vue'
import { useI18n } from 'vue-i18n'
import HelpTooltip from '@/components/common/HelpTooltip.vue'
import Icon from '@/components/icons/Icon.vue'
import { formatMultiplier } from '@/utils/formatters'
import type { Account, UpstreamBillingProbeSnapshot } from '@/types'

const props = withDefaults(defineProps<{
  account: Account
  now: number
  probing?: boolean
  globalProbeEnabled?: boolean
}>(), {
  globalProbeEnabled: true
})

defineEmits<{
  (event: 'probe'): void
}>()

const { t } = useI18n()
const CLOCK_SKEW_TOLERANCE_MS = 5 * 60 * 1000
// 探测资格已放宽到全部 API-key 平台（上游是 sub2api 即可应答）。
const eligible = computed(() => props.account.type === 'apikey')
const snapshot = computed<UpstreamBillingProbeSnapshot | undefined>(() => props.account.extra?.upstream_billing_probe)
const data = computed(() => snapshot.value?.data?.object === 'sub2api.key_billing' ? snapshot.value.data : undefined)
const apimart = computed(() => snapshot.value?.data?.object === 'apimart.account_billing' ? snapshot.value.data : undefined)
const usd = (value?: number) => typeof value === 'number' && Number.isFinite(value) ? `${value.toLocaleString(undefined, { maximumFractionDigits: 8 })} USD` : '—'
const credits = (value?: number) => typeof value === 'number' && Number.isFinite(value) ? `${value.toLocaleString(undefined, { maximumFractionDigits: 8 })} Credits` : '—'
const apimartKeyBalance = computed(() => apimart.value?.key_unlimited ? t('admin.accounts.upstreamBilling.apimartUnlimited') : credits(apimart.value?.key_balance_credits))
const showAudit = ref(false)
const hasAPIMartAccount = computed(() => {
  if (apimart.value) return true
  try {
    const u = new URL(String(props.account.credentials?.base_url ?? ''))
    return eligible.value && u.origin === 'https://api.apimart.ai' && !u.username && !u.password && !u.search && !u.hash && ['', '/', '/v1', '/v1/'].includes(u.pathname)
  } catch { return false }
})
const upstreamBalance = computed(() => data.value?.upstream_balance)
const probeEnabled = computed(() => props.account.extra?.upstream_billing_probe_enabled === true)
const nextProbeAt = computed(() => {
  const value = snapshot.value?.next_probe_at
  return typeof value === 'string' && Number.isFinite(Date.parse(value)) ? value : ''
})
const receivedAt = computed(() => typeof snapshot.value?.received_at === 'string' ? Date.parse(snapshot.value.received_at) : Number.NaN)
const freshUntil = computed(() => {
  if (typeof snapshot.value?.fresh_until === 'string') return Date.parse(snapshot.value.fresh_until)
  if (snapshot.value?.status !== 'ok' || typeof snapshot.value.next_probe_at !== 'string') return Number.NaN
  const nextProbeAt = Date.parse(snapshot.value.next_probe_at)
  return Number.isFinite(nextProbeAt) && nextProbeAt > receivedAt.value
    ? receivedAt.value + 2 * (nextProbeAt - receivedAt.value)
    : Number.NaN
})
const validTimestamps = computed(() => {
  if (!Number.isFinite(receivedAt.value) || receivedAt.value > props.now + CLOCK_SKEW_TOLERANCE_MS) return false
  return Number.isFinite(freshUntil.value) && freshUntil.value > receivedAt.value
})
const stale = computed(() => {
  if (!snapshot.value) return false
  if (!Number.isFinite(receivedAt.value)) return snapshot.value.status === 'ok'
  if (!validTimestamps.value) return true
  return props.now > freshUntil.value
})
const parseMinute = (value?: string) => {
  if (typeof value !== 'string') return null
  const match = /^(\d{2}):(\d{2})$/.exec(value)
  if (!match) return null
  const hour = Number(match[1])
  const minute = Number(match[2])
  return hour < 24 && minute < 60 ? hour * 60 + minute : null
}
const minuteInTimeZone = (timestamp: number, timeZone?: string) => {
  if (!timeZone) return null
  try {
    const parts = new Intl.DateTimeFormat('en-GB', {
      timeZone,
      hour: '2-digit',
      minute: '2-digit',
      hourCycle: 'h23'
    }).formatToParts(new Date(timestamp))
    const hour = Number(parts.find(part => part.type === 'hour')?.value)
    const minute = Number(parts.find(part => part.type === 'minute')?.value)
    return Number.isInteger(hour) && Number.isInteger(minute) ? hour * 60 + minute : null
  } catch {
    return null
  }
}
const currentEffectiveRate = computed(() => {
  const billing = data.value
  if (!billing) return null
  if (billing.billing_scope !== 'token') return null
  const base = billing.resolved_rate_multiplier
  if (typeof base !== 'number' || !Number.isFinite(base) || base < 0) return null
  if (typeof billing.peak_rate_enabled !== 'boolean') return null
  if (!billing.peak_rate_enabled) return base
  const start = parseMinute(billing.peak_start)
  const end = parseMinute(billing.peak_end)
  const minute = minuteInTimeZone(props.now, billing.timezone)
  const peak = billing.peak_rate_multiplier
  if (start == null || end == null || minute == null || start >= end || typeof peak !== 'number' || !Number.isFinite(peak) || peak < 0) return null
  const value = minute >= start && minute < end ? base * peak : base
  return Number.isFinite(value) ? value : null
})
const lastDetectedRate = computed(() => {
  const value = data.value?.effective_rate_multiplier
  return typeof value === 'number' && Number.isFinite(value) && value >= 0
    ? Number(value.toPrecision(12))
    : null
})
const upstreamBalanceKindLabel = computed(() => {
  switch (upstreamBalance.value?.kind) {
    case 'quota':
      return t('admin.accounts.upstreamBilling.upstreamBalanceQuota')
    case 'subscription':
      return t('admin.accounts.upstreamBilling.upstreamBalanceSubscription')
    default:
      return t('admin.accounts.upstreamBilling.upstreamBalanceWallet')
  }
})
const upstreamBalanceText = computed(() => {
  const balance = upstreamBalance.value
  if (balance?.status !== 'ok' || balance.unlimited || typeof balance.amount !== 'number' || !Number.isFinite(balance.amount) || balance.amount < 0) return ''
  return new Intl.NumberFormat(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 2 }).format(balance.amount)
})
const upstreamBalanceInlineText = computed(() => {
  if (
    !validTimestamps.value ||
    stale.value ||
    !['ok', 'failed'].includes(snapshot.value?.status ?? '') ||
    currentEffectiveRate.value == null
  ) return ''
  if (upstreamBalanceText.value) {
    return t('admin.accounts.upstreamBilling.upstreamBalanceInline', {
      value: upstreamBalanceText.value,
      unit: upstreamBalance.value?.unit
    })
  }
  if (upstreamBalance.value?.status === 'ok' && upstreamBalance.value.unlimited) {
    return t('admin.accounts.upstreamBilling.upstreamBalanceInlineUnlimited')
  }
  return ''
})
const elapsedSinceLastSuccess = computed(() => {
  if (!Number.isFinite(receivedAt.value)) return '-'
  const elapsedMinutes = Math.max(0, Math.floor((props.now - receivedAt.value) / 60_000))
  if (elapsedMinutes < 1) return t('admin.accounts.upstreamBilling.justNow')
  if (elapsedMinutes < 60) return t('admin.accounts.upstreamBilling.minutesAgo', { count: elapsedMinutes })
  const elapsedHours = Math.floor(elapsedMinutes / 60)
  if (elapsedHours < 24) return t('admin.accounts.upstreamBilling.hoursAgo', { count: elapsedHours })
  return t('admin.accounts.upstreamBilling.daysAgo', { count: Math.floor(elapsedHours / 24) })
})
const effectiveRate = computed(() => {
  if (!validTimestamps.value || stale.value || !['ok', 'failed'].includes(snapshot.value?.status ?? '')) return '-'
  const value = currentEffectiveRate.value
  return value == null ? '-' : `${formatMultiplier(value)}x`
})
const statusLabel = computed(() => {
  if (!snapshot.value) return t('admin.accounts.upstreamBilling.notProbed')
  if (snapshot.value.status === 'unsupported') return t('admin.accounts.upstreamBilling.unsupported')
  if (stale.value) return t('admin.accounts.upstreamBilling.stale')
  if (snapshot.value.status === 'failed') return t('admin.accounts.upstreamBilling.failed')
  return ''
})
const statusClass = computed(() => {
  if (!snapshot.value) return 'text-gray-400 dark:text-gray-500'
  if (snapshot.value.status === 'unsupported') return 'text-gray-500 dark:text-gray-400'
  if (stale.value) return 'text-amber-600 dark:text-amber-400'
  if (snapshot.value.status === 'failed') return 'text-red-600 dark:text-red-400'
  return ''
})
const hasEffectiveRate = computed(() => effectiveRate.value !== '-')
const primaryValue = computed(() => apimart.value ? statusLabel.value || 'APIMart' : hasEffectiveRate.value ? effectiveRate.value : statusLabel.value || '-')
const formatDate = (value?: string) => value
  ? new Date(value).toLocaleString(undefined, {
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit'
    })
  : '-'
</script>
