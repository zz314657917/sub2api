import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, shallowMount } from '@vue/test-utils'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import enMessages from '@/i18n/locales/en'
import zhMessages from '@/i18n/locales/zh'
import PaymentView from '../PaymentView.vue'
import { PAYMENT_RECOVERY_STORAGE_KEY } from '@/components/payment/paymentFlow'

const routeState = vi.hoisted(() => ({
  path: '/purchase',
  query: {} as Record<string, unknown>,
}))

const routerReplace = vi.hoisted(() => vi.fn())
const routerPush = vi.hoisted(() => vi.fn())
const routerResolve = vi.hoisted(() => vi.fn(() => ({ href: '/payment/stripe?mock=1' })))
const createOrder = vi.hoisted(() => vi.fn())
const refreshUser = vi.hoisted(() => vi.fn())
const fetchActiveSubscriptions = vi.hoisted(() => vi.fn().mockResolvedValue(undefined))
const showError = vi.hoisted(() => vi.fn())
const showInfo = vi.hoisted(() => vi.fn())
const showWarning = vi.hoisted(() => vi.fn())
const showSuccess = vi.hoisted(() => vi.fn())
const getCheckoutInfo = vi.hoisted(() => vi.fn())
const getMembershipStatus = vi.hoisted(() => vi.fn())
const getMyOrders = vi.hoisted(() => vi.fn())
const getInvoiceSummary = vi.hoisted(() => vi.fn())
const createInvoice = vi.hoisted(() => vi.fn())
const redeem = vi.hoisted(() => vi.fn())
const getBalanceChanges = vi.hoisted(() => vi.fn())
const bridgeInvoke = vi.hoisted(() => vi.fn())

vi.mock('vue-router', async () => {
  const actual = await vi.importActual<typeof import('vue-router')>('vue-router')
  return {
    ...actual,
    useRoute: () => routeState,
    useRouter: () => ({
      replace: routerReplace,
      push: routerPush,
      resolve: routerResolve,
    }),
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
    user: {
      username: 'demo-user',
      balance: 0,
    },
    refreshUser,
  }),
}))

vi.mock('@/stores/payment', () => ({
  usePaymentStore: () => ({
    createOrder,
  }),
}))

vi.mock('@/stores/subscriptions', () => ({
  useSubscriptionStore: () => ({
    activeSubscriptions: [],
    fetchActiveSubscriptions,
  }),
}))

vi.mock('@/stores', () => ({
  useAppStore: () => ({
    showError,
    showInfo,
    showWarning,
    showSuccess,
  }),
}))

vi.mock('@/api/payment', () => ({
  paymentAPI: {
    getCheckoutInfo,
    getMembershipStatus,
    getMyOrders,
    getInvoiceSummary,
    createInvoice,
  },
}))

vi.mock('@/api/redeem', () => ({
  redeemAPI: {
    redeem,
    getBalanceChanges,
  },
}))

vi.mock('@/utils/device', () => ({
  isMobileDevice: () => true,
}))

function checkoutInfoFixture() {
  return {
    data: {
      methods: {
        wxpay: {
          daily_limit: 0,
          daily_used: 0,
          daily_remaining: 0,
          single_min: 0,
          single_max: 0,
          fee_rate: 0,
          available: true,
        },
      },
      global_min: 0,
      global_max: 0,
      plans: [],
      balance_disabled: false,
      balance_recharge_multiplier: 1,
      recharge_fee_rate: 0,
      help_text: '',
      help_image_url: '',
      stripe_publishable_key: '',
    },
  }
}

function checkoutInfoWithPlansFixture() {
  return {
    data: {
      ...checkoutInfoFixture().data,
      plans: [
        {
          id: 7,
          group_id: 3,
          name: 'Starter',
          description: '',
          price: 128,
          original_price: 0,
          validity_days: 30,
          validity_unit: 'day',
          rate_multiplier: 1,
          daily_limit_usd: null,
          weekly_limit_usd: null,
          monthly_limit_usd: null,
          features: [],
          group_platform: 'openai',
          sort_order: 1,
          for_sale: true,
          group_name: 'OpenAI',
        },
      ],
    },
  }
}

function jsapiOrderFixture(resumeToken: string) {
  return {
    order_id: 123,
    amount: 88,
    pay_amount: 88,
    fee_rate: 0,
    expires_at: '2099-01-01T00:10:00.000Z',
    payment_type: 'wxpay',
    out_trade_no: 'sub2_jsapi_123',
    result_type: 'jsapi_ready' as const,
    resume_token: resumeToken,
    jsapi: {
      appId: 'wx123',
      timeStamp: '1712345678',
      nonceStr: 'nonce',
      package: 'prepay_id=wx123',
      signType: 'RSA',
      paySign: 'signed',
    },
  }
}

