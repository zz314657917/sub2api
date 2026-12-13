<template>
  <BaseDialog :show="show" :title="t('dashboard.onboarding.setupTitle')" width="medium" @close="emit('skip')">
    <section class="key-row onboarding-key" data-testid="setup-key-state" aria-live="polite">
      <h3 class="step-title"><span aria-hidden="true">01</span>{{ t('dashboard.onboarding.yourDefaultKey') }}</h3>
      <div v-if="keyState === 'ready'" class="key-actions">
        <code>sk-••••</code>
        <button type="button" class="btn btn-secondary" data-testid="setup-copy" :disabled="copying" @click="copyDefaultKey">
          <Icon :name="copied ? 'check' : 'clipboard'" size="sm" />{{ t(copied ? 'dashboard.onboarding.keyCopied' : 'dashboard.onboarding.copyDefaultKey') }}
        </button>
      </div>
      <template v-else>
        <span>{{ t(`dashboard.onboarding.keyState.${keyState}`) }}</span>
        <button v-if="keyState === 'loading' || keyState === 'error'" type="button" class="btn btn-secondary" :disabled="keyState === 'loading'" @click="loadDefaultKey">
          {{ t(keyState === 'loading' ? 'dashboard.onboarding.loadingKey' : 'dashboard.onboarding.retryKey') }}
        </button>
        <button v-else type="button" class="btn btn-secondary" @click="emit('create')">{{ t('dashboard.onboarding.manageKey') }}</button>
      </template>
    </section>
    <section class="mt-5">
      <h3 class="step-title"><span aria-hidden="true">02</span>{{ t('dashboard.onboarding.chooseTool') }}</h3>
      <div class="tool-grid">
        <article>
          <h4><span class="tool-mark helper-mark" aria-hidden="true"><Icon name="bolt" size="md" /></span>{{ t('dashboard.onboarding.helperName') }}</h4>
          <div class="download-actions">
            <a :href="downloadUrl" download="落叶配置助手.exe" class="btn btn-secondary" data-testid="setup-download"><Icon name="download" size="sm" />{{ t('dashboard.onboarding.downloadHelper') }}</a>
          </div>
          <p>{{ t('dashboard.onboarding.helperInstructions') }}</p>
          <small data-testid="setup-download-warning">{{ t('dashboard.onboarding.helperWarning') }}</small>
        </article>
        <article>
          <h4><span class="tool-mark desktop-mark" aria-hidden="true"><Icon name="sparkles" size="md" /></span>{{ t('dashboard.onboarding.luoyeName') }}</h4>
          <div class="download-actions">
            <a href="/downloads/luoyeai-windows-x64.exe" download="LuoyeAI-0.9.1-Windows-x64-Setup.exe" class="btn btn-primary desktop-download"><Icon name="download" size="sm" />{{ t('dashboard.onboarding.downloadDesktop') }}</a>
          </div>
          <p>{{ t('dashboard.guide.connectHint') }}</p>
        </article>
      </div>
    </section>
    <p v-if="hasBenefit" class="benefit"><Icon name="gift" size="sm" />{{ benefitText }}</p>
    <template #footer>
      <div class="setup-footer"><div>
        <button type="button" @click="emit('tutorial')">{{ t('dashboard.onboarding.manualSetup') }}</button>
        <button type="button" @click="openSupportPopup">{{ t('dashboard.onboarding.joinGroup') }}</button>
      </div><button type="button" @click="emit('skip')">{{ t('dashboard.onboarding.skip') }}</button></div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import { keysAPI } from '@/api/keys'
import { useClipboard } from '@/composables/useClipboard'
import { openSupportPopup } from '@/utils/supportPopup'
import type { ApiKey } from '@/types'

const props = defineProps<{
  show: boolean
  hasApiKey?: boolean
  hasBenefit?: boolean
  benefitLabel?: string
  benefitRewardLabel?: string
  benefitKind?: 'reward' | 'trial' | 'wallet'
}>()
const emit = defineEmits<{
  (e: 'create'): void
  (e: 'tutorial'): void
  (e: 'skip'): void
}>()
const { t } = useI18n()
const { copyToClipboard } = useClipboard()
const downloadUrl = `${import.meta.env.BASE_URL}downloads/chatgpt-config-windows.exe`
const defaultKey = ref<ApiKey | null>(null)
const loadingKey = ref(false)
const loadFailed = ref(false)
const copied = ref(false)
const copying = ref(false)
const checkedAt = ref(Date.now())
let request: AbortController | null = null

