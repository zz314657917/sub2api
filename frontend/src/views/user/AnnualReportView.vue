<template>
  <AppLayout viewport>
    <div v-if="!report || !posterContent" class="annual-report-state" tabindex="0">
      <h1>{{ t('usage.annualReport.title') }}</h1>
      <p v-if="loading" role="status">{{ t('common.loading') }}</p>
      <div v-else-if="error" role="alert">
        <p>{{ t('usage.annualReport.loadError') }}</p>
        <button class="btn btn-secondary mt-3" type="button" @click="loadReport">{{ t('usage.annualReport.retry') }}</button>
      </div>
      <EmptyState v-else :title="t('usage.annualReport.emptyTitle')" :description="t('usage.annualReport.emptyDescription')" />
    </div>
    <div v-else class="annual-report-page">
      <div
        ref="reader"
        class="annual-reader"
        tabindex="0"
        role="region"
        aria-labelledby="annual-cover"
        @keydown.self="onReaderKey"
      >
        <section
          v-for="(chapter, index) in chapters" :key="chapter"
          class="annual-chapter" :class="[chapter, { 'is-active': activePage === index }]"
          :aria-labelledby="`annual-${chapter}`"
        >
          <AnnualPixelScene :chapter="chapter" :active="activePage === index" :has-title="hasTitle" />
          <div class="chapter-body">
            <p class="chapter-stop">{{ t(`usage.annualReport.scene.${chapter}`) }}</p>
            <template v-if="chapter === 'cover'">
              <p class="eyebrow">{{ t('usage.annualReport.journey', { year: report.year }) }}</p>
              <h1 id="annual-cover" :aria-label="t('usage.annualReport.title')">{{ posterContent.heading[1] }}</h1>
              <p class="cover-brand">{{ posterContent.brand }}</p>
              <button class="annual-action" type="button" @click="goTo(1)">
                {{ t('usage.annualReport.start') }} <Icon name="arrowDown" size="sm" aria-hidden="true" />
              </button>
              <p class="note">{{ t('usage.annualReport.privateNote') }}</p>
            </template>
            <template v-else-if="chapter === 'meeting'">
              <h2 id="annual-meeting">{{ chapterTitle(chapter) }}</h2>
              <div class="traveler-card">
                <p class="nickname">{{ posterContent.nickname }}</p>
                <p>{{ t('usage.annualReport.sinceJoining') }}</p>
                <strong class="hero-number reveal">{{ displayMetric(posterContent.metrics[0].value) }}</strong>
              </div>
            </template>
            <template v-else-if="chapter === 'footprint'">
              <h2 id="annual-footprint">{{ chapterTitle(chapter) }}</h2>
              <div v-if="Array.isArray(report.daily_usage)" class="footprint-switch" role="group" :aria-label="chapterTitle(chapter)">
                <button type="button" :aria-pressed="!showMonthly" @click="showMonthly = false">{{ t('usage.annualReport.calendar.daily') }}</button>
                <button type="button" :aria-pressed="showMonthly" @click="showMonthly = true">{{ t('usage.annualReport.monthlyTrend') }}</button>
              </div>
              <AnnualPixelCalendar
                v-if="Array.isArray(report.daily_usage) && !showMonthly"
                :year="report.year" :timezone="report.timezone" :generated-at="report.generated_at" :usage="report.daily_usage" :active="activePage === index"
              />
              <template v-else>
                <p>{{ t('usage.annualReport.activeDays') }} <strong class="inline-number reveal">{{ usageNumber(report.summary.active_days) }}</strong></p>
                <h3>{{ t('usage.annualReport.monthlyTokens') }}</h3>
                <ul v-if="chartMonths.some(month => month.available)" class="annual-report-chart" :aria-label="t('usage.annualReport.monthlyTokens')">
                  <li v-for="(month, i) in chartMonths" :key="month.month" :style="{ '--i': i }">
                    <span class="sr-only">{{ monthLabel(month.month) }}: {{ month.available ? formatNumber(month.tokens) : t('usage.annualReport.unavailable') }}</span>
                    <span aria-hidden="true">{{ month.available ? compactNumber(month.tokens) : '' }}</span>
                    <div class="chart-track" aria-hidden="true">
                      <span v-if="month.available" class="annual-report-chart-bar" :style="{ height: `${barHeight(month.tokens)}%` }"></span>
                      <span v-else class="annual-report-chart-unavailable">—</span>
                    </div>
                    <span aria-hidden="true">{{ monthLabel(month.month) }}</span>
                  </li>
                </ul>
                <p v-else class="note">{{ t('usage.annualReport.noMonths') }}</p>
              </template>
            </template>
            <template v-else-if="chapter === 'compute'">
              <h2 id="annual-compute">{{ chapterTitle(chapter) }}</h2>
              <dl class="annual-report-metrics">
                <div class="core-reading reveal">
                  <dt>{{ t('usage.annualReport.tokens') }}</dt>
                  <dd class="hero-number">{{ usageNumber(report.summary.tokens) }}</dd>
                </div>
                <div class="reveal" style="--i: 1">
                  <dt>{{ t('usage.annualReport.requests') }}</dt>
                  <dd class="inline-number">{{ usageNumber(report.summary.requests) }}</dd>
                </div>
                <div class="reveal" style="--i: 2">
                  <dt>{{ t('usage.annualReport.actualCost') }}</dt>
                  <dd class="credit-number">{{ hasUsageData ? formatCreditAmount(report.summary.actual_cost) : t('usage.annualReport.unavailable') }}</dd>
                </div>
              </dl>
              <p class="note">{{ t('usage.annualReport.costNote') }}</p>
            </template>
            <template v-else-if="chapter === 'model'">
              <h2 id="annual-model">{{ chapterTitle(chapter) }}</h2>
              <template v-if="topModels === undefined">
                <p>{{ t('usage.annualReport.mostUsed') }}</p>
                <strong class="model-name reveal">{{ posterContent.favoriteModel.value }}</strong>
              </template>
              <template v-else>
                <h3 id="annual-model-ranking">{{ t('usage.annualReport.modelRanking') }}</h3>
                <ol v-if="topModels.length" class="annual-report-models" role="list" aria-labelledby="annual-model-ranking">
                  <li v-for="(model, i) in topModels" :key="model.model" class="reveal" :style="{ '--i': i }">
                    <span class="sr-only">{{ t('usage.annualReport.modelRank', { rank: i + 1 }) }}</span>
                    <span class="rank" aria-hidden="true">0{{ i + 1 }}</span>
                    <strong class="ranked-model-name">{{ model.model }}</strong>
                    <span class="model-requests">{{ model.requestsLabel }}</span>
                  </li>
                </ol>
                <p v-else class="note">{{ t('usage.annualReport.unavailable') }}</p>
              </template>
              <dl class="last-call">
                <dt>{{ posterContent.lastCall.label }}</dt>
                <dd>{{ posterContent.lastCall.value }}</dd>
              </dl>
              <p class="note">{{ t('usage.annualReport.modelLogsBasis', { year: report.year }) }}</p>
            </template>
            <template v-else-if="chapter === 'highlights'">
              <h2 id="annual-highlights">{{ chapterTitle(chapter) }}</h2>
              <div class="city-reading">
                <p><Icon name="moon" class="moon-icon" aria-hidden="true" /> {{ t('usage.annualReport.nightRequests') }} <strong class="inline-number reveal">{{ usageNumber(report.summary.night_requests) }}</strong></p>
                <p class="note">{{ t('usage.annualReport.nightHours', { timezone: report.timezone }) }}</p>
              </div>
              <h3>{{ t('usage.annualReport.peakDays') }} · {{ t('usage.annualReport.peakOrder') }}</h3>
              <ol v-if="peakDays.length" class="annual-report-peaks">
                <li v-for="(day, i) in peakDays" :key="day.date" class="reveal" :style="{ '--i': i }">
                  <span class="rank">0{{ i + 1 }}</span>
                  <div>{{ formatDate(day.date) }} <small>{{ formatNumber(day.requests) }} {{ t('usage.annualReport.requests') }}</small></div>
                  <strong>{{ compactNumber(day.tokens) }} <small>Tokens</small></strong>
                </li>
              </ol>
              <p v-else class="note">{{ t('usage.annualReport.noPeakDays') }}</p>
            </template>
            <template v-else-if="chapter === 'identity'">
              <h2 id="annual-identity">{{ chapterTitle(chapter) }}</h2>
              <div class="title-card">
                <strong class="model-name reveal">{{ posterContent.title }}</strong>
                <p>{{ posterContent.titleNote }}</p>
                <ul v-if="posterContent.tags.length" class="annual-tags">
                  <li v-for="(tag, i) in posterContent.tags" :key="tag" class="reveal" :style="{ '--i': i + 1 }">{{ tag }}</li>
                </ul>
              </div>
              <div class="annual-report-coverage">
                <h3>{{ t('usage.annualReport.coverage') }} · {{ report.coverage.complete ? t('usage.annualReport.complete') : t('usage.annualReport.partial') }}</h3>
                <p>{{ coverageRange ?? t('usage.annualReport.unknownCoverage') }}</p>
                <p v-if="!report.coverage.complete" class="note">{{ t('usage.annualReport.coverageNote') }}</p>
              </div>
            </template>
            <template v-else>
              <h2 id="annual-save">{{ chapterTitle(chapter) }}</h2>
              <figure class="annual-report-poster">
                <canvas
                  v-show="posterReady" :ref="setCanvas" :width="POSTER_WIDTH" :height="POSTER_HEIGHT"
                  class="annual-report-canvas" aria-hidden="true"
                ></canvas>
                <div v-if="!posterReady" class="poster-placeholder" :role="renderError ? 'alert' : 'status'">
                  {{ renderError ? t('usage.annualReport.renderError') : t('common.loading') }}
                </div>
                <figcaption class="sr-only">
                  <p>{{ posterContent.brand }} · {{ posterContent.heading.join(' ') }} · {{ posterContent.nickname }}</p>
                  <p>{{ posterContent.titleLabel }}: {{ posterContent.title }}. {{ posterContent.titleNote }}</p>
                  <dl>
                    <template v-for="metric in posterContent.metrics" :key="metric.label">
                      <dt>{{ metric.label }}</dt><dd>{{ displayMetric(metric.value) }}</dd>
                    </template>
                    <dt>{{ posterContent.favoriteModel.label }}</dt><dd>{{ posterContent.favoriteModel.value }}</dd>
                    <dt>{{ posterContent.lastCall.label }}</dt><dd>{{ posterContent.lastCall.value }}</dd>
                  </dl>
                  <p>{{ posterContent.logsBasis }}</p>
                  <ul v-if="posterContent.tags.length">
                    <li v-for="tag in posterContent.tags" :key="tag">{{ tag }}</li>
                  </ul>
                  <p>{{ posterContent.scope }}. {{ posterContent.partialNote }}</p>
                  <p>{{ posterContent.footer.title }}. {{ posterContent.footer.note }} {{ posterContent.footer.invite?.code }}</p>
                </figcaption>
              </figure>
              <div class="annual-report-actions">
                <button class="annual-action" type="button" :disabled="!posterReady || downloading || inviteLoading" @click="downloadPoster">
                  <Icon name="download" size="sm" aria-hidden="true" />
                  {{ downloading ? t('usage.annualReport.downloading') : t('usage.annualReport.download') }}
                </button>
                <p class="note">{{ t('usage.annualReport.localDownload') }}</p>
                <p v-if="posterContent.footer.invite && posterReady" class="annual-report-share-note">{{ t('usage.annualReport.invitePrivacy') }}</p>
                <p v-if="downloadError" class="annual-report-download-error" role="alert">{{ t('usage.annualReport.downloadError') }}</p>
                <button class="back-to-start" type="button" @click="goTo(0)">
                  <Icon name="arrowUp" size="sm" aria-hidden="true" /> {{ t('usage.annualReport.backToStart') }}
                </button>
              </div>
            </template>
          </div>
        </section>
      </div>
      <nav class="annual-nav" :aria-label="t('usage.annualReport.navigation')">
        <button type="button" :disabled="activePage === 0" :aria-label="t('usage.annualReport.previous')" @click="goTo(activePage - 1)">
          <Icon name="chevronUp" aria-hidden="true" />
        </button>
        <button
          v-for="(chapter, i) in chapters" :key="chapter" class="page-dot" type="button"
          :aria-current="activePage === i ? 'page' : undefined"
          :aria-label="t('usage.annualReport.goTo', { page: i + 1, total: chapters.length, title: chapterTitle(chapter) })"
          :title="chapterTitle(chapter)" @click="goTo(i)"
        ></button>
        <span class="page-counter" aria-hidden="true">{{ activePage + 1 }} / {{ chapters.length }}</span>
        <button type="button" :disabled="activePage === chapters.length - 1" :aria-label="t('usage.annualReport.next')" @click="goTo(activePage + 1)">
          <Icon name="chevronDown" aria-hidden="true" />
        </button>
      </nav>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import EmptyState from '@/components/common/EmptyState.vue'
