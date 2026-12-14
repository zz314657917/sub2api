import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import type { PaymentOrder } from '@/types/payment'
import { usePaymentStore } from '@/stores/payment'

const routeState = vi.hoisted(() => ({
  query: {} as Record<string, unknown>,
}))

const routerPush = vi.hoisted(() => vi.fn())
const getOrder = vi.hoisted(() => vi.fn())
const verifyOrder = vi.hoisted(() => vi.fn())
const verifyOrderPublic = vi.hoisted(() => vi.fn())
const resolveOrderPublicByResumeToken = vi.hoisted(() => vi.fn())
const refreshUser = vi.hoisted(() => vi.fn())

vi.mock('vue-router', async () => {
  const actual = await vi.importActual<typeof import('vue-router')>('vue-router')
  return {
    ...actual,
    useRoute: () => routeState,
    useRouter: () => ({ push: routerPush }),
  }
})

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key,
    }),
  }
})

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({
    refreshUser,
  }),
}))

vi.mock('@/api/payment', () => ({
  paymentAPI: {
    getOrder,
    verifyOrder,
    verifyOrderPublic,
    resolveOrderPublicByResumeToken,
  },
}))

import PaymentResultView from '../PaymentResultView.vue'
import { PAYMENT_RECOVERY_STORAGE_KEY } from '@/components/payment/paymentFlow'
import { formatPaymentAmount } from '@/components/payment/currency'
import { formatCreditAmount } from '@/utils/credits'

const orderFactory = (status: string) => ({
  id: 42,
  user_id: 9,
  amount: 88,
  pay_amount: 88,
  fee_rate: 0,
  payment_type: 'alipay',
  out_trade_no: 'sub2_20260420abcd1234',
  status,
  order_type: 'balance',
  created_at: '2026-04-20T12:00:00Z',
  expires_at: '2026-04-20T12:30:00Z',
  refund_amount: 0,
})

const recoverySnapshotFactory = (resumeToken: string) => ({
  orderId: 42,
  amount: 88,
  qrCode: '',
  expiresAt: '2099-01-01T00:10:00.000Z',
  paymentType: 'alipay',
  payUrl: 'https://pay.example.com/session/42',
  outTradeNo: 'sub2_20260420abcd1234',
  clientSecret: '',
  intentId: '',
  currency: '',
  countryCode: '',
  paymentEnv: '',
  payAmount: 88,
  orderType: 'balance',
  paymentMode: 'popup',
  resumeToken,
  createdAt: Date.UTC(2099, 0, 1, 0, 0, 0),
})

function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (reason: Error) => void
  const promise = new Promise<T>((done, fail) => { resolve = done; reject = fail })
  return { promise, resolve, reject }
}

const mountResult = () => mount(PaymentResultView, { global: { stubs: { OrderStatusBadge: true } } })

