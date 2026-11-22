import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'

const welfareView = readFileSync(resolve(process.cwd(), 'src/views/user/WelfareView.vue'), 'utf8')

const paymentView = readFileSync(resolve(process.cwd(), 'src/views/user/PaymentView.vue'), 'utf8')

describe('user recharge gifts', () => {
  it('separates fixed and estimated first-recharge gifts at checkout', () => {
    expect(paymentView).toContain('pkg.fixed_bonus_amount')
    expect(paymentView).toContain('pkg.effective_first_bonus_amount')
    expect(paymentView).toContain("pt('firstGiftEstimate')")
  })

  it('does not offer the legacy welfare claim', () => {
    expect(welfareView).not.toContain('data-testid="welfare-recharge-go"')
    expect(welfareView).not.toContain('claimWelfareFirstRechargeBonus')
  })
})
