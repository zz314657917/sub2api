<template>
  <AppLayout>
    <div class="mx-auto w-full max-w-[96rem] space-y-5">
      <div :class="overview?.enabled && !error ? 'card flex items-center justify-between gap-4 px-5 py-4 sm:px-6' : 'flex justify-end'">
        <div v-if="overview?.enabled && !error" class="min-w-0">
          <h2 class="text-sm font-semibold text-gray-700 dark:text-gray-200">{{ t('welfare.lifetimePoints') }}</h2>
          <p data-testid="welfare-lifetime-points" class="my-1 text-2xl font-bold tabular-nums">{{ overview.lifetime_reward_points == null ? '—' : formatAmount(overview.lifetime_reward_points) }}</p>
          <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('welfare.lifetimeHint') }}</p>
        </div>
        <button class="btn btn-secondary h-10 shrink-0" type="button" :disabled="loading" @click="loadOverview">
          {{ t('common.refresh') }}
        </button>
      </div>

      <div v-if="loading" class="card flex min-h-[280px] items-center justify-center p-8">
        <div class="text-center">
          <div class="mx-auto h-8 w-8 animate-spin rounded-full border-2 border-[#cc785c] border-t-transparent"></div>
          <p class="mt-3 text-sm text-gray-500 dark:text-gray-400">{{ t('common.loading') }}</p>
        </div>
      </div>

      <div v-else-if="error" class="card p-8 text-center">
        <h2 class="text-lg font-semibold text-gray-900 dark:text-white">{{ t('welfare.errorTitle') }}</h2>
        <p class="mt-2 text-sm text-gray-500 dark:text-gray-400">{{ error }}</p>
        <button class="btn btn-primary mt-5" type="button" @click="loadOverview">{{ t('welfare.retry') }}</button>
      </div>

      <div v-else-if="overview && !overview.enabled" class="card p-8 text-center">
        <h2 class="text-lg font-semibold text-gray-900 dark:text-white">{{ t('welfare.disabledTitle') }}</h2>
        <p class="mt-2 text-sm text-gray-500 dark:text-gray-400">{{ t('welfare.disabledDescription') }}</p>
      </div>

      <template v-else-if="overview">
        <section v-if="voucherWallet" class="card flex flex-wrap items-center justify-between gap-x-4 gap-y-2 px-5 py-4 sm:px-6">
          <div>
            <h2 class="text-sm font-semibold text-gray-700 dark:text-gray-200">{{ t('welfare.wallet.voucher') }}</h2>
            <p class="mt-1 text-xl font-bold tabular-nums">{{ formatCreditExact(voucherWallet.voucher_available) }}</p>
          </div>
          <p v-if="voucherWallet.next_expires_at" class="text-sm text-gray-500 dark:text-gray-400">
            {{ t('welfare.wallet.nextExpiresAt', { time: formatDateTime(voucherWallet.next_expires_at) }) }}
          </p>
        </section>

        <div v-if="draw" class="grid items-start gap-4 lg:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]">
          <section class="card min-w-0 overflow-hidden border-t-4 border-t-primary-500 bg-gradient-to-br from-primary-50 to-white p-5 dark:from-dark-700 dark:to-dark-800 sm:p-6 lg:col-start-1 lg:row-start-1 lg:flex lg:min-h-72 lg:flex-col lg:justify-between">
            <div class="flex flex-col gap-5 lg:flex-row lg:items-end lg:justify-between">
              <header class="min-w-0 max-w-2xl">
                <p v-if="draw.round" class="mb-3 text-xs font-semibold tabular-nums text-primary-700 dark:text-primary-300">
                  {{ t('welfare.draw.numberedRound', { id: draw.round.id }) }}
                </p>
                <div class="flex flex-wrap items-center gap-3">
                  <h2 class="text-2xl font-bold text-gray-900 dark:text-white sm:text-3xl">{{ t('welfare.draw.title') }}</h2>
                  <button v-if="canManageDraw" type="button" class="btn btn-secondary" @click="drawSettingsOpen = true">{{ t('welfare.draw.settings') }}</button>
                </div>
                <p class="mt-2 text-sm leading-relaxed text-gray-600 dark:text-gray-300">{{ draw.round ? t('welfare.draw.rules', { minimum: draw.round.minimum_net_recharge }) : t('welfare.draw.rulesWithoutRound') }}</p>
                <template v-if="draw.round?.minimum_yesterday_spend != null">
                  <p class="mt-2 text-sm text-gray-600 dark:text-gray-300">{{ t('welfare.draw.spendRule', { minimum: draw.round.minimum_yesterday_spend }) }}</p>
                  <p v-if="draw.yesterday_spend != null" class="mt-1 break-words text-sm font-medium tabular-nums">{{ t('welfare.draw.spendAmount', { amount: formatCreditExact(Number(draw.yesterday_spend)) }) }}</p>
                </template>
                <p v-if="draw.round" class="mt-2 text-sm font-medium">{{ t('welfare.draw.prize', { winners: draw.round.winner_count, amount: formatAmount(draw.round.reward_amount), chance: drawChance }) }}</p>
                <p v-else class="mt-3 text-sm font-medium">{{ t('welfare.draw.noRound') }}</p>
              </header>
              <dl v-if="draw.round" class="flex min-w-0 flex-wrap items-end gap-x-6 gap-y-2 border-t border-primary-200 pt-4 dark:border-dark-600 lg:border-l lg:border-t-0 lg:pl-6 lg:pt-0">
                <div class="min-w-0">
                  <dt class="text-xs text-gray-600 dark:text-gray-300">{{ t('welfare.draw.pool') }}</dt>
                  <dd class="mt-1 break-words text-2xl font-bold tabular-nums text-primary-700 dark:text-primary-300 sm:text-3xl">{{ formatAmount(draw.round.winner_count * draw.round.reward_amount) }}</dd>
                </div>
                <div>
                  <dt class="text-xs text-gray-600 dark:text-gray-300">{{ t('welfare.draw.winners') }}</dt>
                  <dd class="mt-1 text-xl font-semibold tabular-nums">{{ draw.round.winner_count }}</dd>
                </div>
              </dl>
            </div>
            <div v-if="draw.round || drawError" class="mt-5 space-y-3 border-t border-gray-200 pt-4 dark:border-dark-600">
              <div v-if="draw.round" class="grid items-center gap-4 md:grid-cols-[minmax(0,1fr)_auto]">
                <div class="min-w-0">
                  <div class="mb-2 flex items-center justify-between gap-2 text-sm">
                    <span>{{ t('welfare.draw.progressLabel') }}</span>
                    <span class="tabular-nums">{{ draw.round.joined_count }} / {{ draw.round.capacity }}</span>
                  </div>
                  <div class="h-2 overflow-hidden rounded-full bg-gray-100 dark:bg-dark-700" role="progressbar" :aria-label="t('welfare.draw.progressLabel')" :aria-valuenow="draw.round.joined_count" :aria-valuemin="0" :aria-valuemax="draw.round.capacity">
                    <div class="h-full rounded-full bg-primary-500" :style="{ width: `${100 * draw.round.joined_count / draw.round.capacity}%` }"></div>
                  </div>
                </div>
                <div class="flex flex-wrap items-center justify-between gap-3">
                  <div v-if="draw.round.settled_at || draw.entry?.settled_at" class="space-y-1 text-sm">
                    <p>{{ t('welfare.draw.settled') }}</p>
                    <p v-if="draw.entry" class="font-medium">{{ drawResult(draw.entry) }}</p>
                  </div>
                  <p v-else-if="draw.entry" class="text-sm font-medium">{{ t('welfare.draw.joined') }}</p>
                  <p v-else-if="!(draw.recharge_eligible ?? draw.eligible)" class="text-sm">{{ t('welfare.draw.shortfall', { amount: formatAmount(draw.round.minimum_net_recharge - draw.net_recharge) }) }}</p>
                  <p v-else-if="!draw.eligible" class="text-sm">{{ t('welfare.draw.spendShortfall') }}</p>
                  <button v-else type="button" class="btn btn-primary" :disabled="joiningDraw" @click="joinDraw">
                    {{ t(joiningDraw ? 'common.loading' : 'welfare.draw.join') }}
                  </button>
                </div>
              </div>
              <p v-if="drawError" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ drawError }}</p>
            </div>
          </section>
          <section class="card order-last flex min-h-0 min-w-0 flex-col p-5 sm:p-6 lg:col-start-2 lg:row-start-1 lg:row-span-2 lg:self-stretch">
            <h2 class="text-lg font-semibold text-gray-900 dark:text-white">{{ t('welfare.draw.recentWinners') }}</h2>
            <ul v-if="draw.recent_winners.length" class="mt-4 space-y-2 lg:h-0 lg:flex-auto lg:overflow-y-auto">
              <li v-for="(winner, index) in draw.recent_winners" :key="index" class="flex items-center gap-2 rounded-lg bg-gray-50 px-3 py-2.5 text-sm dark:bg-dark-700">
                <span class="flex min-w-0 flex-1 items-center gap-1">
                  <bdi class="truncate">{{ winner.display_name || t('welfare.draw.anonymousWinner') }}</bdi>
                  <span class="shrink-0 text-gray-500 dark:text-gray-300">{{ t('welfare.draw.numberedRound', { id: winner.round_id }) }}</span>
                </span>
                <span class="shrink-0 font-semibold tabular-nums text-emerald-700 dark:text-emerald-400">{{ formatCreditAmount(winner.reward_amount, { minimumFractionDigits: 2, maximumFractionDigits: 2, signDisplay: 'always' }) }}</span>
              </li>
            </ul>
            <p v-else class="mt-4 text-sm text-gray-500 dark:text-gray-400">{{ t('welfare.draw.noRecentWinners') }}</p>
          </section>
          <section class="card min-w-0 p-5 sm:p-6 lg:col-start-1 lg:row-start-2 lg:min-h-40">
            <header class="flex flex-wrap items-center justify-between gap-3">
              <h2 class="text-lg font-semibold text-gray-900 dark:text-white">{{ t('welfare.draw.myWins') }}</h2>
              <div class="flex flex-wrap gap-2 text-xs tabular-nums">
                <span class="rounded-full bg-gray-100 px-3 py-1 dark:bg-dark-700">{{ t('welfare.draw.participationCount', { count: draw.participation_count }) }}</span>
                <span class="rounded-full bg-emerald-50 px-3 py-1 text-emerald-800 dark:bg-emerald-900/30 dark:text-emerald-300">{{ t('welfare.draw.winCount', { count: draw.win_count }) }}</span>
              </div>
            </header>
            <ul v-if="draw.my_wins.length" class="mt-3 divide-y divide-gray-100 dark:divide-dark-700 lg:max-h-60 lg:overflow-y-auto">
              <li v-for="entry in draw.my_wins" :key="entry.round_id" class="flex flex-wrap items-center justify-between gap-3 py-3 text-sm">
                <div>
                  <p class="font-medium">{{ t('welfare.draw.numberedRound', { id: entry.round_id }) }}</p>
                  <p class="text-xs text-gray-500 dark:text-gray-400">{{ formatDateTime(entry.settled_at) }} · {{ t('welfare.draw.minimumValue', { minimum: entry.minimum_net_recharge }) }}</p>
                </div>
                <p class="font-medium text-emerald-700 dark:text-emerald-400">{{ t('welfare.draw.won', { amount: formatAmount(entry.reward_amount) }) }}</p>
              </li>
            </ul>
            <p v-else class="mt-4 text-sm text-gray-500 dark:text-gray-400">{{ t('welfare.draw.noMyWins') }}</p>
            <ul v-if="canceledDrawEntries.length" class="mt-3 space-y-2 border-t border-gray-100 pt-3 text-sm text-gray-600 dark:border-dark-700 dark:text-gray-300">
              <li v-for="entry in canceledDrawEntries" :key="entry.round_id">{{ t('welfare.draw.myRoundCanceled', { id: entry.round_id }) }}</li>
            </ul>
          </section>
        </div>

        <section v-else-if="canManageDraw" class="card flex flex-wrap items-center justify-between gap-3 p-5">
          <h2 class="text-lg font-semibold">{{ t('welfare.draw.title') }} · {{ t('welfare.draw.paused') }}</h2>
          <button type="button" class="btn btn-secondary" @click="drawSettingsOpen = true">{{ t('welfare.draw.settings') }}</button>
        </section>

        <section v-if="trial && trial.enabled" class="card p-5">
          <div class="flex flex-col gap-4 lg:flex-row lg:items-center lg:justify-between">
            <div class="min-w-0">
              <div class="flex flex-wrap items-center gap-2">
                <h2 class="text-lg font-semibold text-gray-900 dark:text-white">{{ t('welfare.trial.title') }}</h2>
                <span class="w-fit rounded-full px-3 py-1 text-xs font-medium" :class="trialStatusClass">
                  {{ trialStatusText }}
                </span>
              </div>
              <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('welfare.trial.activationNotice') }}</p>
            </div>
            <button
              class="btn btn-primary h-10 w-full shrink-0 sm:w-auto"
              type="button"
              :disabled="!trial.can_use"
              data-testid="welfare-trial-claim"
              @click="goToTrialActivation"
            >
              {{ t(trial.success_reward_claimed ? 'welfare.trial.manageKeys' : 'welfare.trial.cta') }}
            </button>
          </div>

          <div class="mt-5 border-t border-gray-100 pt-4 dark:border-dark-700">
            <div class="flex items-end justify-between gap-4">
              <div>
                <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('welfare.trial.remaining') }}</p>
                <p class="mt-1 text-2xl font-bold text-gray-900 dark:text-white">{{ formatAmount(trial.remaining_quota) }}</p>
              </div>
              <p class="shrink-0 text-xs text-gray-500 dark:text-gray-400">
                {{ t('welfare.trial.used') }} {{ formatAmount(trial.quota_used) }} / {{ t('welfare.trial.total') }} {{ formatAmount(trial.quota_amount) }}
              </p>
            </div>
            <div class="mt-3 h-2 overflow-hidden rounded-full bg-gray-100 dark:bg-dark-700">
              <div class="h-full rounded-full bg-primary-600 transition-all" :style="{ width: `${trialProgressPercent}%` }"></div>
            </div>
            <p class="mt-3 text-xs text-gray-500 dark:text-gray-400">{{ t('welfare.trial.walletNotice') }}</p>
            <div v-if="trial.success_reward_amount > 0" class="mt-4 flex flex-col gap-3 rounded-md border border-[#d8cec2] bg-[#faf9f5] px-4 py-3 dark:border-[#9ab3a0]/30 dark:bg-[#9ab3a0]/10 sm:flex-row sm:items-center sm:justify-between">
              <div class="min-w-0">
                <p class="text-sm font-semibold text-[#5f7f68] dark:text-[#9ab3a0]">
                  {{ t('welfare.trial.successRewardTitle', { amount: formatAmount(trial.success_reward_amount) }) }}
                </p>
                <p class="mt-1 text-xs text-[#5f7f68] dark:text-[#9ab3a0]">
                  {{ trialSuccessRewardDescription }}
                </p>
              </div>
              <button
                class="btn h-10 w-full shrink-0 sm:w-auto"
                :class="trial.success_reward_claimable ? 'btn-primary' : 'btn-secondary'"
                type="button"
                :disabled="!trial.success_reward_claimable || claimingTrialReward"
                data-testid="welfare-trial-reward-claim"
                @click="claimTrialReward"
              >
                {{ trialRewardButtonText }}
              </button>
            </div>
            <p v-if="trialClaimError" class="mt-3 text-sm text-red-600 dark:text-red-400">{{ trialClaimError }}</p>
          </div>
        </section>



        <section v-if="daily && daily.enabled" class="grid gap-5 xl:grid-cols-[minmax(0,1fr)_20rem]">
          <div class="card p-5">
            <section>
              <div class="flex flex-col gap-5 lg:flex-row lg:items-center lg:justify-between">
                <div class="flex min-w-0 gap-3">
                  <span class="flex h-10 w-10 shrink-0 items-center justify-center rounded-md bg-primary-50 text-primary-700 dark:bg-primary-500/10 dark:text-primary-300">
                    <Icon name="calendar" size="sm" :stroke-width="2" />
                  </span>
                  <div class="min-w-0">
                    <div class="flex flex-wrap items-center gap-2">
                      <h2 class="text-lg font-semibold text-gray-900 dark:text-white">{{ t('welfare.daily.title') }}</h2>
                      <span class="w-fit rounded-full px-3 py-1 text-xs font-medium" :class="dailyStatusClass">
                        {{ dailyStatusText }}
                      </span>
                    </div>
                    <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ dailyActionDescription }}</p>
                  </div>
                </div>
                <div class="flex w-full flex-col gap-3 sm:flex-row sm:items-center lg:w-auto">
                  <div class="rounded-md bg-primary-50 px-4 py-3 dark:bg-primary-500/10">
                    <p class="text-xs text-primary-700 dark:text-primary-300">{{ t('welfare.daily.todayReward') }}</p>
                    <p class="mt-1 truncate text-2xl font-bold text-primary-700 dark:text-primary-200">
                      {{ formatAmount(daily.today_reward_amount) }}
                    </p>
                  </div>
                  <button
                    class="btn h-10 w-full sm:w-auto"
                    :class="daily.can_claim_today ? 'btn-primary' : 'btn-secondary'"
                    type="button"
                    :disabled="!daily.can_claim_today || claimingDaily"
                    data-testid="welfare-daily-claim"
                    @click="claimDaily"
                  >
                    {{ dailyButtonText }}
                  </button>
                </div>
              </div>

              <div class="mt-5 grid gap-3" :class="daily.milestone_enabled ? 'sm:grid-cols-3' : 'sm:grid-cols-2'">
                <div class="rounded-md border border-gray-100 bg-white px-4 py-3 dark:border-dark-700 dark:bg-dark-800">
                  <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('welfare.daily.currentStreak') }}</p>
                  <p class="mt-1 text-2xl font-bold text-gray-900 dark:text-white">
                    {{ daily.current_streak_days }}
                    <span class="text-sm font-medium text-gray-500 dark:text-gray-400">{{ t('welfare.daily.daysUnit') }}</span>
                  </p>
                </div>
                <div class="rounded-md border border-gray-100 bg-white px-4 py-3 dark:border-dark-700 dark:bg-dark-800">
                  <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('welfare.daily.monthDays') }}</p>
                  <p class="mt-1 text-2xl font-bold text-gray-900 dark:text-white">
                    {{ daily.month_checkin_days }}
                    <span class="text-sm font-medium text-gray-500 dark:text-gray-400">{{ t('welfare.daily.daysUnit') }}</span>
                  </p>
                </div>
                <div v-if="daily.milestone_enabled" class="rounded-md border border-gray-100 bg-white px-4 py-3 dark:border-dark-700 dark:bg-dark-800">
                  <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('welfare.milestones.nextTitle') }}</p>
                  <p class="mt-1 text-sm font-medium leading-6 text-gray-900 dark:text-white">{{ nextMilestoneSummary }}</p>
                </div>
              </div>

              <p v-if="claimError" class="mt-4 text-sm text-red-600 dark:text-red-400">{{ claimError }}</p>
            </section>

            <section v-if="daily.milestone_enabled" class="mt-6 border-t border-gray-100 pt-5 dark:border-dark-700">
              <div class="flex items-center justify-between gap-3">
                <div class="flex min-w-0 gap-3">
                  <span class="flex h-10 w-10 shrink-0 items-center justify-center rounded-md bg-amber-50 text-amber-700 dark:bg-amber-500/10 dark:text-amber-300">
                    <Icon name="gift" size="sm" :stroke-width="2" />
                  </span>
                  <div class="min-w-0">
                    <h2 class="text-lg font-semibold text-gray-900 dark:text-white">{{ t('welfare.milestones.title') }}</h2>
                    <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('welfare.milestones.description') }}</p>
                  </div>
                </div>
                <span class="shrink-0 text-xs text-gray-500 dark:text-gray-400">{{ daily.reward_month }}</span>
              </div>

              <div class="mt-4 grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
                <article v-for="milestone in daily.milestones" :key="milestone.day" class="flex min-h-[126px] flex-col justify-between rounded-md border p-4" :class="milestoneCardClass(milestone)">
                  <div>
                    <div class="flex min-w-0 items-center justify-between gap-3">
                      <p class="min-w-0 truncate text-sm font-semibold text-gray-900 dark:text-white" :title="t('welfare.milestones.day', { day: milestone.day })">
                        {{ t('welfare.milestones.day', { day: milestone.day }) }}
                      </p>
                      <span class="max-w-[8rem] shrink-0 truncate rounded-full px-2.5 py-1 text-center text-xs font-medium" :class="milestoneStatusClass(milestone)" :title="milestoneStatusText(milestone)">
                        {{ milestoneStatusText(milestone) }}
                      </span>
                    </div>
                    <p class="mt-3 truncate text-xl font-bold text-gray-900 dark:text-white">
                      {{ formatAmount(milestone.amount) }}
                    </p>
                  </div>
                  <button
                    v-if="milestone.claimable"
                    class="btn mt-4 min-h-10 w-full whitespace-normal px-3 py-2 text-center leading-tight"
                    :class="milestone.claimable ? 'btn-primary' : 'btn-secondary'"
                    type="button"
                    :disabled="claimingMilestoneDay === milestone.day"
                    :data-testid="`welfare-milestone-${milestone.day}`"
                    :title="milestoneButtonText(milestone)"
                    @click="claimMilestone(milestone.day)"
                  >
                    {{ milestoneButtonText(milestone) }}
                  </button>
                </article>
              </div>
            </section>
          </div>

          <aside class="space-y-5 xl:sticky xl:top-20 xl:self-start">
            <section class="card p-5">
              <h2 class="text-base font-semibold text-gray-900 dark:text-white">{{ t('welfare.calendar.title') }}</h2>
              <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('welfare.calendar.description') }}</p>
              <div class="mt-4 grid grid-cols-7 gap-1.5">
                <span
                  v-for="day in monthDays"
                  :key="day.date"
                  class="flex aspect-square items-center justify-center rounded-md text-xs font-medium"
                  :class="day.checked ? 'bg-primary-600 text-white' : day.isToday ? 'border border-primary-400 text-primary-700 dark:text-primary-300' : 'bg-gray-100 text-gray-500 dark:bg-dark-700 dark:text-gray-400'"
                  :title="day.date"
                >
                  {{ day.label }}
                </span>
              </div>
              <p class="mt-4 border-t border-gray-100 pt-3 text-xs text-gray-500 dark:border-dark-700 dark:text-gray-400">
                {{ t('welfare.notes.timezone', { timezone: daily.settlement_timezone }) }}
              </p>
            </section>
          </aside>
        </section>

        <div v-if="!hasVisibleModule" class="card p-8 text-center">
          <h2 class="text-lg font-semibold text-gray-900 dark:text-white">{{ t('welfare.emptyTitle') }}</h2>
          <p class="mt-2 text-sm text-gray-500 dark:text-gray-400">{{ t('welfare.emptyDescription') }}</p>
        </div>
      </template>
      <WelfareDrawSettingsDialog
        v-if="canManageDraw"
        :show="drawSettingsOpen"
        :enabled="Boolean(draw)"
        :refresh-overview="refreshDrawOverview"
        @close="drawSettingsOpen = false"
      />
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import { welfareAPI } from '@/api/welfare'
import { useWelfareStore } from '@/stores/welfare'
import { useAuthStore } from '@/stores/auth'
import WelfareDrawSettingsDialog from './WelfareDrawSettingsDialog.vue'
import type { WelfareDailyCheckin, WelfareDailyCheckinMilestone, WelfareNewUserTrial, WelfareOverview, WelfareRechargeDrawEntry } from '@/types'
import { formatCreditAmount, formatCreditExact } from '@/utils/credits'

