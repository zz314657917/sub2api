<template>
  <button
    type="button"
    class="monitor-card relative col-span-full grid w-full min-w-0 grid-cols-subgrid items-center gap-y-2 overflow-hidden whitespace-nowrap px-1 py-3 text-left hover:bg-gray-50 focus-visible:outline-offset-[-2px] dark:hover:bg-dark-700/50"
    @click="emit('click')"
  >
    <span class="relative flex min-w-0 items-center gap-1.5 text-sm font-semibold" :title="item.name">
      <ProviderIcon :provider="item.provider" :size="16" class="shrink-0" />
      <span class="sr-only">{{ item.provider }}</span>
      <span class="truncate">{{ item.name }}</span>
      <span class="sr-only">{{ formatMonitorModel(displayModelLabel(item.primary_model)) }}</span>
    </span>
    <span
      v-for="metric in trafficMetrics" :key="metric.key" :title="metric.hint"
      class="text-center text-xs tabular-nums"
    >
      <span class="sr-only">{{ metric.hint }}</span>
      <span aria-hidden="true">
        {{ metric.value ?? '—' }}
      </span>
    </span>
    <MonitorTimeline compact :length="LIST_HISTORY_POINTS" :buckets="item.timeline" :countdown-seconds="countdownSeconds" />
  </button>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { UserMonitorView } from '@/api/channelMonitor'
import { useChannelMonitorFormat } from '@/composables/useChannelMonitorFormat'
import { displayModelLabel } from '@/utils/modelDisplay'
import MonitorTimeline from './MonitorTimeline.vue'
import ProviderIcon from './ProviderIcon.vue'
import { LIST_HISTORY_POINTS } from '@/constants/channelMonitor'

const props = defineProps<{
  item: UserMonitorView
  window: '7d' | '15d' | '30d'
  countdownSeconds: number
}>()
const emit = defineEmits<{ (e: 'click'): void }>()
const { t } = useI18n()
const { formatMonitorModel } = useChannelMonitorFormat()
const windowLabel = computed(() => t(`channelStatus.windowTab.${props.window}`))
const trafficMetrics = computed(() => {
  const sample = props.item.traffic_metrics?.[props.window]
  const ms = sample?.avg_first_token_ms
  const pct = sample?.cache_read_pct
  return [
    { key: 'firstToken', value: ms == null ? null : t('channelStatus.traffic.seconds', { value: (ms / 1000).toFixed(2) }) },
    { key: 'cache', value: pct == null ? null : `${Number(pct.toFixed(1))}%` },
  ].map(({ key, value }) => ({
    key, value,
    hint: t(`channelStatus.traffic.${key}Hint`, { window: windowLabel.value, value: value ?? t('channelStatus.traffic.noSamples') }),
  }))
})
</script>
