import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

const pollOrderStatus = vi.hoisted(() => vi.fn())
const cancelOrder = vi.hoisted(() => vi.fn())
const verifyOrder = vi.hoisted(() => vi.fn())
const showError = vi.hoisted(() => vi.fn())
const toCanvas = vi.hoisted(() => vi.fn())

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key,
    }),
  }
})

vi.mock('@/stores/payment', () => ({
  usePaymentStore: () => ({
    pollOrderStatus,
  }),
}))

vi.mock('@/stores', () => ({
  useAppStore: () => ({
    showError,
  }),
}))

vi.mock('@/api/payment', () => ({
  paymentAPI: {
    cancelOrder,
    verifyOrder,
  },
}))

vi.mock('qrcode', () => ({
  default: {
    toCanvas,
  },
}))

import PaymentStatusPanel from '../PaymentStatusPanel.vue'

const orderFactory = (status: string, paymentType = 'alipay') => ({
  id: 42,
  user_id: 9,
  amount: 88,
  pay_amount: 88,
  fee_rate: 0,
  payment_type: paymentType,
  out_trade_no: 'sub2_20260420abcd1234',
  status,
  order_type: 'balance',
  created_at: '2026-04-20T12:00:00Z',
  expires_at: '2099-01-01T12:30:00Z',
  refund_amount: 0,
  ...(status === 'COMPLETED' || status === 'RECHARGING' ? { paid_at: '2026-04-20T12:01:00Z' } : {}),
})

