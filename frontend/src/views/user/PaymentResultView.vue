<template>
  <div class="mc-pixel-grid flex min-h-screen items-center justify-center bg-primary-50 px-4 dark:bg-dark-950">
    <div class="w-full max-w-md space-y-6">
      <!-- Loading -->
      <div v-if="loading" class="flex items-center justify-center py-20">
        <div class="h-8 w-8 animate-spin rounded-full border-4 border-[#cc785c] border-t-transparent"></div>
      </div>
      <template v-else>
        <!-- Status Icon -->
        <div class="text-center">
          <div v-if="isSuccess"
            class="mx-auto flex h-20 w-20 items-center justify-center rounded-full bg-[#9ab3a0]/20 dark:bg-[#9ab3a0]/10">
            <svg class="h-10 w-10 text-[#5f7f68] dark:text-[#9ab3a0]" fill="none" viewBox="0 0 24 24" stroke="currentColor"
              stroke-width="2">
              <path stroke-linecap="round" stroke-linejoin="round" d="M5 13l4 4L19 7" />
            </svg>
          </div>
          <div v-else-if="isPending"
            class="mx-auto flex h-20 w-20 items-center justify-center rounded-full bg-yellow-100 dark:bg-yellow-900/30">
            <div class="h-10 w-10 animate-spin rounded-full border-4 border-yellow-500 border-t-transparent"></div>
          </div>
          <div v-else
            class="mx-auto flex h-20 w-20 items-center justify-center rounded-full bg-red-100 dark:bg-red-900/30">
            <svg class="h-10 w-10 text-red-500" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2">
              <path stroke-linecap="round" stroke-linejoin="round" d="M6 18L18 6M6 6l12 12" />
            </svg>
          </div>
          <h2 class="mt-4 text-2xl font-bold text-gray-900 dark:text-white">
            {{ statusTitle }}
          </h2>
          <p v-if="isPending" class="mt-2 text-sm text-gray-500 dark:text-gray-400">
            {{ t(isUSDTProcessing ? 'payment.result.usdtPaidProcessing' : 'payment.result.processingHint') }}
          </p>
          <p v-if="isUSDTFulfillmentError" class="mt-2 text-sm text-red-600 dark:text-red-400">
            {{ t('payment.result.usdtFulfillmentError') }}
          </p>
          <p v-if="isUSDTFulfillmentError && order?.out_trade_no" class="mt-1 text-sm text-gray-600 dark:text-gray-300">
            {{ t('payment.result.usdtFulfillmentOrderHint', { orderNo: order.out_trade_no }) }}
          </p>
          <p v-if="order && isUSDTOrder(order) && ['CANCELLED', 'EXPIRED'].includes(displayOrderStatus(order.status))" class="mt-2 text-sm text-gray-500 dark:text-gray-400">
            {{ t('payment.usdtStopTransfer') }}
          </p>
        </div>
        <!-- Order Info -->
        <div v-if="order" class="card p-5">
          <div class="space-y-3 text-sm">
            <div v-if="hasOrderId(order)" class="flex justify-between">
              <span class="text-gray-500 dark:text-gray-400">{{ t('payment.orders.orderId') }}</span>
              <span class="font-medium text-gray-900 dark:text-white">#{{ order.id }}</span>
            </div>
            <div v-if="order.out_trade_no" class="flex justify-between">
              <span class="text-gray-500 dark:text-gray-400">{{ t('payment.orders.orderNo') }}</span>
              <span class="font-medium text-gray-900 dark:text-white">{{ order.out_trade_no }}</span>
            </div>
            <div v-if="hasAmountFields(order)" class="flex justify-between">
              <span class="text-gray-500 dark:text-gray-400">{{ t('payment.orders.baseAmount') }}</span>
              <span class="font-medium text-gray-900 dark:text-white">{{ formatGatewayAmount(baseAmount) }}</span>
            </div>
            <div v-if="hasAmountFields(order) && order.fee_rate > 0" class="flex justify-between">
              <span class="text-gray-500 dark:text-gray-400">{{ t('payment.orders.fee') }} ({{ order.fee_rate }}%)</span>
              <span class="font-medium text-gray-900 dark:text-white">{{ formatGatewayAmount(feeAmount) }}</span>
            </div>
            <div v-if="hasAmountFields(order)" class="flex justify-between">
              <span class="text-gray-500 dark:text-gray-400">{{ t('payment.orders.payAmount') }}</span>
              <span class="font-bold text-primary-600 dark:text-primary-400">{{ formatGatewayAmount(order.pay_amount) }}</span>
            </div>
            <div v-if="hasAmountFields(order) && order.amount !== order.pay_amount" class="flex justify-between">
              <span class="text-gray-500 dark:text-gray-400">{{ t('payment.orders.creditedAmount') }}</span>
              <span class="font-medium text-gray-900 dark:text-white">{{ formatOrderAmount(order) }}</span>
            </div>
            <div v-if="hasPaymentType(order)" class="flex justify-between">
              <span class="text-gray-500 dark:text-gray-400">{{ t('payment.orders.paymentMethod') }}</span>
              <span class="font-medium text-gray-900 dark:text-white">{{ t(paymentMethodI18nKey(order.payment_type), normalizedOrderPaymentType(order.payment_type)) }}</span>
            </div>
            <div class="flex justify-between">
              <span class="text-gray-500 dark:text-gray-400">{{ t('payment.orders.status') }}</span>
              <OrderStatusBadge :status="displayOrderStatus(order.status)" :fulfillment-failed="isUSDTFulfillmentError" />
            </div>
          </div>
        </div>
        <!-- EasyPay return info (when no order loaded) -->
        <div v-else-if="returnInfo" class="card p-5">
          <div class="space-y-3 text-sm">
            <div v-if="returnInfo.outTradeNo" class="flex justify-between">
              <span class="text-gray-500 dark:text-gray-400">{{ t('payment.orders.orderId') }}</span>
              <span class="font-medium text-gray-900 dark:text-white">{{ returnInfo.outTradeNo }}</span>
            </div>
            <div v-if="returnInfo.money" class="flex justify-between">
              <span class="text-gray-500 dark:text-gray-400">{{ t('payment.orders.payAmount') }}</span>
              <span class="font-medium text-gray-900 dark:text-white">{{ formatGatewayAmount(Number(returnInfo.money) || 0) }}</span>
            </div>
            <div v-if="returnInfo.type" class="flex justify-between">
              <span class="text-gray-500 dark:text-gray-400">{{ t('payment.orders.paymentMethod') }}</span>
              <span class="font-medium text-gray-900 dark:text-white">{{ t(paymentMethodI18nKey(returnInfo.type), normalizedOrderPaymentType(returnInfo.type)) }}</span>
            </div>
          </div>
        </div>
        <!-- Actions -->
        <div class="flex gap-3">
          <button v-if="!isUSDTFulfillmentError && !isUSDTProcessing && !usdtRecoveryUnverified" class="btn btn-secondary flex-1" @click="router.push('/purchase')">{{ t('payment.result.backToRecharge') }}</button>
          <button class="btn btn-primary flex-1" :class="{ 'w-full': isUSDTFulfillmentError || isUSDTProcessing || usdtRecoveryUnverified }" @click="router.push('/orders')">{{ t('payment.result.viewOrders') }}</button>
        </div>
      </template>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onBeforeUnmount, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import OrderStatusBadge from '@/components/payment/OrderStatusBadge.vue'
