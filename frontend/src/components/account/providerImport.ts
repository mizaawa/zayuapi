import type { Account, AccountPlatform } from '@/types'

/** How a new account receives its API key. */
export type AccountImportSource = 'api' | 'provider'

/**
 * A provider key chosen for a new account. It only names the key: the server
 * resolves the secret when the account is created.
 */
export interface ProviderAccountSelection {
  providerId: string
  providerName: string
  keyId: string
  keyName: string
  groupName: string
  groupMultiplier: number | null
  /** The base URL the server stores for the selected account platform. */
  endpoint: string
}

/** One row of the rich provider, key and group pickers. */
export interface ProviderPickerOption {
  id: string
  name: string
  detail?: string
  badge?: string
  badgeTone?: 'honey' | 'success' | 'neutral' | 'warning'
  /** Unavailable rows are shown but cannot be chosen. Defaults to true. */
  available?: boolean
}

/** Mirrors the backend's providerAccountBaseURL. */
export function providerAccountEndpoint(origin: string, platform: AccountPlatform | string): string {
  const base = origin.trim().replace(/\/+$/, '')
  return platform === 'grok' || platform === 'custom' ? `${base}/v1` : base
}

/** Non-secret provenance the server stores in extra.provider_binding on import. */
export interface AccountProviderBinding {
  providerId: string
  providerName: string
  siteType: string
  keyName: string
  groupName: string
}

const bindingText = (value: unknown): string => (typeof value === 'string' ? value.trim() : '')

/** Reads where an imported account came from; null for accounts entered by hand. */
export function accountProviderBinding(account: Pick<Account, 'extra'> | null | undefined): AccountProviderBinding | null {
  const raw = account?.extra?.provider_binding
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return null
  const binding = raw as Record<string, unknown>
  const providerId = bindingText(binding.provider_id)
  const providerName = bindingText(binding.provider_name)
  if (!providerId && !providerName) return null
  return {
    providerId,
    providerName,
    siteType: bindingText(binding.site_type),
    keyName: bindingText(binding.key_name),
    groupName: bindingText(binding.group_name)
  }
}

export function formatProviderMultiplier(value: number | null | undefined): string {
  if (typeof value !== 'number' || !Number.isFinite(value)) return '—'
  return `${Number(value.toFixed(4))}×`
}

// accounts.rate_multiplier is DECIMAL(10,4).
const ACCOUNT_RATE_SCALE = 10_000
const ACCOUNT_RATE_MAX = 999_999.9999

/**
 * The account billing multiplier that mirrors a provider key's group
 * multiplier, rounded to the column's precision. Null when the provider
 * reported no usable value.
 */
export function providerAccountRateMultiplier(value: number | null | undefined): number | null {
  if (typeof value !== 'number' || !Number.isFinite(value) || value < 0) return null
  const rate = Math.round(value * ACCOUNT_RATE_SCALE) / ACCOUNT_RATE_SCALE
  return rate <= ACCOUNT_RATE_MAX ? rate : null
}

/** Formats a sync time as MM/DD HH:mm in the viewer's time zone. */
export function formatProviderSyncedAt(value?: string): string {
  if (!value) return ''
  const time = new Date(value)
  if (Number.isNaN(time.getTime())) return ''
  const pad = (part: number) => String(part).padStart(2, '0')
  return `${pad(time.getMonth() + 1)}/${pad(time.getDate())} ${pad(time.getHours())}:${pad(time.getMinutes())}`
}

const platformLabels: Record<string, string> = {
  anthropic: 'Anthropic',
  openai: 'OpenAI',
  gemini: 'Gemini',
  antigravity: 'Antigravity',
  grok: 'Grok',
  custom: 'Custom',
  composite: 'Custom'
}

export function providerPlatformLabel(platform?: string): string {
  if (!platform) return ''
  return platformLabels[platform.toLowerCase()] ?? platform
}

export function suggestedProviderAccountName(selection: ProviderAccountSelection): string {
  const name = `${selection.providerName} · ${selection.keyName}`
  // Ent's MaxLen(100) checks UTF-8 bytes, not JavaScript code units.
  const { read } = new TextEncoder().encodeInto(name, new Uint8Array(100))
  return name.slice(0, read)
}

interface ProviderRequestError {
  status?: unknown
  reason?: unknown
  message?: unknown
  metadata?: unknown
}

export function providerErrorReason(error: unknown): string {
  const reason = (error as ProviderRequestError | null)?.reason
  return typeof reason === 'string' ? reason : ''
}

export function providerErrorStatus(error: unknown): number {
  const status = (error as ProviderRequestError | null)?.status
  return typeof status === 'number' ? status : 0
}

export function providerErrorText(error: unknown, fallback: string): string {
  const message = (error as ProviderRequestError | null)?.message
  return typeof message === 'string' && message.trim() ? message.trim().slice(0, 300) : fallback
}

const localizedReasons = new Set([
  'PROVIDER_NOT_FOUND',
  'PROVIDER_KEY_NOT_FOUND',
  'PROVIDER_KEY_UNAVAILABLE',
  'PROVIDER_KEY_SECRET_UNAVAILABLE',
  'PROVIDER_LOGIN_UNAVAILABLE',
  'PROVIDER_LOGIN_FAILED',
  'PROVIDER_REFRESH_INVALID',
  'PROVIDER_REFRESH_EXPIRED',
  'PROVIDER_SESSION_BOUND',
  'PROVIDER_SESSION_REVOKED',
  'PROVIDER_TOKEN_EXPIRED',
  'PROVIDER_TOKEN_RETIRED',
  'PROVIDER_SCOPE_DENIED',
  'PROVIDER_GATEWAY_UNAVAILABLE'
])

/** The permission a New API access token lacked, such as api_key:reveal. */
function providerErrorScope(error: unknown): string {
  const metadata = (error as ProviderRequestError | null)?.metadata
  const scope = metadata && typeof metadata === 'object' ? (metadata as Record<string, unknown>).scope : undefined
  return typeof scope === 'string' ? scope : ''
}

/**
 * Describes a provider-import failure reported by the server. Any other error
 * yields an empty string, so callers keep their existing fallback message.
 */
export function providerImportErrorMessage(
  error: unknown,
  translate: (key: string, params?: Record<string, unknown>) => string
): string {
  const reason = providerErrorReason(error)
  if (!reason.startsWith('PROVIDER_')) return ''
  if (!localizedReasons.has(reason)) return providerErrorText(error, '')
  if (reason === 'PROVIDER_GATEWAY_UNAVAILABLE') {
    const metadata = (error as ProviderRequestError).metadata as { status?: string } | undefined
    return translate('admin.providerImport.errors.PROVIDER_GATEWAY_UNAVAILABLE', { status: metadata?.status || 502 })
  }
  if (reason === 'PROVIDER_SCOPE_DENIED') {
    const scope = providerErrorScope(error)
    return scope ? translate(`admin.providerImport.errors.${reason}`, { scope }) : providerErrorText(error, '')
  }
  return translate(`admin.providerImport.errors.${reason}`)
}
