import { describe, expect, it } from 'vitest'
import { calculatePaymentPreview, currencySymbol, formatPaymentAmount, formatPaymentAmountCompact, inferPaymentPrincipal } from '../currency'

describe('formatPaymentAmount', () => {
  it('uses the currency default fraction digits', () => {
    expect(formatPaymentAmount(100, 'JPY', 'en-US')).not.toContain('.00')
    expect(formatPaymentAmount(100, 'KRW', 'en-US')).not.toContain('.00')
    expect(formatPaymentAmount(100, 'HKD', 'en-US')).toContain('.00')
  })

  it('uses backend payment precision even when Intl defaults differ', () => {
    expect(formatPaymentAmount(7.071, 'IQD', 'en-US')).toContain('7.071')
    expect(formatPaymentAmountCompact(7.071, 'IQD', 'en-US')).toContain('7.071')
    expect(formatPaymentAmount(100, 'CLF', 'en-US')).toContain('100.00')
    expect(formatPaymentAmount(100, 'CLF', 'en-US')).not.toContain('100.0000')
  })
})

describe('calculatePaymentPreview', () => {
  it.each([
    { amount: 7, feeRate: 1, currency: 'CNY', feeAmount: 0.07, totalAmount: 7.07 },
    { amount: 100, feeRate: 1.1, currency: 'CNY', feeAmount: 1.1, totalAmount: 101.1 },
    { amount: 7.001, feeRate: 1, currency: 'IQD', feeAmount: 0.071, totalAmount: 7.072 },
  ])('calculates $currency fee and total using backend rounding', ({ amount, feeRate, currency, feeAmount, totalAmount }) => {
    expect(calculatePaymentPreview(amount, feeRate, currency)).toEqual({ feeAmount, totalAmount })
  })
})

describe('inferPaymentPrincipal', () => {
  it('finds the unique currency-unit principal that produces the stored total', () => {
    expect(inferPaymentPrincipal(8, 1, 'JPY')).toBe(7)
    expect(inferPaymentPrincipal(103, 3, 'CNY')).toBe(100)
    expect(inferPaymentPrincipal(7.072, 1, 'IQD')).toBe(7.001)
  })
})

describe('formatPaymentAmountCompact', () => {
  it('removes insignificant trailing zeros', () => {
    expect(formatPaymentAmountCompact(80, 'CNY', 'zh-CN')).not.toContain('.00')
    expect(formatPaymentAmountCompact(699.5, 'CNY', 'zh-CN')).toContain('.5')
  })
})

describe('currencySymbol', () => {
  it('uses configured symbols and falls back to normalized currency code', () => {
    expect(currencySymbol('usd')).toBe('$')
    expect(currencySymbol('CNY')).toBe('¥')
    expect(currencySymbol('hkd')).toBe('HK$')
    expect(currencySymbol('xyz')).toBe('XYZ')
    expect(currencySymbol('bad-code')).toBe('¥')
  })
})
