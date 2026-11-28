export const OPENAI_IMAGE_SIZE_TIERS = ['1K', '2K', '4K'] as const
export type OpenAIImageSizeTier = typeof OPENAI_IMAGE_SIZE_TIERS[number]
export const OPENAI_IMAGE_SIZE_TIERS_KEY = 'openai_image_size_tiers'

export function normalizeOpenAIImageSizeTiers(value: unknown): OpenAIImageSizeTier[] {
  if (!Array.isArray(value)) return []
  const values = new Set(value.filter((item): item is string => typeof item === 'string').map(item => item.trim().toUpperCase()))
  const tiers = OPENAI_IMAGE_SIZE_TIERS.filter(tier => values.has(tier))
  return tiers.length === OPENAI_IMAGE_SIZE_TIERS.length ? [] : tiers
}

// Extra is owned by the caller; unrelated fields remain untouched. An explicit
// empty array is also the bulk JSONB-merge representation of clearing a limit.
export function writeOpenAIImageSizeTiers(extra: Record<string, unknown>, value: unknown): void {
  extra[OPENAI_IMAGE_SIZE_TIERS_KEY] = normalizeOpenAIImageSizeTiers(value)
}
