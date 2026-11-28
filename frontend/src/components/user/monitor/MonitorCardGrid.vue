<template>
  <div class="monitor-list">
    <div
      v-if="loading && items.length === 0"
      class="monitor-card-grid grid gap-3"
    >
      <div
        v-for="i in 6"
        :key="i"
        class="rounded-lg border border-gray-200/80 px-3 py-2.5 dark:border-dark-700/70 animate-pulse"
      >
        <div class="h-5 w-2/3 rounded bg-gray-200 dark:bg-dark-700"></div>
        <div class="mt-2 h-2.5 w-full rounded bg-gray-100 dark:bg-dark-900/40"></div>
      </div>
    </div>

    <EmptyState
      v-else-if="items.length === 0"
      :title="t('channelStatus.empty.title')"
      :description="t('channelStatus.empty.description')"
    />

    <div
      v-else
      class="monitor-rows grid min-w-0 divide-y divide-gray-200 dark:divide-dark-700"
      data-testid="monitor-card-grid"
    >
      <div aria-hidden="true" class="col-span-full grid grid-cols-subgrid items-end px-1 pb-1 text-[11px] text-gray-600 dark:text-gray-400">
        <span>{{ t('channelStatus.columns.name') }}</span>
        <span class="text-center">{{ t('channelStatus.traffic.firstToken') }}</span>
        <span class="text-center">{{ t('channelStatus.traffic.cache') }}</span>
        <span class="truncate text-center">{{ t('monitorCommon.history60pts', { n: LIST_HISTORY_POINTS }) }}</span>
      </div>
      <MonitorCard
        v-for="item in orderedItems"
        :key="item.id"
        :item="item"
        :window="window"
        :countdown-seconds="countdownSeconds"
        @click="emit('cardClick', item)"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { LIST_HISTORY_POINTS, STATUS_OPERATIONAL } from '@/constants/channelMonitor'
import type { UserMonitorView } from '@/api/channelMonitor'
import EmptyState from '@/components/common/EmptyState.vue'
import MonitorCard from './MonitorCard.vue'

const props = defineProps<{
  items: UserMonitorView[]
  window: '7d' | '15d' | '30d'
  countdownSeconds: number
  loading: boolean
}>()

const emit = defineEmits<{
  (e: 'cardClick', item: UserMonitorView): void
}>()

const { t } = useI18n()

const orderedItems = computed(() => [
  ...props.items.filter(item => item.primary_status !== STATUS_OPERATIONAL),
  ...props.items.filter(item => item.primary_status === STATUS_OPERATIONAL),
])

</script>

<style scoped>
.monitor-list {
  container-type: inline-size;
}

.monitor-rows {
  grid-template-columns: minmax(0, 3.8fr) max-content minmax(max-content, 0.8fr) minmax(0, 2fr);
  column-gap: clamp(5px, 2cqw, 24px);
}

.monitor-card-grid {
  grid-template-columns: minmax(0, 1fr);
}

@container (min-width: 760px) {
  .monitor-card-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
