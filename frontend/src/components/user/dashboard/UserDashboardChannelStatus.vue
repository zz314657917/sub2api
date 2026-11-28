<template>
  <section class="rounded-xl border border-gray-200 bg-white dark:border-dark-700 dark:bg-dark-800">
    <header class="flex items-center gap-2 px-3 py-2 text-sm">
      <div class="flex min-w-0 flex-1 flex-wrap items-baseline gap-x-2">
        <h2 class="font-semibold">{{ t('channelStatus.title') }}</h2>
        <span
          role="status"
          class="min-w-0 text-xs"
          :class="{
            'text-amber-700 dark:text-amber-300': listFailed || overallStatus === 'degraded',
            'text-emerald-700 dark:text-emerald-300': overallStatus === 'operational',
            'text-gray-600 dark:text-gray-300': !overallStatus && !listFailed,
          }"
        >{{ summary }}</span>
      </div>
      <MonitorHero
        v-if="overallStatus"
        class="ml-auto"
        v-model:window="currentWindow"
        :loading="loading"
        @refresh="refresh()"
      />
      <button
        v-else type="button" class="ml-auto h-8 w-8 shrink-0" :disabled="loading"
        :aria-label="t(listFailed ? 'channelStatus.retry' : 'common.refresh')"
        :title="t(listFailed ? 'channelStatus.retry' : 'common.refresh')" @click="refresh()"
      >
        <Icon name="refresh" size="md" class="mx-auto" />
      </button>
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
            :window="currentWindow"
            :loading="loading"
            @group-click="openGroup"
          />
        </section>
      </div>
    </div>

    <BaseDialog :show="!!selectedGroup && !showDetail" :title="selectedGroup?.name ?? ''" @close="selectedGroup = null">
      <p v-if="!selectedGroup?.monitors.length" class="py-4 text-sm text-gray-500">{{ t('channelStatus.groups.noMonitors') }}</p>
      <ul v-else class="divide-y divide-gray-100 dark:divide-dark-700">
        <li v-for="monitor in selectedGroup.monitors" :key="monitor.monitor_id">
          <button type="button" class="w-full rounded px-3 py-3 text-left hover:bg-gray-50 dark:hover:bg-dark-700" @click="openDetail(monitor)">{{ monitor.name }}</button>
        </li>
      </ul>
    </BaseDialog>
    <MonitorDetailDialog
      :show="showDetail"
      :group-id="selectedGroup?.group_id"
      :monitor-id="detailTarget?.monitor_id ?? null"
      :title="detailTitle"
      @close="closeDetail"
    />
  </section>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onBeforeUnmount, watch } from 'vue'
import Icon from '@/components/icons/Icon.vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
import {
  listGroups as listChannelMonitorViews,
  type UserGroupMonitorView,
} from '@/api/channelMonitor'
import { getAccountCapacityPools } from '@/api/user'
import type { UserAccountCapacityPool, UserAccountCapacityPools } from '@/types'
import MonitorHero, {
  type MonitorWindow,
  type OverallStatus,
} from '@/components/user/monitor/MonitorHero.vue'
import AccountCapacityPools from '@/components/user/monitor/AccountCapacityPools.vue'
import GroupMonitorList from '@/components/user/monitor/GroupMonitorList.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import MonitorDetailDialog from '@/components/user/MonitorDetailDialog.vue'
import { DEFAULT_INTERVAL_SECONDS, STATUS_OPERATIONAL } from '@/constants/channelMonitor'
import { useAutoRefresh } from '@/composables/useAutoRefresh'

const { t } = useI18n()
const appStore = useAppStore()

// ── State ──
const items = ref<UserGroupMonitorView[]>([])
const loading = ref(true)
const listFailed = ref(false)
const capacityLoading = ref(false)
const capacityPools = ref<UserAccountCapacityPools | null>(null)
const currentWindow = ref<MonitorWindow>('7d')
const showDetail = ref(false)
const selectedGroup = ref<UserGroupMonitorView | null>(null)
const detailTarget = ref<UserGroupMonitorView['monitors'][number] | null>(null)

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
const abnormalCount = computed(() => items.value.filter(it => it.status !== STATUS_OPERATIONAL).length)
const overallStatus = computed<OverallStatus | null>(() => {
  if (loading.value || listFailed.value || !items.value.length) return null
  return abnormalCount.value ? 'degraded' : 'operational'
})
const summary = computed(() => {
  if (loading.value) return t('common.loading')
  if (listFailed.value) return t('channelStatus.loadError')
  if (!items.value.length) return t('channelStatus.groups.empty')
  return t('channelStatus.summary', { total: items.value.length, abnormal: abnormalCount.value })
})

const detailTitle = computed(() => {
  return detailTarget.value?.name || t('channelStatus.detailTitle')
})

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
    if (selectedGroup.value) {
      selectedGroup.value = items.value.find(item => item.group_id === selectedGroup.value?.group_id) ?? null
      if (!selectedGroup.value || (detailTarget.value && !selectedGroup.value.monitors.some(monitor => monitor.monitor_id === detailTarget.value?.monitor_id))) {
        closeDetail()
      }
    }
    listFailed.value = false
    return true
  } catch (err: unknown) {
    if (ctrl.signal.aborted || abortController !== ctrl) return
    listFailed.value = true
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
    appStore.showError(extractApiErrorMessage(err, t('channelStatus.capacityPools.loadError')))
  } finally {
    if (capacityAbortController === ctrl) {
      if (!silent) capacityLoading.value = false
      capacityAbortController = null
    }
  }
}

async function refresh(silent = false) {
  if (unmounted) return
  await Promise.all([reload(silent), loadCapacityPools(silent)])
}

// ── Handlers ──

function openGroup(row: UserGroupMonitorView) {
  selectedGroup.value = row
  showDetail.value = false
  detailTarget.value = null
}

function openDetail(row: UserGroupMonitorView['monitors'][number]) {
  detailTarget.value = row
  showDetail.value = true
}

function closeDetail() {
  showDetail.value = false
  detailTarget.value = null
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