import Icon from '@/components/icons/Icon.vue'
import { getAnnualReport, type UserAnnualReport } from '@/api/usage'
import userAPI from '@/api/user'
import { useAppStore } from '@/stores/app'
import { formatCreditAmount } from '@/utils/credits'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'
import { formatNumber } from '@/utils/format'
import AnnualPixelCalendar from './AnnualPixelCalendar.vue'
import AnnualPixelScene from './AnnualPixelScene.vue'
import {
  POSTER_HEIGHT, POSTER_WIDTH, annualReportBadges, availableDateRange, createPosterInvite,
  drawAnnualReportPoster, encodeAnnualReportPoster, formatPosterCall, formatPosterNumber,
  type PosterContent, type PosterInvite
} from './annualReportPoster'

const { t, locale } = useI18n()
const appStore = useAppStore()
const report = ref<UserAnnualReport | null>(null)
const loading = ref(true)
const error = ref(false)
const posterCanvas = ref<HTMLCanvasElement | null>(null)
const posterReady = ref(false)
const renderError = ref(false)
const downloading = ref(false)
const downloadError = ref(false)
const invite = shallowRef<PosterInvite | null>(null)
const inviteLoading = ref(false)
const inviteEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.affiliate))
const coverageRange = computed(() => report.value ? availableDateRange(report.value.coverage) : null)
const chartMonths = computed(() => report.value?.monthly_trend ?? [])
const maxTokens = computed(() => Math.max(1, ...chartMonths.value.filter((month) => month.available).map((month) => month.tokens)))
const hasUsageData = computed(() => {
  const data = report.value
  return !!data && (data.coverage.complete || coverageRange.value !== null || data.summary.requests > 0 || chartMonths.value.some((month) => month.available))
})
const showPoster = computed(() => {
  const data = report.value
  return data !== null && !(data.summary.requests === 0 && data.coverage.complete)
})

