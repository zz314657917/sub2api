import { describe, expect, it } from 'vitest'
import { buildCodexConfig, DEFAULT_CODEX_MODEL } from '../codexConfig'

describe('Codex configuration export', () => {
  it('preserves unoptioned tutorial defaults and local branding', () => {
    expect(DEFAULT_CODEX_MODEL).toBe('gpt-6.3-astra')
    expect(buildCodexConfig('https://example.test/v1')).toBe(`model_provider = "OpenAI"
model = "gpt-6.3-astra"
review_model = "gpt-6.3-astra"
model_reasoning_effort = "xhigh"

[model_providers.OpenAI]
name = "3Z API"
base_url = "https://example.test/v1"
wire_api = "responses"
requires_openai_auth = true
request_max_retries = 0
stream_max_retries = 1`)
    expect(buildCodexConfig('https://example.test', true)).toContain('supports_websockets = true\n\n[features]\nresponses_websockets_v2 = true')
    expect(buildCodexConfig('https://example.test', true)).not.toContain('web_search')
  })
  it.each([false, true])('exports API-key image auth with WS=%s', websockets => {
    const key = 'sk-"\\\n中文'
    const config = buildCodexConfig('https://example.test', { apiKeyMode: true, apiKey: key, webSearch: true, imageGeneration: true, websockets })
    expect(config.split('[model_providers.')[0]).toContain('web_search = "live"')
    expect(config).toContain(`experimental_bearer_token = ${JSON.stringify(key)}`)
    expect(config).toContain('requires_openai_auth = false')
    expect(config).toContain('image_generation = true')
    expect(config.includes('responses_websockets_v2 = true')).toBe(websockets)
    expect(config).not.toContain('image_generation = true\\nresponses_websockets')
  })
  it('exports explicit legacy authentication without native image generation', () => {
    const config = buildCodexConfig('https://example.test', { webSearch: true, apiKeyMode: false })
    expect(config).toContain('requires_openai_auth = true')
    expect(config).not.toContain('experimental_bearer_token')
    expect(config).not.toContain('image_generation')
    expect(config).not.toContain('local-image-extension')
  })
  it('quotes non-bare provider IDs and all caller strings', () => {
    const config = buildCodexConfig('ignored', { providerId: 'a.b"中', providerName: '3Z "测试', baseUrl: 'https://example.test/"', model: 'gpt-6.1-terra', webSearch: false })
    expect(config).toContain(`[model_providers.${JSON.stringify('a.b"中')}]`)
    expect(config).toContain(`name = ${JSON.stringify('3Z "测试')}`)
    expect(config).toContain('web_search = "disabled"')
  })
})
