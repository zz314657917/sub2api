<template>
  <section class="dashboard-panel setup-guide" aria-labelledby="setup-guide-title">
    <header><h2 id="setup-guide-title">{{ t('dashboard.guide.title') }}</h2><RouterLink class="dashboard-inline-link" to="/tutorial/getting-started">{{ t('dashboard.guide.tutorial') }} →</RouterLink></header>
    <ol>
      <li>
        <span class="step-number" aria-hidden="true">1</span>
        <div class="flex flex-wrap items-baseline gap-x-2">
          <strong class="text-sm">{{ t('dashboard.onboarding.yourDefaultKey') }}</strong>
          <code>sk-••••</code>
          <button class="dashboard-inline-link" type="button" :disabled="loadingKey" :aria-label="t('dashboard.onboarding.copyDefaultKey')" @click="copyDefaultKey">{{ t(keyCopied ? 'dashboard.guide.copied' : 'common.copy') }}</button>
        </div>
      </li>
      <li>
        <span class="step-number" aria-hidden="true">2</span>
        <div>
          <strong class="text-sm">{{ t('dashboard.guide.connect') }}</strong>
          <div class="setup-options">
            <div class="setup-choice">
              <a class="setup-option" aria-describedby="setup-desktop-tip" href="/downloads/luoyeai-windows-x64.exe" download="LuoyeAI-0.9.1-Windows-x64-Setup.exe">
                <img src="/onboarding/luoyeai-logo.png" alt="" width="24" height="24" />
                {{ t('keys.downloadLuoyeAi') }}
              </a>
              <p id="setup-desktop-tip" role="tooltip">{{ t('dashboard.guide.desktopTip') }}</p>
            </div>
            <div class="setup-choice">
              <a class="setup-option" aria-describedby="setup-android-tip" href="/downloads/luoyeai-android-arm64.apk" download="LuoyeAI-0.1.8-Android-arm64.apk">
                <img src="/onboarding/luoyeai-logo.png" alt="" width="24" height="24" />
                {{ t('dashboard.guide.androidDownload') }}
              </a>
              <p id="setup-android-tip" role="tooltip">{{ t('dashboard.guide.androidTip') }}</p>
            </div>
            <div v-if="auth.user?.role !== 'admin'" class="setup-choice">
              <button type="button" class="setup-option" aria-describedby="setup-helper-tip" data-testid="quick-setup" @click="emit('setup')">
                <img src="/onboarding/config-helper-logo.png" alt="" width="24" height="24" />
                {{ t('dashboard.onboarding.helperName') }}
              </button>
              <p id="setup-helper-tip" role="tooltip">{{ t('dashboard.guide.helperTip') }}</p>
            </div>
          </div>
        </div>
      </li>
    </ol>
    <footer v-if="endpoint"><small>{{ t('dashboard.guide.endpoint') }}</small><div><code>{{ endpoint }}</code><button class="dashboard-inline-link" type="button" @click="copyToClipboard(endpoint)">{{ t(copied ? 'dashboard.guide.copied' : 'dashboard.guide.copy') }}</button></div></footer>
  </section>
</template>
<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { keysAPI } from '@/api/keys'
import { useI18n } from 'vue-i18n'
import { useClipboard } from '@/composables/useClipboard'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
const emit = defineEmits<{ setup: [] }>()
const { t } = useI18n()
const app = useAppStore()
const { copied, copyToClipboard } = useClipboard()
const auth = useAuthStore()
const { copied: keyCopied, copyToClipboard: copyKey } = useClipboard()
const loadingKey = ref(false)
let keyRequest: AbortController | undefined
onBeforeUnmount(() => keyRequest?.abort())
async function copyDefaultKey() {
  if (loadingKey.value) return
  const request = new AbortController()
  keyRequest = request
  loadingKey.value = true
  try {
    const result = await keysAPI.list(1, 1, { sort_by: 'id', sort_order: 'asc' }, { signal: request.signal })
    if (request.signal.aborted) return
    const key = result.items.find(item => item.is_default)?.key
    if (key) await copyKey(key, t('dashboard.onboarding.keyCopied'))
    else app.showError(t('common.copyFailed'))
  } catch {
    if (!request.signal.aborted) app.showError(t('common.copyFailed'))
  } finally {
    loadingKey.value = false
  }
}
const endpoint = computed(() => {
  try {
    const configured = app.cachedPublicSettings?.api_base_url?.trim() || ''
    const url = /^\/(?![\/\\])/.test(configured)
      ? new URL(configured, window.location.origin)
      : new URL(configured || window.location.origin)
    if (!['http:', 'https:'].includes(url.protocol) || url.username || url.password) return ''
    const base = url.origin + url.pathname.replace(/\/+$/, '')
    return base.endsWith('/v1') ? base : `${base}/v1`
  } catch { return '' }
})
</script>
<style scoped>
header, footer div { display: flex; align-items: baseline; justify-content: space-between; flex-wrap: wrap; gap: .4rem 1rem; }
h2 { font-size: .95rem; font-weight: 650; }
ol { margin: .65rem 0; }
li { display: flex; align-items: flex-start; gap: .7rem; padding: .6rem 0; }
li + li, footer { border-top: 1px solid var(--console-border); }
.step-number { display: grid; place-items: center; flex: none; width: 1.5rem; height: 1.5rem; border-radius: 50%; color: var(--console-accent); background: var(--console-surface-soft); font-size: .75rem; }
.setup-options { display: flex; flex-wrap: wrap; gap: .5rem; margin: .45rem 0; }
.setup-option { display: inline-flex; align-items: center; gap: .5rem; min-height: 2.6rem; padding: .35rem .75rem; border: 1px solid var(--console-border); border-radius: .55rem; background: var(--console-surface-soft); color: inherit; font-size: .85rem; font-weight: 600; text-align: start; }
.setup-choice { position: relative; max-width: 100%; }
.setup-choice [role="tooltip"] { margin-top: .3rem; max-width: 32ch; line-height: 1.55; }
@media (hover: hover) and (min-width: 640px) {
  .setup-choice [role="tooltip"] { display: none; position: absolute; inset-block-start: 100%; inset-inline-start: 0; z-index: 10; width: 100%; min-width: 10rem; margin: 0; padding: .55rem .7rem; border-radius: .55rem; background: var(--console-surface, #fff); color: var(--console-text, #38332e); box-shadow: 0 3px 16px #0002; }
  .setup-choice:hover [role="tooltip"], .setup-choice:focus-within [role="tooltip"] { display: block; }
}
.setup-option img { flex: none; width: 24px; height: 24px; object-fit: contain; }
.setup-option:hover, .setup-option:focus-visible { border-color: var(--console-accent); color: var(--console-accent); }
p, small { color: var(--console-muted-strong); font-size: .75rem; }
footer { padding-top: .55rem; } code { font-size: .8rem; overflow-wrap: anywhere; }
</style>
