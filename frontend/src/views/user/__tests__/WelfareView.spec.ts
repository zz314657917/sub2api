import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createI18n } from 'vue-i18n'
import welfare from '@/i18n/locales/en/welfare'
import type { WelfareNewUserTrial, WelfareOverview } from '@/types'
import { CREDIT_SYMBOL } from '@/utils/credits'
import WelfareView from '../WelfareView.vue'

const { getWelfareOverview, claimWelfareNewUserTrialReward, listRounds, openRound, cancelRound, auth } = vi.hoisted(() => ({
  getWelfareOverview: vi.fn(),
  claimWelfareNewUserTrialReward: vi.fn(),
  listRounds: vi.fn(),
  openRound: vi.fn(),
  cancelRound: vi.fn(),
  auth: { isAdmin: false },
}))

vi.mock('@/api/welfare', () => ({ welfareAPI: { getWelfareOverview, claimWelfareNewUserTrialReward }, adminRechargeDrawAPI: { listRounds, openRound, cancelRound } }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => auth }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<main><slot /></main>' } }))
vi.mock('vue-router', () => ({ useRouter: () => ({ push: vi.fn() }) }))

enableAutoUnmount(afterEach)
afterEach(() => {
  auth.isAdmin = false
  vi.resetAllMocks()
  vi.restoreAllMocks()
})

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
        en: { welfare, common: { refresh: 'Refresh', loading: 'Loading', close: 'Close' } },
      } })],
    },
  })
  await flushPromises()
  return wrapper
}

const managedRound = { id: 8, minimum_net_recharge: 500, capacity: 60, winner_count: 6, reward_amount: 5, joined_count: 1, opened_at: '2026-12-02T00:00:00Z' }
const enabledDraw: WelfareOverview = { ...overview, recharge_draw: {
  recent_winners: [], my_wins: [], participation_count: 0, win_count: 0, history: [], net_recharge: 0, eligible: false,
} }

function dialogButton(label: string): HTMLButtonElement | undefined {
  return [...document.querySelectorAll<HTMLButtonElement>('[role="dialog"] button')].find(button => button.textContent?.trim() === label)
}

async function showDrawSettings(wrapper: Awaited<ReturnType<typeof mountWelfare>>) {
  await wrapper.findAll('button').find(button => button.text() === 'Draw settings')!.trigger('click')
  await flushPromises()
}

