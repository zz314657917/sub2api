<template>
  <AppLayout>
    <div class="user-dashboard-page" :class="{ 'dashboard-monitor-entry': openChannelStatus }">
      <div class="dashboard-main-column">
      <div v-if="!stats && loading" class="dashboard-loading-state" role="status">
        <LoadingSpinner />
      </div>
      <div v-else-if="!stats && statsError" class="dashboard-panel dashboard-chart-state" role="alert">
        <p>{{ t('dashboard.console.loadError') }}</p>
        <button type="button" class="btn btn-secondary" @click="loadStats">
          {{ t('dashboard.console.retry') }}
        </button>
      </div>
      <UserDashboardStats v-if="stats" :stats="stats" :balance="user?.balance" />
      <p v-if="stats && (loading || statsError)" class="dashboard-panel-subtitle" role="status">
        {{ t(statsError ? 'dashboard.console.refreshFailed' : 'dashboard.console.refreshing') }}
        <button v-if="statsError" type="button" class="dashboard-inline-link" @click="loadStats">{{ t('dashboard.console.retry') }}</button>
      </p>
      <UserDashboardVip v-if="!openChannelStatus" :key="user?.id" class="my-5" />
      <div class="dashboard-report-body">
        <UserDashboardCharts
          v-model:startDate="startDate"
          v-model:endDate="endDate"
          v-model:granularity="granularity"
          :loading="loadingCharts"
          :trend="trendData"
          :error="chartsError"
          :display-start-date="trendRange.startDate"
          :display-end-date="trendRange.endDate"
          :snapshot-loaded="trendLoaded"
          :first-use="stats?.total_requests === 0"
          @dateRangeChange="loadRangeData"
          @retry="loadCharts"
        >
          <template #model-details>
            <UserDashboardModels
              :models="modelData"
              :start-date="modelsLoaded ? modelRange.startDate : startDate"
              :end-date="modelsLoaded ? modelRange.endDate : endDate"
              :loading="loadingModels"
              :error="modelsError"
              :snapshot-loaded="modelsLoaded"
              @retry="loadModels"
            />
          </template>
        </UserDashboardCharts>
        <div v-if="stats && stats.total_requests > 0" class="dashboard-panel min-w-0">
          <UserDashboardActivity />
        </div>
        <section v-if="stats || accountShareEnabled" aria-labelledby="dashboard-detailed-stats">
          <h2 id="dashboard-detailed-stats" class="dashboard-panel-title">{{ t('dashboard.console.detailedStats') }}</h2>
          <div class="dashboard-details-body">
            <UserDashboardPerformanceStats v-if="stats" :stats="stats" />
            <UserDashboardPlatformBreakdown v-if="stats" :stats="stats" />
            <div v-if="accountShareEnabled && accountUsageError && !accountLoaded" class="dashboard-panel dashboard-chart-state" role="alert">
              <p>{{ t('dashboard.console.accountLoadError') }}</p>
              <button type="button" class="btn btn-secondary" @click="loadAccountUsage">{{ t('dashboard.console.retry') }}</button>
            </div>
            <p v-if="accountShareEnabled && accountLoaded && (loadingAccountUsage || accountUsageError)" class="dashboard-panel-subtitle" role="status">
              {{ t(accountUsageError ? 'dashboard.console.refreshFailed' : 'dashboard.console.refreshing') }}
              <button v-if="accountUsageError" type="button" class="dashboard-inline-link" @click="loadAccountUsage">{{ t('dashboard.console.retry') }}</button>
            </p>
            <UserDashboardAccountUsage
              v-if="accountShareEnabled && (accountLoaded || !accountUsageError)"
              :summary="accountUsageSummary"
              :loading="loadingAccountUsage && !accountLoaded"
              :start-date="accountLoaded ? accountRange.startDate : startDate"
              :end-date="accountLoaded ? accountRange.endDate : endDate"
            />
          </div>
        </section>
      </div>
      </div>
      <aside class="dashboard-side-column">
        <UserDashboardSetupGuide @setup="quickSetupOpen = true" />
        <UserDashboardChannelStatus
          v-if="appStore.cachedPublicSettings && appStore.cachedPublicSettings.channel_monitor_enabled !== false"
          class="dashboard-channel-rail"
        />
      </aside>
    </div>
    <UserApiKeyOnboardingDialog
      :key="user?.id"
      :show="showApiKeyOnboarding"
      :has-api-key="hasApiKeyForOnboarding"
      :has-benefit="hasOnboardingBenefit"
      :benefit-kind="onboardingBenefitKind"
      :benefit-label="onboardingBenefitLabel"
      :benefit-reward-label="onboardingBenefitRewardLabel"
      @create="startApiKeyOnboardingCreate"
      @tutorial="openApiKeyTutorial"
      @skip="skipApiKeyOnboarding"
    />
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useAuthStore } from '@/stores/auth'
import { useAppStore } from '@/stores/app'
import { usageAPI, type UserDashboardStats as UserStatsType } from '@/api/usage'
import { userAPI } from '@/api/user'
import { welfareAPI } from '@/api/welfare'
import AppLayout from '@/components/layout/AppLayout.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import UserDashboardSetupGuide from '@/components/user/dashboard/UserDashboardSetupGuide.vue'
import UserDashboardChannelStatus from '@/components/user/dashboard/UserDashboardChannelStatus.vue'
import UserDashboardStats from '@/components/user/dashboard/UserDashboardStats.vue'
import UserDashboardVip from '@/components/user/dashboard/UserDashboardVip.vue'
import UserDashboardPerformanceStats from '@/components/user/dashboard/UserDashboardPerformanceStats.vue'
import UserDashboardCharts from '@/components/user/dashboard/UserDashboardCharts.vue'
import UserDashboardActivity from '@/components/user/dashboard/UserDashboardActivity.vue'
import UserDashboardModels from '@/components/user/dashboard/UserDashboardModels.vue'
import { calendarRange } from '@/components/user/dashboard/dashboardRange'
import UserDashboardPlatformBreakdown from '@/components/user/dashboard/UserDashboardPlatformBreakdown.vue'
import UserDashboardAccountUsage from '@/components/user/dashboard/UserDashboardAccountUsage.vue'
import UserApiKeyOnboardingDialog from '@/components/user/dashboard/UserApiKeyOnboardingDialog.vue'
import type {
  TrendDataPoint,
  UserAccountUsageSummary,
  WelfareNewUserTrial,
  ModelStat
} from '@/types'

