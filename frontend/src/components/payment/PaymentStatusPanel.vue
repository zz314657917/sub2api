<template>
  <div class="space-y-4">
    <!-- ═══ Terminal States: show result, user clicks to return ═══ -->

    <!-- Success -->
    <template v-if="outcome === 'success'">
      <div class="card p-6">
        <div class="flex flex-col items-center space-y-4 py-4">
          <div class="flex h-16 w-16 items-center justify-center rounded-full bg-[#7f9d8a]/15 dark:bg-[#7f9d8a]/15">
            <Icon name="check" size="lg" class="text-[#5f7f68] dark:text-[#9ab3a0]" />
          </div>
          <p class="text-lg font-bold text-gray-900 dark:text-white">{{ successTitle }}</p>
          <div v-if="paidOrder" class="w-full rounded-xl bg-gray-50 p-4 dark:bg-dark-800">
            <div class="space-y-2 text-sm">
              <div class="flex justify-between">
                <span class="text-gray-500 dark:text-gray-400">{{ t('payment.orders.orderId') }}</span>
                <span class="font-medium text-gray-900 dark:text-white">#{{ paidOrder.id }}</span>
              </div>
              <div v-if="paidOrder.out_trade_no" class="flex justify-between">
                <span class="text-gray-500 dark:text-gray-400">{{ t('payment.orders.orderNo') }}</span>
                <span class="font-medium text-gray-900 dark:text-white">{{ paidOrder.out_trade_no }}</span>
              </div>
              <div class="flex justify-between">
                <span class="text-gray-500 dark:text-gray-400">{{ t('payment.orders.amount') }}</span>
                <span class="font-medium text-gray-900 dark:text-white">{{ formatOrderAmount(paidOrder) }}</span>
              </div>
              <div class="flex justify-between">
                <span class="text-gray-500 dark:text-gray-400">{{ t('payment.orders.payAmount') }}</span>
                <span class="font-medium text-gray-900 dark:text-white">{{ formatGatewayAmount(paidOrder.pay_amount) }}</span>
              </div>
            </div>
          </div>
          <button class="btn btn-primary" @click="handleDone">{{ t('common.confirm') }}</button>
        </div>
      </div>
    </template>

    <!-- Cancelled -->
    <template v-else-if="outcome === 'cancelled'">
      <div class="card p-6">
        <div class="flex flex-col items-center space-y-4 py-4">
          <div class="flex h-16 w-16 items-center justify-center rounded-full bg-gray-100 dark:bg-dark-700">
            <svg class="h-8 w-8 text-gray-400 dark:text-gray-500" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2">
              <path stroke-linecap="round" stroke-linejoin="round" d="M6 18L18 6M6 6l12 12" />
            </svg>
          </div>
          <p class="text-lg font-bold text-gray-900 dark:text-white">{{ t('payment.qr.cancelled') }}</p>
          <p class="text-sm text-gray-500 dark:text-gray-400">{{ t(paymentType === 'usdt' ? 'payment.usdtStopTransfer' : 'payment.qr.cancelledDesc') }}</p>
          <button class="btn btn-primary" @click="handleDone">{{ t('common.confirm') }}</button>
        </div>
      </div>
    </template>

    <!-- Expired / Failed -->
    <template v-else-if="outcome === 'expired'">
      <div class="card p-6">
        <div class="flex flex-col items-center space-y-4 py-4">
          <div class="flex h-16 w-16 items-center justify-center rounded-full bg-orange-100 dark:bg-orange-900/30">
            <svg class="h-8 w-8 text-orange-500" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2">
              <path stroke-linecap="round" stroke-linejoin="round" d="M12 6v6h4.5m4.5 0a9 9 0 11-18 0 9 9 0 0118 0z" />
            </svg>
          </div>
          <p class="text-lg font-bold text-gray-900 dark:text-white">{{ t('payment.qr.expired') }}</p>
          <p class="text-sm text-gray-500 dark:text-gray-400">{{ t(paymentType === 'usdt' ? 'payment.usdtStopTransfer' : 'payment.qr.expiredDesc') }}</p>
          <button class="btn btn-primary" @click="handleDone">{{ t('common.confirm') }}</button>
        </div>
      </div>
    </template>

    <template v-else-if="outcome === 'payment_error'">
      <div class="card p-6 space-y-2 text-center text-sm text-red-600 dark:text-red-400">
          <p class="font-semibold">{{ t('payment.result.usdtFulfillmentErrorTitle') }}</p>
          <p>{{ t('payment.result.usdtFulfillmentError') }}</p>
        <p v-if="paidOrder?.out_trade_no" class="text-gray-600 dark:text-gray-300">
          {{ t('payment.result.usdtFulfillmentOrderHint', { orderNo: paidOrder.out_trade_no }) }}
        </p>
      </div>
    </template>

    <!-- ═══ Active States: QR or Popup waiting ═══ -->

    <!-- A USDT transfer is final once paid; keep checking fulfillment, never offer payment controls. -->
    <template v-else-if="paidProcessing || expiryChecking || awaitingOrderCheck">
      <div class="card p-6 text-center">
        <div class="mx-auto h-10 w-10 animate-spin rounded-full border-4 border-primary-500 border-t-transparent"></div>
        <p class="mt-4 text-sm text-gray-600 dark:text-gray-300">{{ t(paidProcessing ? 'payment.result.usdtPaidProcessing' : 'common.processing') }}</p>
        <p v-if="paidOrder?.out_trade_no" class="mt-2 text-xs text-gray-500 dark:text-gray-400">
          {{ t('payment.result.usdtFulfillmentOrderHint', { orderNo: paidOrder.out_trade_no }) }}
        </p>
      </div>
    </template>

    <template v-else-if="paymentType === 'usdt'">
      <iframe
        v-if="checkoutUrl"
        :src="checkoutUrl"
        :title="t('payment.usdtCashier')"
        class="block w-full rounded-xl border-0 bg-white"
        style="height: 62vh; max-height: 660px"
        sandbox="allow-scripts allow-same-origin"
        allow="clipboard-write"
        referrerpolicy="no-referrer"
      />
      <p class="text-center text-xs text-gray-500 dark:text-gray-400">{{ t('payment.usdtUnavailable') }}</p>
      <div class="flex items-center justify-between gap-3 text-sm">
        <span class="tabular-nums">{{ t('payment.qr.expiresIn') }} {{ countdownDisplay }}</span>
        <button class="btn btn-secondary w-full max-w-fit" :disabled="cancelling" @click="handleCancel">
          {{ cancelling ? t('common.processing') : t('payment.qr.cancelOrder') }}
        </button>
      </div>
    </template>

    <!-- QR Code Mode -->
    <template v-else-if="qrUrl">
      <div class="card p-6">
        <div class="flex flex-col items-center space-y-4">
          <p class="text-lg font-semibold text-gray-900 dark:text-white">{{ scanTitle }}</p>
          <div :class="['relative rounded-lg border-2 p-4', qrBorderClass]">
            <canvas ref="qrCanvas" class="mx-auto"></canvas>
            <!-- Brand logo overlay -->
            <div class="pointer-events-none absolute inset-0 flex items-center justify-center">
              <span :class="['rounded-full p-2 shadow ring-2 ring-white', qrLogoBgClass]">
                <img :src="isAlipay ? alipayIcon : wxpayIcon" alt="" class="h-5 w-5 brightness-0 invert" />
              </span>
            </div>
          </div>
          <p v-if="scanHint" class="text-center text-sm text-gray-500 dark:text-gray-400">{{ scanHint }}</p>
          <button v-if="payUrl" class="btn btn-secondary text-sm" @click="reopenPopup">
            {{ t('payment.qr.openPayWindow') }}
          </button>
        </div>
      </div>
      <div class="card p-4 text-center">
        <p class="text-sm text-gray-500 dark:text-gray-400">{{ t('payment.qr.expiresIn') }}</p>
        <p class="mt-1 text-2xl font-bold tabular-nums text-gray-900 dark:text-white">{{ countdownDisplay }}</p>
        <p class="mt-1 text-xs text-gray-400 dark:text-gray-500">{{ t('payment.qr.waitingPayment') }}</p>
      </div>
      <button class="btn btn-secondary w-full" :disabled="cancelling" @click="handleCancel">
        {{ cancelling ? t('common.processing') : t('payment.qr.cancelOrder') }}
      </button>
    </template>

    <!-- Waiting for Popup/Redirect Mode -->
    <template v-else>
      <div class="card p-6">
        <div class="flex flex-col items-center space-y-4 py-4">
          <div class="h-10 w-10 animate-spin rounded-full border-4 border-primary-500 border-t-transparent"></div>
          <p class="text-sm text-gray-500 dark:text-gray-400">{{ t('payment.qr.payInNewWindowHint') }}</p>
          <button v-if="payUrl" class="btn btn-secondary text-sm" @click="reopenPopup">
            {{ t('payment.qr.openPayWindow') }}
          </button>
        </div>
      </div>
      <div class="card p-4 text-center">
        <p class="mt-1 text-2xl font-bold tabular-nums text-gray-900 dark:text-white">{{ countdownDisplay }}</p>
        <p class="mt-1 text-xs text-gray-400 dark:text-gray-500">{{ t('payment.qr.waitingPayment') }}</p>
      </div>
      <button class="btn btn-secondary w-full" :disabled="cancelling" @click="handleCancel">
        {{ cancelling ? t('common.processing') : t('payment.qr.cancelOrder') }}
      </button>
    </template>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, watch, onUnmounted, nextTick } from 'vue'
