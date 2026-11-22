import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'

const settingsView = readFileSync(resolve(process.cwd(), 'src/views/admin/SettingsView.vue'), 'utf8')

describe('admin SettingsView recharge gifts', () => {
  it('edits gifts by tier rather than old welfare settings', () => {
    expect(settingsView).toContain('v-model.number="pkg.fixed_bonus_amount"')
    expect(settingsView).toContain('v-model.number="pkg.first_bonus_percent"')
    expect(settingsView).not.toContain('v-model.number="form.welfare_first_recharge_bonus_amount"')
    expect(settingsView).not.toContain('welfare_first_recharge_bonus_stack_monthly:')
  })
})
