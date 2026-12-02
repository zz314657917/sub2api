import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createI18n } from 'vue-i18n'
import welfare from '@/i18n/locales/en/welfare'
import type { WelfareNewUserTrial, WelfareOverview } from '@/types'
import { CREDIT_SYMBOL } from '@/utils/credits'
import WelfareView from '../WelfareView.vue'

const { getWelfareOverview, claimWelfareNewUserTrialReward } = vi.hoisted(() => ({
  getWelfareOverview: vi.fn(),
  claimWelfareNewUserTrialReward: vi.fn(),
}))

vi.mock('@/api/welfare', () => ({ welfareAPI: { getWelfareOverview, claimWelfareNewUserTrialReward } }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<main><slot /></main>' } }))
vi.mock('vue-router', () => ({ useRouter: () => ({ push: vi.fn() }) }))

enableAutoUnmount(afterEach)
afterEach(() => vi.resetAllMocks())

const overview: WelfareOverview = {
  enabled: true,
  modules: { daily_checkin: false, new_user_trial: true, recharge: false, vip: false },
}

const trial: WelfareNewUserTrial = {
  enabled: true,
  quota_amount: 10,
  quota_used: 2,
  remaining_quota: 8,
  success_reward_amount: 3,
  success_reward_claimable: true,
  success_reward_claimed: false,
  success_reward_reason: '',
  status: 'active',
  can_use: true,
  reason: '',
}

async function mountWelfare(data: WelfareOverview) {
  getWelfareOverview.mockResolvedValueOnce(data)
  const wrapper = mount(WelfareView, {
    global: {
      plugins: [createPinia(), createI18n({ legacy: false, locale: 'en', messages: {
        en: { welfare, common: { refresh: 'Refresh', loading: 'Loading' } },
      } })],
    },
  })
  await flushPromises()
  return wrapper
}

const decimalSeparator = new Intl.NumberFormat().formatToParts(0.1).find(part => part.type === 'decimal')?.value ?? '.'

describe('welfare balances and eligibility', () => {
  it('keeps usable trial credits after claiming the first-call reward', async () => {
    const claimedTrial = { ...trial, success_reward_claimed: true, success_reward_claimable: false }
    claimWelfareNewUserTrialReward.mockResolvedValueOnce({ new_user_trial: claimedTrial, claimed_amount: 3 })
    const wrapper = await mountWelfare({ ...overview, new_user_trial: trial })
    getWelfareOverview.mockResolvedValueOnce({ ...overview, new_user_trial: claimedTrial })
    const reward = '[data-testid="welfare-trial-reward-claim"]'
    await wrapper.get(reward).trigger('click')
    await flushPromises()

    expect(claimWelfareNewUserTrialReward).toHaveBeenCalledOnce()
    expect(wrapper.get(reward).text()).toBe('Claimed')
    expect(wrapper.get<HTMLButtonElement>(reward).element.disabled).toBe(true)
    expect(wrapper.get<HTMLButtonElement>('[data-testid="welfare-trial-claim"]').element.disabled).toBe(false)
    expect(wrapper.text()).toContain(`${CREDIT_SYMBOL} 8${decimalSeparator}00`)
  })

  it('keeps the claimed trial card hidden once the credits are no longer usable', async () => {
    const wrapper = await mountWelfare({ ...overview, new_user_trial: {
      ...trial, success_reward_claimed: true, success_reward_claimable: false,
      can_use: false, remaining_quota: 0, status: 'exhausted',
    } })
    expect(wrapper.find('[data-testid="welfare-trial-claim"]').exists()).toBe(false)
  })

  it.each([undefined, 0, -1, 0.00000001])('shows historical vouchers only with a positive available amount (%s)', async (amount) => {
    const wrapper = await mountWelfare({ ...overview, voucher_wallet: amount === undefined ? null : {
      balance: 10, voucher_available: amount, total_available: 10 + amount, next_expires_at: '2027-01-01T00:00:00Z',
    } })
    if (amount !== undefined && amount > 0) {
      expect(wrapper.text()).toContain('Voucher balance')
      expect(wrapper.text()).toContain(`${CREDIT_SYMBOL} 0${decimalSeparator}00000001`)
      expect(wrapper.text()).toContain('Next expires:')
      expect(wrapper.text()).not.toContain('No welfare available')
    } else {
      expect(wrapper.text()).not.toContain('Voucher balance')
      expect(wrapper.text()).not.toContain('Next expires:')
      expect(wrapper.text()).toContain('No welfare available')
    }
  })

  it('shows eight decimal places without duplicating the credit unit or deriving eligibility from display', async () => {
    const wrapper = await mountWelfare({ ...overview, recharge_draw: {
      recent_winners: [], my_wins: [], participation_count: 0, win_count: 0, history: [],
      net_recharge: 1, recharge_eligible: true, eligible: false, yesterday_spend: '0.12345679',
      round: {
        id: 1, minimum_net_recharge: 1, minimum_yesterday_spend: 0.12345678,
        capacity: 2, winner_count: 1, reward_amount: 10, joined_count: 0, opened_at: '2026-12-01T00:00:00Z',
      },
    } })
    expect(wrapper.text()).toContain(`exceed ${CREDIT_SYMBOL} 0${decimalSeparator}12345678 (site time)`)
    expect(wrapper.text()).toContain(`Your actual balance spend yesterday: ${CREDIT_SYMBOL} 0${decimalSeparator}12345679`)
    expect(wrapper.text()).not.toContain(`${CREDIT_SYMBOL} 0${decimalSeparator}12345679 points`)
    expect(wrapper.text()).toContain('Yesterday’s balance spend did not exceed the threshold.')
    expect(wrapper.text()).not.toContain('Join this round')
  })
})
