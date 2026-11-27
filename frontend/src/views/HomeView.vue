<template>
  <!-- Custom Home Content: Full Page Mode -->
  <div v-if="shouldRenderCustomHomeContent" class="min-h-screen">
    <!-- iframe mode -->
    <iframe
      v-if="isHomeContentUrl"
      :src="homeContent.trim()"
      :title="siteName"
      referrerpolicy="no-referrer"
      class="h-screen w-full border-0"
      allowfullscreen
    ></iframe>
    <!-- HTML mode - SECURITY: homeContent is admin-only setting, XSS risk is acceptable -->
    <div v-else v-html="homeContent"></div>
  </div>

  <!-- Default Home Page -->
  <div v-else class="home-page-root home-mimo-bg relative flex flex-col overflow-x-hidden">
    <PublicTopNav />

    <main class="home-main-stage relative z-10 overflow-hidden px-4 sm:px-6">
      <PublicRevealBackdrop variant="hero" />
      <section class="home-mimo-hero mx-auto" :aria-label="heroHeadline">
        <div class="home-mimo-copy">
          <component
            :is="announcementUrl ? 'a' : 'span'"
            v-if="announcementText"
            class="home-announcement"
            :href="announcementUrl || undefined"
            rel="noopener noreferrer"
          >
            <span class="home-announcement-orbit" aria-hidden="true"></span>
            <span>{{ announcementText }}</span>
            <svg v-if="announcementUrl" viewBox="0 0 16 16" aria-hidden="true"><path d="m6 3 5 5-5 5" /></svg>
          </component>
          <h1 class="home-mimo-title" :aria-label="heroHeadline">
            <span class="home-mimo-title-line">{{ heroTitleTop }}</span>
            <span class="home-mimo-title-line home-mimo-title-line-sweep" :data-title="heroTitleBottom">
              {{ heroTitleBottom }}
            </span>
          </h1>

          <p class="home-mimo-description">
            <Transition name="home-subtitle-slide" mode="out-in">
              <span :key="heroDescriptionText" class="home-mimo-description-text">
                {{ heroDescriptionText }}
              </span>
            </Transition>
          </p>

          <button
            type="button"
            class="home-command-pill"
            :aria-label="`${t('home.copyApiEntry')}: ${publicApiEntryUrl}`"
            @click="copyApiEntryUrl"
          >
            <span>{{ t('home.apiEntryLabel') }}</span>
            <code>{{ publicApiEntryUrl }}</code>
            <span class="home-command-copy-state">
              <Icon :name="apiEntryCopied ? 'check' : 'copy'" size="xs" aria-hidden="true" />
              <span>{{ apiEntryCopied ? t('home.apiEntryCopied') : t('home.copyApiEntry') }}</span>
            </span>
          </button>

          <div class="home-mimo-actions">
            <button v-if="!isAuthenticated" type="button" class="home-action-button is-primary" @click="openAuthPanel">
              <span class="home-button-inner">
                <span>{{ registrationEnabled ? t('home.claimButton') : t('home.login') }}</span>
                <Icon name="arrowRight" size="sm" class="home-button-icon" aria-hidden="true" />
              </span>
            </button>
          </div>

          <ul class="home-trust-signals" :aria-label="t('home.trustSignalsLabel')">
            <li v-for="item in trustSignals" :key="item">
              <Icon name="check" size="xs" aria-hidden="true" />
              <span>{{ item }}</span>
            </li>
          </ul>
        </div>

        <AuthAccessPanel
          v-if="!isAuthenticated"
          id="home-auth-panel"
          class="home-auth-panel"
          :class="{ 'is-mobile-open': mobileAuthExpanded }"
          embedded
          :initial-mode="authMode"
          :registration-enabled="registrationEnabled"
        />
        <div v-else class="home-account-column">
          <aside class="home-account-workbench" :aria-label="t('home.accountWorkbench.ariaLabel')">
            <div class="home-account-workbench-header">
              <div class="home-account-user-chip" :title="accountWorkbenchUserName">
                <span>{{ accountWorkbenchUserName }}</span>
              </div>
            </div>

            <div class="home-account-balance-card">
              <span>{{ t('home.accountWorkbench.currentBalance') }}</span>
              <strong>{{ accountWorkbenchBalance }}</strong>
            </div>

            <div class="home-account-stat-grid">
              <article
                v-for="card in accountWorkbenchCards"
                :key="card.key"
                class="home-account-stat-card"
              >
                <span>{{ card.label }}</span>
                <strong>{{ card.value }}</strong>
              </article>
            </div>

            <p v-if="accountWorkbenchLoading" class="home-account-workbench-state">
              {{ t('home.accountWorkbench.loading') }}
            </p>
            <p v-else-if="accountWorkbenchError" class="home-account-workbench-state is-error">
              {{ t('home.accountWorkbench.loadFailed') }}
            </p>

            <router-link to="/purchase" class="home-account-workbench-link">
              <span>{{ t('home.accountWorkbench.rechargeBalance') }}</span>
              <Icon name="arrowRight" size="sm" aria-hidden="true" />
            </router-link>
            <router-link :to="dashboardPath" class="home-account-workbench-link is-dashboard">
              <span>{{ t('home.goToDashboard') }}</span>
              <Icon name="arrowRight" size="sm" aria-hidden="true" />
            </router-link>
          </aside>
        </div>
      </section>
      <a v-show="!scrolled" class="hero-scroll-cue" href="#gateway-intro" :aria-label="t('home.gatewayCatalog.scroll')">
        <svg viewBox="0 0 36 16" aria-hidden="true"><path d="m4 5 14 6 14-6" /></svg>
      </a>
    </main>

    <GatewayConstellation />
    <section id="desktop-client" v-desktop-light :aria-label="t('home.desktopClient')">
      <DesktopDemo />
    </section>
    <PriceComparison />
    <UsageExample id="usage-preview" />
    <ModelObservatory />
    <HomeFaq />
    <HomeClosing
      :authenticated="isAuthenticated"
      :dashboard-path="dashboardPath"
      :site-name="siteName"
      :legal-documents="footerLegalDocuments"
      @register="openAuthPanel"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { useAuthStore, useAppStore } from '@/stores'