const { t } = useI18n()
const router = useRouter()
const welfareStore = useWelfareStore()

const overview = computed<WelfareOverview | null>(() => welfareStore.overview)
const draw = computed(() => overview.value?.recharge_draw)
const authStore = useAuthStore()
const canManageDraw = computed(() => authStore.isAdmin && overview.value?.enabled === true)
const drawSettingsOpen = ref(false)
async function refreshDrawOverview() {
  welfareStore.setOverview(await welfareAPI.getWelfareOverview())
}
const canceledDrawEntries = computed(() => draw.value?.history.filter(entry => entry.canceled_at) ?? [])
const joiningDraw = ref(false)
const drawError = ref('')
const drawChance = computed(() => {
  const round = draw.value?.round
  return round ? new Intl.NumberFormat(undefined, { style: 'percent', maximumFractionDigits: 2 }).format(round.winner_count / round.capacity) : ''
})

function drawResult(entry: WelfareRechargeDrawEntry): string {
  if (!entry.settled_at) return t('welfare.draw.joined')
  if (entry.reward_amount > 0) return t('welfare.draw.won', { amount: formatAmount(entry.reward_amount) })
  return t('welfare.draw.lost')
}

async function joinDraw(): Promise<void> {
  const current = draw.value
  if (!current?.round || current.round.settled_at || current.entry || !current.eligible || joiningDraw.value) return
  joiningDraw.value = true
  drawError.value = ''
  try {
    await welfareAPI.joinRechargeDraw(current.round.id)
    await loadOverview()
  } catch (err) {
    await loadOverview()
    drawError.value = extractErrorMessage(err, t('welfare.draw.joinFailed'))
  } finally {
    joiningDraw.value = false
  }
}
const loading = ref(false)
const error = ref('')
const claimError = ref('')
const trialClaimError = ref('')
const claimingDaily = ref(false)
const claimingMilestoneDay = ref<number | null>(null)
const claimingTrialReward = ref(false)