import { useI18n } from 'vue-i18n'
import { usePaymentStore } from '@/stores/payment'
import { useAppStore } from '@/stores'
import { paymentAPI } from '@/api/payment'
import { extractApiErrorCode, extractI18nErrorMessage } from '@/utils/apiError'
import { getPaymentPopupFeatures } from '@/components/payment/providerConfig'
import { isUsdtCheckoutUrl } from '@/components/payment/paymentFlow'
import { formatPaymentAmount, normalizePaymentCurrency } from '@/components/payment/currency'
import { formatCreditAmount } from '@/utils/credits'
import type { PaymentOrder } from '@/types/payment'
import Icon from '@/components/icons/Icon.vue'
import QRCode from 'qrcode'
import alipayIcon from '@/assets/icons/alipay.svg'
import wxpayIcon from '@/assets/icons/wxpay.svg'

const props = defineProps<{
  orderId: number
  qrCode: string
  expiresAt: string
  paymentType: string
  payUrl?: string
  orderType?: string
  currency?: string
}>()

type PaymentOutcome = 'success' | 'cancelled' | 'expired' | 'payment_error'
type SettledOutcome = Exclude<PaymentOutcome, 'payment_error'>

const emit = defineEmits<{ done: []; success: []; settled: [outcome: SettledOutcome] }>()