describe('PaymentResultView', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    routeState.query = {}
    routerPush.mockReset()
    getOrder.mockReset()
    verifyOrder.mockReset()
    verifyOrderPublic.mockReset()
    resolveOrderPublicByResumeToken.mockReset()
    refreshUser.mockReset()
    refreshUser.mockResolvedValue({})
    window.localStorage.clear()
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('renders a pending state instead of a failure state when the restored order is still pending', async () => {
    routeState.query = {
      resume_token: 'resume-42',
      order_id: '999',
      status: 'success',
    }
    window.localStorage.setItem(PAYMENT_RECOVERY_STORAGE_KEY, JSON.stringify({
      orderId: 42,
      amount: 88,
      qrCode: '',
      expiresAt: '2099-01-01T00:10:00.000Z',
      paymentType: 'alipay',
      payUrl: 'https://pay.example.com/session/42',
      outTradeNo: 'sub2_20260420abcd1234',
      clientSecret: '',
      intentId: '',
      currency: '',
      countryCode: '',
      paymentEnv: '',
      payAmount: 88,
      orderType: 'balance',
      paymentMode: 'redirect',
      resumeToken: 'resume-42',
      createdAt: Date.UTC(2099, 0, 1, 0, 0, 0),
    }))
    resolveOrderPublicByResumeToken.mockResolvedValue({
      data: orderFactory('PENDING'),
    })

    const wrapper = mount(PaymentResultView, {
      global: {
        stubs: {
          OrderStatusBadge: true,
        },
      },
    })

    await flushPromises()

    expect(resolveOrderPublicByResumeToken).toHaveBeenCalledWith('resume-42')
    expect(getOrder).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('payment.result.processing')
    expect(wrapper.text()).not.toContain('payment.result.success')
    expect(wrapper.text()).not.toContain('payment.result.failed')
  })

  it('prefers the public resume-token result over a stale restored DB snapshot', async () => {
    routeState.query = {
      resume_token: 'resume-authoritative',
      order_id: '42',
      status: 'success',
    }
    window.localStorage.setItem(PAYMENT_RECOVERY_STORAGE_KEY, JSON.stringify({
      orderId: 42,
      amount: 88,
      qrCode: '',
      expiresAt: '2099-01-01T00:10:00.000Z',
      paymentType: 'alipay',
      payUrl: 'https://pay.example.com/session/42',
      outTradeNo: 'sub2_20260420abcd1234',
      clientSecret: '',
      intentId: '',
      currency: '',
      countryCode: '',
      paymentEnv: '',
      payAmount: 88,
      orderType: 'balance',
      paymentMode: 'popup',
      resumeToken: 'resume-authoritative',
      createdAt: Date.UTC(2099, 0, 1, 0, 0, 0),
    }))
    resolveOrderPublicByResumeToken.mockResolvedValue({
      data: {
        ...orderFactory('PAID'),
        amount: 100,
        pay_amount: 103,
        fee_rate: 3,
      },
    })

    const wrapper = mount(PaymentResultView, {
      global: {
        stubs: {
          OrderStatusBadge: true,
        },
      },
    })

    await flushPromises()

    expect(getOrder).not.toHaveBeenCalled()
    expect(resolveOrderPublicByResumeToken).toHaveBeenCalledWith('resume-authoritative')
    expect(refreshUser).toHaveBeenCalledTimes(1)
    expect(wrapper.text()).toContain('payment.result.success')
    expect(wrapper.text()).toContain('103.00')
    expect(wrapper.text()).toContain('100.00')
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toBeNull()
  })

  it('waits for completed fulfillment before refreshing the user balance', async () => {
    vi.useFakeTimers()
    routeState.query = {
      resume_token: 'resume-77',
    }
    window.localStorage.setItem(
      PAYMENT_RECOVERY_STORAGE_KEY,
      JSON.stringify(recoverySnapshotFactory('resume-77')),
    )
    resolveOrderPublicByResumeToken
      .mockResolvedValueOnce({
        data: orderFactory('PENDING'),
      })
      .mockResolvedValueOnce({
        data: orderFactory('COMPLETED'),
      })

    const wrapper = mount(PaymentResultView, {
      global: {
        stubs: {
          OrderStatusBadge: true,
        },
      },
    })

    await flushPromises()

    expect(resolveOrderPublicByResumeToken).toHaveBeenCalledTimes(1)
    expect(refreshUser).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('payment.result.processing')
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).not.toBeNull()

    await vi.advanceTimersByTimeAsync(2000)
    await flushPromises()

    expect(resolveOrderPublicByResumeToken).toHaveBeenCalledTimes(2)
    expect(refreshUser).toHaveBeenCalledTimes(1)
    expect(wrapper.text()).toContain('payment.result.success')
    expect(wrapper.text()).not.toContain('payment.result.failed')
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toBeNull()
  })

  it.each(['first lookup', 'poll'])('does not schedule another request after unmount during the %s', async (phase) => {
    vi.useFakeTimers()
    routeState.query = { resume_token: 'resume-42' }
    const lookup = deferred<{ data: ReturnType<typeof orderFactory> }>()
    const pending = { data: orderFactory('PENDING') }
    if (phase === 'poll') resolveOrderPublicByResumeToken.mockResolvedValueOnce(pending)
    resolveOrderPublicByResumeToken.mockReturnValueOnce(lookup.promise).mockResolvedValue(pending)
    const wrapper = mountResult()
    await flushPromises()
    if (phase === 'poll') await vi.advanceTimersByTimeAsync(2000)
    const requests = phase === 'poll' ? 2 : 1
    expect(resolveOrderPublicByResumeToken).toHaveBeenCalledTimes(requests)
    wrapper.unmount()

    lookup.resolve(pending)
    await vi.advanceTimersByTimeAsync(2000)

    expect(resolveOrderPublicByResumeToken).toHaveBeenCalledTimes(requests)
  })

  it.each(['first lookup', 'poll'])('does not write any terminal result after unmount during the %s', async (phase) => {
    vi.useFakeTimers()
    routeState.query = { order_id: '42' }
    const snapshot = JSON.stringify(recoverySnapshotFactory('resume-42'))
    window.localStorage.setItem(PAYMENT_RECOVERY_STORAGE_KEY, snapshot)
    const lookup = deferred<{ data: PaymentOrder }>()
    const store = usePaymentStore()
    store.currentOrder = { ...orderFactory('PENDING'), status: 'PENDING', order_type: 'balance' }
    if (phase === 'poll') getOrder.mockResolvedValueOnce({ data: store.currentOrder })
    getOrder.mockReturnValueOnce(lookup.promise)
    const wrapper = mountResult()
    await flushPromises()
    if (phase === 'poll') await vi.advanceTimersByTimeAsync(2000)
    expect(getOrder).toHaveBeenCalledTimes(phase === 'poll' ? 2 : 1)
    wrapper.unmount()

    lookup.resolve({ data: { ...orderFactory('COMPLETED'), status: 'COMPLETED', order_type: 'balance' } })
    await flushPromises()

    expect(store.currentOrder?.status).toBe('PENDING')
    expect(refreshUser).not.toHaveBeenCalled()
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toBe(snapshot)
  })

  it('does not dispatch an authenticated or legacy fallback if token lookup fails after unmount', async () => {
    routeState.query = { resume_token: 'resume-42', order_id: '42', out_trade_no: 'legacy-42' }
    const lookup = deferred<never>()
    resolveOrderPublicByResumeToken.mockReturnValueOnce(lookup.promise)
    const wrapper = mountResult()
    wrapper.unmount()
    lookup.reject(new Error('resume failed'))
    await flushPromises()

    expect(getOrder).not.toHaveBeenCalled()
    expect(verifyOrder).not.toHaveBeenCalled()
    expect(verifyOrderPublic).not.toHaveBeenCalled()
  })

  it('does not dispatch a public legacy fallback after unmount', async () => {
    routeState.query = { out_trade_no: 'legacy-42', trade_status: 'TRADE_SUCCESS' }
    const lookup = deferred<never>()
    verifyOrder.mockReturnValueOnce(lookup.promise)
    const wrapper = mountResult()
    wrapper.unmount()
    lookup.reject(new Error('auth required'))
    await flushPromises()

    expect(verifyOrderPublic).not.toHaveBeenCalled()
  })

  it.each([
    { orderId: 77, outTradeNo: 'order-77' },
    { orderId: 42, outTradeNo: 'order-77' },
    { orderId: 77, outTradeNo: orderFactory('PENDING').out_trade_no },
  ])('preserves a replacement snapshot when a terminal poll conflicts with $orderId / $outTradeNo', async (identity) => {
    vi.useFakeTimers()
    routeState.query = { resume_token: 'resume-42' }
    window.localStorage.setItem(PAYMENT_RECOVERY_STORAGE_KEY, JSON.stringify(recoverySnapshotFactory('resume-42')))
    const poll = deferred<{ data: ReturnType<typeof orderFactory> }>()
    resolveOrderPublicByResumeToken.mockResolvedValueOnce({ data: orderFactory('PENDING') }).mockReturnValueOnce(poll.promise)
    const wrapper = mountResult()
    try {
      await flushPromises()
      await vi.advanceTimersByTimeAsync(2000)
      expect(resolveOrderPublicByResumeToken).toHaveBeenCalledTimes(2)
      const replacement = JSON.stringify({ ...recoverySnapshotFactory('resume-77'), ...identity })
      window.localStorage.setItem(PAYMENT_RECOVERY_STORAGE_KEY, replacement)

      poll.resolve({ data: orderFactory('COMPLETED') })
      await flushPromises()

      expect(wrapper.text()).toContain('payment.result.success')
      expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toBe(replacement)
    } finally {
      wrapper.unmount()
    }
  })

  it('keeps purchase hidden while an unverified USDT recovery lookup is unresolved', async () => {
    vi.useFakeTimers()
    routeState.query = { resume_token: 'resume-usdt-pending' }
    const snapshot = JSON.stringify({ ...recoverySnapshotFactory('resume-usdt-pending'), paymentType: 'usdt' })
    window.localStorage.setItem(PAYMENT_RECOVERY_STORAGE_KEY, snapshot)
    resolveOrderPublicByResumeToken.mockRejectedValue(new Error('offline'))

    const wrapper = mountResult()
    await flushPromises()

    expect(wrapper.text()).not.toContain('payment.result.backToRecharge')
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toBe(snapshot)
    wrapper.unmount()
  })

  it('shows paid-but-uncredited failure for anonymous USDT lookup without offering another purchase', async () => {
    routeState.query = { out_trade_no: 'legacy-usdt-failed', trade_status: 'TRADE_SUCCESS' }
    verifyOrder.mockRejectedValue(new Error('auth required'))
    verifyOrderPublic.mockResolvedValue({
      data: {
        out_trade_no: 'legacy-usdt-failed',
        status: 'FAILED',
        paid: true,
        fulfillment_failed: true,
        created_at: '2026-04-20T12:00:00Z',
        expires_at: '2026-04-20T12:30:00Z',
      },
    })

    const wrapper = mountResult()
    await flushPromises()

    expect(wrapper.text()).toContain('payment.result.usdtFulfillmentErrorTitle')
    expect(wrapper.text()).toContain('payment.result.usdtFulfillmentError')
    expect(wrapper.text()).toContain('payment.result.usdtFulfillmentOrderHint')
    expect(wrapper.text()).not.toContain('payment.result.failed')
    expect(wrapper.text()).not.toContain('payment.result.backToRecharge')
    expect(wrapper.text()).toContain('payment.result.viewOrders')
    wrapper.unmount()
  })

  it('shows paid-but-uncredited failure for authenticated USDT order data', async () => {
    routeState.query = { resume_token: 'resume-usdt-failed' }
    resolveOrderPublicByResumeToken.mockResolvedValue({
      data: { ...orderFactory('FAILED'), payment_type: 'usdt', paid_at: '2026-04-20T12:01:00Z' },
    })

    const wrapper = mountResult()
    await flushPromises()

    expect(wrapper.text()).toContain('payment.result.usdtFulfillmentErrorTitle')
    expect(wrapper.text()).toContain('payment.result.usdtFulfillmentError')
    expect(wrapper.text()).not.toContain('payment.result.backToRecharge')
    wrapper.unmount()
  })

  it('keeps ordinary EasyPay failures as ordinary payment failures', async () => {
    routeState.query = { resume_token: 'resume-easypay-failed' }
    resolveOrderPublicByResumeToken.mockResolvedValue({
      data: { ...orderFactory('FAILED'), payment_type: 'easypay', paid_at: '2026-04-20T12:01:00Z' },
    })

    const wrapper = mountResult()
    await flushPromises()

    expect(wrapper.text()).toContain('payment.result.failed')
    expect(wrapper.text()).not.toContain('payment.result.usdtFulfillmentErrorTitle')
    expect(wrapper.text()).toContain('payment.result.backToRecharge')
    wrapper.unmount()
  })

  it('keeps a snapshot when only unverified legacy URL fields are available', async () => {
    routeState.query = { out_trade_no: 'legacy-return', trade_status: 'TRADE_SUCCESS', money: '88' }
    const snapshot = JSON.stringify(recoverySnapshotFactory('resume-42'))
    window.localStorage.setItem(PAYMENT_RECOVERY_STORAGE_KEY, snapshot)
    verifyOrder.mockRejectedValue(new Error('auth required'))
    verifyOrderPublic.mockRejectedValue(new Error('offline'))
    const wrapper = mountResult()
    try {
      await flushPromises()
      expect(wrapper.text()).toContain('legacy-return')
      expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toBe(snapshot)
    } finally {
      wrapper.unmount()
    }
  })

  it('does not show USDT balance success until the persisted order is completed', async () => {
    vi.useFakeTimers()
    routeState.query = { resume_token: 'resume-usdt', status: 'success' }
    resolveOrderPublicByResumeToken
      .mockResolvedValueOnce({ data: { ...orderFactory('RECHARGING'), payment_type: 'usdt' } })
      .mockResolvedValueOnce({ data: { ...orderFactory('COMPLETED'), payment_type: 'usdt' } })
    const wrapper = mount(PaymentResultView, { global: { stubs: { OrderStatusBadge: true } } })
    await flushPromises()
    expect(wrapper.text()).toContain('payment.result.processing')
    expect(refreshUser).not.toHaveBeenCalled()
    await vi.advanceTimersByTimeAsync(2000)
    await flushPromises()
    expect(wrapper.text()).toContain('payment.result.success')
    expect(refreshUser).toHaveBeenCalledTimes(1)
    wrapper.unmount()
  })

  it.each(['PAID', 'RECHARGING'])('shows USDT %s as paid processing and clears only its matching recovery snapshot', async (status) => {
    routeState.query = { resume_token: 'resume-42' }
    window.localStorage.setItem(PAYMENT_RECOVERY_STORAGE_KEY, JSON.stringify({ ...recoverySnapshotFactory('resume-42'), paymentType: 'usdt' }))
    resolveOrderPublicByResumeToken.mockResolvedValue({
      data: { ...orderFactory(status), payment_type: 'usdt' },
    })

    const wrapper = mountResult()
    await flushPromises()

    expect(wrapper.text()).toContain('payment.result.usdtPaidProcessing')
    expect(wrapper.text()).not.toContain('payment.result.backToRecharge')
    expect(wrapper.text()).toContain('payment.result.viewOrders')
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toBeNull()
    wrapper.unmount()
  })

  it('waits for fulfillment on the minimal anonymous order result', async () => {
    routeState.query = { out_trade_no: 'legacy-usdt', trade_status: 'TRADE_SUCCESS' }
    window.localStorage.setItem(PAYMENT_RECOVERY_STORAGE_KEY, JSON.stringify({
      ...recoverySnapshotFactory('resume-42'), paymentType: 'usdt', outTradeNo: 'legacy-usdt',
    }))
    getOrder.mockResolvedValueOnce({ data: null })
    verifyOrder.mockRejectedValue(new Error('auth required'))
    verifyOrderPublic.mockResolvedValue({
      data: { out_trade_no: 'legacy-usdt', status: 'PAID', paid: true, fulfillment_pending: true },
    })
    const wrapper = mount(PaymentResultView, { global: { stubs: { OrderStatusBadge: true } } })
    await flushPromises()
    expect(wrapper.text()).toContain('payment.result.usdtPaidProcessing')
    expect(wrapper.text()).not.toContain('payment.result.backToRecharge')
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toBeNull()
    expect(wrapper.text()).not.toContain('payment.result.success')
    expect(refreshUser).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('keeps the successful result when refreshing the user balance fails', async () => {
    routeState.query = {
      resume_token: 'resume-refresh-failure',
    }
    resolveOrderPublicByResumeToken.mockResolvedValueOnce({
      data: orderFactory('COMPLETED'),
    })
    refreshUser.mockRejectedValueOnce(new Error('profile refresh failed'))

    const wrapper = mount(PaymentResultView, {
      global: {
        stubs: {
          OrderStatusBadge: true,
        },
      },
    })

    await flushPromises()

    expect(refreshUser).toHaveBeenCalledTimes(1)
    expect(wrapper.text()).toContain('payment.result.success')
    expect(wrapper.text()).not.toContain('payment.result.failed')
  })

  it('falls back to order_id polling when resume-token recovery fails', async () => {
    routeState.query = {
      resume_token: 'resume-fail',
      order_id: '77',
    }
    window.localStorage.setItem(
      PAYMENT_RECOVERY_STORAGE_KEY,
      JSON.stringify({
        ...recoverySnapshotFactory('resume-fail'),
        orderId: 42,
      }),
    )
    resolveOrderPublicByResumeToken.mockRejectedValueOnce(new Error('resume failed'))
    getOrder.mockResolvedValueOnce({ data: {
      ...orderFactory('PAID'),
      id: 77,
      out_trade_no: 'order-77',
    } })

    const wrapper = mount(PaymentResultView, {
      global: {
        stubs: {
          OrderStatusBadge: true,
        },
      },
    })

    await flushPromises()

    expect(resolveOrderPublicByResumeToken).toHaveBeenCalledWith('resume-fail')
    expect(getOrder).toHaveBeenCalledWith(77)
    expect(verifyOrderPublic).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('payment.result.success')
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toBe(JSON.stringify(recoverySnapshotFactory('resume-fail')))
  })

  it('falls back to public out_trade_no verification when resume_token recovery fails in legacy return flows', async () => {
    routeState.query = {
      resume_token: 'resume-fail',
      out_trade_no: 'legacy-should-not-run',
      trade_status: 'TRADE_SUCCESS',
    }
    resolveOrderPublicByResumeToken.mockRejectedValueOnce(new Error('resume failed'))
    verifyOrderPublic.mockResolvedValueOnce({
      data: {
        ...orderFactory('PAID'),
        out_trade_no: 'legacy-should-not-run',
      },
    })

    const wrapper = mount(PaymentResultView, {
      global: {
        stubs: {
          OrderStatusBadge: true,
        },
      },
    })

    await flushPromises()

    expect(resolveOrderPublicByResumeToken).toHaveBeenCalledWith('resume-fail')
    expect(verifyOrderPublic).toHaveBeenCalledWith('legacy-should-not-run')
    expect(getOrder).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('payment.result.success')
  })

  it('ignores a stale global recovery snapshot when legacy return markers do not identify the order', async () => {
    routeState.query = {
      trade_status: 'TRADE_SUCCESS',
    }
    window.localStorage.setItem(
      PAYMENT_RECOVERY_STORAGE_KEY,
      JSON.stringify(recoverySnapshotFactory('resume-stale')),
    )

    const wrapper = mount(PaymentResultView, {
      global: {
        stubs: {
          OrderStatusBadge: true,
        },
      },
    })

    await flushPromises()

    expect(resolveOrderPublicByResumeToken).not.toHaveBeenCalled()
    expect(verifyOrderPublic).not.toHaveBeenCalled()
    expect(getOrder).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('payment.result.failed')
    expect(wrapper.text()).not.toContain('sub2_20260420abcd1234')
  })

  it('uses public out_trade_no verification when no signed resume context is available', async () => {
    routeState.query = {
      out_trade_no: 'legacy-123',
      trade_status: 'TRADE_SUCCESS',
    }
    verifyOrder.mockRejectedValue(new Error('auth required'))
    verifyOrderPublic.mockResolvedValue({
      data: orderFactory('PAID'),
    })

    const wrapper = mount(PaymentResultView, {
      global: {
        stubs: {
          OrderStatusBadge: true,
        },
      },
    })

    await flushPromises()

    expect(verifyOrder).toHaveBeenCalledWith('legacy-123')
    expect(verifyOrderPublic).toHaveBeenCalledWith('legacy-123')
    expect(getOrder).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('payment.result.success')
  })

  it('renders a minimal public out_trade_no verification result without amount fields', async () => {
    routeState.query = {
      out_trade_no: 'legacy-minimal',
      trade_status: 'TRADE_SUCCESS',
    }
    verifyOrder.mockRejectedValue(new Error('auth required'))
    verifyOrderPublic.mockResolvedValue({
      data: {
        out_trade_no: 'legacy-minimal',
        status: 'PAID',
        paid: true,
        created_at: '2026-04-20T12:00:00Z',
        expires_at: '2026-04-20T12:30:00Z',
      },
    })

    const wrapper = mount(PaymentResultView, {
      global: {
        stubs: {
          OrderStatusBadge: true,
        },
      },
    })

    await flushPromises()

    expect(wrapper.text()).toContain('payment.result.success')
    expect(wrapper.text()).toContain('legacy-minimal')
    expect(wrapper.text()).not.toContain('payment.orders.paymentMethod')
    expect(wrapper.text()).not.toContain('payment.orders.payAmount')
  })

  it('prefers authenticated order verification before falling back to public lookup', async () => {
    routeState.query = {
      out_trade_no: 'auth-verify-123',
      trade_status: 'TRADE_SUCCESS',
    }
    verifyOrder.mockResolvedValue({
      data: orderFactory('COMPLETED'),
    })

    const wrapper = mount(PaymentResultView, {
      global: {
        stubs: {
          OrderStatusBadge: true,
        },
      },
    })

    await flushPromises()

    expect(verifyOrder).toHaveBeenCalledWith('auth-verify-123')
    expect(verifyOrderPublic).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('payment.result.success')
  })

  it('does not use public out_trade_no verification for bare order numbers without legacy return markers', async () => {
    routeState.query = {
      out_trade_no: 'legacy-bare',
    }

    mount(PaymentResultView, {
      global: {
        stubs: {
          OrderStatusBadge: true,
        },
      },
    })

    await flushPromises()

    expect(verifyOrderPublic).not.toHaveBeenCalled()
  })

  it('resolves order by resume token when local recovery snapshot is missing', async () => {
    routeState.query = {
      resume_token: 'resume-77',
    }
    resolveOrderPublicByResumeToken.mockResolvedValue({
      data: orderFactory('PAID'),
    })

    const wrapper = mount(PaymentResultView, {
      global: {
        stubs: {
          OrderStatusBadge: true,
        },
      },
    })

    await flushPromises()

    expect(resolveOrderPublicByResumeToken).toHaveBeenCalledWith('resume-77')
    expect(wrapper.text()).toContain('payment.result.success')
  })

  it('infers the original JPY balance principal without treating credited amount as money', async () => {
    routeState.query = { resume_token: 'resume-jpy-balance' }
    resolveOrderPublicByResumeToken.mockResolvedValue({
      data: {
        ...orderFactory('COMPLETED'),
        order_type: 'balance',
        currency: 'JPY',
        amount: 35,
        pay_amount: 8,
        fee_rate: 1,
      },
    })

    const wrapper = mountResult()
    await flushPromises()

    const rows = wrapper.findAll('.card > div > div')
    const rendered = rows.map(row => row.text())
    expect(rendered).toContain(`payment.orders.baseAmount${formatPaymentAmount(7, 'JPY')}`)
    expect(rendered).toContain(`payment.orders.fee (1%)${formatPaymentAmount(1, 'JPY')}`)
    expect(rendered).toContain(`payment.orders.payAmount${formatPaymentAmount(8, 'JPY')}`)
    expect(rendered).toContain(`payment.orders.creditedAmount${formatCreditAmount(35)}`)
    wrapper.unmount()
  })

  it('shows a subscription fee rounded to the order currency precision', async () => {
    routeState.query = { resume_token: 'resume-iqd' }
    resolveOrderPublicByResumeToken.mockResolvedValue({
      data: {
        ...orderFactory('COMPLETED'),
        order_type: 'subscription',
        currency: 'IQD',
        amount: 7.001,
        pay_amount: 7.072,
        fee_rate: 1,
      },
    })

    const wrapper = mountResult()
    await flushPromises()

    expect(wrapper.text()).toContain(formatPaymentAmount(7.001, 'IQD'))
    expect(wrapper.text()).toContain(formatPaymentAmount(0.071, 'IQD'))
    expect(wrapper.text()).toContain(formatPaymentAmount(7.072, 'IQD'))
    expect(wrapper.text()).not.toContain(formatPaymentAmount(0.070, 'IQD'))
    wrapper.unmount()
  })

  it('uses the currency returned by the order API when rendering amounts', async () => {
    routeState.query = {
      resume_token: 'resume-hkd',
    }
    resolveOrderPublicByResumeToken.mockResolvedValue({
      data: {
        ...orderFactory('PAID'),
        currency: 'HKD',
        amount: 100,
        pay_amount: 103,
        fee_rate: 3,
      },
    })

    const wrapper = mount(PaymentResultView, {
      global: {
        stubs: {
          OrderStatusBadge: true,
        },
      },
    })

    await flushPromises()

    expect(wrapper.text()).toContain(formatPaymentAmount(103, 'HKD'))
  })

  it('normalizes aliased payment methods before rendering the label', async () => {
    routeState.query = {
      resume_token: 'resume-88',
    }
    resolveOrderPublicByResumeToken.mockResolvedValueOnce({
      data: {
        ...orderFactory('PAID'),
        payment_type: 'alipay_direct',
      },
    })

    const wrapper = mount(PaymentResultView, {
      global: {
        stubs: {
          OrderStatusBadge: true,
        },
      },
    })

    await flushPromises()

    expect(wrapper.text()).toContain('payment.methods.alipay')
    expect(wrapper.text()).not.toContain('payment.methods.alipay_direct')
  })
})
