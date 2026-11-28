<template>
  <section class="activity">
    <header class="mb-3 flex items-baseline justify-between gap-2"><h3 class="text-sm font-semibold">{{ t('dashboard.console.activity') }}</h3><small>{{ t('dashboard.console.activityWindow') }}</small></header>
    <LoadingSpinner v-if="loading" size="sm" />
    <div v-else-if="error" role="alert" class="text-xs">{{ t('dashboard.console.loadError') }} <button class="dashboard-inline-link" @click="load">{{ t('dashboard.console.retry') }}</button></div>
    <template v-else>
      <div ref="scroll" class="calendar-scroll">
        <div class="calendar" :style="{ '--weeks': weeks }">
          <small v-for="w in weekdays" :key="w.row" class="weekday" :style="{ gridArea: `${w.row} / 1` }">{{ w.label }}</small>
          <small v-for="month in months" :key="month.col" :style="{ gridArea: `1 / ${month.col + 1}` }">{{ month.label }}</small>
          <button v-for="(d, index) in days" :key="d.date" type="button" :title="description(d)" :aria-label="description(d)" :tabindex="selected === index ? 0 : -1" :style="{ gridArea: `${(offset + index) % 7 + 2} / ${2 + Math.floor((offset + index) / 7)}` }" :data-level="level(d.tokens)" @click="selected = index" @focus="selected = index" @keydown="navigate($event, index)" />
        </div>
      </div>
      <footer><span>{{ description(days[selected]) }}</span><span class="legend">{{ t('dashboard.console.less') }} <i v-for="n in 5" :key="n" :data-level="n-1" /> {{ t('dashboard.console.more') }}</span></footer>
    </template>
  </section>
</template>
<script setup lang="ts">
import { computed, nextTick, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { usageAPI } from '@/api/usage'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import { calendarRange } from './dashboardRange'
const { t, locale } = useI18n()
const range = calendarRange(365)
const start = Date.parse(`${range.startDate}T00:00:00Z`)
const offset = (new Date(start).getUTCDay() + 6) % 7
const weeks = Math.ceil((offset + 365) / 7)
const samples = ref(new Map<string, number>())
const loading = ref(true), error = ref(false), selected = ref(364), scroll = ref<HTMLElement>()
const days = computed(() => Array.from({ length: 365 }, (_, i) => {
  const date = new Date(start + i * 86400000).toISOString().slice(0, 10)
  return { date, tokens: samples.value.get(date) ?? 0 }
}))
const months = computed(() => {
  const formatter = new Intl.DateTimeFormat(locale.value, { month: 'short', timeZone: 'UTC' })
  return days.value.flatMap((d, i) => {
    const col = Math.floor((offset + i) / 7) + 1
    return d.date.endsWith('-01') && col < weeks - 1 ? [{ col, label: formatter.format(new Date(`${d.date}T00:00:00Z`)) }] : []
  })
})
const weekdays = computed(() => {
  const fmt = new Intl.DateTimeFormat(locale.value, { weekday: 'short', timeZone: 'UTC' })
  return [0, 2, 4].map(i => ({ row: i + 2, label: fmt.format(Date.UTC(2024, 0, 1 + i)) }))
})
const thresholds = computed(() => {
  const active = days.value.map(d => d.tokens).filter(n => n > 0).sort((a, b) => a - b)
  return [0.25, 0.5, 0.75].map(q => active[Math.ceil(active.length * q) - 1])
})
const level = (n: number) => n > 0 ? 1 + thresholds.value.filter(q => n > q).length : 0
const description = (d: { date: string; tokens: number }) => `${d.date} · ${d.tokens.toLocaleString(locale.value)} Token`
function navigate(e: KeyboardEvent, i: number) {
  const step: Record<string, number> = { ArrowLeft: -7, ArrowRight: 7, ArrowUp: -1, ArrowDown: 1 }
  if (!(e.key in step)) return
  e.preventDefault()
  scroll.value?.querySelectorAll('button')[Math.max(0, Math.min(i + step[e.key], 364))]?.focus()
}
async function load() {
  loading.value = true
  error.value = false
  try {
    const { trend } = await usageAPI.getDashboardTrend({ start_date: range.startDate, end_date: range.endDate, timezone: Intl.DateTimeFormat().resolvedOptions().timeZone, granularity: 'day' })
    samples.value = new Map((trend ?? []).map(d => [d.date, d.total_tokens]))
  } catch { error.value = true }
  finally { loading.value = false }
  await nextTick()
  if (scroll.value) scroll.value.scrollLeft = scroll.value.scrollWidth
}
onMounted(load)
</script>
<style scoped>
.activity small, footer { font-size: .72rem; color: var(--console-muted-strong); }
.calendar-scroll { container-type: inline-size; overflow-x: auto; scrollbar-width: thin; }
.calendar { --cell: clamp(14px, calc((100cqw - 54px) / var(--weeks)), 24px); width: max-content; margin-inline: auto; display: grid; align-items: center; padding: 3px 12px 5px 2px; grid-template-columns: 40px repeat(var(--weeks), var(--cell)); grid-template-rows: 28px repeat(7, var(--cell)); }
.calendar small { white-space: nowrap; color: var(--console-muted); font-size: 12px; }
.weekday { justify-self: start; }
[data-level] { --ink: color-mix(in srgb, var(--console-border) 65%, var(--console-surface)); }
[data-level="1"] { --ink: color-mix(in srgb, var(--console-accent) 25%, var(--console-surface)); }
[data-level="2"] { --ink: color-mix(in srgb, var(--console-accent) 45%, var(--console-surface)); }
[data-level="3"] { --ink: color-mix(in srgb, var(--console-accent) 70%, var(--console-surface)); }
[data-level="4"] { --ink: var(--console-accent); }
.calendar button { display: grid; place-items: center; width: var(--cell); height: var(--cell); background: transparent; }
.calendar button::after { content: ''; width: calc(var(--cell) - 4px); transform: scale(0.8); aspect-ratio: 1.12; border-radius: 2.5px; background: var(--ink); box-shadow: 0 0 1px color-mix(in srgb, var(--ink) 55%, transparent); }
button[data-level]:hover::after, button[data-level]:focus-visible::after { outline: 1px solid currentColor; outline-offset: 1px; }
footer, .legend { display: flex; align-items: center; gap: .35rem; }
footer { margin-top: .6rem; justify-content: space-between; flex-wrap: wrap; }
.legend i { width: 8px; height: 8px; border-radius: 50%; background: var(--ink); }
</style>
