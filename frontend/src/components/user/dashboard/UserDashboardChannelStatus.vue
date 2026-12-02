<template>
  <section class="rounded-xl border border-gray-200 bg-white dark:border-dark-700 dark:bg-dark-800">
    <header class="px-3 py-2 text-sm">
      <h2 class="font-semibold">{{ t('channelStatus.title') }}</h2>
    </header>
    <div class="channel-status-body">
      <div
        class="channel-status-columns grid grid-cols-1 items-start gap-4 border-t border-gray-200 p-3 dark:border-dark-700"
        :class="{ 'xl:grid-cols-2': showCapacityColumn }"
        data-testid="channel-status-layout"
      >
        <div
          v-if="showCapacityColumn"
          class="space-y-4"
          data-testid="capacity-column"
        >
          <AccountCapacityPools
            v-if="showSharedCapacityPool"
            :pools="visibleCapacityPools"
            :loading="capacityLoading"
            :pool-keys="['shared']"
          />

          <AccountCapacityPools
            v-if="showMineCapacityPool"
            :pools="visibleCapacityPools"
            :loading="capacityLoading"
            :pool-keys="['mine']"
          />
        </div>

        <section class="space-y-3" data-testid="channel-monitor-panel">
          <GroupMonitorList
            v-if="!listFailed || loading"
            :items="loading ? [] : items"
            window="7d"
            :loading="loading"
          />
          <div v-else role="alert" class="flex flex-wrap items-center justify-between gap-2 text-sm">
            <p>{{ t('channelStatus.loadError') }}</p>
            <button type="button" class="btn btn-secondary" @click="refresh()">
              {{ t('channelStatus.retry') }}
            </button>
          </div>
        </section>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onBeforeUnmount, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
import {
  listGroups as listChannelMonitorViews,
  type UserGroupMonitorView,
} from '@/api/channelMonitor'
import { getAccountCapacityPools } from '@/api/user'
import type { UserAccountCapacityPool, UserAccountCapacityPools } from '@/types'
import AccountCapacityPools from '@/components/user/monitor/AccountCapacityPools.vue'
import GroupMonitorList from '@/components/user/monitor/GroupMonitorList.vue'
import { DEFAULT_INTERVAL_SECONDS } from '@/constants/channelMonitor'
import { useAutoRefresh } from '@/composables/useAutoRefresh'

const { t } = useI18n()
const appStore = useAppStore()

// ── State ──
const items = ref<UserGroupMonitorView[]>([])
const loading = ref(true)
const listFailed = ref(false)
const capacityLoading = ref(false)
const capacityPools = ref<UserAccountCapacityPools | null>(null)

let hasLoadedList = false
let abortController: AbortController | null = null
let capacityAbortController: AbortController | null = null
let unmounted = false

const autoRefresh = useAutoRefresh({
  storageKey: 'channel-status-auto-refresh',
  intervals: [30, 60, 120] as const,
  defaultInterval: DEFAULT_INTERVAL_SECONDS,
  onRefresh: () => refresh(true),
  shouldPause: () => document.hidden || loading.value || capacityLoading.value,
})

// ── Computed ──
const accountShareEnabled = computed(() => appStore.cachedPublicSettings?.account_share_enabled !== false)
const accountShareChannelStatusVisible = computed(
  () => accountShareEnabled.value && appStore.cachedPublicSettings?.account_share_channel_status_visible !== false,
)
const externalCapacityReferenceFeatureEnabled = false
const externalCapacityReferenceEnabled = computed(
  () => externalCapacityReferenceFeatureEnabled
    && appStore.cachedPublicSettings?.external_capacity_reference_enabled === true,
)
const visibleCapacityPools = computed<UserAccountCapacityPools | null>(() => {
  if (!capacityPools.value) return null
  if (externalCapacityReferenceEnabled.value) return capacityPools.value
  return {
    ...capacityPools.value,
    external: null,
  }
})
const showSharedCapacityPool = computed(() => accountShareChannelStatusVisible.value && hasVisibleCapacityPool(visibleCapacityPools.value?.shared))
const showMineCapacityPool = computed(() => accountShareChannelStatusVisible.value && hasVisibleCapacityPool(visibleCapacityPools.value?.mine))
const showCapacityColumn = computed(() => showSharedCapacityPool.value || showMineCapacityPool.value)

// ── Loaders ──
async function reload(silent = false) {
  if (abortController) abortController.abort()
  const ctrl = new AbortController()
  abortController = ctrl
  if (!silent) loading.value = true
  try {
    const res = await listChannelMonitorViews({ signal: ctrl.signal })
    if (ctrl.signal.aborted || abortController !== ctrl) return
    items.value = res.items || []
    hasLoadedList = true
    listFailed.value = false
    return true
  } catch (err: unknown) {
    if (ctrl.signal.aborted || abortController !== ctrl) return
    if (!silent || !hasLoadedList) listFailed.value = true
    if (!silent) appStore.showError(extractApiErrorMessage(err, t('channelStatus.loadError')))
  } finally {
    if (abortController === ctrl && !unmounted) {
      loading.value = false
      autoRefresh.resetCountdown()
      abortController = null
    }
  }
}

async function loadCapacityPools(silent = false) {
  if (!accountShareChannelStatusVisible.value) {
    if (capacityAbortController) capacityAbortController.abort()
    capacityPools.value = null
    capacityLoading.value = false
    return
  }
  if (capacityAbortController) capacityAbortController.abort()
  const ctrl = new AbortController()
  capacityAbortController = ctrl
  if (!silent) capacityLoading.value = true
  try {
    const res = await getAccountCapacityPools({ signal: ctrl.signal })
    if (ctrl.signal.aborted || capacityAbortController !== ctrl) return
    capacityPools.value = res
  } catch (err: unknown) {
    if (ctrl.signal.aborted || capacityAbortController !== ctrl) return
    if (!silent) appStore.showError(extractApiErrorMessage(err, t('channelStatus.capacityPools.loadError')))
  } finally {
    if (capacityAbortController === ctrl) {
      capacityLoading.value = false
      capacityAbortController = null
    }
  }
}

async function refresh(silent = false) {
  if (unmounted) return
  await Promise.all([reload(silent), loadCapacityPools(silent)])
}

function hasVisibleCapacityPool(pool: UserAccountCapacityPool | null | undefined): boolean {
  if (!pool) return false
  return positiveCount(pool.total_accounts) > 0
    || (pool.sections ?? []).some(section => positiveCount(section.total_accounts) > 0)
    || (pool.groups ?? []).some(group => positiveCount(group.total_accounts) > 0)
}

function positiveCount(value?: number | null): number {
  if (!Number.isFinite(value ?? 0)) return 0
  return Math.max(0, Math.round(value ?? 0))
}

watch(
  () => appStore.cachedPublicSettings?.channel_monitor_enabled,
  (enabled) => {
    if (enabled === false) autoRefresh.stop()
    else if (autoRefresh.enabled.value) autoRefresh.start()
  },
)

watch(accountShareChannelStatusVisible, () => {
  void loadCapacityPools()
})

onMounted(() => {
  void reload()
  void loadCapacityPools()
  if (appStore.cachedPublicSettings?.channel_monitor_enabled !== false) {
    autoRefresh.setEnabled(true)
  }
})

onBeforeUnmount(() => {
  unmounted = true
  if (abortController) abortController.abort()
  if (capacityAbortController) capacityAbortController.abort()
})
</script>
