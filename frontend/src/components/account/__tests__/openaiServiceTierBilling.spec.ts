import { describe, expect, it } from 'vitest'
import { isCustomOpenAIBaseUrl } from '../openaiServiceTierBilling'

describe('isCustomOpenAIBaseUrl', () => {
  it.each([
    ['', false],
    ['   ', false],
    [null, false],
    [undefined, false],
    ['https://api.openai.com', false],
    ['https://api.openai.com/', false],
    ['https://api.openai.com/v1', false],
    ['HTTPS://API.OPENAI.COM/v1/', false],
    ['https://api.openai.com./v1', false],
    ['https://api.openai.com:443/v1', false],
    ['http://[::1]:8080/v1', true],
    ['http://localhost:8080/v1', true],
    ['  https://codex-relay.example.com/v1  ', true],
    ['https://', false],
    ['not-a-url', false],
    ['ftp://relay.example.com', false]
  ])('classifies %j as custom: %s', (input, want) => {
    expect(isCustomOpenAIBaseUrl(input)).toBe(want)
  })
})
