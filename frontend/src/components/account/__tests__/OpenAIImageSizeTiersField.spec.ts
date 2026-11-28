import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import OpenAIImageSizeTiersField from '../OpenAIImageSizeTiersField.vue'
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

describe('OpenAIImageSizeTiersField', () => {
  it('edits independent explicit tiers and can clear to unrestricted', async () => {
    const wrapper = mount(OpenAIImageSizeTiersField, { props: { modelValue: ['2K'] } })
    expect((wrapper.get('input[value="2K"]').element as HTMLInputElement).checked).toBe(true)
    await wrapper.get('input[value="4K"]').setValue(true)
    expect(wrapper.emitted('update:modelValue')?.[0]).toEqual([['2K', '4K']])
    await wrapper.get('button').trigger('click')
    expect(wrapper.emitted('update:modelValue')?.[1]).toEqual([[]])
  })
  it('disables every control when a bulk update is not enabled', () => {
    const wrapper = mount(OpenAIImageSizeTiersField, { props: { modelValue: [], disabled: true } })
    for (const input of wrapper.findAll('input')) expect(input.attributes('disabled')).toBeDefined()
    expect(wrapper.get('button').attributes('disabled')).toBeDefined()
  })
})