const daily = computed(() => overview.value?.daily_checkin ?? null)
const trial = computed(() => {
  const state = overview.value?.new_user_trial
  return state?.enabled && (!state.success_reward_claimed || state.can_use) ? state : null
})
const voucherWallet = computed(() => {
  const wallet = overview.value?.voucher_wallet
  return wallet && wallet.voucher_available > 0 ? wallet : null
})
const hasVisibleModule = computed(() => Boolean(canManageDraw.value || draw.value || trial.value || daily.value?.enabled || voucherWallet.value))

const checkedDateSet = computed(() => new Set(daily.value?.checkin_dates ?? []))

const monthDays = computed(() => {
  const state = daily.value
  if (!state?.reward_month) return []
  const [yearRaw, monthRaw] = state.reward_month.split('-')
  const year = Number(yearRaw)
  const month = Number(monthRaw)
  if (!Number.isFinite(year) || !Number.isFinite(month)) return []
  const days = new Date(year, month, 0).getDate()
  return Array.from({ length: days }, (_, index) => {
    const day = index + 1
    const date = `${state.reward_month}-${String(day).padStart(2, '0')}`
    return {
      date,
      label: String(day),
      checked: checkedDateSet.value.has(date),
      isToday: state.today === date,
    }
  })
})

const trialProgressPercent = computed(() => {
  const state = trial.value
  if (!state || state.quota_amount <= 0) return 0
  return Math.max(0, Math.min(100, (state.quota_used / state.quota_amount) * 100))
})

