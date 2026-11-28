import { describe, expect, it } from 'vitest'
import { normalizeOpenAIImageSizeTiers, writeOpenAIImageSizeTiers } from '../openaiImageSizeTiers'

describe('OpenAI image size tier metadata', () => {
  it.each([
    { value: undefined }, { value: null }, { value: [] },
    { value: ['1K', '2K', '4K'] }, { value: ['bad'] }
  ])('normalizes $value as unrestricted', ({ value }) => {
    expect(normalizeOpenAIImageSizeTiers(value)).toEqual([])
  })
  it('treats an actual all-three selection as unrestricted without altering the input', () => {
    const value = ['4K', '1K', '2K']
    expect(normalizeOpenAIImageSizeTiers(value)).toEqual([])
    expect(value).toEqual(['4K', '1K', '2K'])
  })
  it('normalizes trim/case/dedup in deterministic tier order', () => {
    expect(normalizeOpenAIImageSizeTiers([' 4k', '2k ', '2K', 3, 'bad'])).toEqual(['2K', '4K'])
  })
  it('preserves unrelated extra while distinguishing explicit bulk clear', () => {
    const extra = { private_field: { untouched: true }, openai_image_size_tiers: ['1K'] }
    const original = extra.private_field
    writeOpenAIImageSizeTiers(extra, ['2k'])
    expect(extra.openai_image_size_tiers).toEqual(['2K'])
    expect(extra.private_field).toBe(original)
    writeOpenAIImageSizeTiers(extra, [])
    expect(extra).toHaveProperty('openai_image_size_tiers', [])
    expect(extra.private_field).toBe(original)
    expect(extra.private_field).toEqual({ untouched: true })
  })
})
