import { apiClient } from './client'
import type { VipAdminStatus, VipGrantInput, VipStatus } from '@/types/membership'

const userMembership = (userId: number) => `/admin/users/${userId}/membership`

export const membershipAPI = {
  async getStatus(signal?: AbortSignal) {
    const { data } = await apiClient.get<VipStatus>('/membership/status', { signal })
    return data
  },
  async getUserStatus(userId: number, signal?: AbortSignal) {
    const { data } = await apiClient.get<VipAdminStatus>(userMembership(userId), { signal })
    return data
  },
  async grant(userId: number, request: VipGrantInput & { request_id: string }) {
    const { data } = await apiClient.post<{ grant_id: number }>(`${userMembership(userId)}/grants`, request)
    return data
  },
  async revoke(userId: number, grantId: number, request: { reason: string; request_id: string }) {
    await apiClient.delete(`${userMembership(userId)}/grants/${grantId}`, { data: request })
  }
}
