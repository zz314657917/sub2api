export const DEFAULT_PAYMENT_CURRENCY = 'CNY'

const PAYMENT_CURRENCY_SYMBOLS: Record<string, string> = {
  USD: '$',
  CNY: '¥',
  RMB: '¥',
  EUR: '€',
  GBP: '£',
  JPY: '¥',
  HKD: 'HK$',
  TWD: 'NT$',
  KRW: '₩',
  AUD: 'A$',
  CAD: 'C$',
  SGD: 'S$',
  NZD: 'NZ$',
  MOP: 'MOP$',
  MYR: 'RM',
  THB: '฿',
  PHP: '₱',
  INR: '₹',
}

export function normalizePaymentCurrency(currency?: string | null): string {
  const normalized = String(currency || '').trim().toUpperCase()
  return /^[A-Z]{3}$/.test(normalized) ? normalized : DEFAULT_PAYMENT_CURRENCY
}

export function currencySymbol(currency?: string | null): string {
  const normalized = normalizePaymentCurrency(currency)
  return PAYMENT_CURRENCY_SYMBOLS[normalized] || normalized
}

// Payment precision follows backend/internal/payment/currency.go, not the runtime's Intl defaults.
const ZERO_DECIMAL_CURRENCIES = new Set([
  'BIF', 'CLP', 'DJF', 'GNF', 'JPY', 'KMF', 'KRW', 'MGA', 'PYG', 'RWF', 'VND', 'VUV', 'XAF', 'XOF', 'XPF', 'ISK', 'UGX',
])
const THREE_DECIMAL_CURRENCIES = new Set(['BHD', 'IQD', 'JOD', 'KWD', 'LYD', 'OMR', 'TND'])

export function paymentCurrencyFractionDigits(currency: string): number {
  if (ZERO_DECIMAL_CURRENCIES.has(currency)) return 0
  if (THREE_DECIMAL_CURRENCIES.has(currency)) return 3
  return 2
}

function decimalParts(value: number): [coefficient: bigint, exponent: number] {
  const [mantissa, exponent = '0'] = value.toString().split('e')
  const [whole, fraction = ''] = mantissa.split('.')
  return [BigInt(whole + fraction), Number(exponent) - fraction.length]
}

// Scale a nonnegative decimal coefficient to an integer, without binary-float rounding.
function roundDecimalToInt(coefficient: bigint, exponent: number, roundUp = false): bigint {
  if (exponent >= 0) return coefficient * 10n ** BigInt(exponent)
  const divisor = 10n ** BigInt(-exponent)
  return (coefficient + (roundUp ? divisor - 1n : divisor / 2n)) / divisor
}

/** Compute a checkout preview using the same fee rounding as backend/internal/payment/fee.go. */
export function calculatePaymentPreview(amount: number, feeRate: number, currency?: string | null): {
  feeAmount: number
  totalAmount: number
} {
  if (!Number.isFinite(amount) || amount <= 0) return { feeAmount: 0, totalAmount: 0 }

  const digits = paymentCurrencyFractionDigits(normalizePaymentCurrency(currency))
  const [amountCoefficient, amountExponent] = decimalParts(amount)
  const amountMinor = roundDecimalToInt(amountCoefficient, amountExponent + digits)
  let feeMinor = 0n
  if (Number.isFinite(feeRate) && feeRate > 0) {
    const [rateCoefficient, rateExponent] = decimalParts(feeRate)
    // shopspring/decimal Div first rounds to 16 decimal places, then RoundUp applies the currency precision.
    const divisionDigits = 16
    const dividedFee = roundDecimalToInt(amountCoefficient * rateCoefficient, amountExponent + rateExponent - 2 + divisionDigits)
    feeMinor = roundDecimalToInt(dividedFee, digits - divisionDigits, true)
  }
  // The fee is already an integer number of minor units, so adding it commutes with rounding the positive total.
  return { feeAmount: Number(`${feeMinor}e-${digits}`), totalAmount: Number(`${amountMinor + feeMinor}e-${digits}`) }
}

/** Recover the charged principal from a total using backend fee rounding when the credited order amount differs. */
export function inferPaymentPrincipal(totalAmount: number, feeRate: number, currency?: string | null): number {
  if (!Number.isFinite(totalAmount) || totalAmount <= 0 || !Number.isFinite(feeRate) || feeRate <= 0) {
    return Number.isFinite(totalAmount) && totalAmount > 0 ? totalAmount : 0
  }

  const digits = paymentCurrencyFractionDigits(normalizePaymentCurrency(currency))
  const scale = 10 ** digits
  const totalMinor = Math.round(totalAmount * scale)
  const estimate = Math.round((totalMinor / (1 + feeRate / 100)))
  const matching: number[] = []
  for (let delta = -2; delta <= 2; delta += 1) {
    const principalMinor = estimate + delta
    if (principalMinor <= 0) continue
    const principal = principalMinor / scale
    if (calculatePaymentPreview(principal, feeRate, currency).totalAmount === totalMinor / scale) {
      matching.push(principal)
    }
  }
  return matching.length === 1 ? matching[0] : estimate / scale
}

function trimFractionTrailingZeros(value: string): string {
  if (!value.includes('.')) return value
  return value.replace(/(\.\d*?[1-9])0+$/, '$1').replace(/\.0+$/, '')
}

export function formatPaymentAmount(amount: number, currency?: string | null, locale?: string): string {
  const normalized = normalizePaymentCurrency(currency)
  const fractionDigits = paymentCurrencyFractionDigits(normalized)
  const value = Number.isFinite(amount) ? amount : 0
  try {
    return new Intl.NumberFormat(locale || undefined, {
      style: 'currency',
      currency: normalized,
      currencyDisplay: 'narrowSymbol',
      minimumFractionDigits: fractionDigits,
      maximumFractionDigits: fractionDigits,
    }).format(value)
  } catch {
    return `${normalized} ${value.toFixed(fractionDigits)}`
  }
}

export function formatPaymentAmountCompact(amount: number, currency?: string | null, locale?: string): string {
  const normalized = normalizePaymentCurrency(currency)
  const fractionDigits = paymentCurrencyFractionDigits(normalized)
  const value = Number.isFinite(amount) ? amount : 0
  try {
    return new Intl.NumberFormat(locale || undefined, {
      style: 'currency',
      currency: normalized,
      currencyDisplay: 'narrowSymbol',
      minimumFractionDigits: 0,
      maximumFractionDigits: fractionDigits,
    }).format(value)
  } catch {
    return `${normalized} ${trimFractionTrailingZeros(value.toFixed(fractionDigits))}`
  }
}
