import type { ModelMarketCatalog, ModelMarketCategory, ModelMarketGroup, ModelMarketPriceRow } from '@/api/modelMarket'
import { displayModelLabel } from '@/utils/modelDisplay'

export const modelApiPath = '/tutorial/api-reference/models'
export const modelApiCategories = [
  { id: 'chat', label: '推理' },
  { id: 'video', label: '视频' },
  { id: 'image', label: '图像' }
] as const

interface Call {
  protocol: '3zapi' | '3zapi_v2'
  model: string
  // One exact, visible no-reference-video row is needed to show the text-only example.
  resolutions: Readonly<Record<string, string>>
}
interface Identity {
  category: ModelMarketCategory
  group: string
  key: string
  rows: readonly string[]
  label?: string
  call?: Call
}
const familyPrefixes: [RegExp, string][] = [
  [/^(?:doubao[- ]+)?seedance/i, 'Seedance'], [/^(?:doubao[- ]+)?seedream/i, 'Seedream'],
  [/^gpt[- ]image/i, 'GPT Image'], [/^(?:nano[- ]+)?banana/i, 'Nano Banana'],
  [/^gemini/i, 'Gemini'], [/^veo/i, 'Veo'], [/^grok[- ]imagine/i, 'Grok Imagine'], [/^grok/i, 'Grok'],
  [/^(?:kling|可灵)/i, 'Kling'], [/^wan/i, 'Wan'], [/^muse/i, 'Muse'],
  [/^(?:chatgpt|gpt|o[134])/i, 'ChatGPT'], [/^claude/i, 'Claude'], [/^kimi/i, 'Kimi'],
  [/^deepseek/i, 'DeepSeek'], [/^glm/i, 'GLM'], [/^mimo/i, 'MiMo'], [/^minimax/i, 'MiniMax'], [/^qwen/i, 'Qwen']
]
function directoryNames(label: string, group: ModelMarketGroup, row: ModelMarketPriceRow) {
  for (const value of [label, row.model, group.title, group.id]) {
    const match = value && familyPrefixes.find(([pattern]) => pattern.test(value.trim()))
    if (!match) continue
    const [prefix, family] = match
    const navLabel = !prefix.test(label) && prefix.test(group.title) ? `${group.title} · ${label}` : label
    return { family, navLabel }
  }
  return { family: '其他', navLabel: label }
}
export interface ModelApiDoc {
  family: string
  navLabel: string
  key: string
  label: string
  category: ModelMarketCategory
  rows: ModelMarketPriceRow[]
  call?: { protocol: Call['protocol']; model: string; resolution: string; requiresReferenceVideo?: true }
}

