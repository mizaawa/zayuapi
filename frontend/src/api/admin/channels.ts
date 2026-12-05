import type { VideoClipDuration } from '@/utils/videoClipPricing'
import type { TokenWindow } from '@/utils/tokenPriceWindows'
/**
 * Admin Channels API endpoints
 * Handles channel management for administrators
 */

import { apiClient } from '../client'
import type { BillingMode, ChannelStatus, BillingModelSource } from '@/constants/channel'

export type { BillingMode } from '@/constants/channel'

export interface PricingInterval extends VideoClipDuration {
  id?: number
  min_tokens: number
  max_tokens: number | null
  tier_label: string
  input_price: number | null
  output_price: number | null
  cache_write_price: number | null
  cache_read_price: number | null
  per_request_price: number | null
  sort_order: number
}

export interface ChannelModelPricing {
  media_limits?: import('@/utils/mediaCapabilities').MediaLimits
  time_windows?: TokenWindow[]
  id?: number
  platform: string
  models: string[]
  billing_mode: BillingMode
  input_price: number | null
  output_price: number | null
  cache_write_price: number | null
  cache_read_price: number | null
  image_input_price: number | null
  image_output_price: number | null
  per_request_price: number | null
  intervals: PricingInterval[]
}

export interface AccountStatsPricingRule {
  id?: number
  name: string
  group_ids: number[]
  account_ids: number[]
  pricing: ChannelModelPricing[]
}

export interface Channel {
  id: number
  name: string
  description: string
  status: ChannelStatus
  billing_model_source: BillingModelSource
  restrict_models: boolean
  features_config?: Record<string, unknown>
  group_ids: number[]
  model_pricing: ChannelModelPricing[]
  model_mapping: Record<string, Record<string, string>> // platform → {src→dst}
  apply_pricing_to_account_stats: boolean
  account_stats_pricing_rules: AccountStatsPricingRule[]
  created_at: string
  updated_at: string
}

// Portable pricing rows keep references (group_ids/account_ids), not database row IDs.
type ConfigPricing = Omit<ChannelModelPricing, 'id' | 'intervals'> & {
  intervals: Omit<PricingInterval, 'id'>[]
}

export interface ChannelPricingConfig {
  version: 1
  billing_model_source: BillingModelSource
  restrict_models: boolean
  apply_pricing_to_account_stats: boolean
  features_config: Record<string, unknown>
  group_ids: number[]
  model_mapping: Channel['model_mapping']
  model_pricing: ConfigPricing[]
  account_stats_pricing_rules: (Omit<AccountStatsPricingRule, 'id' | 'pricing'> & { pricing: ConfigPricing[] })[]
}

export interface PricingConfigImportResult {
  added: number
  modified: number
  removed: number
}

export interface CreateChannelRequest {
  name: string
  description?: string
  group_ids?: number[]
  model_pricing?: ChannelModelPricing[]
  model_mapping?: Record<string, Record<string, string>>
  billing_model_source?: string
  restrict_models?: boolean
  features_config?: Record<string, unknown>
  apply_pricing_to_account_stats?: boolean
  account_stats_pricing_rules?: AccountStatsPricingRule[]
}

export interface UpdateChannelRequest {
  name?: string
  description?: string
  status?: string
  group_ids?: number[]
  model_pricing?: ChannelModelPricing[]
  model_mapping?: Record<string, Record<string, string>>
  billing_model_source?: string
  restrict_models?: boolean
  features_config?: Record<string, unknown>
  apply_pricing_to_account_stats?: boolean
  account_stats_pricing_rules?: AccountStatsPricingRule[]
}

interface PaginatedResponse<T> {
  items: T[]
  total: number
}

/**
 * List channels with pagination
 */
export async function list(
  page: number = 1,
  pageSize: number = 20,
  filters?: {
    status?: string
    search?: string
    sort_by?: string
    sort_order?: 'asc' | 'desc'
  },
  options?: { signal?: AbortSignal }
): Promise<PaginatedResponse<Channel>> {
  const { data } = await apiClient.get<PaginatedResponse<Channel>>('/admin/channels', {
    params: {
      page,
      page_size: pageSize,
      ...filters
    },
    signal: options?.signal
  })
  return data
}

/**
 * Get channel by ID
 */
export async function getById(id: number): Promise<Channel> {
  const { data } = await apiClient.get<Channel>(`/admin/channels/${id}`)
  return data
}

/** Fetch the saved pricing snapshot, independent of the platform tabs in the editor. */
export async function exportPricingConfig(id: number): Promise<ChannelPricingConfig> {
  const { data } = await apiClient.get<ChannelPricingConfig>(`/admin/channels/${id}/pricing-config`)
  // Keep unrelated top-level channel metadata out of the v1 download.
  return {
    version: data.version,
    billing_model_source: data.billing_model_source,
    restrict_models: data.restrict_models,
    apply_pricing_to_account_stats: data.apply_pricing_to_account_stats,
    features_config: data.features_config,
    group_ids: data.group_ids,
    model_mapping: data.model_mapping,
    model_pricing: data.model_pricing,
    account_stats_pricing_rules: data.account_stats_pricing_rules,
  }
}

export async function importPricingConfig(id: number, rawJSON: string): Promise<PricingConfigImportResult> {
  const { data } = await apiClient.put<PricingConfigImportResult>(`/admin/channels/${id}/pricing-config`, rawJSON, {
    headers: { 'Content-Type': 'application/json' },
    // The backend reports locations in the uploaded file. Axios's default JSON
    // transform trims valid JSON strings and quotes invalid ones.
    transformRequest: [(text: string) => text],
  })
  return data
}

/**
 * Create a new channel
 */
export async function create(req: CreateChannelRequest): Promise<Channel> {
  const { data } = await apiClient.post<Channel>('/admin/channels', req)
  return data
}

/**
 * Update a channel
 */
export async function update(id: number, req: UpdateChannelRequest): Promise<Channel> {
  const { data } = await apiClient.put<Channel>(`/admin/channels/${id}`, req)
  return data
}

/**
 * Delete a channel
 */
export async function remove(id: number): Promise<void> {
  await apiClient.delete(`/admin/channels/${id}`)
}

export interface ModelDefaultPricing {
  found: boolean
  input_price?: number    // per-token price
  output_price?: number
  cache_write_price?: number
  cache_read_price?: number
  image_input_price?: number
  image_output_price?: number
}

export async function getModelDefaultPricing(model: string): Promise<ModelDefaultPricing> {
  const { data } = await apiClient.get<ModelDefaultPricing>('/admin/channels/model-pricing', {
    params: { model }
  })
  return data
}

export interface SyncPricingModelsResult {
  models: string[]
}

/**
 * Fetch the latest model names from the LiteLLM pricing catalog for the given platform
 */
export async function syncPricingModels(platform: string): Promise<SyncPricingModelsResult> {
  const { data } = await apiClient.get<SyncPricingModelsResult>('/admin/channels/pricing/sync-models', {
    params: { platform }
  })
  return data
}

const channelsAPI = { list, getById, create, update, remove, exportPricingConfig, importPricingConfig, getModelDefaultPricing, syncPricingModels }
export default channelsAPI
