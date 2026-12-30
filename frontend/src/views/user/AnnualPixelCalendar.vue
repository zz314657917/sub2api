<template>
  <div class="pixel-calendar" :class="{ 'play-calendar': active }">
    <p class="calendar-intro" id="annual-calendar-help">{{ t(`${copy}.intro`) }}</p>
    <div class="year-grid" :aria-label="t(`${copy}.year`, { year })" role="group">
      <button
        v-for="month in calendar.months" :key="month.number" class="month-button" type="button"
        :style="{ '--moon-delay': `${40 + (month.number - 1) * 80}ms` }"
        :aria-label="t(`${copy}.openMonth`, { month: monthName(month.number) })"
        aria-haspopup="dialog" aria-controls="annual-month-dialog" aria-describedby="annual-calendar-help"
        @click="openMonth(month, $event)"
      >
        <span class="month-name" aria-hidden="true">{{ monthName(month.number, true) }}</span>
        <span class="month-overview" aria-hidden="true">
          <span v-for="n in month.offset" :key="`pad-${n}`"></span>
          <span v-for="day in month.days" :key="day.date" class="day-pixel" :data-state="day.state" :data-level="day.intensity"></span>
        </span>
      </button>
    </div>
    <ul class="calendar-legend" role="list">
      <li :aria-label="t(`${copy}.intensity`)">
        <span aria-hidden="true">{{ t(`${copy}.less`) }}</span>
        <span class="legend-swatches" aria-hidden="true"><i v-for="level in 4" :key="level" class="day-pixel" data-state="active" :data-level="level"></i></span>
        <span aria-hidden="true">{{ t(`${copy}.more`) }}</span>
      </li>
      <li v-for="state in legendStates" :key="state"><i class="day-pixel" :data-state="state" aria-hidden="true"></i>{{ t(`${copy}.${state}`) }}</li>
    </ul>
    <div class="calendar-summary">
      <dl>
        <div>
          <dt>{{ t('usage.annualReport.activeDays') }}</dt>
          <dd>{{ calendar.recordedDays ? number(calendar.activeDays) : t('usage.annualReport.unavailable') }}</dd>
        </div>
        <div>
          <dt>{{ t(`${copy}.streak`) }}</dt>
          <dd>{{ calendar.recordedDays ? t(`${copy}.streakDays`, { count: number(calendar.longestStreak) }) : t('usage.annualReport.unavailable') }}</dd>
        </div>
        <div>
          <dt>{{ t(`${copy}.busiest`) }}</dt>
          <dd v-if="calendar.busiestMonth">
            {{ monthName(calendar.busiestMonth.number) }}
            <small>{{ t('usage.annualReport.modelRequests', { count: number(calendar.busiestMonth.requests) }) }}</small>
          </dd>
          <dd v-else>{{ t('usage.annualReport.unavailable') }}</dd>
        </div>
      </dl>
      <p>{{ t(`${copy}.basis`) }}</p>
      <p v-if="!calendar.recordedDays" class="calendar-empty">{{ t(`${copy}.noDays`) }}</p>
    </div>

    <dialog id="annual-month-dialog" ref="dialog" class="month-dialog" aria-labelledby="annual-month-title" @close="resetDialog" @cancel.prevent="closeMonth">
      <div v-if="chosenMonth && selectedDay" class="month-panel" @keydown.stop>
        <header>
          <h3 id="annual-month-title">{{ monthName(chosenMonth.number) }} · {{ year }}</h3>
          <button class="dialog-close" type="button" @click="closeMonth">{{ t(`${copy}.close`) }}</button>
        </header>
        <div class="weekday-grid" aria-hidden="true">
          <span v-for="(weekday, i) in weekdays" :key="i">{{ weekday }}</span>
        </div>
        <div class="weekday-grid" role="group" :aria-label="t(`${copy}.daysOfMonth`)">
          <span v-for="n in chosenMonth.offset" :key="`pad-${n}`" aria-hidden="true"></span>
          <button
            v-for="day in chosenMonth.days" :key="day.date" class="day-button" type="button"
            :data-date="day.date" :data-state="day.state" :data-level="day.intensity"
            :tabindex="selectedDay.date === day.date ? 0 : -1" :aria-pressed="selectedDay.date === day.date"
            :aria-label="`${dayName(day.date)} · ${t(`${copy}.${day.state}`)}`"
            @click="selectedDay = day" @keydown="onDayKey($event, day)"
          >{{ day.number }}</button>
        </div>
        <div class="day-detail" aria-live="polite" aria-atomic="true">
          <p>{{ dayName(selectedDay.date) }} · {{ t(`${copy}.${selectedDay.state}`) }}</p>
          <dl v-if="selectedDay.usage">
            <div><dt>{{ t('usage.annualReport.requests') }}</dt><dd>{{ number(selectedDay.usage.requests) }}</dd></div>
            <div><dt>{{ t('usage.annualReport.tokens') }}</dt><dd>{{ number(selectedDay.usage.tokens) }}</dd></div>
          </dl>
          <p v-else>{{ t(`${copy}.${selectedDay.state}Detail`) }}</p>
        </div>
      </div>
    </dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import type { AnnualReportDailyUsage } from '@/api/usage'