// Stable catalog identities, not request-model aliases. Source: DefaultModelMarketCatalog
// and migrations in backend/internal/service/model_market_catalog.go.
const pairRows = (ids: readonly string[], suffix = '-input') => ids.flatMap(id => [id, id + suffix])
const ark20Rows = (variant: string, resolutions: readonly string[]) => resolutions.map(res => `doubao-seedance-2-0${variant}-${res}`)
const ark = (model: string, rows: Readonly<Record<string, string>>): Call => ({ protocol: '3zapi', model, resolutions: rows })
const ark20 = ark20Rows('', ['720p', '480p', '1080p', '4k'])
const arkFast = ark20Rows('-fast', ['720p', '480p'])
const arkMini = ['row-1783505306521', 'row-1783505307724']
export const seedance25Specs = [
  { resolution: '480p', plain: 'row-1786974751489', reference: 'row-1786974751659' },
  { resolution: '720p', plain: 'row-1786974750959', reference: 'row-1786974751152' },
  { resolution: '1080p', plain: 'row-1786974745545', reference: 'row-1786974750779' },
  { resolution: '4k', plain: 'seedance-2-5-4k', reference: 'seedance-2-5-4k-input' },
] as const
const resolutions = (ids: readonly string[], values: readonly string[]) => Object.fromEntries(ids.map((id, i) => [id, values[i]]))
// Exact supported pricing sizes. The API may return default
// colon keys or persisted (normalized) hyphen keys for the same identity.
const officialImageSizes = '1024x1024 1024x1280 1024x1536 1024x2048 1024x3072 1024x768 1086x1448 1122x1402 1152x2048 1152x2688 1280x1024 1280x3840 1360x2048 1402x1122 1448x1086 1536x1024 1536x512 1536x864 1648x3840 1672x941 1774x887 1881x836 1915x821 2016x864 2048x1024 2048x1152 2048x1360 2048x2048 2160x3840 2576x3216 2688x1152 2880x2880 3072x1024 3216x2576 3840x1280 3840x1648 3840x2160 512x1536 768x1024 821x1915 836x1881 864x1536 864x2016 887x1774 941x1672'.split(' ')
const officialImageRows = ['default', ...officialImageSizes.flatMap(size =>
  ['auto', 'low', 'medium', 'high'].flatMap(quality => [`${size}:${quality}`, `${size}-${quality}`])
)]
const image = (group: string, key: string, rows: readonly string[], label?: string): Identity => ({ category: 'image', group, key, rows, label })
const video = (group: string, key: string, rows: readonly string[], label?: string, call?: Call): Identity => ({ category: 'video', group, key, rows, label, call })
// Request model IDs are case-sensitive (isRetailV2Seedance); catalog row IDs are not API model IDs.
function special(group: string, key: string, label: string, model: string, sizes: Record<string, string>): Identity {
  return video(group, key, pairRows(Object.keys(sizes), '-ref'), label, { protocol: '3zapi_v2', model, resolutions: sizes })
}
const identities: Identity[] = [
  ...([
    ['chatgpt', ['gpt-5-5', 'gpt-5-4', 'gpt-5-4-mini']],
    ['gemini', ['gemini-3-1-pro', 'gemini-3-1-flash', 'gemini-3-1-flash-lite']],
    ['claude', ['claude-opus-4-8', 'claude-sonnet-4-6', 'claude-haiku-4-5']]
  ] as const).flatMap(([group, rows]) => rows.map(key => ({ category: 'chat' as const, group, key, rows: [key] }))),
  image('gpt-image-2', 'gpt-image-2', ['1k', '2k', '4k']),
  image('gpt-image-2-official', 'gpt-image-2-official', officialImageRows),
  image('doubao-seedance-image', 'doubao-seedance-4-0', ['doubao-seedance-4-0-default'], 'doubao-seedance-4-0'),
  image('doubao-seedance-image', 'doubao-seedance-4-5', ['doubao-seedance-4-5-default'], 'doubao-seedance-4-5'),
  video('muse-video', 'muse-video', ['muse-video-per-second'], 'Muse 视频生成'),
  video('kling-v3-omni', 'kling-v3-omni', ['default', 'pro', 'sound', 'video', 'pro-sound', 'pro-video', '4k', '4k-sound']),
  video('kling-v2-6', 'kling-v2-6', ['default', 'pro', 'pro-sound', 'pro-sound-voice']),
  video('wan2-7', 'wan2-7', ['default', '1080p']),
  video('veo3-1-fast', 'veo3-1-fast', ['default', 'extend', '4k', 'extend-4k']),
  video('doubao-seedance-video', 'seedance-2-0', pairRows(ark20), 'Doubao Seedance 2.0', ark('doubao-seedance-2-0-260128', resolutions(ark20, ['720p', '480p', '1080p', '4k']))),
  video('doubao-seedance-video', 'seedance-2-0-fast', pairRows(arkFast), 'Doubao Seedance 2.0 Fast', ark('doubao-seedance-2-0-fast-260128', resolutions(arkFast, ['720p', '480p']))),
  video('group-1783505248249', 'seedance-2-0-mini', [...arkMini, 'row-1783505313753', 'row-1783505307543'], 'Doubao Seedance 2.0 Mini', ark('doubao-seedance-2-0-mini-260615', resolutions(arkMini, ['720p', '480p']))),
  video('seedance-2-5', 'seedance-2-5', seedance25Specs.flatMap(s => [s.plain, s.reference]), 'Doubao Seedance 2.5', ark('doubao-seedance-2-5-260628', Object.fromEntries(seedance25Specs.map(s => [s.plain, s.resolution])))),
  special('seedance-2-5-special', 'seedance-2-5-flash-special', 'Doubao Seedance 2.5 Flash 特价版', 'sd_2.5_flash_special', { 'flash-720p': '720p' }),
  special('seedance-2-5-special', 'seedance-2-5-v1-special', 'Doubao Seedance 2.5 V1 特价版', 'sd_2.5_special_v1', { 'v1-720p': '720p', 'v1-1080p': '1080p' }),
  special('seedance-2-5-relay-special', 'seedance-2-5-relay-special', 'Doubao Seedance 2.5 官转特价版', 'sd_2.5_ORelay_special', { 'sd-2-5-orelay-special-720p': '720p', 'sd-2-5-orelay-special-1080p': '1080p' }),
  special('seedance-2-0-special', 'seedance-2-0-special', 'Doubao Seedance 2.0 特价版', 'sd_2.0_special', { 'sd-2-0-special-720p': '720p', 'sd-2-0-special-1080p': '1080p', 'sd-2-0-special-2k': '2k', 'sd-2-0-special-4k': '4k' }),
  special('seedance-2-0-special', 'seedance-2-0-fast-special', 'Doubao Seedance 2.0 Fast 特价版', 'sd_2.0_fast_special', { 'sd-2-0-fast-special-720p': '720p' }),
  special('seedance-2-0-special', 'seedance-2-0-mini-special', 'Doubao Seedance 2.0 Mini 特价版', 'sd_2.0_mini_special', { 'sd-2-0-mini-special-720p': '720p' })
]
const rowIdentity = (group: ModelMarketGroup, row: ModelMarketPriceRow) => JSON.stringify([group.category, group.id, row.id])
const mapped = new Map(identities.flatMap(identity => identity.rows.map(id => [
  JSON.stringify([identity.category, identity.group, id]), identity
] as const)))

