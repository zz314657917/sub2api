<template>
  <section class="card" data-testid="managed-usdt" @keydown.enter="preventImplicitSubmit">
    <div class="flex items-center justify-between gap-3 border-b border-gray-100 px-6 py-4 dark:border-dark-700">
      <div>
        <h2 class="text-lg font-semibold text-gray-900 dark:text-white">{{ text('title') }}</h2>
        <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ text('intro') }}</p>
      </div>
      <button type="button" class="btn btn-secondary btn-sm" :disabled="busy" @click="load">
        {{ t('common.refresh') }}
      </button>
    </div>
    <div class="space-y-4 p-6">
      <p v-if="busy" role="status">{{ t('common.loading') }}</p>
      <template v-if="status">
        <div class="flex items-center justify-between gap-4">
          <div>
            <label class="input-label" for="managed-usdt-enabled">{{ text('enable') }}</label>
            <p class="text-sm text-gray-500 dark:text-gray-400" role="status">
              {{ status.enabled ? t('common.enabled') : t('common.disabled') }} · {{ statusLabel }}
            </p>
          </div>
          <Toggle
            id="managed-usdt-enabled"
            v-model="draft.enabled"
            :disabled="busy || (!status.available && !status.enabled)"
          />
        </div>
        <p v-if="status.reason" class="break-words text-sm text-amber-700 dark:text-amber-300">{{ status.reason }}</p>
        <p v-if="!status.available" class="text-sm text-amber-700 dark:text-amber-300">{{ text('unavailable') }}</p>
        <p v-if="!paymentEnabled" class="text-sm text-amber-700 dark:text-amber-300">{{ text('globalHint') }}</p>
        <fieldset v-if="status.available || status.configured" class="space-y-4" :disabled="busy || !status.available">
          <div class="grid gap-4 md:grid-cols-2">
            <div>
              <label class="input-label" for="managed-usdt-gateway">{{ text('gateway') }}</label>
              <input id="managed-usdt-gateway" v-model="draft.gateway" class="input" autocomplete="off" placeholder="https://pay.example.com" />
            </div>
            <div>
              <label class="input-label" for="managed-usdt-callback">{{ text('callback') }}</label>
              <input id="managed-usdt-callback" v-model="draft.callback" class="input" autocomplete="off" placeholder="https://www.example.com" />
            </div>
          </div>
          <div>
            <label class="input-label" for="managed-usdt-returns">{{ text('returns') }}</label>
            <textarea id="managed-usdt-returns" v-model="draft.returns" rows="2" class="input" placeholder="https://app.example.com" />
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ text('originHint') }}</p>
          </div>
          <div class="grid gap-4 md:grid-cols-3">
            <div>
              <label class="input-label" for="managed-usdt-network">{{ text('network') }}</label>
              <select id="managed-usdt-network" v-model="draft.network" class="input">
                <option v-for="(name, network) in networks" :key="network" :value="network">{{ name }}</option>
              </select>
            </div>
            <div class="md:col-span-2">
              <label class="input-label" for="managed-usdt-address">{{ text('address') }}</label>
              <input id="managed-usdt-address" v-model="draft.address" autocomplete="off" spellcheck="false" class="input font-mono" />
              <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ text('addressHint') }}</p>
            </div>
          </div>
        </fieldset>
        <div v-if="status.available || status.enabled" class="flex flex-wrap items-center justify-between gap-3">
          <span class="text-xs text-gray-500 dark:text-gray-400">{{ disabling ? text('disableHint') : text('saveHint') }}</span>
          <button
            type="button" class="btn btn-primary" data-testid="managed-usdt-save"
            :disabled="busy || (!disabling && (!draft.enabled || !status.available))"
            @click="review"
          >
            {{ disabling ? text('disable') : text('review') }}
          </button>
        </div>
      </template>
      <p v-if="error" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ error }}</p>
      <p v-if="saved" role="status" class="text-sm text-gray-600 dark:text-gray-300">{{ t('common.saved') }}</p>
    </div>
    <BaseDialog :show="!!pending" :title="text('review')" width="medium" @close="resetReview">
      <div v-if="pending" class="space-y-4 text-sm">
        <div v-if="changing && status" class="break-all rounded-lg bg-gray-100 p-3 dark:bg-dark-700">
          <p>{{ text('previous') }} · {{ networks[status.network] }}</p>
          <code>{{ status.address }}</code>
        </div>
        <div class="break-all rounded-lg border border-primary-500 p-3">
          <p>{{ text('destination') }} · {{ networks[pending.network] }}</p>
          <code>{{ pending.address }}</code>
        </div>
        <dl class="space-y-1 break-all">
          <dt class="font-medium">{{ text('gateway') }}</dt><dd>{{ pending.gateway_origin }}</dd>
          <dt class="font-medium">{{ text('callback') }}</dt><dd>{{ pending.callback_origin }}</dd>
          <dt class="font-medium">{{ text('returns') }}</dt>
          <dd v-if="!pending.return_origins.length">{{ text('mainOnly') }}</dd>
          <dd v-for="origin in pending.return_origins" :key="origin">{{ origin }}</dd>
        </dl>
        <label class="flex items-start gap-2">
          <input v-model="confirmed" type="checkbox" class="mt-1" />
          {{ text('confirm') }}
        </label>
        <label v-if="changing" class="flex items-start gap-2 text-amber-700 dark:text-amber-300">
          <input v-model="changeConfirmed" type="checkbox" class="mt-1" />
          {{ text('confirmChange') }}
        </label>
      </div>
      <template #footer>
        <button type="button" class="btn btn-secondary" @click="resetReview">{{ t('common.cancel') }}</button>
        <button type="button" class="btn btn-primary" :disabled="!canConfirm" @click="confirm">{{ text('apply') }}</button>
      </template>
    </BaseDialog>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminPaymentAPI, type ManagedUsdtNetwork, type ManagedUsdtStatus, type ManagedUsdtUpdate } from '@/api/admin/payment'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Toggle from '@/components/common/Toggle.vue'

