export type VipLevel = 1 | 2 | 3 | 4 | 5

export interface VipTier {
  level: VipLevel
  usage_threshold: number
  recharge_threshold: number | null
  concurrency: number
  rpm: number
  discount_factor: number
}

export interface VipGroup {
  group_id: number
  name: string
  base_multiplier: number
  effective_multiplier: number
  tier_multipliers?: { level: VipLevel; effective_multiplier: number }[]
  discount_eligible: boolean
  exclusion_reason: string | null
}

export interface VipStatus {
  effective_level: VipLevel
  usage_level: VipLevel
  recharge_level: VipLevel | null
  admin_level: VipLevel | null
  recharge_expires_at: string | null
  admin_expires_at: string | null
  admin_permanent: boolean
  timezone: string
  window_start: string
  window_end: string
  usage_points_7d: number
  next_usage_level: VipLevel | null
  next_usage_threshold: number | null
  remaining_usage_points: number | null
  effective_concurrency: number
  effective_rpm: number
  enabled: boolean
  rate_policy_enabled: boolean
  tiers: VipTier[]
  groups: VipGroup[]
}

export interface VipGrant {
  grant_id: number
  level: VipLevel
  permanent: boolean
  expires_at: string | null
  reason: string
}

export type VipGrantInput = { level: VipLevel; reason: string } & (
  { permanent: true; expires_at: null } | { permanent?: false; expires_at: string }
)

export interface VipAdminStatus extends VipStatus {
  active_grants: VipGrant[]
}

export interface VipGroupRule {
  group_id: number
  excluded: boolean
  min_factor: number | null
  max_factor: number | null
}

export interface VipSettings {
  version: number
  enabled: boolean
  rate_policy_enabled: boolean
  tiers: VipTier[]
  group_rules: VipGroupRule[]
}
