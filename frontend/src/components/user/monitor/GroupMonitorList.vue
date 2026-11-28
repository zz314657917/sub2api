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
        <button type="button" class="col-span-4 grid min-w-0 grid-cols-subgrid items-center gap-y-2 px-1 py-3 text-left hover:bg-gray-50 dark:hover:bg-dark-700/50" :aria-label="t('channelStatus.groups.viewChannels', { name: item.name })" @click="emit('groupClick', item)">
          <span class="min-w-0">
            <GroupBadge :name="item.name" :platform="item.platform" :subscription-type="item.subscription_type" :rate-multiplier="item.rate_multiplier" :user-rate-multiplier="item.user_rate_multiplier" :peak-rate-enabled="item.peak_rate_enabled" :peak-start="item.peak_start" :peak-end="item.peak_end" :peak-rate-multiplier="item.peak_rate_multiplier" always-show-rate :truncate="false" />
          </span>
          <span v-for="metric in metrics(item)" :key="metric.key" class="text-center text-xs tabular-nums" :title="metric.hint">{{ metric.value }}</span>
          <span class="flex min-w-0 gap-[2px]" :aria-label="t('channelStatus.groups.history')">
            <span v-for="(bucket, index) in timeline(item)" :key="index" class="h-5 min-w-0 flex-1 rounded-sm" :class="statusClass(bucket.status)" :title="bucketLabel(bucket)" />
          </span>
        </button>
        <RouterLink class="ml-1 flex h-8 w-8 items-center justify-center rounded-lg text-lg hover:bg-gray-100 focus-visible:outline dark:hover:bg-dark-700" :to="{ path: '/keys', query: { create: '1', group_id: String(item.group_id) } }" :aria-label="t('channelStatus.groups.createKey', { name: item.name })" :title="t('channelStatus.groups.createKey', { name: item.name })">+</RouterLink>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'
import type { GroupMonitorStatus, UserGroupMonitorView } from '@/api/channelMonitor'
import GroupBadge from '@/components/common/GroupBadge.vue'
import EmptyState from '@/components/common/EmptyState.vue'

const props = defineProps<{ items: UserGroupMonitorView[]; window: '7d' | '15d' | '30d'; loading: boolean }>()
const emit = defineEmits<{ (e: 'groupClick', item: UserGroupMonitorView): void }>()
const { t } = useI18n()
function metrics(item: UserGroupMonitorView) {
  const sample = item.traffic_metrics?.[props.window]
  return [
    { key: 'firstToken', value: sample?.avg_first_token_ms == null ? '—' : t('channelStatus.traffic.seconds', { value: (sample.avg_first_token_ms / 1000).toFixed(2) }) },
    { key: 'cache', value: sample?.cache_read_pct == null ? '—' : `${Number(sample.cache_read_pct.toFixed(1))}%` },
  ].map(metric => ({ ...metric, hint: t(`channelStatus.groups.${metric.key}Hint`, { window: t(`channelStatus.windowTab.${props.window}`), value: metric.value === '—' ? t('channelStatus.traffic.noSamples') : metric.value }) }))
}
function timeline(item: UserGroupMonitorView) {
  return item.timeline.length ? item.timeline.slice(-20) : Array.from({ length: 20 }, () => ({ status: item.status, start_at: '', end_at: '' }))
}
function statusClass(status: GroupMonitorStatus) {
  return { operational: 'bg-emerald-500', partial: 'bg-amber-400', failed: 'bg-red-500', unknown: 'bg-gray-300 dark:bg-gray-600', unmonitored: 'bg-gray-100 dark:bg-dark-700' }[status]
}
function bucketLabel(bucket: UserGroupMonitorView['timeline'][number]) {
  const label = t(`channelStatus.groups.status.${bucket.status}`)
  return bucket.start_at ? `${new Date(bucket.start_at).toLocaleString()} – ${new Date(bucket.end_at).toLocaleString()}: ${label}` : label
}
</script>

<style scoped>
.group-monitor-list { container-type: inline-size; }
.group-monitor-rows { grid-template-columns: minmax(0, 3.8fr) max-content minmax(max-content, 0.8fr) minmax(0, 2fr) 2rem; column-gap: clamp(4px, 1.5cqw, 20px); }
@container (max-width: 460px) { .group-monitor-rows { grid-template-columns: minmax(0, 1.6fr) max-content max-content minmax(60px, 1fr) 2rem; column-gap: 4px; } }
</style>