const topModels = computed(() => {
  const models = report.value?.top_models
  return models === undefined ? undefined : (models ?? []).slice(0, 5).map(({ model, requests }) => ({
    model,
    requestsLabel: t('usage.annualReport.modelRequests', { count: requests.toLocaleString(locale.value) })
  }))
})
const peakDays = computed(() => [...(report.value?.peak_days ?? [])].sort((a, b) => b.tokens - a.tokens).slice(0, 3))
const badges = computed(() => report.value ? annualReportBadges(report.value.summary) : null)
const hasTitle = computed(() => !!badges.value && badges.value.title !== 'none')
const chapters = ['cover', 'meeting', 'footprint', 'compute', 'model', 'highlights', 'identity', 'save'] as const
const reader = ref<HTMLElement | null>(null)
const activePage = ref(0)
const showMonthly = ref(false)

function chapterTitle(chapter: typeof chapters[number]) {
  return t(`usage.annualReport.chapters.${chapter}`)
}
function displayMetric(value: string) {
  return value === '—' ? t('usage.annualReport.unavailable') : value
}
function usageNumber(value: number) {
  return hasUsageData.value ? formatNumber(value) : t('usage.annualReport.unavailable')
}
// A named template ref inside v-for would return an array, even with just one canvas.
function setCanvas(element: unknown) {
  posterCanvas.value = element instanceof HTMLCanvasElement ? element : null
}

