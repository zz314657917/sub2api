import { apiClient } from '../client'

export interface VideoSKU {
  sku: string
  revision: string
  model_key: string
  display_name: string
  child_model_key?: string
  input_token_price?: string
  output_token_price?: string
  billing_unit: string
  unit_price: string
  price_display: string
  fixed_cost_multiplier?: string
  auto_max_credits?: string
  official_discount_eligible: boolean
  configured: boolean
  official_public_model?: string
  official_status?: 'available' | 'confirmed' | 'blocked'
  official_status_reason?: string
  official_max_credits?: string
  official_rule_revision?: string
  official_enabled?: boolean
  official_can_reenable?: boolean
  resolution?: string
  has_reference_video?: boolean | null
}
export interface SaleRule {
  sku: string
  sku_revision: string
  mode: 'official_discount' | 'cost_multiplier'
  credit_rate: string
  max_credits: string
  purchase_discount?: string
  customer_discount?: string
  cost_multiplier?: string
  confirmed: boolean
}
export interface VideoCatalog {
  catalog_revision?: string
  skus: VideoSKU[]
  rules: Record<string, SaleRule>
}
export interface OfficialSaleSelection {
  sku: string
  sku_revision: string
  max_credits: string
}
export interface OfficialDisableSelection {
  sku: string
  sku_revision: string
}
export interface OfficialSaleRequest {
  catalog_revision: string
  items: OfficialSaleSelection[]
  disable_skus?: OfficialDisableSelection[]
}
export interface OfficialSalePreview {
  catalog_revision: string
  preview_version: string
  items?: (OfficialSaleSelection & {
    public_model: string
    resolution: string
    has_reference_video: boolean
    account_price_display?: string
    account_input_token_price?: string
    account_output_token_price?: string
    estimated_unit_price?: string
    estimated_billing_unit?: string
    reserve_credits_per_second: string
    max_duration_seconds: number
    estimated_max_charge: string
    cost_multiplier: string
  })[] | null
  disabled_skus?: OfficialDisableSelection[] | null
}

export interface ReviewTask {
  id: number
  task_id?: string
  state: string
  account_id: number
  user_id: number
  api_key_id: number
  group_id: number
  snapshot?: { model_key?: string; sku?: string; max_credits?: string }
  reserved_cost: string
  amount?: string | null
  settled_amount?: string | null
  charged_cost?: string | null
  absorbed_cost?: string | null
  reason?: string
  created_at: string
}
export type ReviewAction =
  | { action: 'settle' | 'absorb_overage'; evidence_ref: string; amount: string }
  | { action: 'bind'; evidence_ref: string; task_id: string }
  | { action: 'refund'; evidence_ref: string }

const catalogBase = (accountID: number) => `/admin/accounts/${accountID}/globalaiopc-v2`
const reviewBase = '/admin/globalaiopc-v2/reconciliation'
export interface SeedanceOverrides {
  official_multiplier: string
  special_multiplier: string
}
export interface SeedancePolicy extends SeedanceOverrides { default_multiplier: string }
const seedancePricingPath = '/admin/globalaiopc-v2/seedance-pricing'
export const videoAdmin = {
  async seedancePolicy(): Promise<SeedancePolicy> {
    return (await apiClient.get<SeedancePolicy>(seedancePricingPath)).data
  },
  async updateSeedancePolicy(patch: Partial<SeedanceOverrides>): Promise<SeedancePolicy> {
    return (await apiClient.patch<SeedancePolicy>(seedancePricingPath, patch)).data
  },
  async catalog(accountID: number): Promise<VideoCatalog> {
    return (await apiClient.get(`${catalogBase(accountID)}/catalog`)).data
  },
  async sync(accountID: number): Promise<VideoCatalog> {
    return (await apiClient.post(`${catalogBase(accountID)}/catalog/sync`, undefined, { timeout: 120000 })).data
  },
  async previewOfficial(accountID: number, body: OfficialSaleRequest): Promise<OfficialSalePreview> {
    return (await apiClient.post<OfficialSalePreview>(`${catalogBase(accountID)}/official/preview`, body)).data
  },
  async confirmOfficial(accountID: number, body: OfficialSaleRequest & { preview_version: string }): Promise<VideoCatalog> {
    return (await apiClient.post<VideoCatalog>(`${catalogBase(accountID)}/official/confirm`, body)).data
  },
  async save(accountID: number, rule: SaleRule): Promise<SaleRule> {
    return (await apiClient.put(`${catalogBase(accountID)}/rule`, rule)).data
  },
  async reviews(afterID: number): Promise<{ items: ReviewTask[]; next_after_id: number }> {
    return (await apiClient.get(reviewBase, { params: { after_id: afterID, limit: 50 } })).data
  },
  async reconcile(id: number, body: ReviewAction): Promise<ReviewTask> {
    return (await apiClient.post<ReviewTask>(`${reviewBase}/${id}`, body)).data
  },
}
