import type { OpenAIEndpointCapability } from '@/types'

export const defaultOpenAIEndpoints: readonly OpenAIEndpointCapability[] = ['chat_completions', 'embeddings']
const editableOpenAIEndpoints: readonly OpenAIEndpointCapability[] = [...defaultOpenAIEndpoints, 'seedance']

export function normalizeOpenAIEndpointCapabilities(values: readonly string[]): OpenAIEndpointCapability[] {
  return editableOpenAIEndpoints.filter(value => values.includes(value))
}

export function isDefaultOpenAIEndpoints(values: readonly OpenAIEndpointCapability[]): boolean {
  return values.length === defaultOpenAIEndpoints.length && defaultOpenAIEndpoints.every(value => values.includes(value))
}

// A V2 opt-in must never silently fall back to the OpenAI account form's public default.
export function hasExplicitV2BaseURL(raw: string): boolean {
  try {
    const u = new URL(raw.trim())
    return ['http:', 'https:'].includes(u.protocol) && u.hostname !== 'api.openai.com' && !u.username && !u.password && !u.search && !u.hash
  } catch { return false }
}

export function isAPIMartBillingURL(raw: string): boolean {
  return /^https:\/\/api\.apimart\.ai(?::443)?(?:\/v1)?\/?$/i.test(raw.trim())
}

export function writeAPIMartVideoMultiplier(creds: Record<string, unknown>, raw: string | number, eligible: boolean): boolean {
  const key = 'apimart_video_cost_multiplier'
  if (!eligible || String(raw).trim() === '') {
    if (key in creds) creds[key] = null
    return true
  }
  const value = Number(raw)
  if (!Number.isFinite(value) || value <= 0 || value >= 1e12) return false
  creds[key] = value
  return true
}

function endpointName(value: string) { return value.trim().toLowerCase() }

export function readOpenAIEndpointCapabilities(raw: unknown): OpenAIEndpointCapability[] {
  if (Array.isArray(raw) && raw.length) {
    return normalizeOpenAIEndpointCapabilities(raw.filter((v): v is string => typeof v === 'string').map(endpointName))
  }
  if (raw && typeof raw === 'object' && Object.keys(raw).length) {
    return normalizeOpenAIEndpointCapabilities(Object.entries(raw).filter(([, v]) => v === true).map(([k]) => endpointName(k)))
  }
  return [...defaultOpenAIEndpoints]
}

export function writeOpenAIEndpointCapabilities(credentials: Record<string, unknown>, selection: OpenAIEndpointCapability[]) {
  const raw = credentials.openai_capabilities
  const previous = readOpenAIEndpointCapabilities(raw)
  const selected = normalizeOpenAIEndpointCapabilities(selection)
  if (previous.length === selected.length && previous.every(value => selected.includes(value))) return

  // Only replace the capabilities these API-key forms edit (e.g. don't discard legacy live entries).
  const isEditable = (key: string) => editableOpenAIEndpoints.some(value => value === endpointName(key))
  if (raw && typeof raw === 'object' && !Array.isArray(raw)) {
    const others = Object.entries(raw).filter(([key]) => !isEditable(key))
    if (others.length) {
      credentials.openai_capabilities = { ...Object.fromEntries(others), ...Object.fromEntries(selected.map(value => [value, true])) }
      return
    }
  }
  const others = Array.isArray(raw) ? raw.filter((v): v is string => typeof v === 'string' && !isEditable(v)) : []
  if (!others.length && isDefaultOpenAIEndpoints(selected)) delete credentials.openai_capabilities
  else credentials.openai_capabilities = [...selected, ...others]
}

export function applyInterceptWarmup(
  credentials: Record<string, unknown>,
  enabled: boolean,
  mode: 'create' | 'edit'
): void {
  if (enabled) {
    credentials.intercept_warmup_requests = true
  } else if (mode === 'edit') {
    delete credentials.intercept_warmup_requests
  }
}

export type CnAccountMode = 'payg' | 'coding'
export type CnProviderPlatform = 'kimi' | 'zhipu' | 'deepseek' | 'minimax'
export type CnNativeProtocol = 'chat_completions' | 'anthropic' | 'responses'
export type CnApiProtocol = CnNativeProtocol | 'adaptive'
export const cnProtocolLabels = { chat_completions: 'chatCompletions', anthropic: 'anthropic', responses: 'responses' } as const

export function isCNPlatform(platform: string): platform is CnProviderPlatform {
  return Object.prototype.hasOwnProperty.call(CN_BASE_URL_PRESETS, platform)
}

export function minimaxAdaptiveUrls(credentials: Record<string, unknown> = {}) {
  const stored = credentials.api_base_urls as Partial<Record<CnNativeProtocol, unknown>> | null
  const endpoint = (protocol: CnNativeProtocol) => {
    const raw = stored?.[protocol]
    if (typeof raw === 'string' && raw.trim()) return raw.trim()
    if (protocol === 'chat_completions' && typeof credentials.base_url === 'string' && credentials.base_url.trim()) return credentials.base_url.trim()
    return defaultCNBaseUrl('minimax', 'payg', protocol)
  }
  return { chat_completions: endpoint('chat_completions'), anthropic: endpoint('anthropic'), responses: endpoint('responses') }
}

export function adaptiveCredentials(urls: Record<CnNativeProtocol, string>) {
  const normalized = minimaxAdaptiveUrls({ api_base_urls: urls })
  return { base_url: normalized.chat_completions, api_base_urls: normalized }
}