watch(reader, (root, _, onCleanup) => {
  if (!root) return
  const pages = Array.from(root.querySelectorAll<HTMLElement>('.annual-chapter'))
  let observer: IntersectionObserver | undefined
  const updatePage = () => {
    const middle = root.scrollTop + root.clientHeight / 2
    const index = pages.findIndex(page => page.offsetTop + page.offsetHeight > middle)
    if (index >= 0) activePage.value = index
  }
  const observe = () => {
    updatePage()
    if (!window.IntersectionObserver) return
    observer?.disconnect()
    // A thin band at the reader's midpoint also detects chapters taller than the viewport.
    // Vertical rootMargin percentages use root width, so calculate the inset in pixels.
    const inset = Math.max(0, Math.floor((root.clientHeight - 2) / 2))
    observer = new IntersectionObserver(updatePage, { root, rootMargin: `-${inset}px 0px` })
    pages.forEach(page => observer?.observe(page))
  }
  observe()
  if (!observer) root.addEventListener('scroll', updatePage, { passive: true })
  const resize = window.ResizeObserver ? new ResizeObserver(observe) : null
  if (resize) resize.observe(root)
  else window.addEventListener('resize', observe)
  onCleanup(() => {
    observer?.disconnect()
    resize?.disconnect()
    root.removeEventListener('scroll', updatePage)
    window.removeEventListener('resize', observe)
  })
}, { flush: 'post' })

function goTo(index: number) {
  const root = reader.value
  const page = root?.children[index] as HTMLElement | undefined
  if (!root || !page) return
  const reduced = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
  root.focus({ preventScroll: true })
  root.scrollTo({ top: page.offsetTop, behavior: reduced ? 'instant' : 'smooth' })
}

function onReaderKey(event: KeyboardEvent) {
  const root = reader.value
  if (!root || event.altKey || event.ctrlKey || event.metaKey || event.shiftKey || event.isComposing) return
  const page = root.children[activePage.value] as HTMLElement
  let index: number
  if (event.key === 'Home') index = 0
  else if (event.key === 'End') index = chapters.length - 1
  else {
    const forward = event.key === 'ArrowDown' || event.key === 'PageDown'
    if (!forward && event.key !== 'ArrowUp' && event.key !== 'PageUp') return
    // Leave native scrolling available until both edges of a long chapter can be read.
    if (forward ? page.offsetTop + page.offsetHeight > root.scrollTop + root.clientHeight + 1 : page.offsetTop < root.scrollTop - 1) return
    index = activePage.value + (forward ? 1 : -1)
  }
  if (index < 0 || index >= chapters.length) return
  event.preventDefault()
  goTo(index)
}

