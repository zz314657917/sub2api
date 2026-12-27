<template>
  <section class="dashboard-panel">
    <div class="dashboard-panel-header">
      <div>
        <h2 class="dashboard-panel-title">{{ chartTitle }}</h2>
        <p v-if="hasSnapshot || (!loading && !error)" class="dashboard-panel-subtitle">
          {{ t('dashboard.console.intervalActual') }} <strong>{{ formatCost(totals.actual) }}</strong>
          · {{ t('dashboard.standard') }} {{ formatCost(totals.standard) }}
        </p>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <div class="dashboard-range-tabs" role="group" :aria-label="t('dashboard.console.usageAnalysis')">
          <button
            v-for="mode in modes"
            :key="mode"
            type="button"
            class="dashboard-range-tab"
            :class="{ 'dashboard-range-tab--active': metric === mode }"
            :aria-pressed="metric === mode"
            @click="metric = mode"
          >
            {{ t(mode === 'spend' ? 'dashboard.console.spend' : 'dashboard.tokens') }}
          </button>
        </div>
        <div class="dashboard-range-tabs" role="group" :aria-label="t('dashboard.timeRange')">
          <button
            v-for="days in presets"
            :key="days"
            type="button"
            class="dashboard-range-tab"
            :aria-pressed="activeDays === days"
            :class="{ 'dashboard-range-tab--active': activeDays === days }"
            @click="applyRange(days)"
          >
            {{ t(`dashboard.overview.last${days}Days`) }}
          </button>
        </div>
      </div>
    </div>
    <div v-if="!hasSnapshot && loading" class="trend-state" role="status">
      <LoadingSpinner size="md" />
    </div>
    <div v-else-if="!hasSnapshot && error" class="trend-state" role="alert">
      <p>{{ t('dashboard.console.loadError') }}</p>
      <button type="button" class="btn btn-secondary" @click="emit('retry')">
        {{ t('dashboard.console.retry') }}
      </button>
    </div>
    <p v-if="hasSnapshot && (loading || error)" class="dashboard-panel-subtitle" role="status">
      {{ t(error ? 'dashboard.console.refreshFailed' : 'dashboard.console.refreshing') }}
      <span>{{ shownStart }} — {{ shownEnd }}</span>
      <button v-if="error" type="button" class="dashboard-inline-link" @click="emit('retry')">{{ t('dashboard.console.retry') }}</button>
    </p>
    <template v-if="hasSnapshot || (!loading && !error)">
      <div class="dashboard-cost-layout">
        <div class="flex min-w-0 flex-col">
          <div v-if="!hasRequests" class="trend-state" role="status">
            <p>{{ t(firstUse ? 'dashboard.console.firstUseTitle' : 'dashboard.console.rangeEmptyTitle') }}</p>
            <p class="dashboard-panel-subtitle">
              {{ t(firstUse ? 'dashboard.console.firstUseDescription' : 'dashboard.console.rangeEmptyDescription') }}
            </p>
            <router-link v-if="firstUse" to="/tutorial/getting-started" class="dashboard-inline-link">
              {{ t('dashboard.console.readGuide') }}
            </router-link>
            <button v-else-if="activeDays !== 30" type="button" class="dashboard-inline-link" @click="applyRange(30)">
              {{ t('dashboard.console.showLast30Days') }}
            </button>
          </div>
          <template v-else>
            <div class="trend-plot">
              <Bar :data="chartData" :options="barOptions" dataset-id-key="id" role="img" :aria-label="chartTitle" />
            </div>
            <p v-if="totals.actual === 0" class="dashboard-panel-subtitle">{{ t('dashboard.console.zeroCost') }}</p>
          </template>
        </div>
        <div class="dashboard-range-summary">
          <div>
            <span>{{ t('dashboard.console.cacheRate') }}</span>
            <strong :title="t('dashboard.console.cacheRateFormula')">{{ cacheRate }}</strong>
            <small>{{ t('dashboard.console.rangeCacheRate') }}</small>
          </div>
          <div>
            <span>{{ t('dashboard.tokens') }}</span>
            <strong>{{ compact(totals.tokens) }}</strong>
            <small>{{ t('dashboard.console.reportedTokens') }}</small>
          </div>
          <router-link :to="detailsRoute" class="dashboard-inline-link">
            {{ t('dashboard.viewUsage') }} <Icon name="arrowRight" size="xs" />
          </router-link>
        </div>
      </div>
    </template>
    <slot name="model-details" />
    <div v-if="hasSnapshot || (!loading && !error)" class="dashboard-token-analysis">
      <div class="dashboard-panel-header">
        <h3 class="dashboard-panel-title">{{ t('dashboard.console.tokenAnalysis') }}</h3>
        <span class="dashboard-panel-subtitle">{{ t('dashboard.console.tokenDescription') }}</span>
      </div>
      <div class="dashboard-token-grid">
        <div v-for="item in tokenBreakdown" :key="item.key" :data-category="item.key">
          <span class="dashboard-token-dot" :style="{ background: item.color }" />
          <span>{{ item.label }}</span>
          <strong v-if="item.tokens !== null">{{ compact(item.tokens) }} Token</strong>
          <div class="dashboard-token-spend">
            <template v-if="item.spend !== null">
              <strong>{{ formatCost(item.spend) }}</strong><span>{{ formatShare(item.share) }}</span>
            </template>
            <span v-else>{{ t('dashboard.console.spendUnavailable') }}</span>
          </div>
          <div class="dashboard-token-track"><i :style="{ width: `${item.share}%`, background: item.color }" /></div>
        </div>
      </div>
      <p class="dashboard-panel-subtitle dashboard-spend-explanation">{{ t('dashboard.console.spendAllocation') }}</p>
    </div>
    <slot />
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { BarElement, CategoryScale, Chart as ChartJS, Legend, LinearScale, Tooltip, type TooltipItem } from 'chart.js'
import { Bar } from 'vue-chartjs'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import Icon from '@/components/icons/Icon.vue'
import { formatCreditAmount } from '@/utils/credits'
import { calendarDayCount, calendarRange } from './dashboardRange'
import type { TrendDataPoint } from '@/types'