const nextMilestone = computed(() => {
  const state = daily.value
  if (!state) return null
  return state.milestones.find((item) => !item.claimed && item.day >= state.current_streak_days) ?? state.milestones.find((item) => !item.claimed) ?? null
})

const nextMilestoneSummary = computed(() => {
  const state = daily.value
  const milestone = nextMilestone.value
  if (!state || !milestone) return t('welfare.milestones.allDone')
  if (milestone.claimable) {
    return t('welfare.milestones.readySummary', {
      day: milestone.day,
      amount: formatAmount(milestone.amount),
    })
  }
  return t('welfare.milestones.nextSummary', {
    days: Math.max(0, milestone.day - state.current_streak_days),
    day: milestone.day,
    amount: formatAmount(milestone.amount),
  })
})

const dailyStatusText = computed(() => {
  const state = daily.value
  if (!state) return t('welfare.notOpen')
  if (state.checked_today) return t('welfare.daily.checked')
  if (state.can_claim_today) return t('welfare.daily.canClaim')
  return reasonText(state.reason)
})

const dailyActionDescription = computed(() => {
  const state = daily.value
  if (!state) return t('welfare.daily.description')
  if (state.checked_today) {
    return t('welfare.daily.claimedDescription', {
      amount: formatAmount(state.today_reward_amount),
      streak: state.current_streak_days,
    })
  }
  if (state.can_claim_today) return t('welfare.daily.description')
  return reasonText(state.reason)
})