function oauthOrderFixture() {
  return {
    order_id: 456,
    amount: 128,
    pay_amount: 128,
    fee_rate: 0,
    expires_at: '2099-01-01T00:10:00.000Z',
    payment_type: 'wxpay',
    result_type: 'oauth_required' as const,
    oauth: {
      authorize_url: '/api/v1/auth/oauth/wechat/payment/start?payment_type=wxpay&redirect=%2Fpurchase%3Ffrom%3Dwechat',
      appid: 'wx123',
      scope: 'snsapi_base',
      redirect_url: '/auth/wechat/payment/callback',
    },
  }
}

describe('PaymentView WeChat JSAPI flow', () => {
  beforeEach(() => {
    routeState.path = '/purchase'
    routeState.query = {
      wechat_resume: '1',
      wechat_resume_token: 'resume-token-123',
    }
    routerReplace.mockReset().mockResolvedValue(undefined)
    routerPush.mockReset().mockResolvedValue(undefined)
    routerResolve.mockClear()
    createOrder.mockReset()
    refreshUser.mockReset()
    fetchActiveSubscriptions.mockReset().mockResolvedValue(undefined)
    showError.mockReset()
    showInfo.mockReset()
    showWarning.mockReset()
    showSuccess.mockReset()
    getCheckoutInfo.mockReset().mockResolvedValue(checkoutInfoFixture())
    getMembershipStatus.mockReset().mockResolvedValue({ data: null })
    getMyOrders.mockReset().mockResolvedValue({ data: { items: [], total: 0 } })
    getInvoiceSummary.mockReset().mockResolvedValue({
      data: {
        currency: 'CNY',
        eligible_amount: 300,
        requested_amount: 120,
        available_amount: 180,
      },
    })
    createInvoice.mockReset().mockResolvedValue({ data: {} })
    getBalanceChanges.mockReset().mockResolvedValue({ items: [], total: 0, page: 1, page_size: 10, pages: 0 })
    redeem.mockReset()
    bridgeInvoke.mockReset()
    window.localStorage.clear()
    ;(window as Window & { WeixinJSBridge?: { invoke: typeof bridgeInvoke } }).WeixinJSBridge = {
      invoke: bridgeInvoke,
    }
  })

  it('shows claimed and available first bonuses independently by recharge amount', async () => {
    routeState.query = {}
    getCheckoutInfo.mockResolvedValue({ data: {
      ...checkoutInfoFixture().data,
      monthly_recharge_bonus_claimed: false,
      recharge_packages: [
        { id: 'small', pay_amount: 10, credited_amount: 11, effective_credited_amount: 10, first_bonus_amount: 1, effective_first_bonus_amount: 0 },
        { id: 'large', pay_amount: 50, credited_amount: 55, effective_credited_amount: 55, first_bonus_amount: 5, effective_first_bonus_amount: 5 },
      ],
    } })
    const wrapper = shallowMount(PaymentView, {
      global: { stubs: { AppLayout: { template: '<div><slot /></div>' } } },
    })
    try {
      await flushPromises()
      const [small, large] = wrapper.findAll('button.pricing-preset')
      expect(wrapper.text()).toContain('One first recharge bonus per amount')
      expect(small.text()).toContain('Already claimed')
      expect(large.text()).toContain('Estimated first recharge bonus: ✪ 5')
      await small.trigger('click')
      expect(wrapper.get('.pricing-recharge-summary').text()).toContain('Already claimed')
      await large.trigger('click')
      expect(wrapper.get('.pricing-recharge-summary').text()).not.toContain('Already claimed')
    } finally {
      wrapper.unmount()
    }
  })

  it.each([
    { state: 'eligible', claimed: false, fixed: 7, first: 13, effectiveFirst: 13, credited: 113,
      gifts: [['Estimated first recharge bonus', '✪ 13']] },
    { state: 'claimed', claimed: true, fixed: 7, first: 13, effectiveFirst: 0, credited: 107,
      gifts: [['Fixed bonus', '✪ 7'], ['Estimated first recharge bonus', 'Already claimed']] },
    { state: 'fixed only', claimed: false, fixed: 7, first: 0, effectiveFirst: 0, credited: 107,
      gifts: [['Fixed bonus', '✪ 7']] },
    { state: 'no gifts', claimed: false, fixed: 0, first: 0, effectiveFirst: 0, credited: 100, gifts: [] },
  ])('itemizes $state package credits without changing the charge', async ({ claimed, fixed, first, effectiveFirst, credited, gifts }) => {
    routeState.query = {}
    getCheckoutInfo.mockResolvedValue({ data: {
      ...checkoutInfoFixture().data,
      recharge_fee_rate: 2,
      monthly_recharge_bonus_claimed: claimed,
      recharge_packages: [{ id: 'pack', pay_amount: 100, credited_amount: 100 + (first || fixed),
        bonus_amount: first || fixed, fixed_bonus_amount: fixed, first_bonus_amount: first,
        effective_first_bonus_amount: effectiveFirst, effective_bonus_amount: effectiveFirst || fixed,
        effective_credited_amount: credited, sort_order: 1 }],
    } })
    createOrder.mockResolvedValue({ ...jsapiOrderFixture('pack-token'), result_type: 'qr_code', qr_code: 'mock-qr' })
    const wrapper = shallowMount(PaymentView, {
      global: { stubs: { AppLayout: { template: '<div><slot /></div>' } } },
    })
    try {
      await flushPromises()
      const card = wrapper.get('button.pricing-preset')
      expect(card.findAll('span').map(span => span.text())).toEqual([
        '¥100', `Credits ✪ ${credited}`, ...gifts.map(([label, value]) => `${label}: ${value}`),
      ])
      await card.trigger('click')
      const summary = wrapper.get('.pricing-recharge-summary')
      const rows = summary.findAll('div').filter(div => div.element.children.length === 2 &&
        Array.from(div.element.children).every(child => child.tagName === 'SPAN'))
      const pairs = rows.map(row => row.findAll('span').map(span => span.text()))
      expect(pairs.filter(([label]) => label.includes('bonus'))).toEqual(gifts)
      expect(pairs).toEqual(expect.arrayContaining([
        ['Purchase amount', '¥100'], ['payment.creditedBalance', `✪ ${credited}`],
        ['payment.fee (2%)', '¥2'], ['Total due', '¥102'],
      ]))
      await summary.get('button').trigger('click')
      expect(createOrder).toHaveBeenCalledTimes(1)
      expect(createOrder).toHaveBeenCalledWith(expect.objectContaining({ amount: 100, recharge_package_id: 'pack', order_type: 'balance' }))
    } finally {
      wrapper.unmount()
    }
  })

  it.each([
    { currency: 'CNY', amount: 100, rate: 1.1, expectedFee: 1.1, expectedTotal: 101.1 },
    { currency: 'CNY', amount: 7, rate: 1, expectedFee: 0.07, expectedTotal: 7.07 },
    { currency: 'JPY', amount: 7, rate: 1, expectedFee: 1, expectedTotal: 8 },
    { currency: 'IQD', amount: 7.001, rate: 1, expectedFee: 0.071, expectedTotal: 7.072 },
  ])('uses the same backend fee for a $currency recharge and subscription ($amount at $rate%)', async ({
    currency, amount, rate, expectedFee, expectedTotal,
  }) => {
    routeState.query = {}
    const { data } = checkoutInfoWithPlansFixture()
    getCheckoutInfo.mockResolvedValue({ data: {
      ...data,
      methods: { wxpay: { ...data.methods.wxpay, currency } },
      plans: [{ ...data.plans[0], price: amount }],
      recharge_fee_rate: rate,
      recharge_packages: [{ id: 'pack', pay_amount: amount, credited_amount: amount, sort_order: 1 }],
    } })
    const wrapper = shallowMount(PaymentView, {
      global: { stubs: {
        AppLayout: { template: '<div><slot /></div>' },
        BaseDialog: { template: '<div class="test-subscription-dialog"><slot /></div>' },
      } },
    })
    const amountLabel = (value: number) => new Intl.NumberFormat(undefined, {
      style: 'currency', currency, currencyDisplay: 'narrowSymbol',
      minimumFractionDigits: 0, maximumFractionDigits: currency === 'IQD' ? 3 : currency === 'JPY' ? 0 : 2,
    }).format(value)
    try {
      await flushPromises()
      await wrapper.get('button.pricing-preset').trigger('click')
      const recharge = wrapper.get('.pricing-recharge-summary')
      await wrapper.get('.pricing-plan-card button').trigger('click')
      const subscription = wrapper.get('.test-subscription-dialog .pricing-summary')
      for (const summary of [recharge, subscription]) {
        const rows = summary.findAll('div').filter(div => div.element.children.length === 2 &&
          Array.from(div.element.children).every(child => child.tagName === 'SPAN'))
        expect.soft(rows.map(row => row.findAll('span').map(span => span.text()))).toEqual(expect.arrayContaining([
          [`payment.fee (${rate}%)`, amountLabel(expectedFee)],
          ['Total due', amountLabel(expectedTotal)],
        ]))
      }
    } finally {
      wrapper.unmount()
    }
  })

  it.each([false, true])('shows the loaded transaction count and scrolls with reduced motion=%s', async (reduceMotion) => {
    routeState.query = {}
    getMyOrders.mockResolvedValue({ data: { items: [{ id: 11 }, { id: 12 }], total: 42 } })
    const matchMedia = vi.fn().mockReturnValue({ matches: reduceMotion })
    vi.stubGlobal('matchMedia', matchMedia)
    const wrapper = shallowMount(PaymentView, {
      attachTo: document.body,
      global: { stubs: { AppLayout: { template: '<div><slot /></div>' } } },
    })
    try {
      await flushPromises()
      const hints = wrapper.findAll('button[aria-controls="payment-order-history"]')
      expect(hints).toHaveLength(2)
      for (const hint of hints) {
        expect(hint.text()).toMatch(/2/)
        expect(hint.text()).not.toContain('42')
        expect(hint.text()).not.toContain('{count}')
      }
      const target = wrapper.get('#payment-order-history').element as HTMLElement
      target.scrollIntoView = vi.fn()
      await hints[0].trigger('click')
      expect(matchMedia).toHaveBeenCalledWith('(prefers-reduced-motion: reduce)')
      expect(target.scrollIntoView).toHaveBeenCalledWith({
        behavior: reduceMotion ? 'instant' : 'smooth', block: 'start',
      })
      expect(createOrder).not.toHaveBeenCalled()
    } finally {
      wrapper.unmount()
      vi.unstubAllGlobals()
    }
  })

  it('hides transaction shortcuts when there are no recent orders', async () => {
    routeState.query = {}
    const wrapper = shallowMount(PaymentView, {
      global: { stubs: { AppLayout: { template: '<div><slot /></div>' } } },
    })
    try {
      await flushPromises()
      expect(wrapper.find('button[aria-controls="payment-order-history"]').exists()).toBe(false)
      expect(wrapper.find('#payment-order-history').exists()).toBe(true)
    } finally {
      wrapper.unmount()
    }
  })

  it('paginates signed balance changes without replacing orders or their navigation', async () => {
    routeState.query = {}
    const orders = [{ id: 11 }, { id: 12 }]
    getMyOrders.mockResolvedValue({ data: { items: orders, total: 42 } })
    const row = (id: number, source: string, amount: number) => ({ id, source, amount, used_at: '2026-01-02T12:00:00Z' })
    const firstPage = {
      items: [row(1, 'admin_credit', 5), row(2, 'admin_debit', -1.25), row(3, 'redeem', 2),
        ...Array.from({ length: 7 }, (_, i) => row(4 + i, 'payment', 10))],
      total: 11, page: 1, page_size: 10, pages: 2,
    }
    getBalanceChanges.mockResolvedValueOnce(firstPage).mockRejectedValueOnce(new Error('offline'))
      .mockResolvedValueOnce({ ...firstPage, items: [row(11, 'redeem', 99)], page: 2 }).mockResolvedValueOnce(firstPage)
    const wrapper = shallowMount(PaymentView, {
      global: { stubs: { AppLayout: { template: '<div><slot /></div>' } } },
    })
    try {
      await flushPromises()
      const changes = wrapper.get('#payment-balance-changes')
      const history = wrapper.get('#payment-order-history')
      expect(history.element.nextElementSibling).toBe(changes.element)
      expect(changes.get('router-link-stub').attributes('to')).toBe('/usage')
      expect(getBalanceChanges).toHaveBeenNthCalledWith(1, 1, 10)
      expect(changes.findAll('li')).toHaveLength(10)
      for (const source of ['admin_credit', 'admin_debit', 'payment', 'redeem']) {
        expect(changes.text()).toContain(`payment.balanceChanges.source.${source}`)
      }
      expect(changes.text()).toContain('+5.00')
      expect(changes.text()).toContain('-1.25')
      expect(changes.get('time').attributes('datetime')).toBe(firstPage.items[0].used_at)
      const [previous, next] = changes.findAll('nav button')
      expect(previous.element.disabled).toBe(true)
      await next.trigger('click')
      await flushPromises()
      expect(changes.get('[role="alert"]').text()).toBe('payment.balanceChanges.error')
      expect(changes.find('li').exists()).toBe(false)
      expect(changes.text()).not.toContain('payment.balanceChanges.empty')
      expect(wrapper.getComponent({ name: 'OrderTable' }).props('orders')).toEqual(orders)
      await history.get('button.btn-secondary').trigger('click')
      expect(routerPush).toHaveBeenCalledWith('/orders')
      await changes.get('[role="alert"] + button').trigger('click')
      await flushPromises()
      expect(getBalanceChanges.mock.calls).toEqual([[1, 10], [2, 10], [2, 10]])
      expect(changes.findAll('li')).toHaveLength(1)
      expect(changes.text()).toContain('+99.00')
      expect(next.element.disabled).toBe(true)
      await previous.trigger('click')
      await flushPromises()
      expect(changes.findAll('li')).toHaveLength(10)
      expect(getBalanceChanges).toHaveBeenLastCalledWith(1, 10)
      expect(getMyOrders).toHaveBeenCalledTimes(1)
    } finally {
      wrapper.unmount()
    }
  })

  it('renders orders while balance changes load, then shows their own empty state', async () => {
    routeState.query = {}
    let finish!: () => void
    getBalanceChanges.mockImplementationOnce(() => new Promise(resolve => {
      finish = () => resolve({ items: [], total: 0, page: 1, page_size: 10, pages: 0 })
    }))
    const wrapper = shallowMount(PaymentView, {
      global: { stubs: { AppLayout: { template: '<div><slot /></div>' } } },
    })
    try {
      await flushPromises()
      expect(wrapper.get('#payment-order-history').exists()).toBe(true)
      const changes = wrapper.get('#payment-balance-changes')
      expect(changes.get('[role="status"]').text()).toBe('common.loading')
      finish()
      await flushPromises()
      expect(changes.text()).toContain('payment.balanceChanges.empty')
      expect(changes.find('nav').exists()).toBe(false)
      expect(changes.find('[role="alert"]').exists()).toBe(false)
    } finally {
      wrapper.unmount()
    }
  })

  it('resets payment state and redirects to /payment/result after JSAPI reports success', async () => {
    createOrder.mockResolvedValue(jsapiOrderFixture('resume-token-123'))
    bridgeInvoke.mockImplementation((_action, _payload, callback) => {
      callback({ err_msg: 'get_brand_wcpay_request:ok' })
    })

    shallowMount(PaymentView, {
      global: {
        stubs: {
          Teleport: true,
          Transition: false,
        },
      },
    })
    await flushPromises()
    await flushPromises()

    expect(routerReplace).toHaveBeenCalledWith({ path: '/purchase', query: {} })
    expect(routerPush).toHaveBeenCalledWith({
      path: '/payment/result',
      query: {
        order_id: '123',
        out_trade_no: 'sub2_jsapi_123',
        resume_token: 'resume-token-123',
      },
    })
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toBeNull()
  })

  it('resets payment state when JSAPI reports cancellation', async () => {
    createOrder.mockResolvedValue(jsapiOrderFixture('resume-token-cancel'))
    bridgeInvoke.mockImplementation((_action, _payload, callback) => {
      callback({ err_msg: 'get_brand_wcpay_request:cancel' })
    })

    shallowMount(PaymentView, {
      global: {
        stubs: {
          Teleport: true,
          Transition: false,
        },
      },
    })
    await flushPromises()
    await flushPromises()

    expect(showInfo).toHaveBeenCalledWith('payment.qr.cancelled')
    expect(routerPush).not.toHaveBeenCalled()
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toBeNull()
  })

  it('clears stale recovery state when JSAPI never becomes available', async () => {
    vi.useFakeTimers()
    createOrder.mockResolvedValue(jsapiOrderFixture('resume-token-missing-bridge'))
    ;(window as Window & { WeixinJSBridge?: { invoke: typeof bridgeInvoke } }).WeixinJSBridge = undefined

    const wrapper = shallowMount(PaymentView, {
      global: {
        stubs: {
          Teleport: true,
          Transition: false,
        },
      },
    })

    await flushPromises()
    await vi.advanceTimersByTimeAsync(4000)
    await flushPromises()
    await flushPromises()

    expect(showError).toHaveBeenCalledWith(
      'payment.errors.wechatJsapiUnavailable payment.errors.wechatOpenInWeChatHint',
    )
    expect(routerPush).not.toHaveBeenCalled()
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toBeNull()
    expect(wrapper.html()).not.toContain('payment-status-panel-stub')
  })

  it('clears a stale recovery snapshot before handling wechat resume callback params', async () => {
    createOrder.mockRejectedValueOnce(new Error('resume failed'))
    window.localStorage.setItem(PAYMENT_RECOVERY_STORAGE_KEY, JSON.stringify({
      orderId: 999,
      amount: 66,
      qrCode: 'stale-qr',
      expiresAt: '2099-01-01T00:10:00.000Z',
      paymentType: 'alipay',
      payUrl: 'https://pay.example.com/stale',
      outTradeNo: 'stale-out-trade-no',
      clientSecret: '',
      intentId: '',
      currency: '',
      countryCode: '',
      paymentEnv: '',
      payAmount: 66,
      orderType: 'balance',
      paymentMode: 'popup',
      resumeToken: '',
      createdAt: Date.UTC(2099, 0, 1, 0, 0, 0),
    }))

    shallowMount(PaymentView, {
      global: {
        stubs: {
          Teleport: true,
          Transition: false,
        },
      },
    })
    await flushPromises()
    await flushPromises()

    expect(createOrder).toHaveBeenCalledWith(expect.objectContaining({
      wechat_resume_token: 'resume-token-123',
    }))
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toBeNull()
  })

  it('keeps subscription resume context for token-only WeChat callbacks', async () => {
    routeState.query = {
      wechat_resume: '1',
      wechat_resume_token: 'resume-subscription-7',
      payment_type: 'wxpay_direct',
      order_type: 'subscription',
      plan_id: '7',
    }
    getCheckoutInfo.mockResolvedValue(checkoutInfoWithPlansFixture())
    createOrder.mockResolvedValue(oauthOrderFixture())

    const originalLocation = window.location
    const locationState = {
      href: 'http://localhost/purchase',
      origin: 'http://localhost',
    }
    Object.defineProperty(window, 'location', {
      configurable: true,
      value: locationState,
    })

    shallowMount(PaymentView, {
      global: {
        stubs: {
          Teleport: true,
          Transition: false,
        },
      },
    })
    await flushPromises()
    await flushPromises()

    expect(routerReplace).toHaveBeenCalledWith({ path: '/purchase', query: {} })
    expect(createOrder).toHaveBeenCalledWith(expect.objectContaining({
      payment_type: 'wxpay',
      order_type: 'subscription',
      plan_id: 7,
      wechat_resume_token: 'resume-subscription-7',
    }))
    expect(locationState.href).toContain('/api/v1/auth/oauth/wechat/payment/start?')
    expect(new URL(locationState.href, 'http://localhost').searchParams.get('redirect')).toBe(
      '/purchase?from=wechat&payment_type=wxpay&order_type=subscription&plan_id=7',
    )

    Object.defineProperty(window, 'location', {
      configurable: true,
      value: originalLocation,
    })
  })

  it('falls back to QR flow when mobile WeChat payment is unavailable', async () => {
    routeState.query = {
      wechat_resume: '1',
      wechat_resume_token: 'resume-token-h5',
      payment_type: 'wxpay_direct',
    }
    createOrder
      .mockRejectedValueOnce({ reason: 'WECHAT_H5_NOT_AUTHORIZED' })
      .mockResolvedValueOnce({
        order_id: 778,
        amount: 88,
        pay_amount: 88,
        fee_rate: 0,
        expires_at: '2099-01-01T00:10:00.000Z',
        payment_type: 'wxpay',
        qr_code: 'weixin://wxpay/bizpayurl?pr=fallback-native',
        out_trade_no: 'sub2_qr_778',
      })

    shallowMount(PaymentView, {
      global: {
        stubs: {
          Teleport: true,
          Transition: false,
        },
      },
    })
    await flushPromises()
    await flushPromises()

    expect(createOrder).toHaveBeenNthCalledWith(1, expect.objectContaining({
      payment_type: 'wxpay',
      is_mobile: true,
      wechat_resume_token: 'resume-token-h5',
    }))
    expect(createOrder).toHaveBeenNthCalledWith(2, expect.objectContaining({
      payment_type: 'wxpay',
      is_mobile: false,
      payment_source: 'hosted_redirect',
    }))
    expect(showWarning).toHaveBeenCalledWith('payment.errors.mobilePaymentFallbackToQr')
    expect(showError).not.toHaveBeenCalled()
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toContain('weixin://wxpay/bizpayurl?pr=fallback-native')
  })
})

