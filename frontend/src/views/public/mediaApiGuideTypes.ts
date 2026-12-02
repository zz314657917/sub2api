export type MediaApiGuide = {
  key: string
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