const dailyStatusClass = computed(() => {
  const state = daily.value
  if (state?.checked_today) return 'bg-[#9ab3a0]/20 text-[#5f7f68] dark:bg-[#9ab3a0]/10 dark:text-[#9ab3a0]'
  if (state?.can_claim_today) return 'bg-primary-50 text-primary-700 dark:bg-primary-500/10 dark:text-primary-300'
  return 'bg-gray-100 text-gray-500 dark:bg-dark-700 dark:text-gray-400'
})

const dailyButtonText = computed(() => {
  if (claimingDaily.value) return t('welfare.daily.claiming')
  if (daily.value?.checked_today) return t('welfare.daily.claimed')
  return daily.value?.can_claim_today ? t('welfare.daily.claim') : reasonText(daily.value?.reason)
})

const trialRewardButtonText = computed(() => {
  if (claimingTrialReward.value) return t('welfare.trial.rewardClaiming')
  if (trial.value?.success_reward_claimed) return t('welfare.trial.rewardClaimed')
  return trial.value?.success_reward_claimable ? t('welfare.trial.rewardClaim') : reasonText(trial.value?.success_reward_reason)
})

const trialSuccessRewardDescription = computed(() => {
  const state = trial.value
  if (!state) return t('welfare.trial.successRewardPending')
  if (state.success_reward_claimed) return t('welfare.trial.successRewardClaimed')
  if (state.success_reward_claimable) return t('welfare.trial.successRewardClaimable')
  return t('welfare.trial.successRewardPending')
})