export interface CnBaseUrlPreset {
  mode: CnAccountMode
  protocol: CnApiProtocol
  label: string
  url: string
}

export const CN_BASE_URL_PRESETS: Record<CnProviderPlatform, CnBaseUrlPreset[]> = {
  kimi: [
    { mode: 'payg', protocol: 'chat_completions', label: 'Moonshot', url: 'https://api.moonshot.cn/v1' },
    { mode: 'payg', protocol: 'anthropic', label: 'Moonshot Anthropic', url: 'https://api.moonshot.cn/anthropic' },
    { mode: 'coding', protocol: 'chat_completions', label: 'Kimi For Coding', url: 'https://api.kimi.com/coding/v1' },
    { mode: 'coding', protocol: 'anthropic', label: 'Kimi Coding Anthropic', url: 'https://api.kimi.com/coding' }
  ],
  zhipu: [
    { mode: 'payg', protocol: 'chat_completions', label: 'GLM PaaS', url: 'https://open.bigmodel.cn/api/paas/v4' },
    { mode: 'payg', protocol: 'anthropic', label: 'GLM Anthropic', url: 'https://open.bigmodel.cn/api/anthropic' },
    { mode: 'coding', protocol: 'chat_completions', label: 'GLM Coding', url: 'https://open.bigmodel.cn/api/coding/paas/v4' },
    { mode: 'coding', protocol: 'anthropic', label: 'GLM Coding Anthropic', url: 'https://open.bigmodel.cn/api/anthropic' }
  ],
  minimax: [
    { mode: 'payg', protocol: 'chat_completions', label: 'MiniMax CN', url: 'https://api.minimaxi.com/v1' },
    { mode: 'payg', protocol: 'anthropic', label: 'MiniMax CN Anthropic', url: 'https://api.minimaxi.com/anthropic' },
    { mode: 'payg', protocol: 'responses', label: 'MiniMax CN Responses', url: 'https://api.minimaxi.com/v1' },
    { mode: 'payg', protocol: 'chat_completions', label: 'MiniMax Intl', url: 'https://api.minimax.io/v1' },
    { mode: 'payg', protocol: 'anthropic', label: 'MiniMax Intl Anthropic', url: 'https://api.minimax.io/anthropic' },
    { mode: 'payg', protocol: 'responses', label: 'MiniMax Intl Responses', url: 'https://api.minimax.io/v1' },
    { mode: 'coding', protocol: 'chat_completions', label: 'MiniMax Coding CN', url: 'https://api.minimaxi.com/v1' },
    { mode: 'coding', protocol: 'anthropic', label: 'MiniMax Coding CN Anthropic', url: 'https://api.minimaxi.com/anthropic' },
    { mode: 'coding', protocol: 'responses', label: 'MiniMax Coding CN Responses', url: 'https://api.minimaxi.com/v1' },
    { mode: 'coding', protocol: 'chat_completions', label: 'MiniMax Coding Intl', url: 'https://api.minimax.io/v1' },
    { mode: 'coding', protocol: 'anthropic', label: 'MiniMax Coding Intl Anthropic', url: 'https://api.minimax.io/anthropic' },
    { mode: 'coding', protocol: 'responses', label: 'MiniMax Coding Intl Responses', url: 'https://api.minimax.io/v1' }
  ],
  deepseek: [
    { mode: 'payg', protocol: 'chat_completions', label: 'DeepSeek', url: 'https://api.deepseek.com' },
    { mode: 'payg', protocol: 'anthropic', label: 'DeepSeek Anthropic', url: 'https://api.deepseek.com/anthropic' },
    { mode: 'payg', protocol: 'responses', label: 'DeepSeek Responses', url: 'https://api.deepseek.com' }
  ]
}

export function defaultCNBaseUrl(
  platform: string,
  mode: CnAccountMode,
  protocol: CnApiProtocol = 'chat_completions'
): string {
  return CN_BASE_URL_PRESETS[platform as keyof typeof CN_BASE_URL_PRESETS]
    ?.find(candidate => candidate.mode === mode && candidate.protocol === (protocol === 'adaptive' ? 'chat_completions' : protocol))?.url ?? ''
}

export function isOfficialMiniMaxCodingAccount(type: string, credentials?: Record<string, unknown> | null): boolean {
  if (type !== 'apikey' || credentials?.account_mode !== 'coding') return false
  const urls: unknown[] = [credentials.base_url]
  if (credentials.api_protocol === 'adaptive') {
    const native = credentials.api_base_urls as Partial<Record<CnNativeProtocol, unknown>> | undefined
    urls.push(native?.chat_completions, native?.anthropic, native?.responses)
  }
  return urls.every(raw => {
    if (raw == null || raw === '') return true
    if (typeof raw !== 'string') return false
    try {
      const url = new URL(raw)
      return url.protocol === 'https:' && !url.port && !url.username && !url.password &&
        ['api.minimaxi.com', 'api.minimax.io', 'api.minimax.com'].includes(url.hostname)
    } catch { return false }
  })
}

export function cnQuotaCellVisible(platform: string, accountMode: string): boolean {
  return (platform === 'kimi' || platform === 'zhipu' || platform === 'minimax') && accountMode === 'coding'
}

export function cnBalanceCellVisible(platform: string, accountMode: string): boolean {
  return (platform === 'kimi' || platform === 'deepseek') && accountMode !== 'coding'
}
