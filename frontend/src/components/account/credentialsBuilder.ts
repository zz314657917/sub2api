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
export type CnApiProtocol = 'chat_completions' | 'anthropic' | 'responses'

export interface CnBaseUrlPreset {
  mode: CnAccountMode
  protocol: CnApiProtocol
  label: string
  url: string
}

export const CN_BASE_URL_PRESETS: Record<'kimi' | 'zhipu' | 'deepseek', CnBaseUrlPreset[]> = {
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
    ?.find(candidate => candidate.mode === mode && candidate.protocol === protocol)?.url ?? ''
}

export function cnQuotaCellVisible(platform: string, accountMode: string): boolean {
  return (platform === 'kimi' || platform === 'zhipu') && accountMode === 'coding'
}

export function cnBalanceCellVisible(platform: string, accountMode: string): boolean {
  return (platform === 'kimi' || platform === 'deepseek') && accountMode !== 'coding'
}