const trialStatusText = computed(() => {
  const state = trial.value
  if (!state) return t('welfare.notOpen')
  switch (state.status) {
    case 'available':
      return t('welfare.trial.status.available')
    case 'active':
      return t('welfare.trial.status.active')
    case 'in_progress':
      return t('welfare.trial.status.inProgress')
    case 'exhausted':
      return t('welfare.trial.status.exhausted')
    default:
      return reasonText(state.reason)
  }
})

const trialStatusClass = computed(() => {
  const state = trial.value
  if (state?.status === 'exhausted') return 'bg-gray-100 text-gray-500 dark:bg-dark-700 dark:text-gray-400'
  if (state?.status === 'in_progress') return 'bg-amber-50 text-amber-700 dark:bg-amber-500/10 dark:text-amber-300'
  if (state?.can_use) return 'bg-primary-50 text-primary-700 dark:bg-primary-500/10 dark:text-primary-300'
  return 'bg-gray-100 text-gray-500 dark:bg-dark-700 dark:text-gray-400'
})

function formatAmount(value: number | null | undefined): string {
  return formatCreditAmount(value, { minimumFractionDigits: 2, maximumFractionDigits: 2 })
}

function formatDateTime(value: string | null | undefined): string {
  if (!value) return ''
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return new Intl.DateTimeFormat(undefined, {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  }).format(date)
}