const API_KEY_ONBOARDING_SKIP_DAYS = 7
const API_KEY_ONBOARDING_SKIP_MS = API_KEY_ONBOARDING_SKIP_DAYS * 24 * 60 * 60 * 1000

const props = defineProps<{ openChannelStatus?: boolean }>()

const router = useRouter()
const { t } = useI18n()
const authStore = useAuthStore()
const appStore = useAppStore()
const user = computed(() => authStore.user)
const accountShareEnabled = computed(
  () => appStore.cachedPublicSettings?.account_share_enabled === true
)
const initialRange = calendarRange(7)
const startDate = ref(initialRange.startDate)
const endDate = ref(initialRange.endDate)
const granularity = ref('day')
const userTimezone = () => Intl.DateTimeFormat().resolvedOptions().timeZone || undefined

const stats = ref<UserStatsType | null>(null)
const loading = ref(false)
const loadingCharts = ref(false)
const loadingAccountUsage = ref(false)
const loadingModels = ref(false)
const statsError = ref(false)
const chartsError = ref(false)
const modelsError = ref(false)
const accountUsageError = ref(false)
const modelData = ref<ModelStat[]>([])
const trendData = ref<TrendDataPoint[]>([])
const trendRange = ref({ startDate: startDate.value, endDate: endDate.value })
const trendLoaded = ref(false)
const modelRange = ref({ startDate: startDate.value, endDate: endDate.value })
const modelsLoaded = ref(false)
const accountRange = ref({ startDate: startDate.value, endDate: endDate.value })
const accountLoaded = ref(false)
const accountUsageSummary = ref<UserAccountUsageSummary | null>(null)
let statsGeneration = 0
let mounted = true
const inFlight = new Map<string, Promise<unknown>>()
const snapshotKey = (kind: string, start: string, end: string, timezone: string | undefined) =>
  `${kind}:${start}:${end}:${timezone ?? ''}`
const dedupe = <T>(key: string, run: () => Promise<T>): Promise<T> => {
  const existing = inFlight.get(key) as Promise<T> | undefined
  if (existing) return existing
  const request = run().finally(() => { if (inFlight.get(key) === request) inFlight.delete(key) })
  inFlight.set(key, request)
  return request
}
const apiKeyOnboardingDismissed = ref(false)
const quickSetupOpen = ref(false)
const welfareTrial = ref<WelfareNewUserTrial | null>(null)