const i18n = useI18n()
const { t } = i18n
const paymentStore = usePaymentStore()
const appStore = useAppStore()

const qrCanvas = ref<HTMLCanvasElement | null>(null)
const qrUrl = ref('')
const remainingSeconds = ref(0)
const cancelling = ref(false)
const paidOrder = ref<PaymentOrder | null>(null)
const paidProcessing = ref(false)
const expiryChecking = ref(false)
const awaitingOrderCheck = ref(false)
const checkoutUrl = ref('')
const paymentCurrency = computed(() => normalizePaymentCurrency(props.currency))
const localeCode = computed(() => {
  const raw = i18n.locale as unknown
  if (typeof raw === 'string') return raw
  if (raw && typeof raw === 'object' && 'value' in raw) {
    return String((raw as { value?: string }).value || '')
  }
  return undefined
})

// Terminal outcome: null = still active, 'success' | 'cancelled' | 'expired'
const outcome = ref<PaymentOutcome | null>(null)

let pollTimer: ReturnType<typeof setInterval> | null = null
let countdownTimer: ReturnType<typeof setInterval> | null = null
let verifyAttempts = 0
let lastVerifyAt = 0
let disposed = false
let orderGeneration = 0
let pollingGeneration: number | null = null
let pollingPromise: Promise<void> | null = null
let paymentUncertain = false

const VERIFY_RETRY_INTERVAL_MS = 15000
const VERIFY_RETRY_MAX_ATTEMPTS = 6

const isAlipay = computed(() => props.paymentType.includes('alipay'))
const isWxpay = computed(() => props.paymentType.includes('wxpay'))

const qrBorderClass = computed(() => {
  if (isAlipay.value) return 'border-[#00AEEF] bg-blue-50 dark:border-[#00AEEF]/70 dark:bg-blue-950/20'
  if (isWxpay.value) return 'border-[#2BB741] bg-green-50 dark:border-[#2BB741]/70 dark:bg-green-950/20'
  return 'border-gray-200 bg-white dark:border-dark-600 dark:bg-dark-800'
})

const qrLogoBgClass = computed(() => {
  if (isAlipay.value) return 'bg-[#00AEEF]'
  if (isWxpay.value) return 'bg-[#2BB741]'
  return 'bg-gray-400'
})

const scanTitle = computed(() => {
  if (isAlipay.value) return t('payment.qr.scanAlipay')
  if (isWxpay.value) return t('payment.qr.scanWxpay')
  return t('payment.qr.scanToPay')
})

const scanHint = computed(() => {
  if (isAlipay.value) return t('payment.qr.scanAlipayHint')
  if (isWxpay.value) return t('payment.qr.scanWxpayHint')
  return ''
})

const successTitle = computed(() => {
  if (props.orderType === 'subscription') return t('payment.result.subscriptionSuccess')
  if (props.orderType === 'group_buy') return t('payment.result.groupBuySuccess')
  return t('payment.result.success')
})