ChartJS.register(CategoryScale, LinearScale, BarElement, Legend, Tooltip)
const props = defineProps<{
  loading: boolean
  error?: boolean
  firstUse?: boolean
  startDate: string
  endDate: string
  granularity: string
  trend: TrendDataPoint[]
  displayStartDate?: string
  displayEndDate?: string
  snapshotLoaded?: boolean
}>()
const emit = defineEmits<{
  'update:startDate': [value: string]
  'update:endDate': [value: string]
  'update:granularity': [value: string]
  dateRangeChange: [range: { startDate: string; endDate: string; preset: '7d' | '30d' | '90d' }]
  retry: []
}>()
const { t } = useI18n()
const modes = ['spend', 'tokens'] as const
const metric = ref<(typeof modes)[number]>('spend')
const chartTitle = computed(() => t(metric.value === 'spend' ? 'dashboard.overview.dailyCostTrend' : 'dashboard.console.tokenTimeTrend'))
const presets = [7, 30, 90] as const
const activeDays = computed(() => calendarDayCount(props.startDate, props.endDate))
const shownStart = computed(() => props.displayStartDate || props.startDate)
const shownEnd = computed(() => props.displayEndDate || props.endDate)
const hasSnapshot = computed(() => props.snapshotLoaded ?? (props.trend.length > 0))
const detailsRoute = computed(() => ({
  path: '/usage', query: { start_date: shownStart.value, end_date: shownEnd.value }
}))
function applyRange(days: (typeof presets)[number]) {
  const range = calendarRange(days)
  emit('update:startDate', range.startDate)
  emit('update:endDate', range.endDate)
  emit('update:granularity', 'day')
  emit('dateRangeChange', { ...range, preset: `${days}d` })
}
const totals = computed(() => props.trend.reduce((a, d) => ({
  actual: a.actual + Number(d.actual_cost ?? 0),
  standard: a.standard + Number(d.cost ?? 0),
  requests: a.requests + Number(d.requests ?? 0),
  tokens: a.tokens + Number(d.total_tokens ?? 0),
  input: a.input + Number(d.input_tokens ?? 0),
  cacheRead: a.cacheRead + Number(d.cache_read_tokens ?? 0)
}), { actual: 0, standard: 0, requests: 0, tokens: 0, input: 0, cacheRead: 0 }))
const hasRequests = computed(() => totals.value.requests > 0)
const cacheRate = computed(() => {
  const denominator = totals.value.input + totals.value.cacheRead
  return denominator > 0
    ? new Intl.NumberFormat(undefined, { style: 'percent', minimumFractionDigits: 1, maximumFractionDigits: 1 }).format(totals.value.cacheRead / denominator)
    : '—'
})
const compact = (v: number) => new Intl.NumberFormat(undefined, { notation: 'compact', maximumFractionDigits: 1 }).format(v)
const formatCost = (v: number) => formatCreditAmount(v, { minimumFractionDigits: 2, maximumFractionDigits: 4 })
const dark = ref(document.documentElement.classList.contains('dark'))
const observer = new MutationObserver(() => { dark.value = document.documentElement.classList.contains('dark') })
onMounted(() => observer.observe(document.documentElement, { attributes: true, attributeFilter: ['class'] }))
onBeforeUnmount(() => observer.disconnect())