function reasonText(reason?: string): string {
  switch (reason) {
    case 'already_checked':
    case 'already_claimed':
      return t('welfare.reason.alreadyClaimed')
    case 'not_reached':
      return t('welfare.reason.notReached')
    case 'zero_reward':
      return t('welfare.reason.zeroReward')
    case 'disabled':
      return t('welfare.reason.disabled')
    case 'not_configured':
      return t('welfare.reason.notConfigured')
    case 'in_progress':
      return t('welfare.reason.inProgress')
    case 'exhausted':
      return t('welfare.reason.exhausted')
    case 'daily_limit':
      return t('welfare.reason.dailyLimit')
    case 'registration_too_new':
      return t('welfare.reason.registrationTooNew')
    case 'expired':
      return t('welfare.reason.expired')
    default:
      return t('welfare.reason.unavailable')
  }
}

function milestoneStatusText(milestone: WelfareDailyCheckinMilestone): string {
  if (milestone.claimed) return t('welfare.milestones.claimed')
  if (milestone.claimable) return t('welfare.milestones.canClaim')
  return reasonText(milestone.reason)
}

function milestoneStatusClass(milestone: WelfareDailyCheckinMilestone): string {
  if (milestone.claimed) return 'bg-[#9ab3a0]/20 text-[#5f7f68] dark:bg-[#9ab3a0]/10 dark:text-[#9ab3a0]'
  if (milestone.claimable) return 'bg-primary-50 text-primary-700 dark:bg-primary-500/10 dark:text-primary-300'
  return 'bg-gray-100 text-gray-500 dark:bg-dark-700 dark:text-gray-400'
}

