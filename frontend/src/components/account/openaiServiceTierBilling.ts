export const OPENAI_IGNORE_DEFAULT_SERVICE_TIER_DOWNGRADE_EXTRA_KEY =
  'openai_ignore_default_service_tier_downgrade' as const

export function isCustomOpenAIBaseUrl(raw: string | null | undefined): boolean {
  const value = (raw ?? '').trim()
  if (!value) return false
  try {
    const url = new URL(value)
    if (url.protocol !== 'http:' && url.protocol !== 'https:') return false
    return url.hostname.toLowerCase().replace(/\.$/, '') !== 'api.openai.com'
  } catch {
    return false
  }
}
