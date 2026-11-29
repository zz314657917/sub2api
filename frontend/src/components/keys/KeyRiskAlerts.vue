<template>
  <section v-if="alerts.length" class="rounded-lg border border-amber-200 bg-amber-50 text-sm dark:border-amber-800 dark:bg-amber-950/30">
    <button
      type="button"
      class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-left font-semibold text-amber-900 dark:text-amber-200"
      :aria-expanded="expanded"
      aria-controls="key-risk-alert-details"
      @click="expanded = !expanded"
    >
      <Icon name="shield" size="sm" aria-hidden="true" />
      <span class="flex-1">{{ t('keys.riskAlerts.summary', { count: alerts.length }) }}</span>
      <Icon name="chevronDown" size="sm" aria-hidden="true" :class="{ 'rotate-180': expanded }" />
    </button>
    <div v-if="expanded" id="key-risk-alert-details" class="space-y-3 border-t border-amber-200 px-3 py-3 dark:border-amber-800">
      <p class="text-gray-700 dark:text-dark-200">{{ t('keys.riskAlerts.advice') }}</p>
      <ul class="max-h-72 space-y-2 overflow-y-auto">
        <li v-for="alert in alerts" :key="alert.id" class="flex flex-wrap items-center justify-between gap-2 rounded-md bg-white px-3 py-2 dark:bg-dark-800">
          <div class="min-w-0">
            <p class="break-words font-medium text-gray-900 dark:text-white">{{ alert.key_name }}</p>
            <div class="flex flex-wrap gap-x-3 text-xs text-gray-600 dark:text-dark-300">
              <time :datetime="alert.detected_at">{{ t('keys.riskAlerts.detectedAt', { time: formatDateTime(alert.detected_at) }) }}</time>
              <span>{{ t('keys.riskAlerts.sources', { count: alert.source_count }) }}</span>
            </div>
          </div>
          <button type="button" class="btn btn-secondary btn-sm" :disabled="pending.has(alert.id)" @click="acknowledge(alert.id)">
            {{ t('keys.riskAlerts.acknowledge') }}
          </button>
        </li>
      </ul>
      <RouterLink :to="{ path: '/tickets', query: { thread: 'system' } }" class="inline-flex items-center gap-1 font-medium text-primary-700 underline dark:text-primary-300">
        {{ t('keys.riskAlerts.viewTicket') }}
        <Icon name="arrowRight" size="xs" aria-hidden="true" />
      </RouterLink>
    </div>
  </section>
</template>

<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { keysAPI } from '@/api'
import type { KeyRiskAlert } from '@/api/keys'
import Icon from '@/components/icons/Icon.vue'
import { useAppStore } from '@/stores/app'
import { formatDateTime } from '@/utils/format'

const { t } = useI18n()
const appStore = useAppStore()
const alerts = ref<KeyRiskAlert[]>([])
const expanded = ref(false)
const pending = ref(new Set<number>())

let requestSequence = 0

async function refresh(hiddenKeyId?: number) {
  const sequence = ++requestSequence
  if (hiddenKeyId !== undefined) {
    alerts.value = alerts.value.filter(alert => alert.api_key_id !== hiddenKeyId)
  }
  try {
    const result = await keysAPI.listRiskAlerts()
    if (sequence === requestSequence) alerts.value = result.items
  } catch {
    // Alerts are optional; a failed request must not interrupt key management.
  }
}

onMounted(() => { void refresh() })
onUnmounted(() => { requestSequence++ })
defineExpose({ refresh })

async function acknowledge(id: number) {
  if (pending.value.has(id)) return
  pending.value.add(id)
  try {
    await keysAPI.acknowledgeRiskAlert(id)
    requestSequence++
    alerts.value = alerts.value.filter(alert => alert.id !== id)
  } catch {
    appStore.showError(t('keys.riskAlerts.ackFailed'))
  } finally {
    pending.value.delete(id)
  }
}
</script>
