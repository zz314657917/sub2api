import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'

import { describe, expect, it } from 'vitest'

const settingsView = readFileSync(resolve(process.cwd(), 'src/views/admin/SettingsView.vue'), 'utf8')

describe('admin support popup settings', () => {
  it('describes support popup items as configurable QR codes with captions', () => {
    expect(settingsView).toContain('客服弹窗')
    expect(settingsView).toContain('可添加多个二维码')
    expect(settingsView).toContain('添加二维码')
    expect(settingsView).toContain('客服二维码')
    expect(settingsView).toContain('二维码下方说明')
    expect(settingsView).toContain('二维码覆盖角标')
    expect(settingsView).toContain('form.support_popup_items')
  })
})

describe('admin settings tabs dark theme', () => {
  it('keeps the settings tabs on a dark surface in dark mode', () => {
    expect(settingsView).not.toContain(':global(.dark) .settings-tabs')
    expect(settingsView).not.toContain(':global(.dark) .settings-tab')
    const rule = (selector: string) => settingsView.split(`${selector} {`)[1]?.split('}')[0]
    expect(rule('.settings-tabs-shell')).toContain('dark:bg-slate-950/95')
    for (const selector of ['.settings-tabs-shell:is(.dark *)', '.dark .settings-tabs-shell']) {
      expect(rule(selector)).toContain('background: var(--console-surface)')
      expect(rule(selector)).toContain('border-color: var(--console-border)')
    }
    expect(rule('.settings-tabs-scroll:is(.dark *)')).toContain('background: var(--console-surface)')
    expect(rule('.settings-tab')).toContain('dark:text-slate-400')
    expect(rule('.settings-tab:is(.dark *)')).toContain('color: var(--console-muted)')
    expect(rule('.settings-tab:is(.dark *)::before')).toContain('background: var(--console-surface-hover)')
    expect(rule('.settings-tab-active:is(.dark *)')).toContain('background: var(--console-accent-soft)')
    expect(rule('.settings-tab:is(.dark *):hover,\n.settings-tab:is(.dark *):focus-visible')).toContain('color: var(--console-text)')
  })
})