describe('PaymentView pricing layout', () => {
  it('keeps the pricing layout resilient when locale chunks are stale', () => {
    const source = readFileSync(resolve(process.cwd(), 'src/views/user/PaymentView.vue'), 'utf8')

    expect(source).toContain('pricingCatalog')
    expect(source).toContain("pt('flexibleCredit')")
    expect(source).toContain("pt('plansTitle')")
    expect(source).toContain("pt('faqTitle')")
    expect(source).toContain("pt('faq.bulkDiscount.title')")
    expect(source).toContain("pt('faq.bulkDiscount.body')")
    expect(source).toContain("pt('historyTitle')")
    expect(source).toContain('pricing-main-grid')
    expect(source).toContain('pricing-side-stack')
    expect(source).toContain('xl:mt-[2.75rem]')
    expect(source).toContain('max-w-[1500px]')
    expect(source).toContain('xl:grid-cols-[minmax(0,1fr)_minmax(280px,320px)]')
    expect(source).toContain('2xl:grid-cols-[minmax(0,1120px)_minmax(300px,340px)]')
    expect(source).toContain('lg:grid-cols-[minmax(0,1fr)_minmax(280px,320px)]')
    expect(source).toContain('xl:grid-cols-[minmax(0,1fr)_minmax(300px,340px)]')
    expect(source).toContain('lg:grid-cols-3')
    expect(source).toContain('xl:grid-cols-3')
    expect(source).toContain('pricing-recharge-summary')
    expect(source).toContain('pricing-order-scroll')
    expect(source).toContain('historyScrollHint')
    expect(source).toContain('scrollToOrderHistory')
    expect(source).toContain('id="payment-order-history"')
    expect(source).toContain('max-height: min(26rem, 44vh)')
    expect(source).toContain('handleInlineRedeem')
    expect(source).toContain("from '@/api/redeem'")
    expect(source).toContain('fetchRecentOrders')
    expect(source).toContain('payment.invoices.applyTitle')
    expect(source).toContain('payment.invoices.applyHint')
    expect(source).not.toContain('payment.invoices.summaryHint')
    expect(source).toContain('fetchInvoiceSummary')
    expect(source).toContain('openInvoiceDialog')
    expect(source).toContain('submitInvoice')
    expect(source).toContain('getInvoiceSummary')
    expect(source).toContain('createInvoice')
    expect(source).toContain(':show-actions="false"')
    expect(source).toContain('pricing-preset--selected')
    expect(source).toContain('pricing-plan-card--recommended')
    expect(source).toContain('refreshCheckoutInfo')
    expect(source).toContain('pricing-refresh-button')
    expect(source).toContain('recharge_packages')
    expect(source).toContain('selectedRechargePackageId')
    expect(source).toContain('recharge_package_id')
    expect(source).toContain('monthly_recharge_bonus_claimed')
    expect(source).not.toContain('setCustomAmountFromEvent')
    expect(source).not.toContain('customUnits')
    expect(source).not.toContain('purchase-pricing-open')
    expect(source).not.toContain('body.purchase-pricing-open .console-shell')
    expect(source).toContain('handleSubmitRecharge')
    expect(source).toContain('confirmSubscribe')
    expect(source).toContain("import BaseDialog from '@/components/common/BaseDialog.vue'")
    expect(source).toContain(":show=\"selectedPlan !== null && paymentPhase === 'select'\"")
    expect(source).toContain(':close-on-escape="!submitting"')
    expect(source).toContain(':close-on-click-outside="!submitting"')
    expect(source).toContain('@close="closeSubscriptionDialog"')
    expect(source).toContain('function closeSubscriptionDialog()')
    expect(source).not.toContain('v-if="selectedPlan" class="pricing-confirm-panel')
    expect(source).toContain('displaySubscriptionLimit(plan.daily_limit_usd)')
    expect(source).toContain('hasAnySubscriptionLimit(sub.group)')
  })

  it('defines pricing copy in both locale files', () => {
    for (const messages of [zhMessages, enMessages]) {
      expect(messages.payment.pricing).toBeDefined()
      expect(messages.payment.pricing.flexibleCredit).toBeTruthy()
      expect(messages.payment.pricing.plansTitle).toBeTruthy()
      expect(messages.payment.pricing.faqTitle).toBeTruthy()
      expect(messages.payment.pricing.faq.bulkDiscount.title).toBeTruthy()
      expect(messages.payment.pricing.faq.bulkDiscount.body).toBeTruthy()
      expect(messages.payment.pricing.historyTitle).toBeTruthy()
      const changes = messages.payment.balanceChanges
      expect(changes.title).toBeTruthy()
      expect(changes.description).toMatch(/不含 API 调用消耗|API usage charges are not included/)
      expect(changes.usageLink).toContain('API')
      for (const source of ['admin_credit', 'admin_debit', 'payment', 'redeem'] as const) {
        expect(changes.source[source]).toBeTruthy()
      }
    }
  })

  it('opens USDT in-page and reuses the order after closing without losing the selection', async () => {
    routeState.query = {}
    window.localStorage.clear()
    const { data } = checkoutInfoWithPlansFixture()
    getCheckoutInfo.mockResolvedValue({ data: { ...data, methods: { wxpay: data.methods.wxpay, usdt: data.methods.wxpay },
      recharge_packages: [50, 88].map(pay_amount => ({ id: `p${pay_amount}`, pay_amount, credited_amount: pay_amount, sort_order: pay_amount })),
    } })
    getMyOrders.mockResolvedValue({ data: { items: [], total: 0 } })
    getBalanceChanges.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 10, pages: 0 })
    createOrder.mockReset().mockResolvedValue({ ...jsapiOrderFixture('usdt'), payment_type: 'usdt', result_type: 'order_created', pay_url: 'https://cash.example/pay/checkout/Trade42' })
    const open = vi.spyOn(window, 'open').mockReturnValue(null)
    const wrapper = shallowMount(PaymentView, { global: { stubs: {
      AppLayout: { template: '<div><slot /></div>' },
      BaseDialog: { props: ['show'], template: `<div v-if="show" class="dialog"><button @click="$emit('close')"/><slot /></div>` },
    } } })
    try {
      await flushPromises()
      await wrapper.findAll('.pricing-preset')[1].trigger('click')
      const usdt = wrapper.findAll('.pricing-method-option').find(b => b.text().includes('payment.methods.usdt'))!
      await usdt.trigger('click')
      await wrapper.get('.pricing-recharge-summary button').trigger('click')
      await flushPromises()
      expect(wrapper.get('.dialog payment-status-panel-stub').attributes('orderid')).toBe('123')
      await wrapper.get('.dialog button').trigger('click')
      expect(wrapper.find('.dialog').exists()).toBe(false)
      expect(usdt.classes()).toContain('pricing-method-option--selected')
      expect(wrapper.findAll('.pricing-preset')[1].classes()).toContain('pricing-preset--selected')
      await wrapper.get('.pricing-recharge-summary button').trigger('click')
      expect(wrapper.get('.dialog payment-status-panel-stub').attributes('orderid')).toBe('123')
      expect(createOrder).toHaveBeenCalledTimes(1)
      expect(open).not.toHaveBeenCalled()
    } finally {
      open.mockRestore()
      wrapper.unmount()
      window.localStorage.clear()
    }
  })

  it('prices and submits a subscription in its fallback currency without changing the USDT recharge choice', async () => {
    routeState.query = {}
    window.localStorage.clear()
    createOrder.mockReset()
    getMembershipStatus.mockResolvedValue({ data: null })
    getMyOrders.mockResolvedValue({ data: { items: [], total: 0 } })
    getBalanceChanges.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 10, pages: 0 })
    const { data } = checkoutInfoWithPlansFixture()
    const method = data.methods.wxpay
    getCheckoutInfo.mockResolvedValue({ data: {
      ...data,
      balance_recharge_multiplier: 5,
      recharge_fee_rate: 2,
      methods: {
        usdt: { ...method, currency: 'CNY' },
        stripe: { ...method, currency: 'USD' },
        wxpay: { ...method, currency: 'CNY', single_max: 100 },
      },
    } })
    createOrder.mockResolvedValue({ ...jsapiOrderFixture('sub-token'), payment_type: 'stripe', result_type: 'qr_code', qr_code: 'mock-qr' })
    const wrapper = shallowMount(PaymentView, {
      global: { stubs: {
        AppLayout: { template: '<div><slot /></div>' },
        BaseDialog: { template: '<div class="test-subscription-dialog"><slot /></div>' },
      } },
    })
    try {
      await flushPromises()
      const usdt = wrapper.findAll('.pricing-recharge-card .pricing-method-option').find(button => button.text().includes('payment.methods.usdt'))
      expect(usdt).toBeDefined()
      await usdt!.trigger('click')
      expect(usdt!.classes()).toContain('pricing-method-option--selected')
      expect(wrapper.get('.pricing-plan-price').text()).toContain('$128')
      await wrapper.get('.pricing-plan-card button').trigger('click')
      const dialog = wrapper.get('.test-subscription-dialog')
      expect(dialog.text()).toContain('$128')
      expect(dialog.text()).toContain('$2.56')
      expect(dialog.text()).toContain('$130.56')
      expect(dialog.text()).not.toContain('payment.methods.usdt')
      expect(usdt!.classes()).toContain('pricing-method-option--selected')
      await dialog.get('button.btn-stripe').trigger('click')
      await flushPromises()
      expect(createOrder).toHaveBeenCalledWith(expect.objectContaining({
        order_type: 'subscription', amount: 128, plan_id: 7, payment_type: 'stripe',
      }))
    } finally {
      wrapper.unmount()
    }
  })

  it('keeps subscription checkout amount independent from the balance recharge multiplier', () => {
    const source = readFileSync(resolve(process.cwd(), 'src/views/user/PaymentView.vue'), 'utf8')

    expect(source).toContain("await createOrder(selectedPlan.value.price, 'subscription', selectedPlan.value.id, { paymentType: subscriptionMethod.value })")
    expect(source).toContain('balance_recharge_multiplier')
    expect(source).not.toContain("selectedPlan.value.price * checkout.value.balance_recharge_multiplier")
    expect(source).not.toContain("selectedPlan.value.price * checkout.balance_recharge_multiplier")
  })
})