defineProps<{ paymentEnabled: boolean }>()
const emit = defineEmits<{ saved: [] }>()
const { t } = useI18n()
const text = (key: string) => t(`admin.settings.payment.managedUsdt.${key}`)
const networks: Record<ManagedUsdtNetwork, string> = { trc20: 'TRC20 (TRON)', erc20: 'ERC20 (Ethereum)', bep20: 'BEP20 (BNB Smart Chain)' }
const status = ref<ManagedUsdtStatus>()
const busy = ref(false)
const saved = ref(false)
const error = ref('')
const draft = reactive({ enabled: false, gateway: '', callback: '', returns: '', network: 'trc20' as ManagedUsdtNetwork, address: '' })
const pending = ref<Extract<ManagedUsdtUpdate, { enabled: true }>>()
const confirmed = ref(false)
const changeConfirmed = ref(false)
const disabling = computed(() => status.value?.enabled && !draft.enabled)
const changing = computed(() => status.value?.configured && pending.value && (
  pending.value.network !== status.value.network || pending.value.address !== status.value.address
))
const canConfirm = computed(() => pending.value && !busy.value && confirmed.value && (!changing.value || changeConfirmed.value))
const statusLabel = computed(() => {
  if (!status.value?.configured) return text('notConfigured')
  return status.value.ready ? text('ready') : text('notReady')
})

// The surrounding settings form saves unrelated fields, not the managed gateway.
function preventImplicitSubmit(event: KeyboardEvent) {
  if (event.target instanceof HTMLInputElement) event.preventDefault()
}

function resetReview() {
  pending.value = undefined
  confirmed.value = false
  changeConfirmed.value = false
}

watch(draft, () => {
  resetReview()
  saved.value = false
  error.value = ''
}, { flush: 'sync' })

function setStatus(data: ManagedUsdtStatus) {
  status.value = data
  Object.assign(draft, {
    enabled: data.enabled, gateway: data.gateway_origin, callback: data.callback_origin,
    returns: (data.return_origins || []).join('\n'), network: data.network || 'trc20', address: data.address,
  })
}

async function load() {
  if (busy.value) return
  busy.value = true
  saved.value = false
  error.value = ''
  resetReview()
  try {
    setStatus((await adminPaymentAPI.getManagedUsdt()).data)
  } catch {
    error.value = text('loadError')
  } finally {
    busy.value = false
  }
}

function origin(value: string): string {
  const input = value.trim()
  if (!/^https:\/\/[a-z0-9.-]+(?::\d{1,5})?\/?$/i.test(input)) return ''
  try {
    const url = new URL(input)
    const labels = url.hostname.split('.')
    if (labels.length < 2 || /^\d+$/.test(labels[labels.length - 1]) || url.port === '0') return ''
    if (labels.some(label => !label || label.startsWith('-') || label.endsWith('-'))) return ''
    return url.origin
  } catch {
    return ''
  }
}

function review() {
  if (!status.value || busy.value) return
  saved.value = false
  error.value = ''
  resetReview()
  const { revision } = status.value
  if (disabling.value) return save({ revision, enabled: false })
  if (!status.value.available || !draft.enabled) return
  const gateway = origin(draft.gateway)
  const callback = origin(draft.callback)
  const returns = draft.returns.split('\n').filter(line => line.trim()).map(origin)
  if (!gateway || !callback || returns.includes('') || [callback, ...returns].some(site => new URL(site).hostname === new URL(gateway).hostname)) {
    error.value = text('invalidOrigin')
    return
  }
  const extraOrigins = [...new Set(returns.filter(site => site !== callback))]
  if (extraOrigins.length > 32) {
    error.value = text('tooManyReturns')
    return
  }
  const address = draft.address.trim()
  // The server also checks Base58Check / EIP-55 before applying the configuration.
  const valid = draft.network === 'trc20'
    ? /^T[1-9A-HJ-NP-Za-km-z]{33}$/.test(address)
    : /^0x[0-9a-fA-F]{40}$/.test(address) && !/^0x0+$/.test(address)
  if (!valid) {
    error.value = text('invalidAddress')
    return
  }
  pending.value = {
    revision, enabled: true, gateway_origin: gateway, callback_origin: callback,
    return_origins: extraOrigins,
    network: draft.network, address, usdt_only_confirmed: true,
  }
}

function confirm() {
  if (!pending.value || !canConfirm.value) return
  const update = pending.value
  if (changing.value) update.address_change_confirmed = true
  return save(update)
}

async function save(update: ManagedUsdtUpdate) {
  resetReview()
  busy.value = true
  try {
    setStatus((await adminPaymentAPI.updateManagedUsdt(update)).data)
    saved.value = true
    emit('saved')
  } catch (err) {
    const { reason, code, status } = (err || {}) as { reason?: string; code?: string; status?: number }
    const key = reason || code
    if (key === 'USDT_MANAGED_MODE_CONFLICT') error.value = text('disableManualFirst')
    else if (key === 'USDT_MANAGED_PENDING') error.value = text('pendingOrders')
    else if (status === 409 || key === 'USDT_MANAGED_CONFLICT') error.value = text('conflict')
    else if (status === 503 || key === 'USDT_MANAGED_UNAVAILABLE') error.value = text('unavailable')
    else if (status === 400 || key === 'USDT_MANAGED_INVALID') error.value = text('invalid')
    else error.value = text('saveError')
  } finally {
    busy.value = false
  }
}

onMounted(load)
</script>
