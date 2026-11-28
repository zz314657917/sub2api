<template>
  <div class="group-monitor-list">
    <div v-if="loading" class="py-8 text-center text-sm text-gray-500">{{ t('common.loading') }}</div>
    <EmptyState v-else-if="!items.length" :title="t('channelStatus.groups.empty')" :description="t('channelStatus.groups.emptyHint')" />
    <div v-else class="group-monitor-rows grid min-w-0 divide-y divide-gray-200 dark:divide-dark-700" data-testid="group-monitor-list">
      <div aria-hidden="true" class="col-span-full grid grid-cols-subgrid items-end px-1 pb-1 text-[11px] text-gray-600 dark:text-gray-400">
        <span>{{ t('channelStatus.groups.name') }}</span>
        <span class="text-center">{{ t('channelStatus.traffic.firstToken') }}</span>
        <span class="text-center">{{ t('channelStatus.traffic.cache') }}</span>
        <span class="truncate text-center">{{ t('channelStatus.groups.history') }}</span>
        <span />
      </div>
      <div v-for="item in items" :key="item.group_id" class="col-span-full grid min-w-0 grid-cols-subgrid items-center" :data-group-id="item.group_id">
        <div class="col-span-4 grid min-w-0 grid-cols-subgrid items-center gap-y-2 px-1 py-3 text-left">
          <span class="min-w-0">
            <GroupBadge :name="item.name" :platform="item.platform" :subscription-type="item.subscription_type" :rate-multiplier="item.rate_multiplier" :user-rate-multiplier="item.user_rate_multiplier" :peak-rate-enabled="item.peak_rate_enabled" :peak-start="item.peak_start" :peak-end="item.peak_end" :peak-rate-multiplier="item.peak_rate_multiplier" always-show-rate :truncate="false" />
          </span>
          <span v-for="metric in metrics(item)" :key="metric.key" class="text-center text-xs tabular-nums" :title="metric.hint">{{ metric.value }}</span>
          <span class="grid min-w-0 grid-cols-[repeat(20,minmax(0,1fr))] gap-[2px]" :title="t(`channelStatus.groups.status.${item.status}`)">
            <span v-for="(probe, index) in timeline(item)" :key="index" class="h-5 rounded-sm" :class="statusClass(probe.status)" :title="probeLabel(probe)" />
            <span v-if="!timeline(item).length" class="col-span-full text-center text-xs text-gray-500">—</span>
          </span>
        </div>
        <RouterLink class="ml-1 flex h-8 w-8 items-center justify-center rounded-lg text-lg hover:bg-gray-100 focus-visible:outline dark:hover:bg-dark-700" :to="{ path: '/keys', query: { create: '1', group_id: String(item.group_id) } }" :aria-label="t('channelStatus.groups.createKey', { name: item.name })" :title="t('channelStatus.groups.createKey', { name: item.name })">+</RouterLink>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'
import type { GroupMonitorProbe, MonitorStatus, UserGroupMonitorView } from '@/api/channelMonitor'
import GroupBadge from '@/components/common/GroupBadge.vue'
import EmptyState from '@/components/common/EmptyState.vue'

const props = defineProps<{ items: UserGroupMonitorView[]; window: '7d' | '15d' | '30d'; loading: boolean }>()
const { t } = useI18n()
function metrics(item: UserGroupMonitorView) {
  const firstToken = item.probe_metrics?.[props.window]?.avg_first_token_ms
  const cache = item.cache_read_pct_24h
  const firstTokenValue = firstToken == null ? null : t('channelStatus.traffic.seconds', { value: (firstToken / 1000).toFixed(2) })
  const cacheValue = cache == null ? null : `${Number(cache.toFixed(1))}%`
  const noSamples = t('channelStatus.traffic.noSamples')
  return [
    { key: 'firstToken', value: firstTokenValue ?? '—', hint: t('channelStatus.groups.firstTokenHint', { window: t(`channelStatus.windowTab.${props.window}`), value: firstTokenValue ?? noSamples }) },
    { key: 'cache', value: cacheValue ?? '—', hint: t('channelStatus.groups.cacheHint', { value: cacheValue ?? noSamples }) },
  ]
}
function timeline(item: UserGroupMonitorView) {
  return (item.timeline ?? []).filter((probe): probe is GroupMonitorProbe => 'checked_at' in probe && Number.isFinite(Date.parse(probe.checked_at))).slice(-20)
}
function statusClass(status: MonitorStatus) {
  return { operational: 'bg-emerald-500', degraded: 'bg-amber-400', failed: 'bg-red-500', error: 'bg-red-500' }[status]
}
function probeLabel(probe: GroupMonitorProbe) {
  const label = t(`channelStatus.groups.probeStatus.${probe.status}`)
  return `${new Date(probe.checked_at).toLocaleString()}: ${label}`
}
</script>

<style scoped>
.group-monitor-list { container-type: inline-size; }
.group-monitor-rows { grid-template-columns: minmax(0, 3.8fr) max-content minmax(max-content, 0.8fr) minmax(0, 2fr) 2rem; column-gap: clamp(4px, 1.5cqw, 20px); }
@container (max-width: 460px) { .group-monitor-rows { grid-template-columns: minmax(0, 1.6fr) max-content max-content minmax(60px, 1fr) 2rem; column-gap: 4px; } }
</style>
