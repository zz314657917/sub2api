import { apiClient } from './client'
import type {
  WelfareDailyCheckin,
  WelfareDailyCheckinClaimResponse,
  WelfareFirstRechargeBonusClaimResponse,
  WelfareMilestoneClaimResponse,
  WelfareNewUserTrialRewardClaimResponse,
  WelfareOverview,
  WelfareRechargeDrawEntry,
  WelfareRechargeDrawParams,
  WelfareRechargeDrawRound
} from '@/types'

export type {
  WelfareDailyCheckin,
  WelfareDailyCheckinClaimResponse,
  WelfareDailyCheckinMilestone,
  WelfareFirstRechargeBonusClaimResponse,
  WelfareMilestoneClaimResponse,
  WelfareNewUserTrial,
  WelfareNewUserTrialRewardClaimResponse,
  WelfareRecharge,
  WelfareOverview
} from '@/types'

export async function getWelfareOverview(options?: { signal?: AbortSignal }): Promise<WelfareOverview> {
  const { data } = await apiClient.get<WelfareOverview>('/user/welfare/overview', {
    signal: options?.signal
  })
  return data
}

export async function getWelfareDailyCheckin(options?: { signal?: AbortSignal }): Promise<WelfareDailyCheckin> {
  const { data } = await apiClient.get<WelfareDailyCheckin>('/user/welfare/daily-checkin', {
    signal: options?.signal
  })
  return data
}

export async function claimWelfareDailyCheckin(): Promise<WelfareDailyCheckinClaimResponse> {
  const { data } = await apiClient.post<WelfareDailyCheckinClaimResponse>('/user/welfare/daily-checkin/claim')
  return data
}

export async function claimWelfareDailyCheckinMilestone(day: number): Promise<WelfareMilestoneClaimResponse> {
  const { data } = await apiClient.post<WelfareMilestoneClaimResponse>(`/user/welfare/daily-checkin/milestones/${day}/claim`)
  return data
}

export async function claimWelfareNewUserTrialReward(): Promise<WelfareNewUserTrialRewardClaimResponse> {
  const { data } = await apiClient.post<WelfareNewUserTrialRewardClaimResponse>('/user/welfare/new-user-trial/reward/claim')
  return data
}

export async function claimWelfareFirstRechargeBonus(): Promise<WelfareFirstRechargeBonusClaimResponse> {
  const { data } = await apiClient.post<WelfareFirstRechargeBonusClaimResponse>('/user/welfare/recharge/first-bonus/claim')
  return data
}

async function joinRechargeDraw(roundId: number): Promise<WelfareRechargeDrawEntry> {
  const { data } = await apiClient.post<WelfareRechargeDrawEntry>(`/user/welfare/recharge-draw/rounds/${roundId}/join`)
  return data
}

const adminDrawRoundsPath = '/admin/welfare/recharge-draw/rounds'

export const adminRechargeDrawAPI = {
  async listRounds(): Promise<WelfareRechargeDrawRound[]> {
    const { data } = await apiClient.get<WelfareRechargeDrawRound[]>(adminDrawRoundsPath)
    return data
  },
  async openRound(params: WelfareRechargeDrawParams): Promise<WelfareRechargeDrawRound> {
    const { data } = await apiClient.post<WelfareRechargeDrawRound>(adminDrawRoundsPath, params)
    return data
  },
  async cancelRound(roundId: number): Promise<WelfareRechargeDrawRound> {
    const { data } = await apiClient.post<WelfareRechargeDrawRound>(`${adminDrawRoundsPath}/${roundId}/cancel`)
    return data
  }
}

export const welfareAPI = {
  getWelfareOverview,
  joinRechargeDraw,
  getWelfareDailyCheckin,
  claimWelfareDailyCheckin,
  claimWelfareDailyCheckinMilestone,
  claimWelfareNewUserTrialReward,
  claimWelfareFirstRechargeBonus
}

export default welfareAPI