// Separate generations prevent old responses (including errors/finalizers) replacing a new range.
let chartGeneration = 0
let modelGeneration = 0
let accountGeneration = 0
onBeforeUnmount(() => {
  mounted = false
  statsGeneration++
  chartGeneration++
  modelGeneration++
  accountGeneration++
})

const loadStats = async () => {
  if (loading.value) return
  const generation = ++statsGeneration
  loading.value = true
  statsError.value = false
  void authStore.refreshUser().catch(error => console.error('Failed to refresh dashboard user:', error))
  try {
    const next = await dedupe('stats', () => usageAPI.getDashboardStats())
    if (generation !== statsGeneration || !mounted) return
    stats.value = next as UserStatsType
    if (!apiKeyOnboardingDismissed.value) apiKeyOnboardingDismissed.value = readApiKeyOnboardingSkip()
  } catch (error) {
    if (generation === statsGeneration && mounted) statsError.value = true
    console.error('Failed to load dashboard stats:', error)
  } finally {
    if (generation === statsGeneration && mounted) loading.value = false
  }
}

const loadCharts = async () => {
  const generation = ++chartGeneration
  loadingCharts.value = true
  chartsError.value = false
  const start = startDate.value
  const end = endDate.value
  const interval = granularity.value
  try {
    const timezone = userTimezone()
    const trend = await dedupe(snapshotKey(`trend:${interval}`, start, end, timezone), () => usageAPI.getDashboardTrend({
      include_model_spend: 1,
      start_date: start,
      end_date: end,
      granularity: interval as 'day' | 'hour',
      timezone
    })) as { trend?: TrendDataPoint[] }
    if (generation === chartGeneration && mounted) {
      trendData.value = trend.trend || []
      trendRange.value = { startDate: start, endDate: end }
      trendLoaded.value = true
    }
  } catch (error) {
    if (generation === chartGeneration && mounted) chartsError.value = true
    console.error('Failed to load charts:', error)
  } finally {
    if (generation === chartGeneration && mounted) loadingCharts.value = false
  }
}

const loadModels = async () => {
  const generation = ++modelGeneration
  loadingModels.value = true
  modelsError.value = false
  const start = startDate.value
  const end = endDate.value
  try {
    const timezone = userTimezone()
    const response = await dedupe(snapshotKey('models', start, end, timezone), () => usageAPI.getDashboardModels({
      start_date: start,
      end_date: end,
      timezone
    })) as { models?: ModelStat[] }
    if (generation === modelGeneration && mounted) {
      modelData.value = response.models || []
      modelRange.value = { startDate: start, endDate: end }
      modelsLoaded.value = true
    }
  } catch (error) {
    if (generation === modelGeneration && mounted) modelsError.value = true
    console.error('Failed to load dashboard models:', error)
  } finally {
    if (generation === modelGeneration && mounted) loadingModels.value = false
  }
}

const loadAccountUsage = async () => {
  const generation = ++accountGeneration
  accountUsageError.value = false
  if (!accountShareEnabled.value) {
    for (const key of inFlight.keys()) if (key.startsWith('account:')) inFlight.delete(key)
    accountUsageSummary.value = null
    accountLoaded.value = false
    loadingAccountUsage.value = false
    return
  }
  loadingAccountUsage.value = true
  const start = startDate.value
  const end = endDate.value
  try {
    const timezone = userTimezone()
    const summary = await dedupe(snapshotKey('account', start, end, timezone), () => userAPI.getAccountUsageSummary({
      start_date: start,
      end_date: end,
      timezone
    })) as UserAccountUsageSummary | null
    if (generation === accountGeneration && mounted && accountShareEnabled.value) {
      accountUsageSummary.value = summary
      accountRange.value = { startDate: start, endDate: end }
      accountLoaded.value = true
    }
  } catch (error) {
    if (generation === accountGeneration && mounted && accountShareEnabled.value) {
      console.error('Failed to load account usage summary:', error)
      accountUsageError.value = true
    }
  } finally {
    if (generation === accountGeneration && mounted) loadingAccountUsage.value = false
  }
}

watch(accountShareEnabled, loadAccountUsage, { flush: 'sync' })