const posterContent = computed<PosterContent | null>(() => {
  const data = report.value
  const awards = badges.value
  if (!data || !showPoster.value || !awards) return null
  const { year, timezone, summary } = data
  const { title, tags } = awards
  const number = (value: number) => formatPosterNumber(value, locale.value)
  const days = data.days_since_registration
  const nickname = data.masked_username?.trim()
  const model = (data.top_models === undefined ? data.favorite_model : data.top_models?.[0]?.model)?.trim()
  const lastCall = formatPosterCall(data.last_call_at, timezone, locale.value)
  const posterInvite = inviteEnabled.value ? invite.value : null

  return {
    brand: appStore.siteName.trim() || 'Sub2API',
    edition: t('usage.annualReport.poster.edition', { year }),
    heading: [t('usage.annualReport.poster.headingLead', { year }), t('usage.annualReport.poster.headingMain')],
    nickname: nickname && /^.\*{3}$/u.test(nickname) ? `@${nickname}` : t('usage.annualReport.poster.anonymous'),
    titleLabel: t('usage.annualReport.poster.titleLabel'),
    title: t(`usage.annualReport.poster.titles.${title}`),
    titleNote: t(`usage.annualReport.poster.titles.${title}Note`),
    metrics: [
      { label: t('usage.annualReport.poster.daysTogether'), value: days != null && days > 0 ? t('usage.annualReport.poster.daysValue', { count: number(days) }) : '—' },
      { label: t('usage.annualReport.activeDays'), value: hasUsageData.value ? t('usage.annualReport.poster.daysValue', { count: number(summary.active_days) }) : '—' },
      { label: t('usage.annualReport.requests'), value: hasUsageData.value ? t('usage.annualReport.poster.requestValue', { count: number(summary.requests) }) : '—' },
      { label: t('usage.annualReport.tokens'), value: hasUsageData.value ? number(summary.tokens) : '—' }
    ],
    favoriteModel: { label: t('usage.annualReport.poster.favoriteModel'), value: model || t('usage.annualReport.unavailable') },
    lastCall: { label: t('usage.annualReport.poster.lastCall'), value: lastCall ?? t('usage.annualReport.unavailable') },
    logsBasis: t('usage.annualReport.poster.logsBasis'),
    tags: tags.map((tag) => t(`usage.annualReport.poster.tags.${tag}`)),
    scope: t('usage.annualReport.poster.scope', { range: coverageRange.value ?? t('usage.annualReport.poster.unknownScope') }),
    partialNote: data.coverage.complete ? null : t('usage.annualReport.poster.partialScope'),
    footer: {
      title: t(posterInvite ? 'usage.annualReport.poster.inviteTitle' : 'usage.annualReport.poster.noInviteTitle'),
      note: t(posterInvite ? 'usage.annualReport.poster.inviteCodeLabel' : 'usage.annualReport.poster.noInviteNote'),
      invite: posterInvite
    }
  }
})

watch([showPoster, inviteEnabled], async ([available, enabled], _, onCleanup) => {
  invite.value = null
  inviteLoading.value = available && enabled
  if (!available || !enabled) return
  let cancelled = false
  onCleanup(() => { cancelled = true })
  try {
    const detail = await userAPI.getAffiliateDetail()
    if (!cancelled) invite.value = createPosterInvite(window.location.origin, detail.aff_code)
  } catch {
    // Invitations are optional. A request or QR failure must not hide the report.
  } finally {
    if (!cancelled) inviteLoading.value = false
  }
})

watch([posterCanvas, posterContent], async ([canvas, content], _, onCleanup) => {
  posterReady.value = false
  renderError.value = false
  if (!canvas || !content) return
  let cancelled = false
  onCleanup(() => { cancelled = true })
  try {
    await document.fonts?.ready
    if (cancelled) return
    drawAnnualReportPoster(canvas, content)
    posterReady.value = true
  } catch {
    if (!cancelled) renderError.value = true
  }
}, { flush: 'post' })

async function downloadPoster(): Promise<void> {
  const canvas = posterCanvas.value
  const data = report.value
  if (!canvas || !data || !posterReady.value || downloading.value || inviteLoading.value) return
  downloading.value = true
  downloadError.value = false
  try {
    const blob = await encodeAnnualReportPoster(canvas)
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = `ai-annual-report-${data.year}.png`
    document.body.append(link)
    try {
      link.click()
    } finally {
      link.remove()
      window.setTimeout(() => URL.revokeObjectURL(url), 1000)
    }
  } catch {
    downloadError.value = true
  } finally {
    downloading.value = false
  }
}