const keyState = computed(() => {
  if (loadingKey.value) return 'loading'
  if (loadFailed.value) return 'error'
  const key = defaultKey.value
  if (!key) return 'error'
  if (key.status === 'inactive') return 'inactive'
  const expiresAt = key.expires_at ? Date.parse(key.expires_at) : null
  if (key.status === 'expired' || expiresAt !== null && (!Number.isFinite(expiresAt) || expiresAt <= checkedAt.value)) return 'expired'
  if (key.status === 'quota_exhausted' || key.quota > 0 && key.quota_used >= key.quota) return 'quota'
  return key.status === 'active' && key.key?.trim() ? 'ready' : 'error'
})
const benefitText = computed(() => {
  if (props.benefitKind === 'reward') {
    return t('dashboard.onboarding.setupReward', { amount: props.benefitLabel || t('dashboard.onboarding.rewardFallback') })
  }
  if (props.benefitKind === 'wallet') return t('dashboard.onboarding.setupWallet')
  return t('dashboard.onboarding.setupTrial')
})

async function loadDefaultKey() {
  if (!props.show) return
  request?.abort()
  const current = new AbortController()
  request = current
  defaultKey.value = null
  copied.value = false
  loadFailed.value = false
  loadingKey.value = true
  try {
    // Backend identifies the oldest ID as default; never guess from a key's name.
    const result = await keysAPI.list(1, 1, { sort_by: 'id', sort_order: 'asc' }, { signal: current.signal })
    if (current.signal.aborted || request !== current) return
    checkedAt.value = Date.now()
    defaultKey.value = result.items.find(key => key.is_default) || null
  } catch {
    if (!current.signal.aborted && request === current) loadFailed.value = true
  } finally {
    if (request === current) loadingKey.value = false
  }
}
async function copyDefaultKey() {
  checkedAt.value = Date.now()
  if (keyState.value !== 'ready' || !defaultKey.value || copying.value) return
  const current = defaultKey.value
  copying.value = true
  try {
    const success = await copyToClipboard(current.key, t('dashboard.onboarding.keyCopied'))
    if (props.show && defaultKey.value === current) copied.value = success
  } finally {
    copying.value = false
  }
}
watch(() => props.show, show => {
  if (show) void loadDefaultKey()
  else {
    request?.abort()
    request = null
    defaultKey.value = null
    copied.value = false
  }
}, { immediate: true })
onUnmounted(() => { request?.abort(); defaultKey.value = null })
</script>

<style scoped>
.key-actions { display: inline-flex; align-items: center; gap: .5rem; }
.step-title, .key-row, h4, .benefit, .setup-footer, .setup-footer > div { display: flex; align-items: center; gap: .6rem; }
.step-title, h4 { font-size: 1rem; font-weight: 650; }
.step-title span, .tool-mark { display: inline-grid; place-items: center; flex: none; border-radius: .55rem; }
.step-title span { width: 1.75rem; height: 1.75rem; background: var(--console-surface-soft, #f1ede8); font-size: .75rem; }
.key-row, .setup-footer, .setup-footer > div, .download-actions { flex-wrap: wrap; }
.key-row { padding-bottom: 1rem; border-bottom: 1px solid var(--console-border, #d7d2cb); }
.key-row code { padding: .35rem .6rem; border-radius: .4rem; background: var(--console-surface-soft, #f1ede8); letter-spacing: .06em; }
.tool-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: .65rem 1rem; margin-top: .8rem; }
article { display: grid; grid-template-rows: subgrid; grid-row: span 4; min-width: 0; padding: 1rem; border: 1px solid var(--console-border, #d7d2cb); border-radius: .85rem; }
.tool-mark { width: 2rem; height: 2rem; }
.helper-mark { color: #325e78; background: #dfeef6; }
.desktop-mark { color: #34654d; background: #e0efe5; }
article p, article small, .benefit, .setup-footer { color: var(--console-muted-strong, currentColor); font-size: .82rem; line-height: 1.55; }
article small { font-size: .74rem; }
.download-actions { display: flex; gap: .5rem; }
article .btn { align-self: start; justify-self: start; }
.benefit { margin-top: 1rem; }
.setup-footer { width: 100%; justify-content: space-between; }
.setup-footer button:hover { text-decoration: underline; }

/* BaseDialog teleports to body, outside the console shell's palette. */
.dark .step-title span,
.dark .key-row code {
  background: var(--console-control-surface-soft, #292621);
  color: var(--console-control-text, #f3efe7);
}
.dark .key-row,
.dark article { border-color: var(--console-control-border, #51493f); }
.dark article p,
.dark article small,
.dark .benefit,
.dark .setup-footer { color: var(--console-control-muted, #b9b3a8); }
.dark .helper-mark { color: #a8d2ea; background: #283a46; }
.dark .desktop-mark { color: #a9d8bb; background: #283d34; }
.dark .desktop-download {
  background: var(--console-control-accent, #e3a58c);
  border-color: var(--console-control-accent, #e3a58c);
  color: #141413;
}
.dark .desktop-download:hover { filter: brightness(1.08); }

@media (max-width: 639px) {
  .tool-grid { grid-template-columns: minmax(0, 1fr); }
  article { grid-template-rows: auto; grid-row: auto; gap: .6rem; }
}
</style>
