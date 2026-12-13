import { buildCodexApiKeyAuthConfig } from './codexAuthConfig'

export const DEFAULT_CODEX_MODEL = 'gpt-6.3-astra'

export interface CodexConfigOptions {
  model?: string
  reviewModel?: string
  reasoningEffort?: string
  providerName?: string
  providerId?: string
  apiKey?: string
  apiKeyMode?: boolean
  baseUrl?: string
  webSearch?: boolean
  imageGeneration?: boolean
  websockets?: boolean
}

function tomlString(value: string): string { return JSON.stringify(value) }

export function buildCodexConfig(baseUrl: string, websocketsOrOptions: boolean | CodexConfigOptions = false): string {
  const options: CodexConfigOptions = typeof websocketsOrOptions === 'boolean' ? { websockets: websocketsOrOptions } : websocketsOrOptions
  const model = options.model || DEFAULT_CODEX_MODEL
  const reviewModel = options.reviewModel || model
  const providerId = options.providerId || 'OpenAI'
  const providerName = options.providerName || '3Z API'
  const providerBaseUrl = options.baseUrl || baseUrl
  const reasoning = options.reasoningEffort ? `model_reasoning_effort = ${tomlString(options.reasoningEffort)}\n` : 'model_reasoning_effort = "xhigh"\n'
  const auth = options.apiKeyMode ? `${buildCodexApiKeyAuthConfig(options.apiKey || '')}\n` : 'requires_openai_auth = true\n'
  const search = typeof websocketsOrOptions === 'object' && options.webSearch !== undefined
    ? `web_search = ${tomlString(options.webSearch ? 'live' : 'disabled')}\n`
    : ''
  const providerTable = /^[A-Za-z0-9_-]+$/.test(providerId) ? providerId : tomlString(providerId)
  const features = [
    options.imageGeneration ? 'image_generation = true' : '',
    options.websockets ? 'responses_websockets_v2 = true' : ''
  ].filter(Boolean)
  return `model_provider = ${tomlString(providerId)}
model = ${tomlString(model)}
review_model = ${tomlString(reviewModel)}
${reasoning}${search}
[model_providers.${providerTable}]
name = ${tomlString(providerName)}
base_url = ${tomlString(providerBaseUrl)}
wire_api = "responses"
${auth}request_max_retries = 0
stream_max_retries = 1${options.websockets ? '\nsupports_websockets = true' : ''}${features.length ? `\n\n[features]\n${features.join('\n')}` : ''}`
}
