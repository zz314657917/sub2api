import { enableAutoUnmount, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { createI18n } from 'vue-i18n'
import type { UserMonitorView } from '@/api/channelMonitor'
import en from '@/i18n/locales/en/channelStatus'
import zh from '@/i18n/locales/zh/channelStatus'
import enCommon from '@/i18n/locales/en/monitorCommon'
import zhCommon from '@/i18n/locales/zh/monitorCommon'
import MonitorCard from '../MonitorCard.vue'

enableAutoUnmount(afterEach)

function render(traffic: UserMonitorView['traffic_metrics'], locale = 'en') {
  const item: UserMonitorView = {
    id: 1, provider: 'openai', name: 'A long name', group_name: '', primary_model: 'model',
    primary_status: 'operational', primary_latency_ms: 7410, primary_ping_latency_ms: 9000,
    availability_7d: 99, extra_models: [], timeline: [], traffic_metrics: traffic,
  }
  const i18n = createI18n({ legacy: false, locale,
    // Vitest aliases vue-i18n to the runtime-only build; these fixtures use only named placeholders.
    messageCompiler: message => ctx => String(message).replace(/\{(\w+)\}/g, (_, key) => String(ctx.named(key))),
    messages: {
    en: { channelStatus: en, monitorCommon: enCommon }, zh: { channelStatus: zh, monitorCommon: zhCommon },
  } })
  return mount(MonitorCard, {
    props: { item, window: '7d', countdownSeconds: 0 },
    global: { plugins: [i18n] },
  })
}

describe('channel traffic metrics', () => {
  it('shows selected traffic and history, but no probe status badge or availability', async () => {
    const card = render({
      '7d': { avg_first_token_ms: 450, cache_read_pct: 0 },
      '15d': { avg_first_token_ms: null, cache_read_pct: 47.5 },
      '30d': { avg_first_token_ms: 0, cache_read_pct: null },
    })
    const values = () => card.findAll('.tabular-nums [aria-hidden="true"]').map(el => el.text())
    expect(values()).toEqual(['0.45s', '0%'])
    expect(card.get('[title*="real system requests"]').attributes('title')).toContain('past 7 days')
    expect(card.text()).not.toContain('Operational')
    expect(card.text()).not.toContain('99.00%')
    expect(card.findAll('[data-testid="monitor-timeline-bar"]')).toHaveLength(20)
    await card.setProps({ window: '15d' })
    expect(values()).toEqual(['—', '47.5%'])
    expect(card.text()).toContain('past 15 days: No samples')
    await card.setProps({ window: '30d' })
    expect(values()).toEqual(['0.00s', '—'])
    expect(card.text()).toContain('past 30 days: No samples')
  })

  it.each([undefined, null, { '30d': { avg_first_token_ms: 5000, cache_read_pct: 50 } }])(
    'shows no samples for absent traffic or a missing window, never probe latency', traffic => {
      const card = render(traffic, 'zh')
      expect(card.findAll('.tabular-nums [aria-hidden="true"]').map(el => el.text())).toEqual(['—', '—'])
      expect(card.text()).toContain('最近 7 天，系统经此渠道的真实请求平均首字耗时：无样本')
      expect(card.text()).toContain('真实请求缓存读取占比：无样本')
    },
  )
})