const loadWelfareTrial = async () => {
  if (user.value?.role === 'admin') {
    welfareTrial.value = null
    return
  }
  try {
    const overview = await welfareAPI.getWelfareOverview()
    welfareTrial.value =
      overview.enabled && overview.new_user_trial?.enabled ? overview.new_user_trial : null
  } catch (error) {
    console.error('Failed to load welfare trial:', error)
    welfareTrial.value = null
  }
}

const loadRangeData = () => {
  loadCharts()
  loadModels()
  if (accountShareEnabled.value) loadAccountUsage()
}

const refreshAll = () => {
  loadStats()
  loadWelfareTrial()
  loadRangeData()
}

const apiKeyOnboardingStorageKey = computed(() => {
  return user.value?.id ? `sub2api:user-api-key-onboarding:skip:${user.value.id}` : ''
})

const showApiKeyOnboarding = computed(() => {
  return Boolean(
    user.value?.role !== 'admin' &&
      (quickSetupOpen.value ||
        (user.value?.id && !props.openChannelStatus && stats.value?.total_requests === 0 && !apiKeyOnboardingDismissed.value))
  )
})

const hasApiKeyForOnboarding = computed(() => Number(stats.value?.total_api_keys || 0) > 0)

const onboardingAmountFormatter = new Intl.NumberFormat(undefined, {
  minimumFractionDigits: 0,
  maximumFractionDigits: 8
})

const formatOnboardingAmount = (value: number | null | undefined) => {
  return onboardingAmountFormatter.format(Number(value) || 0)
}

const hasTrialBenefit = computed(() => {
  const trial = welfareTrial.value
  return Boolean(trial?.enabled && trial.can_use && Number(trial.quota_amount) > 0)
})

const hasRewardBenefit = computed(() => {
  const trial = welfareTrial.value
  return Boolean(
    trial?.enabled && !trial.success_reward_claimed && Number(trial.success_reward_amount) > 0
  )
})

const hasOnboardingBenefit = computed(() => hasRewardBenefit.value || hasTrialBenefit.value)
const onboardingBenefitKind = computed<'reward' | 'trial'>(() =>
  hasRewardBenefit.value ? 'reward' : 'trial'
)

const onboardingBenefitLabel = computed(() => {
  const trial = welfareTrial.value
  if (hasRewardBenefit.value) {
    return t('dashboard.onboarding.rewardAmount', {
      amount: formatOnboardingAmount(trial?.success_reward_amount)
    })
  }
  return hasTrialBenefit.value
    ? t('dashboard.onboarding.trialQuotaAmount', {
        amount: formatOnboardingAmount(trial?.quota_amount)
      })
    : ''
})

const onboardingBenefitRewardLabel = computed(() => {
  if (hasRewardBenefit.value) {
    return onboardingBenefitLabel.value
  }
  const trial = welfareTrial.value
  return hasTrialBenefit.value && Number(trial?.success_reward_amount) > 0
    ? formatOnboardingAmount(trial?.success_reward_amount)
    : ''
})

const readApiKeyOnboardingSkip = () => {
  const key = apiKeyOnboardingStorageKey.value
  if (!key) return false
  try {
    const raw = window.localStorage.getItem(key)
    const skippedAt = raw ? Number(raw) : 0
    return Number.isFinite(skippedAt) && Date.now() - skippedAt < API_KEY_ONBOARDING_SKIP_MS
  } catch {
    return false
  }
}

const skipApiKeyOnboarding = () => {
  quickSetupOpen.value = false
  apiKeyOnboardingDismissed.value = true
  const key = apiKeyOnboardingStorageKey.value
  try {
    if (key) {
      window.localStorage.setItem(key, String(Date.now()))
    }
  } catch {
    // Ignore storage failures; the dialog is still dismissed for this page session.
  }
}

const closeApiKeyOnboardingForNavigation = () => {
  quickSetupOpen.value = false
  apiKeyOnboardingDismissed.value = true
}

const startApiKeyOnboardingCreate = async () => {
  closeApiKeyOnboardingForNavigation()
  await router.push(
    hasApiKeyForOnboarding.value ? { path: '/keys' } : { path: '/keys', query: { create: '1' } }
  )
}

const openApiKeyTutorial = async () => {
  closeApiKeyOnboardingForNavigation()
  await router.push('/tutorial/getting-started')
}

watch(apiKeyOnboardingStorageKey, () => {
  apiKeyOnboardingDismissed.value = readApiKeyOnboardingSkip()
}, { immediate: true, flush: 'sync' })

onMounted(refreshAll)
</script>