import {
  PAYMENT_RECOVERY_STORAGE_KEY,
  clearPaymentRecoverySnapshot,
  matchesPaymentRecoveryOrder,
  readPaymentRecoverySnapshot,
} from '@/components/payment/paymentFlow'
import { usePaymentStore } from '@/stores/payment'
import { useAuthStore } from '@/stores/auth'
import { paymentAPI } from '@/api/payment'
import type { PublicOrderVerifyResult } from '@/api/payment'
import type { OrderStatus, PaymentOrder } from '@/types/payment'
import { formatPaymentAmount, inferPaymentPrincipal, normalizePaymentCurrency, paymentCurrencyFractionDigits } from '@/components/payment/currency'
import { formatCreditAmount } from '@/utils/credits'
import { normalizePaymentMethodForDisplay, paymentMethodI18nKey } from './paymentUx'

const i18n = useI18n()
const { t } = i18n
const route = useRoute()
const router = useRouter()
const paymentStore = usePaymentStore()
const authStore = useAuthStore()

type ResolvedOrder = PaymentOrder | PublicOrderVerifyResult

const order = ref<ResolvedOrder | null>(null)
const loading = ref(true)
const currency = ref('CNY')

interface ReturnInfo {
  outTradeNo: string
  money: string
  type: string
  tradeStatus: string
}
const returnInfo = ref<ReturnInfo | null>(null)

