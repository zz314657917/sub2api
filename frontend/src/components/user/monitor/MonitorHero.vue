<template>
  <div class="flex shrink-0 items-center gap-1">
    <div role="tablist" class="inline-flex whitespace-nowrap rounded-xl border border-gray-200/60 bg-gray-100 p-0.5 text-xs dark:border-dark-700/60 dark:bg-dark-800">
      <button
        v-for="opt in windowOptions"
        :key="opt.value"
        type="button"
        role="tab"
        :aria-selected="window === opt.value"
        class="rounded-lg px-1.5 py-1 transition-colors sm:px-2"
        :class="window === opt.value
          ? 'bg-white dark:bg-dark-700 shadow-sm text-gray-900 dark:text-white font-semibold'
          : 'text-gray-500 hover:text-gray-700 dark:text-gray-400 dark:hover:text-gray-200'"
        @click="emit('update:window', opt.value)"
      >{{ opt.label }}</button>
    </div>
    <button
      type="button"
      class="flex h-8 w-8 items-center justify-center rounded-lg text-gray-500 transition-colors hover:bg-gray-100 hover:text-gray-700 disabled:opacity-50 dark:text-gray-400 dark:hover:bg-dark-700 dark:hover:text-gray-200"
      :disabled="loading"
      :aria-label="t('common.refresh')"
      :title="t('common.refresh')"
      @click="emit('refresh')"
    >
      <Icon name="refresh" size="md" />
    </button>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
export type MonitorWindow = '7d' | '15d' | '30d'
export type OverallStatus = 'operational' | 'degraded'

defineProps<{ window: MonitorWindow; loading: boolean }>()
const emit = defineEmits<{
  (e: 'update:window', value: MonitorWindow): void
  (e: 'refresh'): void
}>()
const { t } = useI18n()
const windowOptions = computed<{ value: MonitorWindow; label: string }[]>(() => [
  { value: '7d', label: t('channelStatus.windowTab.7d') },
  { value: '15d', label: t('channelStatus.windowTab.15d') },
  { value: '30d', label: t('channelStatus.windowTab.30d') },
])
</script>
