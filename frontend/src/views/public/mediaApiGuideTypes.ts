export type MediaApiGuide = {
  key: string
  tutorial?: string
  aliases?: string[]
  responses?: { code: string; description: string; examples: { label: string; value: unknown }[] }[]
  category: 'video' | 'image'
  family: string
  label: string
  model: string
  slug: string
  endpoints: { method: 'POST' | 'GET'; path: string; label: string }[]
  fields: [string, string][]
  result: string
  samples: { lang: string; source: string }[]
}