const SUCCESS_STATUSES = new Set(['COMPLETED', 'PAID', 'RECHARGING'])
const PENDING_STATUSES = new Set(['PENDING', 'CREATED', 'WAITING', 'PROCESSING'])
const STATUS_REFRESH_INTERVAL_MS = 2000
const STATUS_REFRESH_MAX_ATTEMPTS = 15

let statusRefreshTimer: ReturnType<typeof setTimeout> | null = null
let disposed = false
let userBalanceRefreshStarted = false
const refreshAttempts = ref(0)
const usdtRecoveryUnverified = ref(false)
const isActive = () => !disposed

/** Subscription and group-buy order.amount is the principal; balance amount is credited currency, not the charge principal. */
const baseAmount = computed(() => {
  if (!hasAmountFields(order.value)) return 0
  const feeRate = Number(order.value.fee_rate) || 0
  if (feeRate <= 0) return order.value.pay_amount
  if (order.value.order_type !== 'balance') return order.value.amount

  // Balance amount may include a multiplier/bonus; infer the unique principal from the persisted total.
  return inferPaymentPrincipal(order.value.pay_amount, feeRate, currency.value)
})

/** Fee display is derived from the charged amount in the order's payment currency. */
const feeAmount = computed(() => {
  if (!hasAmountFields(order.value)) return 0
  const feeRate = Number(order.value.fee_rate) || 0
  if (feeRate <= 0) return 0
  const scale = 10 ** paymentCurrencyFractionDigits(currency.value)
  return Math.round((order.value.pay_amount - baseAmount.value) * scale) / scale
})

const localeCode = computed(() => {
  const raw = i18n.locale as unknown
  if (typeof raw === 'string') return raw
  if (raw && typeof raw === 'object' && 'value' in raw) {
    return String((raw as { value?: string }).value || '')
  }
  return undefined
})

const isSuccess = computed(() => {
  return isSuccessStatus(order.value)
})

const isPending = computed(() => {
  return isPendingStatus(order.value)
})

const isUSDTProcessing = computed(() => hasPendingFulfillment(order.value))

const isUSDTFulfillmentError = computed(() => {
  const resolved = order.value
  if (!resolved || normalizeOrderStatus(resolved.status) !== 'FAILED') return false
  if ('fulfillment_failed' in resolved && resolved.fulfillment_failed === true) return true
  return isUSDTOrder(resolved) && 'paid_at' in resolved && Boolean((resolved as PaymentOrder).paid_at)
})

const statusTitle = computed(() => {
  if (isSuccess.value) {
    return t('payment.result.success')
  }
  if (isPending.value) {
    return t('payment.result.processing')
  }
  if (isUSDTFulfillmentError.value) {
    return t('payment.result.usdtFulfillmentErrorTitle')
  }
  return t('payment.result.failed')
})

function normalizedOrderPaymentType(paymentType: string): string {
  return normalizePaymentMethodForDisplay(paymentType || '') || paymentType || ''
}

function formatGatewayAmount(value: number): string {
  return formatPaymentAmount(value, currency.value, localeCode.value)
}

function formatOrderAmount(nextOrder: PaymentOrder): string {
  return nextOrder.order_type === 'balance'
    ? formatCreditAmount(nextOrder.amount)
    : formatGatewayAmount(nextOrder.amount)
}

function setResolvedOrder(nextOrder: ResolvedOrder | null): void {
  order.value = nextOrder
  if (nextOrder) {
    usdtRecoveryUnverified.value = false
    clearRecoverySnapshotForTerminalStatus(nextOrder)
  }
  if (nextOrder && 'currency' in nextOrder && nextOrder.currency) {
    currency.value = normalizePaymentCurrency(nextOrder.currency)
  }
  refreshUserBalanceForSuccessfulOrder(nextOrder)
}

function refreshUserBalanceForSuccessfulOrder(nextOrder: ResolvedOrder | null): void {
  if (!nextOrder || userBalanceRefreshStarted || !isSuccessStatus(nextOrder)) {
    return
  }
  if ('order_type' in nextOrder && nextOrder.order_type !== 'balance') {
    return
  }

  userBalanceRefreshStarted = true
  void authStore.refreshUser().catch(() => {
    // The order result remains authoritative even if refreshing profile data fails.
  })
}

function hasOrderId(nextOrder: ResolvedOrder | null): nextOrder is PaymentOrder {
  return !!nextOrder && 'id' in nextOrder && typeof nextOrder.id === 'number'
}