function milestoneCardClass(milestone: WelfareDailyCheckinMilestone): string {
  if (milestone.claimable) return 'border-primary-200 bg-primary-50/60 dark:border-primary-500/30 dark:bg-primary-500/10'
  if (milestone.claimed) return 'border-[#9ab3a0]/40 bg-[#9ab3a0]/10 dark:border-[#9ab3a0]/30 dark:bg-[#9ab3a0]/10'
  return 'border-gray-200 bg-white dark:border-dark-700 dark:bg-dark-800'
}

function milestoneButtonText(milestone: WelfareDailyCheckinMilestone): string {
  if (claimingMilestoneDay.value === milestone.day) return t('welfare.milestones.claiming')
  if (milestone.claimed) return t('welfare.milestones.claimed')
  return milestone.claimable ? t('welfare.milestones.claim') : reasonText(milestone.reason)
}

function goToTrialActivation(): void {
  void router.push('/keys')
}



function extractErrorMessage(err: unknown, fallback: string): string {
  if (err && typeof err === 'object' && 'message' in err) {
    const message = String((err as { message?: unknown }).message || '')
    if (message) return message
  }
  return fallback
}

async function loadOverview(): Promise<void> {
  loading.value = true
  error.value = ''
  claimError.value = ''
  trialClaimError.value = ''
  try {
    const nextOverview = await welfareAPI.getWelfareOverview()
    welfareStore.setOverview(nextOverview)
  } catch (err) {
    error.value = extractErrorMessage(err, t('welfare.loadFailed'))
  } finally {
    loading.value = false
  }
}

async function claimDaily(): Promise<void> {
  if (!daily.value?.can_claim_today || claimingDaily.value) return
  claimingDaily.value = true
  claimError.value = ''
  try {
    const result = await welfareAPI.claimWelfareDailyCheckin()
    updateDaily(result.daily_checkin)
    await loadOverview()
  } catch (err) {
    claimError.value = extractErrorMessage(err, t('welfare.daily.claimFailed'))
  } finally {
    claimingDaily.value = false
  }
}

async function claimMilestone(day: number): Promise<void> {
  if (claimingMilestoneDay.value !== null) return
  const milestone = daily.value?.milestones.find((item) => item.day === day)
  if (!milestone?.claimable) return
  claimingMilestoneDay.value = day
  claimError.value = ''
  try {
    const result = await welfareAPI.claimWelfareDailyCheckinMilestone(day)
    updateDaily(result.daily_checkin)
    await loadOverview()
  } catch (err) {
    claimError.value = extractErrorMessage(err, t('welfare.milestones.claimFailed'))
  } finally {
    claimingMilestoneDay.value = null
  }
}

async function claimTrialReward(): Promise<void> {
  if (!trial.value?.success_reward_claimable || claimingTrialReward.value) return
  claimingTrialReward.value = true
  trialClaimError.value = ''
  try {
    const result = await welfareAPI.claimWelfareNewUserTrialReward()
    updateTrial(result.new_user_trial)
    await loadOverview()
  } catch (err) {
    trialClaimError.value = extractErrorMessage(err, t('welfare.trial.rewardClaimFailed'))
  } finally {
    claimingTrialReward.value = false
  }
}



function updateDaily(nextDaily: WelfareDailyCheckin): void {
  if (!overview.value) return
  welfareStore.updateDaily(nextDaily)
}

function updateTrial(nextTrial: WelfareNewUserTrial): void {
  if (!overview.value) return
  welfareStore.updateTrial(nextTrial)
}



onMounted(() => {
  void loadOverview()
})
</script>