describe('draw settings', () => {
  it('hides management from ordinary users and from admins when welfare is disabled', async () => {
    const user = await mountWelfare(enabledDraw)
    expect(user.text()).not.toContain('Draw settings')
    auth.isAdmin = true
    const disabled = await mountWelfare({ ...overview, enabled: false })
    expect(disabled.text()).not.toContain('Draw settings')
    expect(listRounds).not.toHaveBeenCalled()
  })

  it('fetches only after opening and blocks opening a round if listing fails', async () => {
    auth.isAdmin = true
    listRounds.mockRejectedValueOnce(new Error('List unavailable'))
    const wrapper = await mountWelfare(enabledDraw)
    expect(listRounds).not.toHaveBeenCalled()
    await showDrawSettings(wrapper)
    expect(listRounds).toHaveBeenCalledOnce()
    expect(dialogButton('Open a new round')?.disabled).toBe(true)
    expect(document.querySelector('[role="dialog"] [role="alert"]')?.textContent).toContain('List unavailable')
    expect(openRound).not.toHaveBeenCalled()
  })

  it('opens and cancels a round, refreshing both views without closing the dialog', async () => {
    auth.isAdmin = true
    vi.spyOn(window, 'confirm').mockReturnValue(true)
    const openedOverview = { ...enabledDraw, recharge_draw: { ...enabledDraw.recharge_draw!, round: managedRound } }
    const canceled = { ...managedRound, canceled_at: '2026-12-02T01:00:00Z' }
    listRounds.mockResolvedValueOnce([]).mockResolvedValueOnce([managedRound]).mockResolvedValueOnce([canceled])
    openRound.mockResolvedValueOnce(managedRound)
    cancelRound.mockResolvedValueOnce(canceled)
    const wrapper = await mountWelfare(enabledDraw)
    await showDrawSettings(wrapper)
    expect(dialogButton('Open a new round')?.disabled).toBe(false)
    getWelfareOverview.mockResolvedValueOnce(openedOverview)
    dialogButton('Open a new round')!.click()
    await flushPromises()
    expect(openRound).toHaveBeenCalledOnce()
    expect(openRound).toHaveBeenCalledWith({ capacity: 60, winner_count: 6, reward_amount: 5, minimum_net_recharge: 500 })
    expect(wrapper.text()).toContain('Round #8')
    expect(dialogButton('Open a new round')?.disabled).toBe(true)
    getWelfareOverview.mockResolvedValueOnce(enabledDraw)
    dialogButton('Cancel this round')!.click()
    await flushPromises()
    expect(window.confirm).toHaveBeenLastCalledWith(expect.stringContaining('Last reported entries: 1'))
    expect(cancelRound).toHaveBeenCalledOnce()
    expect(cancelRound).toHaveBeenCalledWith(8)
    expect(listRounds).toHaveBeenCalledTimes(3)
    expect(getWelfareOverview).toHaveBeenCalledTimes(3)
    expect(wrapper.text()).not.toContain('Round #8')
    expect(dialogButton('Open a new round')?.disabled).toBe(false)
    expect(document.querySelector('[role="dialog"]')?.textContent).toContain('Canceled')
  })

  it('lets admins cancel when paused and refreshes without hiding a settlement conflict', async () => {
    auth.isAdmin = true
    vi.spyOn(window, 'confirm').mockReturnValue(true)
    listRounds.mockResolvedValueOnce([managedRound]).mockResolvedValueOnce([{ ...managedRound, settled_at: '2026-12-02T01:00:00Z' }])
    cancelRound.mockRejectedValueOnce({ reason: 'WELFARE_DRAW_CANCEL_SETTLED', status: 409 })
    const wrapper = await mountWelfare(overview)
    expect(wrapper.text()).toContain('Lucky Egg Draw · Paused')
    await showDrawSettings(wrapper)
    expect(dialogButton('Open a new round')).toBeUndefined()
    getWelfareOverview.mockResolvedValueOnce(overview)
    dialogButton('Cancel this round')!.click()
    await flushPromises()
    expect(cancelRound).toHaveBeenCalledOnce()
    expect(cancelRound).toHaveBeenCalledWith(8)
    expect(listRounds).toHaveBeenCalledTimes(2)
    expect(getWelfareOverview).toHaveBeenCalledTimes(2)
    expect(document.querySelector('[role="dialog"] [role="alert"]')?.textContent).toContain('already settled')
    expect(dialogButton('Cancel this round')).toBeUndefined()
  })
})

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

  it('shows public winner names, masked emails and the anonymous fallback', async () => {
    const wrapper = await mountWelfare({ ...overview, recharge_draw: {
      ...enabledDraw.recharge_draw!,
      recent_winners: [
        { round_id: 2, reward_amount: 5, display_name: '小星星' },
        { round_id: 2, reward_amount: 5, display_name: 'a***e@example.com' },
        { round_id: 1, reward_amount: 5 },
      ],
    } })
    expect(wrapper.findAll('li bdi').map(name => name.text())).toEqual(['小星星', 'a***e@example.com', 'Anonymous user'])
  })

  it.each([false, true])('shows canceled entries independently of an open round (%s)', async (hasOpenRound) => {
    const wrapper = await mountWelfare({ ...overview, recharge_draw: {
      recent_winners: [], my_wins: [], participation_count: 1, win_count: 0,
      history: [{ round_id: 7, joined_at: '2026-12-01T00:00:00Z', canceled_at: '2026-12-01T01:00:00Z', minimum_net_recharge: 1, reward_amount: 0 }],
      net_recharge: 1, eligible: hasOpenRound,
      round: hasOpenRound ? { id: 8, minimum_net_recharge: 1, capacity: 3, winner_count: 1, reward_amount: 5, joined_count: 0, opened_at: '2026-12-02T00:00:00Z' } : undefined,
    } })
    expect(wrapper.text()).toContain('Round 7 was canceled. No prizes were awarded.')
    expect(wrapper.text()).not.toContain('Not selected this round')
    expect(wrapper.findAll('button').some(button => button.text() === 'Join this round')).toBe(hasOpenRound)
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
    expect(wrapper.text()).toContain('more than 0.12345678 points from your balance yesterday (site time)')
    expect(wrapper.text()).toContain(`Your actual balance spend yesterday: ${CREDIT_SYMBOL} 0${decimalSeparator}12345679`)
    expect(wrapper.text()).not.toContain(`${CREDIT_SYMBOL} 0${decimalSeparator}12345679 points`)
    expect(wrapper.text()).toContain('Yesterday’s balance spend did not exceed the threshold.')
    expect(wrapper.text()).not.toContain('Join this round')
  })
})
