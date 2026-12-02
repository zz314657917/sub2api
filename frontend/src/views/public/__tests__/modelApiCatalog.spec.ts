import { describe, expect, it } from 'vitest'
import type { ModelMarketGroup, ModelMarketPriceRow } from '@/api/modelMarket'
import { buildModelApiDocs, modelDocKey } from '../modelApiCatalog'

const row = (id: string, spec = '同名规格', enabled = true): ModelMarketPriceRow => ({ id, spec, enabled, our_price: '¥1', sort_order: 1 })
const group = (id: string, rows: ModelMarketPriceRow[], category: ModelMarketGroup['category'] = 'video'): ModelMarketGroup => ({ id, rows, category, title: '同名分组', enabled: true, sort_order: 1 })
const build = (groups: ModelMarketGroup[]) => buildModelApiDocs({ version: 27, groups })

describe('stable model API catalog identities', () => {
  it('does not infer from titles, notes or prefixes and keeps unrelated identical labels separate', () => {
    const groupData = group('doubao-seedance-video', [
      row('doubao-seedance-2-0-720p'),
      { ...row('doubao-seedance-2-0-720p-custom'), note: 'doubao-seedance-2-0-260128' },
      row('custom'), row('ignored', 'disabled', false)
    ])
    const docs = build([groupData, group('other-group', [row('custom')]), group('empty', [])])
    expect(docs).toHaveLength(4)
    expect(docs.filter(doc => doc.call).map(doc => doc.key)).toEqual(['seedance-2-0'])
    expect(docs[1].key).toBe(modelDocKey(groupData, groupData.rows[1]))
    expect(new Set(docs.map(doc => doc.key)).size).toBe(4)
  })

  it('keeps known groups distinct and accepts both official image row key forms', () => {
    const docs = build([
      group('gpt-image-2', [row('1k'), row('2k')], 'image'),
      group('gpt-image-2-official', [row('default'), row('1536x512:low'), row('1024x1024-high'), row('custom')], 'image'),
      group('doubao-seedance-image', [row('doubao-seedance-4-0-default'), row('doubao-seedance-4-5-default')], 'image')
    ])
    expect(docs).toHaveLength(5)
    expect(docs.find(doc => doc.key === 'gpt-image-2-official')?.rows).toHaveLength(3)
    expect(docs.every(doc => !doc.call)).toBe(true)
  })

  it('keeps full model names under family headings and qualifies spec-only rows', () => {
    const docs = build([
      group('doubao-seedance-video', [row('doubao-seedance-2-0-fast-720p')]),
      { ...group('custom', [row('1k', '1K')], 'image'), title: 'Doubao Seedream 5 Pro', platform: 'bytedance' },
      group('gpt-image-2', [{ ...row('sunburst'), model: 'gpt-image-2.6-sunburst' }], 'image')
    ])
    expect(docs[0]).toMatchObject({ family: 'Seedance', navLabel: 'Seedance 2.0 Fast', label: 'Seedance 2.0 Fast', call: { model: 'doubao-seedance-2-0-fast-260128' } })
    expect(docs[1]).toMatchObject({ family: 'Seedream', navLabel: 'Seedream 5 Pro · 1K' })
    expect(docs[2]).toMatchObject({ family: 'GPT Image', navLabel: 'gpt-image-2.6-sunburst' })
  })

  it.each([
    ['seedance-2-5-special', 'v1-1080p', 'sd_2.5_special_v1', '1080p'],
    ['seedance-2-5-relay-special', 'sd-2-5-orelay-special-1080p', 'sd_2.5_ORelay_special', '1080p'],
    ['seedance-2-0-special', 'sd-2-0-special-4k', 'sd_2.0_special', '4k'],
    ['seedance-2-0-special', 'sd-2-0-fast-special-720p', 'sd_2.0_fast_special', '720p'],
    ['seedance-2-0-special', 'sd-2-0-mini-special-720p', 'sd_2.0_mini_special', '720p']
  ])('binds %s / %s to the exact request model', (groupId, rowId, model, resolution) => {
    const [doc] = build([group(groupId, [row(rowId)])])
    expect(doc.call).toEqual({ protocol: '3zapi_v2', model, resolution })
  })

  it('selects examples only from visible and exact specs', () => {
    const docs = build([
      group('doubao-seedance-video', [row('doubao-seedance-2-0-fast-720p', 'disabled', false), row('doubao-seedance-2-0-fast-480p')]),
      group('group-1783505248249', [row('row-1783505306521')]),
      group('seedance-2-5', [row('seedance-2-5-4k')]),
      group('seedance-2-5-special', [row('flash-720p-ref'), row('flash-720p', 'disabled', false)])
    ])
    expect(docs.map(doc => doc.call)).toEqual([
      { protocol: '3zapi', model: 'doubao-seedance-2-0-fast-260128', resolution: '480p' },
      { protocol: '3zapi', model: 'doubao-seedance-2-0-mini-260615', resolution: '720p' },
      { protocol: '3zapi', model: 'doubao-seedance-2-5-260628', resolution: '4k' },
      { protocol: '3zapi_v2', model: 'sd_2.5_flash_special', resolution: '720p', requiresReferenceVideo: true }
    ])
  })
})
