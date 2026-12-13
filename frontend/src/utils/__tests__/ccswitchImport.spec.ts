import { describe, expect, it } from 'vitest'
import {
  GROK_CC_SWITCH_MODEL,
  OPENAI_CC_SWITCH_CODEX_MODEL,
  buildCcSwitchImportDeeplink,
  buildCcSwitchUsageScript
} from '@/utils/ccswitchImport'
import type { GroupPlatform } from '@/types'

function paramsFromDeeplink(deeplink: string): URLSearchParams {
  const query = deeplink.split('?')[1] || ''
  return new URLSearchParams(query)
}

describe('ccswitchImport utils', () => {
  it('defaults OpenAI CC Switch imports to the current Codex model', () => {
    expect(OPENAI_CC_SWITCH_CODEX_MODEL).toBe('gpt-6.3-astra')
  })

  it('defaults Grok Build imports to the current Grok model', () => {
    expect(GROK_CC_SWITCH_MODEL).toBe('grok-4.5')
  })

  const baseInput = {
    baseUrl: 'https://api.example.com',
    providerName: 'Sub2API',
    apiKey: 'sk-test',
    usageScript: 'return true'
  }

  it('adds the Codex model parameter for OpenAI imports', () => {
    const params = paramsFromDeeplink(
      buildCcSwitchImportDeeplink({
        ...baseInput,
        platform: 'openai',
        clientType: 'claude'
      })
    )

    expect(params.get('resource')).toBe('provider')
    expect(params.get('app')).toBe('codex')
    expect(params.get('endpoint')).toBe(baseInput.baseUrl)
    expect(params.get('model')).toBe(OPENAI_CC_SWITCH_CODEX_MODEL)
    expect(params.get('apiKey')).toBe(baseInput.apiKey)
    expect(atob(params.get('usageScript') || '')).toBe(baseInput.usageScript)
  })

  it.each([
    'https://api.example.com',
    'https://api.example.com/',
    'https://api.example.com/v1',
    'https://api.example.com/v1/'
  ])('imports Grok Build with one /v1 suffix for base URL %s', (baseUrl) => {
    const params = paramsFromDeeplink(
      buildCcSwitchImportDeeplink({
        ...baseInput,
        baseUrl,
        platform: 'grok',
        clientType: 'claude'
      })
    )

    expect(params.get('app')).toBe('grokbuild')
    expect(params.get('homepage')).toBe(baseUrl.replace(/\/+$/, ''))
    expect(params.get('endpoint')).toBe('https://api.example.com/v1')
    expect(params.get('model')).toBe(GROK_CC_SWITCH_MODEL)
  })

  it.each([
    { platform: 'anthropic' as GroupPlatform, clientType: 'claude' as const, app: 'claude' },
    { platform: 'gemini' as GroupPlatform, clientType: 'gemini' as const, app: 'gemini' }
  ])('does not add a model parameter for $platform imports', ({ platform, clientType, app }) => {
    const params = paramsFromDeeplink(
      buildCcSwitchImportDeeplink({
        ...baseInput,
        platform,
        clientType
      })
    )

    expect(params.get('app')).toBe(app)
    expect(params.get('endpoint')).toBe(baseInput.baseUrl)
    expect(params.has('model')).toBe(false)
  })

  it('keeps Antigravity imports on the selected client endpoint without a model parameter', () => {
    const params = paramsFromDeeplink(
      buildCcSwitchImportDeeplink({
        ...baseInput,
        platform: 'antigravity',
        clientType: 'gemini'
      })
    )

    expect(params.get('app')).toBe('gemini')
    expect(params.get('endpoint')).toBe(`${baseInput.baseUrl}/antigravity`)
    expect(params.has('model')).toBe(false)
  })

  it('normalizes trailing slashes in imported endpoints and homepage', () => {
    const params = paramsFromDeeplink(
      buildCcSwitchImportDeeplink({
        ...baseInput,
        baseUrl: 'https://ai.3zapi.top/',
        platform: 'openai',
        clientType: 'claude'
      })
    )

    expect(params.get('homepage')).toBe('https://ai.3zapi.top')
    expect(params.get('endpoint')).toBe('https://ai.3zapi.top')
  })

  it('embeds UTF-8 escaped provider auth without global features for Codex', () => {
    const apiKey = 'sk-"\\\n中文'
    const baseUrl = 'https://example.test/中文'
    const params = paramsFromDeeplink(buildCcSwitchImportDeeplink({ ...baseInput, apiKey, baseUrl, platform: 'openai', clientType: 'claude' }))
    const bytes = Uint8Array.from(atob(params.get('config') || ''), char => char.charCodeAt(0))
    const payload = JSON.parse(new TextDecoder().decode(bytes)) as { config: string }
    expect(payload.config).toContain('model = "gpt-6.3-astra"')
    expect(payload.config).toContain('name = "3Z API"')
    expect(payload.config).toContain(`base_url = ${JSON.stringify(baseUrl)}`)
    expect(payload.config).toContain(`experimental_bearer_token = ${JSON.stringify(apiKey)}`)
    expect(payload.config).toContain('requires_openai_auth = false')
    expect(payload.config).toContain('"x-openai-actor-authorization" = "local-image-extension"')
    expect(payload.config.split('[model_providers.')[0]).toContain('web_search = "live"')
    expect(payload.config).not.toContain('[features]')
  })

  it.each(['grok', 'anthropic', 'gemini', 'antigravity'] as const)('does not embed Codex configuration for %s', platform => {
    const params = paramsFromDeeplink(buildCcSwitchImportDeeplink({ ...baseInput, platform, clientType: 'claude' }))
    expect(params.has('config')).toBe(false)
  })

  it('normalizes the usage request URL after template replacement', () => {
    const script = buildCcSwitchUsageScript().replaceAll('{{baseUrl}}', 'https://ai.3zapi.top/')
    const config = Function(`return ${script}`)()

    expect(config.request.url).toBe('https://ai.3zapi.top/v1/usage')
  })
})