import { buildAnnualPixelCalendar, type AnnualCalendarDay, type AnnualCalendarMonth } from './annualPixelCalendar'

const props = defineProps<{ year: number; timezone: string; generatedAt: string; usage: AnnualReportDailyUsage[]; active: boolean }>()
const { t, locale } = useI18n()
const copy = 'usage.annualReport.calendar'
const legendStates = ['zero', 'unknown', 'future'] as const
const calendar = computed(() => buildAnnualPixelCalendar({ year: props.year, timezone: props.timezone, generated_at: props.generatedAt, daily_usage: props.usage }))
const weekdays = computed(() => {
  const format = new Intl.DateTimeFormat(locale.value, { weekday: 'short', timeZone: 'UTC' })
  return Array.from({ length: 7 }, (_, i) => format.format(new Date(Date.UTC(2024, 0, i + 1))))
})
const dialog = ref<HTMLDialogElement>()
const chosenMonth = shallowRef<AnnualCalendarMonth>()
const selectedDay = shallowRef<AnnualCalendarDay>()
let opener: HTMLButtonElement | null = null

function number(value: number) { return value.toLocaleString(locale.value) }
function monthName(month: number, compact = false) {
  if (compact && locale.value.startsWith('zh')) return `${String(month).padStart(2, '0')} 月`
  return new Intl.DateTimeFormat(locale.value, { month: compact ? 'short' : 'long', timeZone: 'UTC' }).format(new Date(Date.UTC(props.year, month - 1, 1)))
}
function dayName(date: string) {
  return new Intl.DateTimeFormat(locale.value, { dateStyle: 'full', timeZone: 'UTC' }).format(new Date(`${date}T00:00:00Z`))
}
function focusDay() {
  const panel = dialog.value
  const button = panel?.querySelector<HTMLElement>('[data-date][tabindex="0"]')
  if (!panel || !button) return
  button.focus({ preventScroll: true })
  const view = panel.getBoundingClientRect()
  const day = button.getBoundingClientRect()
  if (day.top < view.top + 4) panel.scrollTop += day.top - view.top - 4
  else if (day.bottom > view.bottom - 4) panel.scrollTop += day.bottom - view.bottom + 4
}
async function openMonth(month: AnnualCalendarMonth, event: MouseEvent) {
  opener = event.currentTarget as HTMLButtonElement
  chosenMonth.value = month
  selectedDay.value = month.days.find(day => day.date === calendar.value.asOf)
    ?? month.days.find(day => day.state === 'active') ?? month.days[0]
  await nextTick()
  dialog.value?.showModal()
  focusDay()
}
function closeMonth() { dialog.value?.close() }
function resetDialog() {
  chosenMonth.value = undefined
  selectedDay.value = undefined
  opener?.focus({ preventScroll: true })
  opener = null
}
async function onDayKey(event: KeyboardEvent, day: AnnualCalendarDay) {
  const month = chosenMonth.value
  if (!month || event.ctrlKey || event.metaKey || event.altKey || event.shiftKey || event.isComposing) return
  const index = day.number - 1
  const weekday = (month.offset + index) % 7
  const deltas: Record<string, number> = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: -7, ArrowDown: 7, Home: -weekday, End: 6 - weekday }
  if (!(event.key in deltas)) return
  event.preventDefault()
  const next = index + deltas[event.key]
  if (event.key === 'Home' || event.key === 'End') selectedDay.value = month.days[Math.max(0, Math.min(month.days.length - 1, next))]
  else if (month.days[next]) selectedDay.value = month.days[next]
  await nextTick()
  focusDay()
}
</script>