const countdownDisplay = computed(() => {
  const m = Math.floor(remainingSeconds.value / 60)
  const s = remainingSeconds.value % 60
  return m.toString().padStart(2, '0') + ':' + s.toString().padStart(2, '0')
})

function formatGatewayAmount(value: number): string {
  return formatPaymentAmount(value, paymentCurrency.value, localeCode.value)
}

function formatOrderAmount(order: PaymentOrder): string {
  return order.order_type === 'balance'
    ? formatCreditAmount(order.amount)
    : formatGatewayAmount(order.amount)
}

function isSuccessStatus(status: string | null | undefined): boolean {
  return props.paymentType === 'usdt'
    ? status === 'COMPLETED'
    : status === 'COMPLETED' || status === 'PAID' || status === 'RECHARGING'
}

type PaymentPollOutcome = PaymentOutcome | 'paid_processing'

function paymentStatusOutcome(order: PaymentOrder): PaymentPollOutcome | null {
  const status = String(order.status || '').trim().toUpperCase()
  if (isSuccessStatus(status)) return 'success'
  if (props.paymentType === 'usdt' && status === 'FAILED' && order.paid_at) return 'payment_error'
  if (props.paymentType === 'usdt' && (status === 'PAID' || status === 'RECHARGING')) return 'paid_processing'
  if (status === 'CANCELLED') return 'cancelled'
  if (status === 'EXPIRED' || status === 'FAILED') return 'expired'
  return null
}

function reopenPopup() {
  if (props.payUrl) {
    if (props.paymentType === 'usdt') return
    const win = window.open(props.payUrl, 'paymentPopup', getPaymentPopupFeatures())
    if (!win || win.closed) {
      window.location.href = props.payUrl
    }
  }
}

function setOutcome(next: PaymentOutcome) {
  if (outcome.value === next) return
  outcome.value = next
  if (next !== 'payment_error') emit('settled', next)
}

async function renderQR() {
  await nextTick()
  if (!qrCanvas.value) return
  if (!qrUrl.value) {
    const context = qrCanvas.value.getContext('2d')
    context?.clearRect(0, 0, qrCanvas.value.width, qrCanvas.value.height)
    return
  }
  await QRCode.toCanvas(qrCanvas.value, qrUrl.value, {
    width: 220, margin: 2,
    errorCorrectionLevel: 'M',
  })
}

async function tryRecoverPendingOrder(order: PaymentOrder, targetOrderId: number, targetGeneration: number): Promise<PaymentOrder> {
  if (!isWxpay.value) return order
  const outTradeNo = String(order.out_trade_no || '').trim()
  if (!outTradeNo) return order
  const normalizedStatus = String(order.status || '').trim().toUpperCase()
  if (normalizedStatus !== 'PENDING') return order
  const now = Date.now()
  if (verifyAttempts >= VERIFY_RETRY_MAX_ATTEMPTS || now - lastVerifyAt < VERIFY_RETRY_INTERVAL_MS) {
    return order
  }

  lastVerifyAt = now
  verifyAttempts += 1
  try {
    const result = await paymentAPI.verifyOrder(outTradeNo)
    return !disposed && props.orderId === targetOrderId && orderGeneration === targetGeneration ? result.data ?? order : order
  } catch {
    return order
  }
}

function pollStatus(): Promise<void> {
  if (!props.orderId || outcome.value) return Promise.resolve()
  const targetGeneration = orderGeneration
  if (pollingGeneration === targetGeneration) return pollingPromise ?? Promise.resolve()
  const targetOrderId = props.orderId
  pollingGeneration = targetGeneration
  const request = pollStatusForOrder(targetOrderId, targetGeneration).finally(() => {
    if (pollingGeneration === targetGeneration) {
      pollingGeneration = null
      pollingPromise = null
    }
  })
  pollingPromise = request
  return request
}