const tokenSeries = [
  ['input_tokens', 'dashboard.input', '#a9583e', '#e3a58c'],
  ['output_tokens', 'dashboard.output', '#648374', '#a4beae'],
  ['cache_read_tokens', 'dashboard.cacheReadTokens', '#8b7ca0', '#b4a5c8'],
  ['cache_creation_tokens', 'dashboard.console.cacheWrite', '#a58449', '#d6b680']
] as const
const costKeys = ['input', 'output', 'cache_read', 'cache_creation', 'other'] as const
const spendBreakdown = computed(() => {
  const sums = { input: 0, output: 0, cache_read: 0, cache_creation: 0, other: 0 }
  for (const point of props.trend) {
    const costs = point.actual_cost_breakdown
    if (!costs || !Number.isFinite(point.actual_cost) || point.actual_cost < 0) return null
    let sum = 0
    for (const key of costKeys) {
      const cost = costs[key]
      if (!Number.isFinite(cost) || cost < 0) return null
      sum += cost
      sums[key] += cost
    }
    if (Math.abs(sum - point.actual_cost) > Math.max(1e-8, point.actual_cost * 1e-9)) return null
  }
  const total = totals.value.actual
  const allocated = costKeys.reduce((sum, key) => sum + sums[key], 0)
  return Number.isFinite(allocated) && Number.isFinite(total) && Math.abs(allocated - total) <= Math.max(1e-8, total * 1e-9) ? sums : null
})
const tokenBreakdown = computed(() => {
  const rows = tokenSeries.map(([field, label, color]) => {
    const key = field.slice(0, -'_tokens'.length) as Exclude<typeof costKeys[number], 'other'>
    return { key, label: t(label), color, tokens: props.trend.reduce((sum, point) => sum + point[field], 0), spend: spendBreakdown.value?.[key] ?? null }
  })
  const other = spendBreakdown.value?.other ?? 0
  const categories = other > 0 ? [...rows, { key: 'other', label: t('dashboard.console.otherSpend'), color: '#7c858e', tokens: null, spend: other }] : rows
  return categories.map(row => ({ ...row, share: totals.value.actual > 0 && row.spend !== null ? Math.min(100, row.spend / totals.value.actual * 100) : 0 }))
})
const formatShare = (share: number) => share > 0 && share < 0.1 ? '<0.1%' : `${new Intl.NumberFormat(undefined, { maximumFractionDigits: 1 }).format(share)}%`
const dailyModelSpend = computed(() => props.trend.map(day => {
  if (!Array.isArray(day.model_spend) || !Number.isFinite(day.actual_cost) || day.actual_cost < 0) return null
  const amounts = new Map<string, number>()
  let sum = 0
  for (const entry of day.model_spend) {
    if (!entry || typeof entry.model !== 'string' || !entry.model.trim() || amounts.has(entry.model)
      || !Number.isFinite(entry.actual_cost) || entry.actual_cost < 0) return null
    amounts.set(entry.model, entry.actual_cost)
    sum += entry.actual_cost
  }
  return Math.abs(sum - day.actual_cost) <= Math.max(1e-8, day.actual_cost * 1e-9) ? amounts : null
}))

const modelPalette = [
  ['#b48e7d', '#cea490'], ['#cf9179', '#ebb49c'],
  ['#b8aa99', '#c5b8aa'], ['#dbac87', '#edc9a8'],
  ['#dfc6a0', '#ebd5b6'], ['#a49a90', '#b9ada2'],
  ['#c4a285', '#dbb798'], ['#dfb0a2', '#eac4b8']
] as const