import { usageAPI, type UserDashboardStats } from '@/api/usage'
import { formatCreditAmount } from '@/utils/credits'
import { useClipboard } from '@/composables/useClipboard'
import { toLegalDocumentLink, type LegalDocumentLink } from '@/utils/legalDocuments'
import AuthAccessPanel from '@/components/auth/AuthAccessPanel.vue'
import Icon from '@/components/icons/Icon.vue'
import GatewayConstellation from '@/components/home/landing/GatewayConstellation.vue'
import DesktopDemo from '@/components/home/landing/DesktopDemo.vue'
import PriceComparison from '@/components/home/landing/PriceComparison.vue'
import UsageExample from '@/components/home/landing/UsageExample.vue'
import ModelObservatory from '@/components/home/landing/ModelObservatory.vue'
import HomeFaq from '@/components/home/landing/HomeFaq.vue'
import HomeClosing from '@/components/home/landing/HomeClosing.vue'
import { vDesktopLight } from '@/components/home/landing/landingMotion'
import { sanitizeUrl } from '@/utils/url'
import PublicTopNav from './public/components/PublicTopNav.vue'
import PublicRevealBackdrop from './public/components/PublicRevealBackdrop.vue'

type AccountWorkbenchCard = {
  key: string
  label: string
  value: string
}

const props = withDefaults(defineProps<{
  authMode?: 'login' | 'register'
}>(), {
  authMode: 'register'
})