describe('PaymentStatusPanel', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    pollOrderStatus.mockReset()
    cancelOrder.mockReset()
    verifyOrder.mockReset()
    showError.mockReset()
    toCanvas.mockReset().mockResolvedValue(undefined)
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('treats RECHARGING as a successful terminal state', async () => {
    pollOrderStatus.mockResolvedValue(orderFactory('RECHARGING'))

    const wrapper = mount(PaymentStatusPanel, {
      props: {
        orderId: 42,
        qrCode: 'https://pay.example.com/qr/42',
        expiresAt: '2099-01-01T12:30:00Z',
        paymentType: 'alipay',
        orderType: 'balance',
      },
      global: {
        stubs: {
          Icon: true,
        },
      },
    })

    await flushPromises()
    await vi.advanceTimersByTimeAsync(3000)
    await flushPromises()

    expect(pollOrderStatus).toHaveBeenCalledWith(42, expect.any(Function))
    expect(wrapper.text()).toContain('payment.result.success')
    expect(wrapper.emitted('success')).toHaveLength(1)
  })

  it('keeps a USDT paid fulfillment failure visible without offering payment controls', async () => {
    pollOrderStatus.mockResolvedValue({ ...orderFactory('FAILED', 'usdt'), paid_at: '2026-04-20T12:01:00Z' })

    const wrapper = mount(PaymentStatusPanel, {
      props: { orderId: 42, qrCode: 'https://pay.example.com/qr/42', expiresAt: '2099-01-01T12:30:00Z', paymentType: 'usdt', payUrl: 'https://pay.example.com/session/42' },
      global: { stubs: { Icon: true } },
    })
    await flushPromises()
    await vi.advanceTimersByTimeAsync(3000)
    await flushPromises()

    expect(wrapper.text()).toContain('payment.result.usdtFulfillmentError')
    expect(wrapper.text()).not.toContain('payment.qr.cancelOrder')
    expect(wrapper.text()).not.toContain('payment.qr.openPayWindow')
    expect(wrapper.emitted('settled')).toBeUndefined()
  })

  it('keeps a USDT paid order processing after the expiry time without reopening payment', async () => {
    pollOrderStatus.mockResolvedValue(orderFactory('RECHARGING', 'usdt'))

    const wrapper = mount(PaymentStatusPanel, {
      props: { orderId: 42, qrCode: '', expiresAt: '2099-01-01T12:30:00Z', paymentType: 'usdt' },
      global: { stubs: { Icon: true } },
    })
    await flushPromises()
    await vi.advanceTimersByTimeAsync(3000)
    await flushPromises()

    expect(wrapper.text()).not.toContain('payment.result.success')
    expect(wrapper.text()).toContain('payment.result.usdtPaidProcessing')
    expect(wrapper.text()).not.toContain('payment.qr.waitingPayment')
    expect(wrapper.text()).not.toContain('payment.qr.cancelOrder')
    expect(wrapper.text()).not.toContain('payment.qr.openPayWindow')
    await vi.advanceTimersByTimeAsync(31 * 60 * 1000)
    expect(wrapper.text()).toContain('payment.result.usdtPaidProcessing')
    expect(wrapper.text()).not.toContain('payment.qr.expired')
  })

  it('shows reopen button in QR mode when payUrl is also available', async () => {
    const openSpy = vi.spyOn(window, 'open').mockReturnValue({ closed: false } as Window)

    const wrapper = mount(PaymentStatusPanel, {
      props: {
        orderId: 42,
        qrCode: 'https://pay.example.com/qr/42',
        payUrl: 'https://pay.example.com/session/42',
        expiresAt: '2099-01-01T12:30:00Z',
        paymentType: 'alipay',
        orderType: 'balance',
      },
      global: {
        stubs: {
          Icon: true,
        },
      },
    })

    await flushPromises()
    expect(wrapper.text()).toContain('payment.qr.openPayWindow')

    await wrapper.get('button.btn.btn-secondary.text-sm').trigger('click')
    expect(openSpy).toHaveBeenCalledWith(
      'https://pay.example.com/session/42',
      'paymentPopup',
      expect.any(String),
    )

    openSpy.mockRestore()
  })

  it('actively verifies a stuck pending order and settles it when upstream confirms payment', async () => {
    pollOrderStatus.mockResolvedValue(orderFactory('PENDING'))
    verifyOrder.mockResolvedValue({
      data: orderFactory('COMPLETED'),
    })

    const wrapper = mount(PaymentStatusPanel, {
      props: {
        orderId: 42,
        qrCode: 'https://pay.example.com/qr/42',
        expiresAt: '2099-01-01T12:30:00Z',
        paymentType: 'wxpay',
        orderType: 'balance',
      },
      global: {
        stubs: {
          Icon: true,
        },
      },
    })

    await flushPromises()
    await vi.advanceTimersByTimeAsync(3000)
    await flushPromises()

    expect(pollOrderStatus).toHaveBeenCalledWith(42, expect.any(Function))
    expect(verifyOrder).toHaveBeenCalledWith('sub2_20260420abcd1234')
    expect(wrapper.text()).toContain('payment.result.success')
    expect(wrapper.emitted('success')).toHaveLength(1)
  })

  it('hides payment controls while checking the order after expiry', async () => {
    let resolvePoll!: (order: ReturnType<typeof orderFactory>) => void
    pollOrderStatus.mockImplementationOnce(() => new Promise(resolve => { resolvePoll = resolve }))
    vi.setSystemTime(new Date('2026-04-20T12:00:00Z'))

    const wrapper = mount(PaymentStatusPanel, {
      props: {
        orderId: 42,
        qrCode: 'https://pay.example.com/qr/42',
        expiresAt: '2026-04-20T12:00:01Z',
        paymentType: 'alipay',
        payUrl: 'https://pay.example.com/session/42',
      },
      global: { stubs: { Icon: true } },
    })

    await flushPromises()
    await vi.advanceTimersByTimeAsync(1000)
    expect(wrapper.text()).not.toContain('payment.qr.cancelOrder')
    expect(wrapper.text()).not.toContain('payment.qr.openPayWindow')
    expect(wrapper.text()).not.toContain('payment.qr.expired')

    resolvePoll(orderFactory('COMPLETED'))
    await flushPromises()
    expect(wrapper.text()).toContain('payment.result.success')
    expect(wrapper.emitted('success')).toHaveLength(1)
  })

  it('refreshes the QR code when order payment props change, including clearing it', async () => {
    const wrapper = mount(PaymentStatusPanel, {
      props: {
        orderId: 42,
        qrCode: 'https://pay.example.com/qr/42',
        expiresAt: '2099-01-01T12:30:00Z',
        paymentType: 'alipay',
      },
      global: { stubs: { Icon: true } },
    })
    await flushPromises()
    expect(toCanvas).toHaveBeenLastCalledWith(expect.any(HTMLCanvasElement), 'https://pay.example.com/qr/42', expect.any(Object))

    await wrapper.setProps({ orderId: 43, qrCode: '' })
    await flushPromises()
    expect(wrapper.find('canvas').exists()).toBe(false)

    await wrapper.setProps({ orderId: 44, qrCode: 'https://pay.example.com/qr/44' })
    await flushPromises()
    expect(toCanvas).toHaveBeenLastCalledWith(expect.any(HTMLCanvasElement), 'https://pay.example.com/qr/44', expect.any(Object))
  })

  it('does not apply an old expiry response to a replacement order', async () => {
    let resolveOldPoll!: (order: ReturnType<typeof orderFactory>) => void
    pollOrderStatus.mockImplementationOnce(() => new Promise(resolve => { resolveOldPoll = resolve }))
    vi.setSystemTime(new Date('2026-04-20T12:00:00Z'))

    const wrapper = mount(PaymentStatusPanel, {
      props: {
        orderId: 42,
        qrCode: 'https://pay.example.com/qr/42',
        expiresAt: '2026-04-20T12:00:01Z',
        paymentType: 'alipay',
      },
      global: { stubs: { Icon: true } },
    })

    await flushPromises()
    await vi.advanceTimersByTimeAsync(1000)
    await wrapper.setProps({ orderId: 43, expiresAt: '2099-01-01T12:30:00Z' })
    pollOrderStatus.mockResolvedValueOnce(orderFactory('PENDING'))
    resolveOldPoll(orderFactory('COMPLETED'))
    await flushPromises()

    expect(wrapper.text()).not.toContain('payment.result.success')
    expect(wrapper.text()).not.toContain('payment.qr.expired')
    expect(wrapper.text()).toContain('payment.qr.waitingPayment')
  })

  it('only exposes a restored USDT checkout after an explicit pending response', async () => {
    const url = 'https://cash.example/pay/checkout/Trade42'
    pollOrderStatus.mockRejectedValueOnce(new Error('offline')).mockResolvedValueOnce({ ...orderFactory('PENDING', 'usdt'), usdt_checkout_url: url })
    const wrapper = mount(PaymentStatusPanel, {
      props: { orderId: 42, qrCode: '', expiresAt: '2099-01-01T12:30:00Z', paymentType: 'usdt', payUrl: 'https://pay.example.com/session/42' },
    })
    expect(wrapper.find('button').exists()).toBe(false)
    await flushPromises()
    expect(wrapper.find('button').exists()).toBe(false)
    await vi.advanceTimersByTimeAsync(3000)
    expect(wrapper.get('iframe').attributes('src')).toBe(url)
    expect(wrapper.get('iframe').attributes('sandbox')).not.toContain('allow-top-navigation')
    expect(wrapper.text()).not.toContain('payment.qr.openPayWindow')
    pollOrderStatus.mockResolvedValueOnce(orderFactory('PAID', 'usdt'))
    await vi.advanceTimersByTimeAsync(3000)
    expect(wrapper.find('iframe').exists()).toBe(false)
    expect(wrapper.text()).toContain('payment.result.usdtPaidProcessing')
    await wrapper.setProps({ orderId: 43 })
    expect(wrapper.find('button').exists()).toBe(false)
    wrapper.unmount()
  })

  it.each(['PAID', 'RECHARGING', 'COMPLETED'])('ignores cancellation arriving after %s', async status => {
    let finishCancel!: (response: { data: { message: string } }) => void
    cancelOrder.mockImplementationOnce(() => new Promise(resolve => { finishCancel = resolve }))
    pollOrderStatus.mockResolvedValueOnce(orderFactory('PENDING', 'usdt'))
      .mockResolvedValueOnce({ ...orderFactory(status, 'usdt'), paid_at: '2026-04-20T12:01:00Z' })
    const wrapper = mount(PaymentStatusPanel, {
      props: { orderId: 42, qrCode: '', expiresAt: '2099-01-01T12:30:00Z', paymentType: 'usdt' },
      global: { stubs: { Icon: true } },
    })
    await flushPromises()
    await wrapper.get('button').trigger('click')
    await vi.advanceTimersByTimeAsync(3000)
    finishCancel({ data: { message: 'cancelled' } })
    await flushPromises()
    expect(wrapper.text()).toContain(status === 'COMPLETED' ? 'payment.result.success' : 'payment.result.usdtPaidProcessing')
    expect(wrapper.text()).not.toContain('payment.qr.cancelled')
    wrapper.unmount()
  })

  it('hides USDT payment controls immediately when cancellation reports already paid', async () => {
    cancelOrder.mockResolvedValue({ data: { message: 'already_paid' } })
    let resolvePoll!: (order: ReturnType<typeof orderFactory>) => void
    pollOrderStatus.mockResolvedValueOnce(orderFactory('PENDING', 'usdt'))
      .mockImplementationOnce(() => new Promise(resolve => { resolvePoll = resolve }))

    const wrapper = mount(PaymentStatusPanel, {
      props: {
        orderId: 42,
        qrCode: 'https://pay.example.com/qr/42',
        expiresAt: '2099-01-01T12:30:00Z',
        paymentType: 'usdt',
        payUrl: 'https://pay.example.com/session/42',
      },
      global: { stubs: { Icon: true } },
    })
    await flushPromises()

    await wrapper.get('button.btn.btn-secondary.w-full').trigger('click')
    await flushPromises()
    expect(wrapper.text()).not.toContain('payment.qr.cancelOrder')
    expect(wrapper.text()).not.toContain('payment.qr.openPayWindow')

    resolvePoll(orderFactory('PENDING', 'usdt'))
    await flushPromises()
    expect(wrapper.text()).not.toContain('payment.qr.cancelOrder')
    expect(wrapper.text()).not.toContain('payment.qr.openPayWindow')
    expect(wrapper.text()).not.toContain('payment.result.usdtPaidProcessing')

    pollOrderStatus.mockResolvedValueOnce(orderFactory('RECHARGING', 'usdt'))
    await vi.advanceTimersByTimeAsync(3000)
    await flushPromises()
    expect(wrapper.text()).toContain('payment.result.usdtPaidProcessing')
  })

  it('rechecks USDT cancellation with an empty success message instead of claiming it cancelled', async () => {
    cancelOrder.mockResolvedValue({ data: { message: '  ' } })
    let resolvePoll!: (order: ReturnType<typeof orderFactory>) => void
    pollOrderStatus.mockResolvedValueOnce(orderFactory('PENDING', 'usdt'))
      .mockImplementationOnce(() => new Promise(resolve => { resolvePoll = resolve }))

    const wrapper = mount(PaymentStatusPanel, {
      props: { orderId: 42, qrCode: '', expiresAt: '2099-01-01T12:30:00Z', paymentType: 'usdt', payUrl: 'https://pay.example.com/session/42' },
      global: { stubs: { Icon: true } },
    })
    await flushPromises()
    await wrapper.get('button.btn.btn-secondary.w-full').trigger('click')
    await flushPromises()

    expect(wrapper.text()).not.toContain('payment.qr.cancelled')
    expect(wrapper.text()).not.toContain('payment.qr.cancelOrder')
    expect(wrapper.text()).not.toContain('payment.qr.openPayWindow')
    resolvePoll(orderFactory('RECHARGING', 'usdt'))
    await flushPromises()
    expect(wrapper.text()).toContain('payment.result.usdtPaidProcessing')
    wrapper.unmount()
  })

  it('does not mark an expired USDT order expired when payment is confirmed as processing', async () => {
    vi.setSystemTime(new Date('2026-04-20T12:00:00Z'))
    pollOrderStatus.mockResolvedValueOnce(orderFactory('RECHARGING', 'usdt'))

    const wrapper = mount(PaymentStatusPanel, {
      props: {
        orderId: 42,
        qrCode: '',
        expiresAt: '2026-04-20T12:00:01Z',
        paymentType: 'usdt',
      },
      global: { stubs: { Icon: true } },
    })

    await flushPromises()
    await vi.advanceTimersByTimeAsync(1000)
    await flushPromises()

    expect(wrapper.text()).toContain('payment.result.usdtPaidProcessing')
    expect(wrapper.text()).not.toContain('payment.qr.expired')
  })

  it('uses group-buy success copy for group-buy orders', async () => {
    pollOrderStatus.mockResolvedValue(orderFactory('COMPLETED'))

    const wrapper = mount(PaymentStatusPanel, {
      props: {
        orderId: 42,
        qrCode: 'https://pay.example.com/qr/42',
        expiresAt: '2099-01-01T12:30:00Z',
        paymentType: 'alipay',
        orderType: 'group_buy',
      },
      global: {
        stubs: {
          Icon: true,
        },
      },
    })

    await flushPromises()
    await vi.advanceTimersByTimeAsync(3000)
    await flushPromises()

    expect(wrapper.text()).toContain('payment.result.groupBuySuccess')
  })
})