function modelColor(model: string): string {
  // Keep each model's color stable across date filters and dataset ordering.
  let hash = 0
  for (let i = 0; i < model.length; i++) hash = (Math.imul(hash, 31) + model.charCodeAt(i)) >>> 0
  return modelPalette[hash % modelPalette.length]![dark.value ? 1 : 0]
}

const spendDatasets = computed(() => {
  const days = dailyModelSpend.value
  const models = [...new Set(days.flatMap(day => day ? [...day.keys()] : []))].sort()
  const series = models.map(model => ({
    id: `model:${model}`, label: model,
    data: days.map(day => day?.get(model) ?? null),
    backgroundColor: modelColor(model),
    maxBarThickness: 28
  }))
  if (days.some(day => !day?.size)) {
    series.push({
      id: 'actual', label: t('dashboard.actual'),
      data: days.map((day, index) => day?.size ? null : props.trend[index].actual_cost),
      backgroundColor: dark.value ? '#d79a7e' : '#bd775e',
      maxBarThickness: 28
    })
  }
  return series
})

const chartData = computed(() => ({
  labels: props.trend.map(d => d.date),
  datasets: metric.value === 'spend' ? spendDatasets.value : tokenSeries.map(([field, label, lightColor, darkColor]) => ({
    id: field, label: t(label), data: props.trend.map(d => d[field]),
    backgroundColor: dark.value ? darkColor : lightColor, maxBarThickness: 28
  }))
}))
const barOptions = computed(() => {
  const tokens = metric.value === 'tokens'
  const color = dark.value ? '#b9b3a8' : '#6c6a64'
  return {
    responsive: true, maintainAspectRatio: false,
    animation: { duration: window.matchMedia?.('(prefers-reduced-motion: reduce)').matches ? 0 : 250 },
    interaction: { mode: 'index' as const, intersect: false },
    plugins: {
      legend: { display: tokens, position: 'bottom' as const, labels: { color, boxWidth: 8, font: { size: 11 } } },
      tooltip: {
        backgroundColor: dark.value ? 'rgba(12, 12, 12, 0.98)' : 'rgba(27, 25, 22, 0.98)',
        borderColor: dark.value ? 'rgba(214, 183, 157, 0.2)' : 'rgba(214, 183, 157, 0.28)',
        borderWidth: 1,
        cornerRadius: 8,
        padding: { top: 12, right: 13, bottom: 12, left: 13 },
        titleColor: '#a89f91',
        titleFont: { size: 11, weight: 'bold' as const },
        titleMarginBottom: 8,
        bodyColor: '#fffdf8',
        bodyFont: { size: 12, weight: 'bold' as const },
        bodySpacing: 4,
        boxWidth: 10,
        boxHeight: 10,
        boxPadding: 5,
        footerColor: '#d6b79d',
        footerFont: { size: 12, weight: 'bold' as const },
        footerMarginTop: 8,
        filter: (item: TooltipItem<'bar'>) => item.raw != null,
        callbacks: {
          label: (ctx: TooltipItem<'bar'>) => tokens
            ? `${ctx.dataset.label}: ${Number(ctx.raw).toLocaleString()}`
            : dailyModelSpend.value[ctx.dataIndex]?.size
              ? `${ctx.dataset.label}: ${formatCost(Number(ctx.raw))}`
              : dailyModelSpend.value[ctx.dataIndex] === null ? t('dashboard.console.modelSpendUnavailable') : '',
          footer: (items: TooltipItem<'bar'>[]) => !tokens && items.length
            ? t('dashboard.console.dailySpendTotal', { amount: formatCost(props.trend[items[0].dataIndex].actual_cost) })
            : ''
        }
      }
    },
    scales: {
      x: { stacked: true, grid: { display: false }, border: { display: false }, ticks: { color, maxTicksLimit: 7, maxRotation: 0 } },
      y: { stacked: true, beginAtZero: true, grid: { color: dark.value ? '#36322d' : '#ece6dd' }, border: { display: false },
        ticks: { color, maxTicksLimit: 4, callback: (v: string | number) => tokens ? compact(Number(v)) : formatCost(Number(v)) } }
    }
  }
})
</script>

<style scoped>
.trend-state { display: grid; justify-items: center; align-content: center; gap: .4rem; padding: 1rem; text-align: center; }
.dashboard-cost-layout .trend-state { flex: 1; }
.trend-plot { position: relative; min-width: 0; min-height: 10.5rem; flex: 1; }
.trend-plot :deep(canvas) { position: absolute; inset: 0; }
</style>