const { t } = useI18n()
const route = useRoute()
const activeHeroDescriptionIndex = ref(0)
const mobileAuthExpanded = ref(route.path === '/login' || route.path === '/register')
watch(() => route.path, path => { mobileAuthExpanded.value = path === '/login' || path === '/register' })
const scrolled = ref(false)
const syncScrollCue = () => { scrolled.value = window.scrollY > 0 }
const accountWorkbenchStats = ref<UserDashboardStats | null>(null)
const accountWorkbenchLoading = ref(false)
const accountWorkbenchError = ref(false)
let heroDescriptionTimer: number | undefined

const authStore = useAuthStore()
const appStore = useAppStore()
const { copied: apiEntryCopied, copyToClipboard } = useClipboard()
const authMode = computed(() => props.authMode)
const registrationEnabled = computed(() => appStore.cachedPublicSettings?.registration_enabled !== false)
const trustSignals = computed(() => [
  t('home.trustSignals.compatible'),
  t('home.trustSignals.routing'),
  t('home.trustSignals.traceable')
])

// Site settings - directly from appStore (already initialized from injected config)
const homeContent = computed(() => appStore.cachedPublicSettings?.home_content || '')
const shouldRenderCustomHomeContent = computed(() => route.path === '/home' && !!homeContent.value)
const siteName = computed(() => appStore.cachedPublicSettings?.site_name || appStore.siteName || 'Sub2API')
const publicApiEntryUrl = computed(() => resolvePublicApiEntryUrl(appStore.cachedPublicSettings?.api_base_url || appStore.apiBaseUrl || ''))
const announcementText = computed(() => appStore.cachedPublicSettings?.home_announcement_text?.trim())
const announcementUrl = computed(() => {
  const raw = appStore.cachedPublicSettings?.home_announcement_url?.trim() || ''
  if (!raw) return '#price-comparison'
  if (/^#[\w-]+$/.test(raw)) return raw
  if (/\s|\\/.test(raw)) return ''
  return sanitizeUrl(raw, { allowRelative: true })
})
const heroTitleTop = computed(() =>
  appStore.cachedPublicSettings?.home_hero_title_top?.trim() || t('home.heroTitleTop')
)
const heroTitleBottom = computed(() =>
  appStore.cachedPublicSettings?.home_hero_title_bottom?.trim() || t('home.heroTitleBottom')
)
const heroHeadline = computed(() => `${heroTitleTop.value} ${heroTitleBottom.value}`.trim())

const footerLegalDocuments = computed(() =>
  (appStore.cachedPublicSettings?.login_agreement_documents ?? [])
    .map(doc => toLegalDocumentLink(doc, {
      terms: t('home.footer.terms'),
      privacy: t('home.footer.privacy'),
      'usage-policy': t('home.footer.usagePolicy'),
      'supported-regions': t('home.footer.supportedRegions'),
      'service-specific-terms': t('home.footer.serviceSpecificTerms')
    }))
    .filter((doc): doc is LegalDocumentLink => doc !== null)
)

async function copyApiEntryUrl(): Promise<void> {
  await copyToClipboard(publicApiEntryUrl.value, t('home.apiEntryCopied'))
}

async function openAuthPanel(): Promise<void> {
  mobileAuthExpanded.value = true
  await nextTick()

  const panel = document.getElementById('home-auth-panel')
  panel?.scrollIntoView({
    behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth',
    block: 'center'
  })
  panel
    ?.querySelector<HTMLInputElement>('input:not([type="hidden"]):not(:disabled)')
    ?.focus({ preventScroll: true })
}

function trimTrailingSlash(value: string): string {
  return value.replace(/\/+$/, '')
}

function resolveCurrentOrigin(): string {
  if (typeof window === 'undefined' || !window.location?.origin) {
    return ''
  }

  return window.location.origin
}

function resolvePublicApiEntryUrl(value: string): string {
  const configured = value.trim()
  const origin = resolveCurrentOrigin()

  if (!configured) {
    return trimTrailingSlash(origin)
  }

  if (configured.startsWith('/') && origin) {
    return trimTrailingSlash(new URL(configured, origin).toString())
  }

  return trimTrailingSlash(configured)
}

function splitHeroSubtitles(value: string | null | undefined): string[] {
  return (value || '')
    .split(/\r?\n/)
    .map((text) => text.trim())
    .filter(Boolean)
}

const defaultHeroDescriptionTexts = computed(() => [
  t('home.heroDescription'),
  t('home.heroDescriptionAltModels'),
  t('home.heroDescriptionAltSupport')
].filter(Boolean))

const heroDescriptionTexts = computed(() => {
  const configured = splitHeroSubtitles(appStore.cachedPublicSettings?.home_hero_subtitles)
  return configured.length > 0 ? configured : defaultHeroDescriptionTexts.value
})

const heroDescriptionText = computed(() => {
  const descriptions = heroDescriptionTexts.value
  if (descriptions.length === 0) return ''
  return descriptions[activeHeroDescriptionIndex.value % descriptions.length]
})

// Check if homeContent is a URL (for iframe display)
const isHomeContentUrl = computed(() => {
  const content = homeContent.value.trim()
  return content.startsWith('http://') || content.startsWith('https://')
})

// Auth state
const isAuthenticated = computed(() => authStore.isAuthenticated)
const isAdmin = computed(() => authStore.isAdmin)
const dashboardPath = computed(() => (isAdmin.value ? '/admin/dashboard' : '/dashboard'))
const accountWorkbenchUserName = computed(() => (
  authStore.user?.username?.trim()
  || authStore.user?.email?.trim()
  || t('home.dashboard')
))
const accountWorkbenchBalance = computed(() => formatHomeCredit(authStore.user?.balance ?? 0))
const accountWorkbenchCards = computed<AccountWorkbenchCard[]>(() => {
  const stats = accountWorkbenchStats.value
  return [
    {
      key: 'total-tokens',
      label: t('home.accountWorkbench.totalTokens'),
      value: formatHomeNumber(stats?.total_tokens ?? 0),
    },
    {
      key: 'total-requests',
      label: t('home.accountWorkbench.totalRequests'),
      value: formatHomeNumber(stats?.total_requests ?? 0),
    },
    {
      key: 'total-cost',
      label: t('home.accountWorkbench.totalCost'),
      value: formatHomeCredit(stats?.total_actual_cost ?? 0),
    },
  ]
})

function formatHomeNumber(value: number | null | undefined): string {
  return new Intl.NumberFormat(undefined, {
    notation: Number(value) >= 10000 ? 'compact' : 'standard',
    maximumFractionDigits: Number(value) >= 10000 ? 1 : 0,
  }).format(Number(value) || 0)
}

function formatHomeCredit(value: number | null | undefined): string {
  return formatCreditAmount(value, {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  })
}

async function loadAccountWorkbench(): Promise<void> {
  if (!isAuthenticated.value || shouldRenderCustomHomeContent.value) {
    accountWorkbenchStats.value = null
    accountWorkbenchLoading.value = false
    accountWorkbenchError.value = false
    return
  }

  accountWorkbenchLoading.value = true
  accountWorkbenchError.value = false
  try {
    const [stats] = await Promise.all([
      usageAPI.getDashboardStats(),
      authStore.refreshUser().catch(() => undefined),
    ])
    accountWorkbenchStats.value = stats
  } catch (error) {
    console.error('Failed to load home account workbench:', error)
    accountWorkbenchError.value = true
  } finally {
    accountWorkbenchLoading.value = false
  }
}

// Initialize theme
function initTheme() {
  const savedTheme = localStorage.getItem('theme')
  if (savedTheme === 'dark') {
    document.documentElement.classList.add('dark')
  }
}

function startHeroDescriptionCarousel() {
  if (heroDescriptionTimer) {
    window.clearInterval(heroDescriptionTimer)
    heroDescriptionTimer = undefined
  }

  if (heroDescriptionTexts.value.length <= 1) return

  heroDescriptionTimer = window.setInterval(() => {
    const total = heroDescriptionTexts.value.length
    if (total <= 1) return
    activeHeroDescriptionIndex.value = (activeHeroDescriptionIndex.value + 1) % total
  }, 3600)
}

watch(heroDescriptionTexts, () => {
  activeHeroDescriptionIndex.value = 0
  startHeroDescriptionCarousel()
})

watch([isAuthenticated, shouldRenderCustomHomeContent], () => {
  void loadAccountWorkbench()
}, { immediate: true })

onMounted(() => {
  syncScrollCue()
  window.addEventListener('scroll', syncScrollCue, { passive: true })
  initTheme()

  // Check auth state
  authStore.checkAuth()

  // Ensure public settings are loaded (will use cache if already loaded from injected config)
  if (!appStore.publicSettingsLoaded) {
    appStore.fetchPublicSettings()
  }

  startHeroDescriptionCarousel()
})

onBeforeUnmount(() => {
  window.removeEventListener('scroll', syncScrollCue)
  if (heroDescriptionTimer) {
    window.clearInterval(heroDescriptionTimer)
    heroDescriptionTimer = undefined
  }
})
</script>

<style scoped>
@import './public/public-page.css';

.home-mimo-bg {
  background: #faf9f5;
}

.home-page-root {
  min-height: 100vh;
  min-height: 100svh;
  font-family: var(--public-font-sans);
  font-weight: 400;
  -webkit-font-smoothing: antialiased;
  text-rendering: geometricPrecision;
}

.home-main-stage {
  flex: 0 0 auto;
  display: grid;
  align-items: center;
  box-sizing: border-box;
  min-height: min(44rem, calc(82vh - 3.75rem));
  min-height: min(44rem, calc(82svh - 3.75rem));
}

.home-mimo-hero {
  position: relative;
  z-index: 1;
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(21rem, 28rem);
  align-items: center;
  justify-items: stretch;
  gap: clamp(2rem, 5vw, 4.5rem);
  width: min(100%, 76rem);
  min-height: auto;
  align-content: center;
  padding: clamp(3.2rem, 7.2vh, 4.8rem) 0 clamp(3.2rem, 7vh, 4.8rem);
  text-align: left;
}

.home-mimo-copy {
  display: grid;
  justify-items: start;
  min-width: 0;
}

.home-mimo-title {
  position: relative;
  display: grid;
  gap: 0.08em;
  margin-top: 0;
  max-width: 12em;
  color: #141413;
  font-family: var(--public-font-display);
  font-size: 4rem;
  font-weight: 760;
  line-height: 1.08;
  letter-spacing: 0;
  text-wrap: balance;
  word-break: keep-all;
}

.home-mimo-title-line {
  position: relative;
  display: block;
}

.home-mimo-title-line-sweep::after {
  content: attr(data-title);
  position: absolute;
  inset: 0;
  pointer-events: none;
  color: transparent;
  background:
    linear-gradient(
      105deg,
      rgba(20, 20, 19, 0) 0%,
      rgba(20, 20, 19, 0) 31%,
      rgba(204, 120, 92, 0.28) 39%,
      rgba(255, 248, 235, 0.98) 47%,
      rgba(255, 255, 255, 0.92) 50%,
      rgba(204, 120, 92, 0.72) 57%,
      rgba(20, 20, 19, 0) 68%,
      rgba(20, 20, 19, 0) 100%
    );
  background-size: 220% 100%;
  background-position: 132% 50%;
  background-clip: text;
  -webkit-background-clip: text;
  -webkit-text-fill-color: transparent;
  filter: drop-shadow(0 0 18px rgba(204, 120, 92, 0.18));
  opacity: 0;
  animation: home-title-light-sweep 10s cubic-bezier(0.45, 0, 0.2, 1) infinite;
}

@keyframes home-title-light-sweep {
  0%,
  12% {
    background-position: 132% 50%;
    opacity: 0;
  }

  20% {
    opacity: 1;
  }

  62% {
    background-position: -42% 50%;
    opacity: 1;
  }

  76%,
  100% {
    background-position: -42% 50%;
    opacity: 0;
  }
}

.home-mimo-description {
  display: grid;
  min-height: 3.9em;
  align-items: center;
  margin-top: 1.42rem;
  max-width: 55rem;
  color: #3d3d3a;
  font-size: 1.14rem;
  font-weight: 400;
  line-height: 1.7;
  text-wrap: balance;
}

.home-mimo-description-text {
  display: block;
}

.home-subtitle-slide-enter-active,
.home-subtitle-slide-leave-active {
  transition:
    opacity 320ms ease,
    transform 320ms ease,
    filter 320ms ease;
}

.home-subtitle-slide-enter-from {
  opacity: 0;
  filter: blur(3px);
  transform: translateY(0.45rem);
}

.home-subtitle-slide-leave-to {
  opacity: 0;
  filter: blur(3px);
  transform: translateY(-0.45rem);
}

.home-command-pill {
  display: inline-flex;
  width: min(100%, 36rem);
  min-height: 3.75rem;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  margin-top: 2.7rem;
  border: 1px solid #e6dfd8;
  border-radius: 8px;
  background: rgba(250, 249, 245, 0.82);
  padding: 0.45rem 1.25rem;
  color: #141413;
  cursor: pointer;
  font: inherit;
  text-align: left;
  box-shadow:
    inset 0 1px 0 rgba(255, 255, 255, 0.72),
    0 10px 24px rgba(20, 20, 19, 0.035);
}

.home-command-pill:hover {
  border-color: #cc785c;
  background: #fffaf5;
}

.home-command-pill:focus-visible {
  outline: 2px solid var(--public-ring);
  outline-offset: 3px;
}

.home-command-pill > span:first-child {
  color: #8e8b82;
  font-size: 0.76rem;
  font-weight: 500;
}

.home-command-pill code {
  min-width: 0;
  overflow: hidden;
  color: #141413;
  font-family: var(--public-font-mono);
  font-size: 0.9rem;
  font-weight: 500;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.home-command-copy-state {
  display: inline-flex;
  flex: 0 0 auto;
  align-items: center;
  gap: 0.34rem;
  color: #a9583e;
  font-size: 0.76rem;
  font-weight: 650;
  white-space: nowrap;
}

.home-mimo-actions {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-start;
  gap: 1.1rem;
  margin-top: 2rem;
}

.home-trust-signals {
  display: flex;
  flex-wrap: wrap;
  gap: 0.62rem 1rem;
  margin: 1.15rem 0 0;
  padding: 0;
  color: #504f49;
  font-size: 0.78rem;
  list-style: none;
}

.home-trust-signals li {
  display: inline-flex;
  align-items: center;
  gap: 0.32rem;
}

.home-trust-signals svg {
  color: #a9583e;
}

.home-auth-panel {
  width: min(100%, 28rem);
}

.home-account-column {
  display: grid;
  gap: 1rem;
  width: min(100%, 28rem);
  min-width: 0;
}

.home-account-workbench {
  position: relative;
  display: grid;
  width: min(100%, 28rem);
  min-height: 24rem;
  align-content: start;
  gap: 0.95rem;
  overflow: hidden;
  border: 1px solid rgba(216, 206, 194, 0.82);
  border-radius: 24px;
  background:
    radial-gradient(circle at 86% 10%, rgba(204, 120, 92, 0.14), rgba(204, 120, 92, 0) 12rem),
    linear-gradient(180deg, rgba(250, 249, 245, 0.78), rgba(239, 233, 222, 0.66)),
    rgba(250, 249, 245, 0.72);
  box-shadow:
    inset 0 1px 0 rgba(255, 255, 255, 0.72),
    0 26px 70px rgba(75, 52, 40, 0.11);
  padding: 1.35rem;
  backdrop-filter: blur(22px) saturate(1.08);
}

.home-account-workbench-header {
  display: grid;
  text-align: left;
}

.home-account-user-chip {
  display: inline-flex;
  min-width: 0;
  max-width: 100%;
  min-height: 2.15rem;
  width: fit-content;
  align-items: center;
  justify-content: center;
  border: 1px solid rgba(216, 206, 194, 0.82);
  border-radius: 999px;
  background: rgba(250, 249, 245, 0.68);
  color: #141413;
  font-size: 0.8rem;
  font-weight: 650;
  padding: 0.32rem 0.78rem;
  box-shadow:
    inset 0 1px 0 rgba(255, 255, 255, 0.72),
    0 8px 18px rgba(20, 20, 19, 0.04);
}

.home-account-user-chip span {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.home-account-balance-card {
  display: grid;
  gap: 0.55rem;
  border: 1px solid rgba(216, 206, 194, 0.88);
  border-radius: 18px;
  background:
    linear-gradient(135deg, rgba(255, 250, 245, 0.86), rgba(239, 233, 222, 0.7)),
    rgba(250, 249, 245, 0.74);
  padding: 1.15rem;
  box-shadow:
    inset 0 1px 0 rgba(255, 255, 255, 0.72),
    0 16px 32px rgba(20, 20, 19, 0.045);
}

.home-account-balance-card span,
.home-account-stat-card span {
  color: rgba(80, 75, 67, 0.7);
  font-size: 0.78rem;
  font-weight: 600;
  line-height: 1.4;
}

.home-account-balance-card strong {
  color: #141413;
  font-family: var(--public-font-display);
  font-size: 2.15rem;
  font-weight: 760;
  line-height: 1;
  letter-spacing: 0;
}

.home-account-stat-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 0.68rem;
}

.home-account-stat-card {
  display: grid;
  min-height: 5.8rem;
  align-content: space-between;
  gap: 0.6rem;
  border: 1px solid rgba(216, 206, 194, 0.72);
  border-radius: 15px;
  background: rgba(255, 250, 245, 0.52);
  padding: 0.82rem 0.72rem;
}

.home-account-stat-card strong {
  min-width: 0;
  overflow: hidden;
  color: #2a2924;
  font-family: var(--public-font-mono);
  font-size: 1rem;
  font-weight: 700;
  line-height: 1.2;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.home-account-workbench-state {
  min-height: 1.2rem;
  color: rgba(80, 75, 67, 0.62);
  font-size: 0.78rem;
  line-height: 1.5;
}

.home-account-workbench-state.is-error {
  color: #a9583e;
}

.home-account-workbench-link {
  display: inline-flex;
  min-height: 2.9rem;
  align-items: center;
  justify-content: center;
  gap: 0.48rem;
  margin-top: auto;
  border: 1px solid #141413;
  border-radius: 999px;
  background: #141413;
  color: #fffaf5;
  font-size: 0.92rem;
  font-weight: 650;
  text-decoration: none;
  transition:
    transform 150ms ease,
    background-color 150ms ease,
    border-color 150ms ease;
}

.home-account-workbench-link:hover {
  border-color: #2a2926;
  background: #2a2926;
  transform: translateY(-1px);
}

.home-account-workbench-link:focus-visible {
  outline: 2px solid var(--public-ring);
  outline-offset: 3px;
}

.home-account-workbench-link.is-dashboard {
  margin-top: 0;
  border-color: var(--public-border-strong);
  background: transparent;
  color: var(--public-text);
}

.home-account-workbench-link.is-dashboard:hover {
  background: var(--public-surface-hover);
}

.home-action-button {
  display: inline-flex;
  min-width: min(9.8rem, calc(100vw - 2rem));
  overflow: hidden;
  border: 1px solid #e6dfd8;
  border-radius: 999px;
  background: rgba(250, 249, 245, 0.68);
  color: #141413;
  cursor: pointer;
  font: inherit;
  text-decoration: none;
  transition:
    transform 120ms ease,
    border-color 120ms ease,
    background 120ms ease;
}

.home-action-button.is-primary {
  border-color: #141413;
  background: #141413;
  color: #fffaf5;
}

.home-action-button:hover {
  border-color: #d8cec2;
  background: #efe9de;
  transform: translateY(-1px);
}

.home-action-button.is-primary:hover {
  border-color: #2a2926;
  background: #2a2926;
}

.home-action-button:active {
  transform: translateY(1px);
}

.home-action-button:focus-visible {
  outline: 2px solid var(--public-ring);
  outline-offset: 3px;
}

.home-button-inner {
  display: inline-flex;
  min-height: 2.72rem;
  width: 100%;
  align-items: center;
  justify-content: center;
  gap: 0.52rem;
  padding: 0.58rem 1.22rem;
  font-weight: 500;
  letter-spacing: 0;
}

.home-button-icon {
  flex: 0 0 auto;
  color: currentColor;
  transition: transform 180ms ease;
}

.home-action-button:hover .home-button-icon {
  transform: translateX(2px);
}

@media (max-width: 640px) {
  .home-main-stage {
    align-items: center;
    min-height: auto;
  }

  .home-mimo-hero {
    display: grid;
    grid-template-columns: 1fr;
    width: min(100%, 34rem);
    min-height: auto;
    gap: 1.45rem;
    padding: 2.55rem 0 3rem;
    text-align: center;
  }

  .home-mimo-copy {
    justify-items: center;
  }

  .home-mimo-title {
    max-width: min(100%, 21rem);
    font-size: 2.55rem;
    line-height: 1.08;
    overflow-wrap: anywhere;
    word-break: normal;
  }

  .home-mimo-description {
    min-height: 4.9em;
    font-size: 1rem;
    line-height: 1.72;
  }

  .home-command-pill {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    justify-content: stretch;
    gap: 0.24rem 0.75rem;
    border-radius: 22px;
    padding: 0.72rem 0.9rem;
    text-align: left;
  }

  .home-command-pill > span:first-child {
    grid-column: 1 / -1;
  }

  .home-command-pill code {
    align-self: center;
  }

  .home-mimo-actions {
    width: 100%;
  }

  .home-action-button {
    width: 100%;
  }

  .home-trust-signals {
    justify-content: center;
    margin-top: 0.75rem;
  }

  .home-auth-panel:not(.is-mobile-open) {
    display: none;
  }

  .home-account-workbench {
    width: 100%;
    min-height: auto;
    border-radius: 20px;
    padding: 1.08rem;
  }

  .home-account-workbench-header {
    justify-items: center;
    text-align: center;
  }

  .home-account-balance-card {
    text-align: center;
  }

  .home-account-balance-card strong {
    font-size: 1.86rem;
  }

  .home-account-stat-grid {
    grid-template-columns: 1fr;
  }

  .home-account-stat-card {
    min-height: auto;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: center;
  }

  .home-account-stat-card strong {
    text-align: right;
  }

}

@media (max-width: 1023px) {
  .home-mimo-hero {
    grid-template-columns: 1fr;
    width: min(100%, 40rem);
    text-align: center;
  }

  .home-mimo-copy {
    justify-items: center;
  }

  .home-mimo-actions {
    justify-content: center;
  }
}

@media (prefers-reduced-motion: reduce) {
  .home-subtitle-slide-enter-active,
  .home-subtitle-slide-leave-active {
    transition: none;
  }

  .home-mimo-title-line-sweep::after {
    animation: none;
    opacity: 0;
  }
}

</style>

<style src="@/components/home/landing/landing.css"></style>