function hasAmountFields(nextOrder: ResolvedOrder | null): nextOrder is PaymentOrder {
  return !!nextOrder
    && 'pay_amount' in nextOrder
    && typeof nextOrder.pay_amount === 'number'
    && 'amount' in nextOrder
    && typeof nextOrder.amount === 'number'
}

function hasPaymentType(nextOrder: ResolvedOrder | null): nextOrder is PaymentOrder {
  return !!nextOrder && 'payment_type' in nextOrder && typeof nextOrder.payment_type === 'string' && nextOrder.payment_type.trim() !== ''
}

function normalizeOrderStatus(status: string | null | undefined): string {
  return String(status || '').trim().toUpperCase()
}

function displayOrderStatus(status: string): OrderStatus {
  return normalizeOrderStatus(status) as OrderStatus
}

function isUSDTOrder(nextOrder: ResolvedOrder | null): boolean {
  return hasPaymentType(nextOrder) && nextOrder.payment_type === 'usdt'
}

function isSuccessStatus(nextOrder: ResolvedOrder | null): boolean {
  const status = normalizeOrderStatus(nextOrder?.status)
  if (hasPendingFulfillment(nextOrder)) return false
  return isUSDTOrder(nextOrder) ? status === 'COMPLETED' : SUCCESS_STATUSES.has(status)
}

function hasPendingFulfillment(nextOrder: ResolvedOrder | null): boolean {
  if (nextOrder && 'fulfillment_pending' in nextOrder && nextOrder.fulfillment_pending === true) return true
  const status = normalizeOrderStatus(nextOrder?.status)
  return isUSDTOrder(nextOrder) && (status === 'PAID' || status === 'RECHARGING')
}

function isPendingStatus(nextOrder: ResolvedOrder | null): boolean {
  const status = normalizeOrderStatus(nextOrder?.status)
  return hasPendingFulfillment(nextOrder) || PENDING_STATUSES.has(status)
}

function readRouteQueryString(key: string): string {
  const value = route.query[key]
  if (Array.isArray(value)) {
    return typeof value[0] === 'string' ? value[0] : ''
  }
  return typeof value === 'string' ? value : ''
}

function restoreRecoverySnapshot(context: {
  resumeToken: string
  routeOrderId: number
  routeOutTradeNo: string
}) {
  if (typeof window === 'undefined') {
    return null
  }

  const rawSnapshot = window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)
  if (!rawSnapshot) {
    return null
  }

  if (context.resumeToken) {
    return readPaymentRecoverySnapshot(rawSnapshot, {
      resumeToken: context.resumeToken,
    })
  }

  if (!context.routeOrderId && !context.routeOutTradeNo) {
    return null
  }

  const restored = readPaymentRecoverySnapshot(rawSnapshot)
  if (!restored) {
    return null
  }

  if (context.routeOrderId > 0 && restored.orderId !== context.routeOrderId) {
    return null
  }

  if (context.routeOutTradeNo && restored.outTradeNo !== context.routeOutTradeNo) {
    return null
  }

  return restored
}

async function resolveOrderFromResumeToken(resumeToken: string): Promise<ResolvedOrder | null> {
  try {
    const result = await paymentAPI.resolveOrderPublicByResumeToken(resumeToken)
    return result.data
  } catch (_err: unknown) {
    return null
  }
}

async function resolveOrderFromOutTradeNo(outTradeNo: string): Promise<ResolvedOrder | null> {
  try {
    const result = await paymentAPI.verifyOrder(outTradeNo)
    return result.data
  } catch (_err: unknown) {
    if (!isActive()) return null
    try {
      const result = await paymentAPI.verifyOrderPublic(outTradeNo)
      return result.data
    } catch (_innerErr: unknown) {
      return null
    }
  }
}

function clearStatusRefreshTimer(): void {
  if (statusRefreshTimer !== null) {
    clearTimeout(statusRefreshTimer)
    statusRefreshTimer = null
  }
}

function clearRecoverySnapshotForTerminalStatus(nextOrder: ResolvedOrder): void {
  const status = normalizeOrderStatus(nextOrder.status)
  if (!status || (PENDING_STATUSES.has(status) && !hasPendingFulfillment(nextOrder)) || typeof window === 'undefined') return

  // Another checkout may have replaced the snapshot while this request was in flight.
  const storage = window.localStorage
  const current = readPaymentRecoverySnapshot(storage.getItem(PAYMENT_RECOVERY_STORAGE_KEY))
  if (current && matchesPaymentRecoveryOrder(current, {
    orderId: hasOrderId(nextOrder) ? nextOrder.id : undefined,
    outTradeNo: nextOrder.out_trade_no,
  })) {
    clearPaymentRecoverySnapshot(storage, PAYMENT_RECOVERY_STORAGE_KEY)
  }
}