function compactNumber(value: number): string {
  return new Intl.NumberFormat(locale.value, { notation: 'compact', maximumFractionDigits: 1 }).format(value)
}
function formatDate(value: string): string {
  return new Intl.DateTimeFormat(locale.value, { month: 'short', day: 'numeric', timeZone: 'UTC' }).format(new Date(`${value}T00:00:00Z`))
}
function monthLabel(value: string): string {
  const month = Number(value.slice(5, 7))
  return Number.isFinite(month) ? new Intl.DateTimeFormat(locale.value, { month: 'short', timeZone: 'UTC' }).format(new Date(Date.UTC(2026, month - 1, 1))) : value
}
function barHeight(value: number): number {
  return value > 0 ? Math.max(4, (value / maxTokens.value) * 100) : 0
}
async function loadReport() {
  loading.value = true
  error.value = false
  try {
    report.value = await getAnnualReport()
  } catch {
    error.value = true
  } finally {
    loading.value = false
  }
}
onMounted(loadReport)
</script>

<style scoped>
.annual-report-state { overflow: auto; padding: 2rem 1rem; text-align: center; }
.annual-report-state h1 { margin-bottom: 1rem; font-size: 1.5rem; font-weight: 700; }
.annual-report-page {
  --gold: #ffe09a;
  --muted: #e4d5f0;
  display: grid;
  grid-template-rows: minmax(0, 1fr) auto;
  min-width: 0;
  overflow: hidden;
  border-radius: 1.25rem;
  background: radial-gradient(ellipse at 48% 0%, #4d2d77, transparent 68%), #160f2c;
  color: #fffaf4;
  container-type: size;
}
.annual-reader {
  position: relative;
  overflow-y: auto;
  overscroll-behavior-y: contain;
  scroll-snap-type: y proximity;
  scrollbar-width: thin;
  scrollbar-color: #aa8fca transparent;
}
.annual-reader:focus-visible, .annual-report-page button:focus-visible { outline: 2px solid var(--gold); outline-offset: -3px; }
.annual-chapter {
  --annual-ground-height: clamp(7rem, 23cqh, 13rem);
  position: relative;
  isolation: isolate;
  display: flex;
  min-height: 100%;
  padding: clamp(1rem, 3.6cqh, 2.6rem) clamp(.65rem, 5cqw, 4rem) var(--annual-ground-height);
  scroll-snap-align: start;
  background: #1a1333;
}
.cover, .meeting { --annual-ground-height: clamp(10rem, 36cqh, 22rem); }
.cover { --gold: #633352; --muted: #3e3853; background: #f8c9ad; color: #231d37; }
.meeting { --gold: #235342; --muted: #254e56; background: #c9e8d7; color: #172f3d; }
.footprint { --annual-ground-height: clamp(5.25rem, 19cqh, 12rem); background: #1e153f; }
.compute { --gold: #adfade; background: #122b39; }
.model { --gold: #b5eaff; background: #17253f; }
.highlights { background: #211739; }
.identity { background: #32203d; }
.save { --annual-ground-height: clamp(5rem, 17cqh, 10rem); background: #381d42; }
.chapter-body {
  z-index: 1;
  position: relative;
  display: grid;
  width: min(100%, 50rem);
  margin: auto;
  gap: clamp(.45rem, 1.6cqh, 1rem);
  grid-template-columns: minmax(0, 1fr);
  justify-items: center;
  align-items: center;
  text-align: center;
  overflow-wrap: anywhere;
  font-variant-numeric: tabular-nums;
}
.chapter-stop { color: var(--gold); font: 700 .77rem/1.27 ui-monospace, monospace; letter-spacing: .09em; }
.cover .chapter-body, .meeting .chapter-body, .footprint .chapter-body { margin-block: 0 auto; }
.footprint .chapter-body { width: min(100%, 49rem); justify-items: start; text-align: start; }
.cover h1 { font-size: clamp(2rem, 8cqw, 5rem); }
.cover-brand { color: var(--muted); font-weight: 650; }
.traveler-card, .city-reading, .title-card { padding: clamp(.65rem, 2cqh, 1.05rem) clamp(.85rem, 4cqw, 2rem); }
.traveler-card { min-width: min(100%, 17rem); background: #f9ffe4e8; border: 2px solid #537965; box-shadow: 4px 4px #466e64; }
.city-reading { background: #201637de; }
.title-card { background: #31203df0; border: 2px solid #f0bd82; box-shadow: 4px 4px #190e34; }
.title-card p { margin-block: .3rem .65rem; }
.footprint-switch { display: flex; flex-wrap: wrap; gap: .3rem; }
.footprint-switch button { min-height: 2.15rem; padding: .2rem .7rem; border: 1px solid #bbabd9; background: #20163fde; color: #fff4dd; font-size: .82rem; }
.footprint-switch [aria-pressed="true"] { background: #ffe09a; border-color: #ffe09a; color: #231834; font-weight: 750; }
.footprint-switch [aria-pressed="true"]:focus-visible { outline-color: #231834; }
.chapter-body :is(h1, h2) { font-weight: 780; line-height: 1.18; text-wrap: balance; font-size: clamp(1.6rem, 5.4cqw, 3.25rem); }
.chapter-body h3 { font-size: 1rem; font-weight: 600; }
.chapter-body .note, .annual-report-peaks small { max-width: 33rem; font-size: .85rem; color: var(--muted); }
.annual-action, .back-to-start { display: inline-flex; gap: .55rem; align-items: center; justify-content: center; min-height: 2.75rem; }
.annual-action { padding: .55rem 1.15rem; margin-top: .35rem; background: #ffe09a; color: #301844; border: 2px solid #3a263f; box-shadow: 3px 3px #522d62; font-weight: 750; }
.annual-action:hover { background: #fff0cb; }
.annual-report-page .annual-action:focus-visible { outline-color: #301844; }
.annual-report-page button:disabled { opacity: .45; cursor: not-allowed; }
.eyebrow { margin-top: clamp(.25rem, 2cqh, 1.15rem); color: var(--gold); font: 800 clamp(.85rem, 3.3cqw, 1.4rem)/1.18 ui-monospace, monospace; letter-spacing: .09em; }
.nickname { margin-bottom: .35rem; font: 800 clamp(1.4rem, 4cqw, 2rem)/1.14 ui-monospace, monospace; }
.hero-number, .inline-number, .model-name { color: var(--gold); line-height: 1.22; font-weight: 780; }
.hero-number { font-size: clamp(2rem, 8.4cqw, 5.4rem); letter-spacing: -.035em; }
.inline-number { display: inline-block; margin-inline: .2em; font-size: clamp(1.5rem, 4.7cqw, 3rem); }
.annual-report-chart { display: grid; width: 100%; grid-template-columns: repeat(auto-fit, minmax(min(3.65rem, 100%), 1fr)); gap: .8rem .25rem; font-size: .78rem; }
.annual-report-chart li { display: grid; grid-template-rows: 1fr auto auto; align-items: end; gap: .3rem; }
.chart-track { display: flex; height: clamp(5rem, 24cqh, 12rem); justify-content: center; align-items: end; border-bottom: 1px solid #d6cce95c; }
.annual-report-chart-unavailable { align-self: center; color: var(--muted); }
.annual-report-chart-bar { width: min(60%, 2rem); background: linear-gradient(#ffe1a0, #cc8cdd 48%, #7b5cca); border-radius: .35rem .35rem 0 0; transform-origin: bottom; }
.annual-report-metrics { display: grid; width: min(100%, 33rem); grid-template-columns: repeat(2, minmax(0, 1fr)); gap: .4rem; }
.annual-report-metrics > div { padding: .55rem .4rem; border: 1px solid #70b7be; background: #102739eb; }
.annual-report-metrics .core-reading { grid-column: 1 / -1; }
.annual-report-metrics dt { margin-bottom: .2rem; color: var(--muted); }
.credit-number { font-size: clamp(1.2rem, 4cqw, 1.65rem); color: #ffe09a; font-weight: 750; }
.model .chapter-body { gap: clamp(.4rem, 1.3cqh, .9rem); }
.model-name { font-size: clamp(1.8rem, 6.5cqw, 4rem); max-width: 100%; }
.annual-report-models { --rank-column: minmax(1.65rem, max-content); width: min(100%, 36rem); }
.annual-report-models li {
  display: grid;
  grid-template-columns: var(--rank-column) minmax(0, 1fr) minmax(0, max-content);
  align-items: baseline;
  gap: .6rem;
  padding: clamp(.42rem, 1.3cqh, .75rem) .6rem;
  border-top: 1px solid #d6cce943;
  text-align: start;
}
.annual-report-models li:first-child {
  border-color: #ffe0a568;
  background: #263a57;
  color: #ffe09a;
}
.annual-report-models .rank { color: var(--muted); font-size: 1.05rem; white-space: nowrap; }
.annual-report-models li:first-child :is(.rank, .model-requests) { color: inherit; }
.ranked-model-name { font-size: clamp(.95rem, 3cqw, 1.25rem); font-weight: 680; }
.model-requests { color: var(--muted); font-size: .85rem; text-align: end; }
.last-call { margin-top: .7rem; }
.last-call dt { color: var(--muted); font-size: .9rem; }
.last-call dd { font-size: 1.2rem; }
.moon-icon { display: inline; vertical-align: baseline; color: var(--gold); }
.annual-report-peaks { width: min(100%, 32rem); }
.annual-report-peaks li { display: flex; gap: .8rem; align-items: center; border-top: 1px solid #d6cce943; padding-block: .7rem; text-align: left; }
.annual-report-peaks small { display: block; }
.annual-report-peaks strong { margin-left: auto; text-align: right; }
.rank { font: 750 1.5rem/1 ui-monospace, monospace; color: var(--gold); }
.annual-tags { display: flex; justify-content: center; flex-wrap: wrap; gap: .4rem; }
.annual-tags li { border: 1px solid #ffe0a568; padding: .28rem .65rem; color: var(--gold); background: #ffe0a51c; }
.annual-report-coverage { display: grid; gap: .3rem; justify-items: center; border-top: 1px solid #d6cce943; padding-top: 1rem; margin-top: .5rem; }
.annual-report-poster { width: min(100%, max(11rem, 28cqh), 18rem); overflow: hidden; border-radius: .85rem; background: #211439; box-shadow: 0 16px 44px #09011166; }
.annual-report-canvas { display: block; width: 100%; height: auto; }
.poster-placeholder { padding: 1rem; }
.annual-report-actions { display: grid; gap: .6rem; justify-items: center; }
.annual-report-share-note { color: var(--gold); font-size: .9rem; }
.annual-report-download-error { color: #ffb7b7; }
.back-to-start { color: var(--muted); font-size: .9rem; }
.annual-nav { display: flex; align-items: center; justify-content: center; padding: .2rem; background: #160f2c; border-top: 1px solid #d6cce927; }
.annual-nav button { display: grid; place-items: center; width: 2.6rem; height: 2.6rem; border-radius: 2rem; }
.annual-nav button:hover { background: #ffffff12; }
.annual-nav .page-dot { width: clamp(1.5rem, 5cqw, 2.2rem); }
.page-dot::after { content: ''; width: .48rem; height: .48rem; border-radius: 1rem; background: #a296be; }
.page-dot[aria-current]::after { width: 75%; background: var(--gold); }
.page-counter { margin-inline: .8rem; white-space: nowrap; color: var(--gold); font-size: .85rem; font-variant-numeric: tabular-nums; }
@container (min-width: 44rem) {
  .save .chapter-body { grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); grid-template-rows: auto auto auto; }
  .save .chapter-stop, .save h2, .annual-report-actions { grid-column: 2; }
  .save .chapter-stop { align-self: end; }
  .annual-report-actions { align-self: start; }
  .annual-report-poster { grid-column: 1; grid-row: 1 / 4; width: min(100%, max(13rem, 42cqh), 24rem); }
}
@container (max-width: 54rem) {
  .annual-report-chart { grid-template-columns: repeat(6, minmax(0, 1fr)); font-size: .72rem; }
  .chart-track { height: clamp(3rem, 12cqh, 6rem); }
}
@container (max-width: 37rem) {
  .footprint { --annual-ground-height: 5.25rem; padding-block-start: .9rem; }
  .footprint .chapter-body { gap: .4rem; }
  .footprint h2 { font-size: 1.5rem; }
  .footprint-switch button { min-height: 1.75rem; padding-inline: .5rem; }
}
@container (max-width: 23rem) {
  .page-counter { display: none; }
  .annual-report-chart { grid-template-columns: repeat(4, minmax(0, 1fr)); }
  .annual-report-models li { grid-template-columns: var(--rank-column) minmax(0, 1fr); row-gap: .15rem; }
  .model-requests { grid-column: 2; text-align: start; }
}
@container (max-height: 28rem) {
  .annual-reader { scroll-snap-type: none; }
  .annual-nav button { height: 2rem; }
}
@media (prefers-reduced-motion: no-preference) {
  .is-active .chapter-body { animation: enter .38s ease-out; }
  .is-active .reveal { animation: rise .46s ease-out calc(65ms + var(--i, 0) * 75ms) backwards; }
  .is-active .annual-report-chart-bar { animation: grow .48s ease-out calc(var(--i) * 28ms) backwards; }
  .page-dot::after { transition: width .18s ease; }
}
@keyframes enter { from { opacity: .55; transform: translateY(.85rem); } }
@keyframes rise { from { opacity: .3; transform: translateY(.65rem) scale(.96); } }
@keyframes grow { from { transform: scaleY(.04); } }
</style>
