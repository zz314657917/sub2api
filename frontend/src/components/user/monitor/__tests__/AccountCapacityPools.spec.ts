import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import en from '@/i18n/locales/en'
import zh from '@/i18n/locales/zh'
import AccountCapacityPools from '../AccountCapacityPools.vue'
import type { UserAccountCapacityPools } from '@/types'

const i18n = createI18n({ legacy: false, locale: 'zh', fallbackLocale: false, messages: { zh, en } })

const pools: UserAccountCapacityPools = {
  mine: {
    key: 'mine',
    title: 'My Account Capacity Pool',
    total_accounts: 1,
    active_accounts: 1,
    schedulable_accounts: 1,
    rate_limited_accounts: 0,
    error_accounts: 0,
    disabled_accounts: 0,
    abnormal_accounts: 0,
    configured_quota: 0,
    remaining_quota: 0,
    sections: [
      {
        platform: 'openai',
        type: 'apikey',
        total_accounts: 1,
        schedulable_accounts: 1,
        configured_quota: 0,
        remaining_quota: 0,
      },
    ],
    groups: [],
  },
  shared: {
    key: 'shared',
    title: 'Shared Platform Capacity Pool',
    total_accounts: 2,
    active_accounts: 2,
    schedulable_accounts: 1,
    own_contributed_accounts: 1,
    rate_limited_accounts: 1,
    error_accounts: 0,
    disabled_accounts: 0,
    abnormal_accounts: 1,
    configured_quota: 0,
    remaining_quota: 0,
    sections: [],
    groups: [
      {
        key: 'share-display:openai:openai pro',
        group_name: 'OpenAI Pro',
        platform: 'openai',
        sort_order: 0,
        total_accounts: 2,
        active_accounts: 2,
        schedulable_accounts: 1,
        own_contributed_accounts: 1,
        rate_limited_accounts: 1,
        error_accounts: 0,
        disabled_accounts: 0,
        abnormal_accounts: 1,
        configured_quota: 0,
        remaining_quota: 0,
        percent_only_quota: true,
        status: 'degraded',
        windows: {
          '5h': {
            used_percent: 40.3,
            snapshot_accounts: 2,
            schedulable_snapshot_accounts: 1,
            remaining_units: 0.6,
          },
          '7d': {
            used_percent: 20,
            snapshot_accounts: 2,
            schedulable_snapshot_accounts: 1,
            remaining_units: 0.8,
          },
        },
      },
    ],
  },
  external: null,
}

describe('AccountCapacityPools', () => {
  it.each(['zh', 'en'] as const)('resolves supported group platforms in %s', locale => {
    for (const platform of ['anthropic', 'openai', 'gemini', 'antigravity', 'grok', 'kimi', 'zhipu', 'deepseek', 'composite']) {
      expect(i18n.global.te(`admin.groups.platforms.${platform}`, locale)).toBe(true)
    }
    expect(i18n.global.t('admin.groups.platforms.grok', {}, { locale })).toBe('Grok')
    expect(i18n.global.t('admin.groups.platforms.composite', {}, { locale })).toBe('Composite')
  })

  it('can render only the shared capacity pool', () => {
    const wrapper = mount(AccountCapacityPools, {
      global: { plugins: [i18n] },
      props: {
        pools,
        poolKeys: ['shared'],
      },
    })

    expect(wrapper.text()).toContain('平台共享容量池')
    expect(wrapper.text()).toContain('OpenAI Pro')
    expect(wrapper.text()).not.toContain('我的账号容量池')
  })

  it('can render only my account capacity pool', () => {
    const wrapper = mount(AccountCapacityPools, {
      global: { plugins: [i18n] },
      props: {
        pools,
        poolKeys: ['mine'],
      },
    })

    expect(wrapper.text()).toContain('我的账号容量池')
    expect(wrapper.text()).toContain('OpenAI / API Key')
    expect(wrapper.text()).not.toContain('平台共享容量池')
    expect(wrapper.text()).not.toContain('OpenAI Pro')
  })
})
