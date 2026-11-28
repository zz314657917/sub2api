import { describe, expect, it } from 'vitest'
import { buildCodexApiKeyAuthConfig } from '../codexAuthConfig'

describe('Codex provider API-key authentication', () => {
  it('escapes keys while keeping the image extension actor marker provider-scoped', () => {
    const key = 'sk-"\\\n中文'
    const config = buildCodexApiKeyAuthConfig(key)
    expect(config).toContain('requires_openai_auth = false')
    expect(config).toContain(`experimental_bearer_token = ${JSON.stringify(key)}`)
    expect(config).toContain('http_headers = { "x-openai-actor-authorization" = "local-image-extension" }')
    expect(config).not.toContain('[features]')
  })
})