export function normalizeModelApiCatalog(value: ModelMarketCatalog): ModelMarketCatalog {
  if (!value || !Array.isArray(value.groups)) throw new Error('模型目录响应格式无效')
  return {
    ...value,
    groups: value.groups.map(group => ({
      ...group,
      title: group.id === 'doubao-seedance-video' && group.title === 'Doubao Seedance 视频'
        ? 'Doubao-Seedance-2.0'
        : group.id === 'seedance-2-5-special' && group.title === 'Doubao Seedance 2.5 按秒特价版'
          ? 'Doubao Seedance 2.5 特价版' : group.title,
      rows: Array.isArray(group.rows) ? group.rows : [],
      supported_groups: Array.isArray(group.supported_groups) ? group.supported_groups : []
    }))
  }
}

export const visibleMarketRows = (group: ModelMarketGroup) => group.rows.filter(row => row.enabled)
export const visibleMarketGroups = (catalog: ModelMarketCatalog) => catalog.groups.filter(group => group.enabled && visibleMarketRows(group).length > 0)

export function marketRequestModel(group: ModelMarketGroup, row: ModelMarketPriceRow): string {
  return mapped.get(rowIdentity(group, row))?.call?.model ?? ''
}

export function modelDocKey(group: ModelMarketGroup, row: ModelMarketPriceRow): string {
  const id = rowIdentity(group, row)
  return mapped.get(id)?.key ?? `catalog:${id}`
}

export const modelDocRoute = (docKey = '') => ({ name: 'ModelApiReference', params: { docKey } })

export function buildModelApiDocs(catalog: ModelMarketCatalog): ModelApiDoc[] {
  const docs = new Map<string, ModelApiDoc>()
  for (const group of visibleMarketGroups(catalog)) {
    if (!modelApiCategories.some(({ id }) => id === group.category)) continue
    for (const row of visibleMarketRows(group)) {
      const identity = mapped.get(rowIdentity(group, row))
      const key = modelDocKey(group, row)
      const existing = docs.get(key)
      if (existing) {
        existing.rows.push(row)
        continue
      }
      const label = displayModelLabel(identity?.label ?? (group.category === 'chat' ? row.model : undefined)
        ?? (identity ? group.title : row.model || row.spec || group.title))
      const { family, navLabel } = directoryNames(label, group, row)
      const brandPrefix = /^doubao[\s_-]+(?=\S)/i
      docs.set(key, { key, family, label: label.replace(brandPrefix, ''), navLabel: navLabel.replace(brandPrefix, ''), category: group.category, rows: [row] })
    }
  }
  for (const identity of identities) {
    const doc = docs.get(identity.key)
    if (!doc || !identity.call) continue
    const { protocol, model, resolutions } = identity.call
    const visibleSizes = Object.entries(resolutions).filter(([id]) => doc.rows.some(row => row.id === id))
    const resolution = (identity.key === 'seedance-2-5' && visibleSizes.find(([, size]) => size === '720p')?.[1]) || visibleSizes[0]?.[1]
    if (resolution) doc.call = { protocol, model, resolution }
    else if (identity.key === 'seedance-2-5') {
      const ref = seedance25Specs.find(s => doc.rows.some(row => row.id === s.reference))
      if (ref) doc.call = { protocol, model, resolution: ref.resolution, requiresReferenceVideo: true }
    } else if (protocol === '3zapi_v2') {
      const ref = Object.entries(resolutions).find(([id]) => doc.rows.some(row => row.id === `${id}-ref`))
      if (ref) doc.call = { protocol, model, resolution: ref[1], requiresReferenceVideo: true }
    }
  }
  return [...docs.values()]
}