async function pollStatusForOrder(targetOrderId: number, targetGeneration: number): Promise<void> {
  let order: PaymentOrder | null = null
  try {
    order = await paymentStore.pollOrderStatus(targetOrderId, () => !disposed && props.orderId === targetOrderId && orderGeneration === targetGeneration)
  } catch {
    return
  }
  if (!order || disposed || props.orderId !== targetOrderId || orderGeneration !== targetGeneration) return
  order = await tryRecoverPendingOrder(order, targetOrderId, targetGeneration)
  if (disposed || props.orderId !== targetOrderId || orderGeneration !== targetGeneration) return
  if (props.paymentType === 'usdt') {
    if (order.id !== targetOrderId || order.payment_type !== 'usdt' || order.order_type !== 'balance') return
    const pending = order.status === 'PENDING' && !order.paid_at && remainingSeconds.value > 0
    // Never embed URLs or QR codes from the local recovery snapshot.
    const url = order.usdt_checkout_url || ''
    checkoutUrl.value = pending && isUsdtCheckoutUrl(url) ? url : ''
    if (pending) awaitingOrderCheck.value = false
  }
  const nextOutcome = paymentStatusOutcome(order)
  if (nextOutcome === 'paid_processing') {
    paymentUncertain = false
    paidProcessing.value = true
    expiryChecking.value = false
    paidOrder.value = order
    if (countdownTimer) { clearInterval(countdownTimer); countdownTimer = null }
    remainingSeconds.value = 0
    return
  }
  if (nextOutcome) {
    paymentUncertain = false
    expiryChecking.value = false
    cleanup()
    if (nextOutcome === 'success' || nextOutcome === 'payment_error') paidOrder.value = order
    setOutcome(nextOutcome)
    if (nextOutcome === 'success') emit('success')
  }
}

async function checkExpiry() {
  if (expiryChecking.value || outcome.value) return
  const targetOrderId = props.orderId
  const targetGeneration = orderGeneration
  expiryChecking.value = true
  await pollStatus()
  if (disposed || props.orderId !== targetOrderId || orderGeneration !== targetGeneration || outcome.value || paidProcessing.value || paymentUncertain) return
  expiryChecking.value = false
  setOutcome('expired')
  cleanup()
}

function startCountdown(seconds: number) {
  remainingSeconds.value = Math.max(0, seconds)
  const deadline = Date.now() + remainingSeconds.value * 1000
  if (remainingSeconds.value <= 0) { void checkExpiry(); return }
  countdownTimer = setInterval(() => {
    remainingSeconds.value = Math.max(0, Math.floor((deadline - Date.now()) / 1000))
    if (remainingSeconds.value <= 0) {
      if (countdownTimer) { clearInterval(countdownTimer); countdownTimer = null }
      void checkExpiry()
    }
  }, 1000)
}

async function handleCancel() {
  if (!props.orderId || cancelling.value) return
  cancelling.value = true
  const targetOrderId = props.orderId
  const targetGeneration = orderGeneration
  try {
    const response = await paymentAPI.cancelOrder(targetOrderId)
    if (disposed || props.orderId !== targetOrderId || orderGeneration !== targetGeneration || paidProcessing.value || outcome.value) return
    const cancelMessage = String(response?.data?.message || '').trim().toLowerCase()
    if (props.paymentType === 'usdt' && (!cancelMessage || cancelMessage === 'already_paid')) {
      paymentUncertain = true
      expiryChecking.value = true
      await pollStatus()
      return
    }
    cleanup()
    setOutcome('cancelled')
  } catch (err: unknown) {
    if (disposed || props.orderId !== targetOrderId || orderGeneration !== targetGeneration || paidProcessing.value || outcome.value) return
    if (props.paymentType === 'usdt' && ['INVALID_STATUS', 'already_paid'].includes(extractApiErrorCode(err) || '')) {
      paymentUncertain = true
      expiryChecking.value = true
      await pollStatus()
      return
    }
    appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error')))
  } finally {
    if (orderGeneration === targetGeneration) cancelling.value = false
  }
}

function handleDone() { cleanup(); emit('done') }

function cleanup() {
  if (pollTimer) { clearInterval(pollTimer); pollTimer = null }
  if (countdownTimer) { clearInterval(countdownTimer); countdownTimer = null }
}

watch(() => [props.orderId, props.qrCode, props.expiresAt, props.paymentType, props.payUrl, props.orderType, props.currency] as const, () => {
  orderGeneration += 1
  cleanup()
  outcome.value = null
  paidProcessing.value = false
  expiryChecking.value = false
  paymentUncertain = false
  cancelling.value = false
  pollingGeneration = null
  pollingPromise = null
  checkoutUrl.value = ''
  qrUrl.value = props.paymentType === 'usdt' ? '' : props.qrCode
  void renderQR()
  paidOrder.value = null
  verifyAttempts = 0
  lastVerifyAt = 0
  let nextSeconds = 30 * 60
  if (props.expiresAt) nextSeconds = Math.floor((new Date(props.expiresAt).getTime() - Date.now()) / 1000)
  awaitingOrderCheck.value = props.paymentType === 'usdt'
  startCountdown(nextSeconds)
  pollTimer = setInterval(pollStatus, 3000)
  if (awaitingOrderCheck.value) void pollStatus()
}, { immediate: true })
onUnmounted(() => {
  disposed = true
  cleanup()
})
</script>