function scheduleStatusRefresh(refreshOrder: (() => Promise<ResolvedOrder | null>) | null): void {
  clearStatusRefreshTimer()
  if (!isActive() || !refreshOrder || !isPending.value || refreshAttempts.value >= STATUS_REFRESH_MAX_ATTEMPTS) {
    return
  }

  statusRefreshTimer = setTimeout(async () => {
    statusRefreshTimer = null
    if (!isActive()) return
    refreshAttempts.value += 1
    const refreshedOrder = await refreshOrder()
    if (!isActive()) return
    if (refreshedOrder) {
      setResolvedOrder(refreshedOrder)
    }

    if (isPendingStatus(order.value)) {
      scheduleStatusRefresh(refreshOrder)
    }
  }, STATUS_REFRESH_INTERVAL_MS)
}

onMounted(async () => {
  const resumeToken = readRouteQueryString('resume_token')
  const routeOrderId = Number(readRouteQueryString('order_id')) || 0
  let outTradeNo = readRouteQueryString('out_trade_no')
  let orderId = 0
  let resumeTokenLookupFailed = false

  const restored = restoreRecoverySnapshot({
    resumeToken,
    routeOrderId,
    routeOutTradeNo: outTradeNo,
  })
  if (restored?.orderId) {
    orderId = restored.orderId
  }
  usdtRecoveryUnverified.value = restored?.paymentType === 'usdt'
  if (restored?.currency) {
    currency.value = normalizePaymentCurrency(restored.currency)
  }
  if (!outTradeNo && restored?.outTradeNo) {
    outTradeNo = restored.outTradeNo
  }

  if (resumeToken) {
    const resolvedOrder = await resolveOrderFromResumeToken(resumeToken)
    if (!isActive()) return
    if (resolvedOrder) {
      setResolvedOrder(resolvedOrder)
      if (!orderId) {
        orderId = hasOrderId(resolvedOrder) ? resolvedOrder.id : 0
      }
    } else if (routeOrderId > 0) {
      resumeTokenLookupFailed = true
      orderId = routeOrderId
    } else {
      resumeTokenLookupFailed = true
    }
  } else if (routeOrderId > 0) {
    orderId = routeOrderId
  }

  const hasLegacyFallbackContext = readRouteQueryString('trade_status').trim() !== ''
  const shouldUsePublicOutTradeNo = outTradeNo !== '' && (hasLegacyFallbackContext || routeOrderId > 0 || orderId > 0)

  if (!order.value && orderId && (!resumeToken || routeOrderId > 0)) {
    const foundOrder = await paymentStore.pollOrderStatus(orderId, isActive)
    if (!isActive()) return
    if (foundOrder) setResolvedOrder(foundOrder)
  }

  if (!order.value && shouldUsePublicOutTradeNo && (!resumeToken || resumeTokenLookupFailed)) {
    const legacyOrder = await resolveOrderFromOutTradeNo(outTradeNo)
    if (!isActive()) return
    if (legacyOrder) {
      setResolvedOrder(legacyOrder)
      if (!orderId) {
        orderId = hasOrderId(legacyOrder) ? legacyOrder.id : 0
      }
    }
  }

  if (!order.value && !orderId && outTradeNo && hasLegacyFallbackContext) {
    returnInfo.value = {
      outTradeNo,
      money: String(route.query.money || ''),
      type: String(route.query.type || ''),
      tradeStatus: String(route.query.trade_status || ''),
    }
  }

  const refreshOrder = async (): Promise<ResolvedOrder | null> => {
    if (!isActive()) return null
    if (resumeToken) {
      const resolvedOrder = await resolveOrderFromResumeToken(resumeToken)
      if (!isActive()) return null
      if (resolvedOrder) return resolvedOrder
    }

    if (orderId) {
      return paymentStore.pollOrderStatus(orderId, isActive)
    }

    return shouldUsePublicOutTradeNo ? resolveOrderFromOutTradeNo(outTradeNo) : null
  }

  if (isPendingStatus(order.value)) {
    scheduleStatusRefresh(refreshOrder)
  }
  loading.value = false
})

onBeforeUnmount(() => {
  disposed = true
  clearStatusRefreshTimer()
})
</script>