<style scoped>
.pixel-calendar { --legend: #e4d5f0; width: 100%; color: #fff4dd; }
.calendar-intro { margin-bottom: clamp(.4rem, 1.4cqh, .9rem); color: var(--legend); font-size: clamp(.88rem, 1.7cqw, 1rem); }
.year-grid { display: grid; grid-template-columns: repeat(6, minmax(0, 1fr)); gap: clamp(.45rem, 1.8cqh, 1.3rem) clamp(.25rem, 1.15cqw, 1.1rem); }
.month-button { display: grid; justify-items: center; gap: .46rem; padding: .38rem .23rem; min-width: 0; border: 1px solid transparent; }
.month-button:hover { border-color: #bcb1e7; background: #15112e99; }
.month-name { color: #fff4dd; font: 750 clamp(.82rem, 2cqw, 1.25rem)/1 ui-monospace, monospace; }
.month-overview {
  display: grid;
  grid-template: repeat(6, 1fr) / repeat(7, 1fr);
  grid-auto-flow: row;
  gap: clamp(1px, .38cqw, 4px);
  width: min(100%, clamp(4.65rem, 13cqh, 7.8rem));
}
.day-pixel { display: block; aspect-ratio: 1; min-width: 0; }
[data-state="zero"] { background: #554575; }
[data-state="unknown"] { border: 1px solid #aa96cc; }
[data-state="future"] { background: #201831; border: 1px dotted #9485ac; }
[data-level="1"] { background: #9a8ff0; }
[data-level="2"] { background: #83eee0; }
[data-level="3"] { background: #ffda8e; }
[data-level="4"] { background: #fff7d8; box-shadow: 0 0 6px #fff1b99c; }
.calendar-legend { display: flex; flex-wrap: wrap; align-items: center; justify-content: center; gap: .35rem 1rem; margin-block: clamp(.6rem, 1.65cqh, 1.1rem); color: var(--legend); font-size: .8rem; }
.calendar-legend li, .legend-swatches { display: flex; align-items: center; gap: .27rem; }
.calendar-legend .day-pixel { width: .65rem; }
.calendar-summary { border-top: 1px solid #f2d2f0a8; padding: clamp(.55rem, 1.8cqh, 1rem) .4rem 0; color: #fff1d8; text-align: center; }
.calendar-summary dl { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); }
.calendar-summary dl > div { min-width: 0; padding: .1rem .2rem; }
.calendar-summary dl > div + div { border-inline-start: 1px solid #ab90bb; }
.calendar-summary dt, .calendar-summary p, .calendar-summary small { font-size: .76rem; }
.calendar-summary dd { color: #ffe09a; font-size: clamp(.86rem, 3.15cqw, 1.3rem); font-weight: 800; line-height: 1.2; margin-top: .2rem; }
.calendar-summary small { display: block; color: #fff1d8; font-weight: 500; }
.calendar-summary p { margin-top: .3rem; }
.calendar-empty { color: #ffe09a; }
.month-dialog {
  --dialog-text: #fff4dd;
  position: fixed;
  margin: auto;
  padding: 0;
  max-width: min(33rem, calc(100vw - 1rem));
  width: 100%;
  max-height: calc(100dvh - 1rem);
  overflow: auto;
  overscroll-behavior: contain;
  border: 2px solid #b0a0db;
  background: #241c40;
  color: var(--dialog-text);
  box-shadow: 6px 6px #100b21;
}
.month-dialog::backdrop { background: #100b21d6; }
.month-panel { padding: clamp(.55rem, 3vw, 1.25rem); }
.month-panel header { display: flex; align-items: center; justify-content: space-between; gap: .6rem; margin-bottom: .5rem; }
.month-panel h3 { font: 750 1.15rem/1.15 ui-monospace, monospace; }
.dialog-close { min-height: 2.25rem; padding-inline: .7rem; border: 1px solid #bcb1e7; }
.weekday-grid { display: grid; grid-template-columns: repeat(7, minmax(0,1fr)); gap: .2rem; text-align: center; font-size: .78rem; }
.weekday-grid + .weekday-grid { margin-top: .25rem; }
.day-button { min-height: 2.2rem; font: 650 .9rem/1 ui-monospace, monospace; }
.day-button[data-state="active"] { color: #19112d; }
.day-button[data-state="future"] { color: #c9bddf; }
.day-button:hover, .day-button[aria-pressed="true"] { box-shadow: inset 0 0 0 2px #ffbc78; }
.month-panel button:focus-visible { outline: 2px solid #fff4dd; outline-offset: 0; }
.day-detail { text-align: start; margin-top: .65rem; padding-top: .55rem; border-top: 1px solid #826b9b; font-size: .86rem; }
.day-detail dl { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: .5rem; margin-top: .3rem; }
.day-detail dd { font-weight: 770; color: #ffe09a; }
@container (max-width: 37rem) {
  .calendar-intro { margin-bottom: .25rem; font-size: .8rem; }
  .year-grid { grid-template-columns: repeat(3, minmax(0, 1fr)); row-gap: .2rem; }
  .month-button { gap: .2rem; padding-block: .1rem; }
  .month-name { font-size: clamp(.75rem, 3cqw, 1rem); }
  .month-overview { width: min(100%, 3.5rem); }
  .calendar-legend { gap: .15rem .42rem; margin-block: .25rem; font-size: .68rem; }
  .calendar-legend li, .legend-swatches { gap: .19rem; white-space: nowrap; }
  .calendar-legend .day-pixel { width: .48rem; }
  .calendar-summary { padding-block: .35rem; }
  .calendar-summary p { margin-top: .18rem; }
}
@media (prefers-reduced-motion: no-preference) {
  .play-calendar .month-overview [data-state="active"] { animation: light-day 120ms steps(3) var(--moon-delay) backwards; }
}
@keyframes light-day { from { opacity: .18; box-shadow: none; } }
@media (max-height: 30rem) {
  .day-button { min-height: 1.9rem; }
}
</style>
