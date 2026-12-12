import { describe, expect, it, vi } from 'vitest'
import { defineComponent } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'

const { updateAccountMock, checkMixedChannelRiskMock, showErrorMock, authStoreMock } = vi.hoisted(() => ({
  updateAccountMock: vi.fn(),
  checkMixedChannelRiskMock: vi.fn(),
  showErrorMock: vi.fn(),
  authStoreMock: {
    isSimpleMode: true
  }
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    showError: showErrorMock,
    showSuccess: vi.fn(),
    showInfo: vi.fn()
  })
}))

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => authStoreMock
}))

vi.mock('@/api/admin', () => ({
  adminAPI: {
    accounts: {
      update: updateAccountMock,
      checkMixedChannelRisk: checkMixedChannelRiskMock
    },
    settings: {
      getWebSearchEmulationConfig: vi.fn().mockResolvedValue({ enabled: false, providers: [] }),
      getSettings: vi.fn().mockResolvedValue({})
    },
    tlsFingerprintProfiles: {
      list: vi.fn().mockResolvedValue([])
    }
  }
}))

vi.mock('@/api/admin/accounts', () => ({
  getAntigravityDefaultModelMapping: vi.fn()
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key
    })
  }
})

import EditAccountModal from '../EditAccountModal.vue'
import ShareDisplayCard from '../ShareDisplayCard.vue'

const BaseDialogStub = defineComponent({
  name: 'BaseDialog',
  props: {
    show: {
      type: Boolean,
      default: false
    },
    width: {
      type: String,
      default: 'normal'
    }
  },
  template: '<div v-if="show"><slot /><slot name="footer" /></div>'
})

const ModelWhitelistSelectorStub = defineComponent({
  name: 'ModelWhitelistSelector',
  props: {
    modelValue: {
      type: Array,
      default: () => []
    }
  },
  emits: ['update:modelValue'],
  template: `
    <div>
      <button
        type="button"
        data-testid="rewrite-to-snapshot"
        @click="$emit('update:modelValue', ['gpt-5.2-2025-12-11'])"
      >
        rewrite
      </button>
      <span data-testid="model-whitelist-value">
        {{ Array.isArray(modelValue) ? modelValue.join(',') : '' }}
      </span>
    </div>
  `
})

const SelectStub = defineComponent({
  name: 'SelectStub',
  props: {
    modelValue: {
      type: [String, Number, Boolean, null],
      default: ''
    },
    options: {
      type: Array,
      default: () => []
    },
    disabled: {
      type: Boolean,
      default: false
    }
  },
  emits: ['update:modelValue'],
  template: `
    <select
      v-bind="$attrs"
      :value="modelValue"
      :disabled="disabled"
      @change="$emit('update:modelValue', $event.target.value)"
    >
      <option v-for="option in options" :key="option.value" :value="option.value">
        {{ option.label }}
      </option>
    </select>
  `
})

const GroupSelectorStub = defineComponent({
  name: 'GroupSelector',
  template: '<div data-testid="group-selector" />'
})

function buildAccount() {
  return {
    id: 1,
    name: 'OpenAI Key',
    notes: '',
    platform: 'openai',
    type: 'apikey',
    credentials: {
      base_url: 'https://api.openai.com',
      model_mapping: {
        'gpt-5.2': 'gpt-5.2'
      }
    },
    credentials_status: {
      has_api_key: true
    },
    extra: {},
    proxy_id: null,
    concurrency: 1,
    priority: 1,
    rate_multiplier: 1,
    status: 'active',
    group_ids: [],
    expires_at: null,
    auto_pause_on_expired: false
  } as any
}

function buildOpenAIAccount(type: 'apikey' | 'oauth' | 'setup-token') {
  const account = buildAccount()
  account.type = type
  if (type !== 'apikey') {
    account.name = type === 'oauth' ? 'OpenAI OAuth' : 'OpenAI Setup Token'
    account.credentials = {
      access_token: 'access-token',
      refresh_token: 'refresh-token'
    }
    delete account.credentials_status
  }
  return account
}

function buildVertexAccount() {
  return {
    id: 2,
    name: 'Vertex SA',
    notes: '',
    platform: 'gemini',
    type: 'service_account',
    credentials: {
      service_account_json: '{"type":"service_account","client_email":"sa@example.iam.gserviceaccount.com","private_key":"-----BEGIN PRIVATE KEY-----\\nMIIE\\n-----END PRIVATE KEY-----\\n"}',
      project_id: 'demo-project',
      client_email: 'sa@example.iam.gserviceaccount.com',
      location: 'us-central1',
      tier_id: 'vertex'
    },
    extra: {},
    proxy_id: null,
    concurrency: 1,
    priority: 1,
    rate_multiplier: 1,
    status: 'active',
    group_ids: [],
    expires_at: null,
    auto_pause_on_expired: false
  } as any
}

function mountModal(account = buildAccount()) {
  return mount(EditAccountModal, {
    props: {
      show: true,
      account,
      proxies: [],
      groups: []
    },
    global: {
      stubs: {
        BaseDialog: BaseDialogStub,
        Select: SelectStub,
        Icon: true,
        ProxySelector: true,
        GroupSelector: GroupSelectorStub,
        ModelWhitelistSelector: ModelWhitelistSelectorStub,
        Input: {
          props: ['modelValue', 'label', 'placeholder', 'dataTestid', 'type', 'hint'],
          emits: ['update:modelValue'],
          template: '<input v-bind="$attrs" :data-testid="dataTestid" :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)" />'
        }
      }
    }
  })
}

describe('EditAccountModal OpenAI billing and automatic reset credits', () => {
  const tierToggle = '[data-testid="openai-ignore-default-service-tier-downgrade-toggle"]'
  const resetToggle = '[data-testid="auto-reset-credit-enabled"]'
  const condition5h = '[data-testid="auto-reset-credit-5h-condition"]'
  const condition7d = '[data-testid="auto-reset-credit-7d-condition"]'
  const threshold5h = '[data-testid="auto-reset-credit-5h-threshold"]'
  const threshold7d = '[data-testid="auto-reset-credit-7d-threshold"]'

  function open(account: ReturnType<typeof buildAccount>) {
    showErrorMock.mockClear()
    updateAccountMock.mockReset().mockResolvedValue(account)
    checkMixedChannelRiskMock.mockReset().mockResolvedValue({ has_risk: false })
    return mountModal(account)
  }

  async function submit(wrapper: ReturnType<typeof mountModal>) {
    await wrapper.get('#edit-account-form').trigger('submit.prevent')
    await flushPromises()
    return updateAccountMock.mock.calls.at(-1)?.[1].extra
  }

  it('loads only a custom relay opt-in, then clears it on every URL change', async () => {
    const account = buildAccount()
    account.credentials.base_url = 'https://relay.example/v1'
    account.extra = { openai_ignore_default_service_tier_downgrade: true }
    const wrapper = open(account)
    const toggle = wrapper.get(tierToggle)
    expect(toggle.attributes('aria-checked')).toBe('true')
    expect(await submit(wrapper)).toHaveProperty('openai_ignore_default_service_tier_downgrade', true)
    const url = wrapper.get('input[placeholder="https://api.openai.com"]')
    await url.setValue('https://api.openai.com/v1')
    expect(toggle.attributes('disabled')).toBeDefined()
    expect(toggle.attributes('aria-checked')).toBe('false')
    await url.setValue('https://other-relay.example/v1')
    expect(toggle.attributes('aria-checked')).toBe('false')
    expect(await submit(wrapper)).not.toHaveProperty('openai_ignore_default_service_tier_downgrade')
    await toggle.trigger('click')
    expect(await submit(wrapper)).toHaveProperty('openai_ignore_default_service_tier_downgrade', true)
    await toggle.trigger('click')
    expect(await submit(wrapper)).not.toHaveProperty('openai_ignore_default_service_tier_downgrade')
    wrapper.unmount()
  })

  it('drops stale official URL opt-ins rather than carrying them to a relay', async () => {
    const account = buildAccount()
    account.extra = { openai_ignore_default_service_tier_downgrade: true }
    const wrapper = open(account)
    expect(wrapper.get(tierToggle).attributes('aria-checked')).toBe('false')
    expect(await submit(wrapper)).not.toHaveProperty('openai_ignore_default_service_tier_downgrade')
    await wrapper.get('input[placeholder="https://api.openai.com"]').setValue('https://relay.example')
    expect(wrapper.get(tierToggle).attributes('aria-checked')).toBe('false')
    wrapper.unmount()
  })

  it('defaults off with both windows selected, validates only enabled conditions and writes ratios', async () => {
    const account = buildOpenAIAccount('oauth')
    account.extra = { codex_auto_reset_credit_state: { status: 'checking' }, openai_ignore_default_service_tier_downgrade: true }
    const wrapper = open(account)
    expect(wrapper.find(tierToggle).exists()).toBe(false)
    expect(wrapper.get(resetToggle).attributes('aria-checked')).toBe('false')
    for (const selector of [condition5h, condition7d]) {
      expect(wrapper.get<HTMLInputElement>(selector).element.checked).toBe(true)
      expect(wrapper.get(selector).attributes('disabled')).toBeDefined()
    }
    expect(wrapper.get<HTMLInputElement>(threshold5h).element.value).toBe('100')
    await wrapper.get(resetToggle).trigger('click')
    await wrapper.get(threshold5h).setValue('0.1')
    await wrapper.get(threshold7d).setValue('100.1')
    await submit(wrapper)
    expect(showErrorMock).toHaveBeenCalledWith('admin.accounts.autoResetCredit.thresholdInvalid')
    await wrapper.get(condition7d).setValue(false)
    expect(wrapper.get(threshold7d).attributes('disabled')).toBeDefined()
    await wrapper.get(condition5h).setValue(false)
    await submit(wrapper)
    expect(showErrorMock).toHaveBeenCalledWith('admin.accounts.autoResetCredit.conditionRequired')
    expect(updateAccountMock).not.toHaveBeenCalled()
    await wrapper.get(condition5h).setValue(true)
    const extra = await submit(wrapper)
    expect(extra).toMatchObject({
      auto_reset_credit_enabled: true, auto_reset_credit_5h_disabled: false,
      auto_reset_credit_7d_disabled: true, auto_reset_credit_5h_threshold: 0.001
    })
    expect(extra).not.toHaveProperty('auto_reset_credit_7d_threshold')
    expect(extra).not.toHaveProperty('codex_auto_reset_credit_state')
    expect(extra).not.toHaveProperty('openai_ignore_default_service_tier_downgrade')
    wrapper.unmount()
  })

  it('preserves a saved threshold for an invalid inactive draft and reloads per account', async () => {
    const account = buildOpenAIAccount('oauth')
    account.extra = { auto_reset_credit_enabled: true, auto_reset_credit_5h_threshold: 0.85, auto_reset_credit_7d_disabled: true }
    const wrapper = open(account)
    expect(wrapper.get<HTMLInputElement>(threshold5h).element.value).toBe('85')
    expect(wrapper.get<HTMLInputElement>(condition7d).element.checked).toBe(false)
    await wrapper.get(threshold5h).setValue('')
    await wrapper.get(condition5h).setValue(false)
    await wrapper.get(condition7d).setValue(true)
    await wrapper.get(threshold7d).setValue('95')
    expect(await submit(wrapper)).toMatchObject({
      auto_reset_credit_enabled: true, auto_reset_credit_5h_disabled: true,
      auto_reset_credit_7d_disabled: false, auto_reset_credit_5h_threshold: 0.85, auto_reset_credit_7d_threshold: 0.95
    })
    await wrapper.get(condition7d).setValue(false)
    await wrapper.get(resetToggle).trigger('click')
    expect(await submit(wrapper)).toMatchObject({
      auto_reset_credit_enabled: false, auto_reset_credit_5h_disabled: true, auto_reset_credit_7d_disabled: true
    })
    await wrapper.setProps({ account: { ...buildOpenAIAccount('oauth'), id: 2 } })
    expect(wrapper.get<HTMLInputElement>(condition5h).element.checked).toBe(true)
    expect(wrapper.get<HTMLInputElement>(condition7d).element.checked).toBe(true)
    expect(wrapper.get<HTMLInputElement>(threshold7d).element.value).toBe('100')
    wrapper.unmount()
  })

  it.each([buildAccount(), { ...buildOpenAIAccount('oauth'), parent_account_id: 7 }, buildVertexAccount()])(
    'hides and strips stale reset settings for $name', async (account) => {
      account.extra = {
        auto_reset_credit_enabled: true, auto_reset_credit_5h_disabled: true, auto_reset_credit_7d_disabled: true,
        auto_reset_credit_5h_threshold: 0.8, auto_reset_credit_7d_threshold: 0.9, codex_auto_reset_credit_state: { status: 'available' }
      }
      const wrapper = open(account)
      expect(wrapper.find('[data-testid="auto-reset-credit-settings"]').exists()).toBe(false)
      const extra = await submit(wrapper)
      expect(updateAccountMock).toHaveBeenCalledTimes(1)
      for (const key of Object.keys(account.extra)) expect(extra).not.toHaveProperty(key)
      wrapper.unmount()
    }
  )
})

describe('EditAccountModal Grok API key', () => {
  it.each([
    { baseUrl: 'https://api.x.ai', legacyKey: 'xai-fixture-existing', editedBaseUrl: undefined, newKey: '  ', expectedBaseUrl: 'https://api.x.ai', expectedKey: undefined },
    { baseUrl: undefined, legacyKey: undefined, editedBaseUrl: '  ', newKey: '  xai-fixture-replacement  ', expectedBaseUrl: 'https://api.x.ai/v1', expectedKey: 'xai-fixture-replacement' },
  ])('edits a Grok API key account with base URL $baseUrl', async ({ baseUrl, legacyKey, editedBaseUrl, newKey, expectedBaseUrl, expectedKey }) => {
    const account = buildAccount()
    account.platform = 'grok'
    account.credentials = { base_url: baseUrl, ...(legacyKey ? { api_key: legacyKey } : {}) }
    if (legacyKey) delete account.credentials_status
    updateAccountMock.mockReset().mockResolvedValue(account)
    checkMixedChannelRiskMock.mockReset().mockResolvedValue({ has_risk: false })

    const wrapper = mountModal(account)
    const urlInput = wrapper.get<HTMLInputElement>('input[placeholder="https://api.x.ai/v1"]')
    const keyInput = wrapper.get<HTMLInputElement>('input[placeholder="xai-..."]')
    expect(urlInput.element.value).toBe(baseUrl || 'https://api.x.ai/v1')
    expect(keyInput.element.value).toBe('')
    if (editedBaseUrl !== undefined) await urlInput.setValue(editedBaseUrl)
    await keyInput.setValue(newKey)
    await wrapper.get('form#edit-account-form').trigger('submit.prevent')
    await flushPromises()

    expect(updateAccountMock).toHaveBeenCalledTimes(1)
    const [id, payload] = updateAccountMock.mock.calls[0]!
    expect(id).toBe(account.id)
    expect(payload.credentials.base_url).toBe(expectedBaseUrl)
    if (expectedKey) {
      expect(payload.credentials.api_key).toBe(expectedKey)
    } else {
      expect(payload.credentials).not.toHaveProperty('api_key')
    }
    wrapper.unmount()
  })
})

describe('EditAccountModal', () => {
  it('keeps the concurrent rate-sync control as a direct full-width grid sibling of the rate cell', async () => {
    const wrapper = mountModal()
    await flushPromises()
    const rate = wrapper.get('[data-testid="account-rate-multiplier"]').element
    const sync = wrapper.get('[data-testid="upstream-billing-rate-sync"]').element
    const rateCell = rate.parentElement!
    const syncRow = sync.parentElement!
    const grid = rateCell.parentElement!
    expect(syncRow).not.toBe(rateCell)
    expect(rateCell.contains(sync)).toBe(false)
    expect(syncRow.parentElement).toBe(grid)
    expect(Array.from(grid.children)).toContain(rateCell)
    expect(Array.from(grid.children)).toContain(syncRow)
    expect(grid.classList.contains('grid')).toBe(true)
    expect(syncRow.classList.contains('col-span-full')).toBe(true)
    expect(grid.children[4]).toBe(syncRow)
  })

  it('loads, updates and clears image tiers while preserving unrelated extra', async () => {
    updateAccountMock.mockReset().mockResolvedValue({ id: 1 })
    checkMixedChannelRiskMock.mockResolvedValue({ has_risk: false })
    const account = { ...buildAccount(), extra: { openai_image_size_tiers: ['2k'], unrelated_private: 'keep' } }
    const wrapper = mountModal(account)
    await flushPromises()
    expect((wrapper.get('[data-testid="openai-image-size-tiers"] input[value="2K"]').element as HTMLInputElement).checked).toBe(true)
    await wrapper.get('[data-testid="openai-image-size-tiers"] input[value="4K"]').setValue(true)
    await wrapper.get('form#edit-account-form').trigger('submit.prevent')
    await flushPromises()
    expect(updateAccountMock).toHaveBeenLastCalledWith(1, expect.objectContaining({ extra: expect.objectContaining({ openai_image_size_tiers: ['2K', '4K'], unrelated_private: 'keep' }) }))
    await wrapper.get('[data-testid="openai-image-size-tiers"] button').trigger('click')
    await wrapper.get('form#edit-account-form').trigger('submit.prevent')
    await flushPromises()
    expect(updateAccountMock).toHaveBeenLastCalledWith(1, expect.objectContaining({ extra: expect.objectContaining({ openai_image_size_tiers: [], unrelated_private: 'keep' }) }))
    expect(account.extra.openai_image_size_tiers).toEqual(['2k'])
  })

	it('places account settings on the left and group controls on the right on wide screens', async () => {
		authStoreMock.isSimpleMode = false
		try {
			const wrapper = mountModal()
			await flushPromises()

			const form = wrapper.get('form#edit-account-form')
			const layout = wrapper.get('[data-testid="edit-account-layout"]')
			const mainColumn = wrapper.get('[data-testid="edit-account-main-column"]')
			const sideColumn = wrapper.get('[data-testid="edit-account-side-column"]')
			const statusSection = wrapper.get('[data-testid="edit-account-status-section"]')
			const groupSelector = wrapper.get('[data-testid="group-selector"]')
			const availabilitySection = wrapper.get('[data-testid="account-time-availability-section"]')

			expect(layout.element.parentElement).toBe(form.element)
			expect(layout.classes()).toContain('grid')
			expect(layout.classes()).toContain('grid-cols-1')
			expect(layout.classes()).toContain('lg:grid-cols-[minmax(0,1fr)_minmax(28rem,36rem)]')
			expect(layout.element.children[0]).toBe(mainColumn.element)
			expect(layout.element.children[1]).toBe(sideColumn.element)
			expect(mainColumn.find('[data-tour="edit-account-form-name"]').exists()).toBe(true)
			expect(statusSection.element.parentElement).toBe(mainColumn.element)
			expect(groupSelector.element.parentElement).toBe(sideColumn.element)
			expect(availabilitySection.element.parentElement).toBe(sideColumn.element)
			expect(wrapper.findComponent(BaseDialogStub).props('width')).toBe('extra-wide')
		} finally {
			authStoreMock.isSimpleMode = true
		}
	})

	it('keeps the availability section separated from status settings in simple mode', async () => {
		const wrapper = mountModal()
		await flushPromises()

		const layout = wrapper.get('[data-testid="edit-account-layout"]')
		const mainColumn = wrapper.get('[data-testid="edit-account-main-column"]')
		const sideColumn = wrapper.get('[data-testid="edit-account-side-column"]')
		const statusSection = wrapper.get('[data-testid="edit-account-status-section"]')
		const availabilitySection = wrapper.get('[data-testid="account-time-availability-section"]')
		expect(layout.classes()).not.toContain('lg:grid-cols-[minmax(0,1fr)_minmax(28rem,36rem)]')
		expect(statusSection.element.parentElement).toBe(mainColumn.element)
		expect(sideColumn.find('[data-testid="group-selector"]').exists()).toBe(false)
		expect(availabilitySection.element.parentElement).toBe(sideColumn.element)
	})

	it('normalizes and preserves a valid disabled availability window in the update payload', async () => {
		const account = buildAccount()
		account.extra = {
			account_availability_enabled: false,
			account_availability_start: '9:00',
			account_availability_end: '18:00'
		}
		updateAccountMock.mockReset()
		checkMixedChannelRiskMock.mockReset()
		checkMixedChannelRiskMock.mockResolvedValue({ has_risk: false })
		updateAccountMock.mockResolvedValue(account)

		const wrapper = mountModal(account)
		await flushPromises()
		await wrapper.get('form#edit-account-form').trigger('submit.prevent')
		await flushPromises()

		expect(updateAccountMock).toHaveBeenCalledTimes(1)
		expect(updateAccountMock.mock.calls[0]?.[1]?.extra).toEqual(expect.objectContaining({
			account_availability_enabled: false,
			account_availability_start: '09:00',
			account_availability_end: '18:00'
		}))
	})

	it('blocks an enabled invalid availability window before updating', async () => {
		const account = buildAccount()
		account.extra = {
			account_availability_enabled: true,
			account_availability_start: '22:00',
			account_availability_end: '18:00'
		}
		updateAccountMock.mockReset()
		checkMixedChannelRiskMock.mockReset()
		showErrorMock.mockReset()

		const wrapper = mountModal(account)
		await flushPromises()
		await wrapper.get('form#edit-account-form').trigger('submit.prevent')

		expect(updateAccountMock).not.toHaveBeenCalled()
		expect(showErrorMock).toHaveBeenCalledWith('admin.accounts.timeAvailability.windowInvalid')
	})

  it('reopening the same account rehydrates the OpenAI whitelist from props', async () => {
    const account = buildAccount()
    updateAccountMock.mockReset()
    checkMixedChannelRiskMock.mockReset()
    checkMixedChannelRiskMock.mockResolvedValue({ has_risk: false })
    updateAccountMock.mockResolvedValue(account)

    const wrapper = mountModal(account)

    expect(wrapper.get('[data-testid="model-whitelist-value"]').text()).toBe('gpt-5.2')

    await wrapper.get('[data-testid="rewrite-to-snapshot"]').trigger('click')
    expect(wrapper.get('[data-testid="model-whitelist-value"]').text()).toBe('gpt-5.2-2025-12-11')

    await wrapper.setProps({ show: false })
    await wrapper.setProps({ show: true })

    expect(wrapper.get('[data-testid="model-whitelist-value"]').text()).toBe('gpt-5.2')

    await wrapper.get('form#edit-account-form').trigger('submit.prevent')

    expect(updateAccountMock).toHaveBeenCalledTimes(1)
    expect(updateAccountMock.mock.calls[0]?.[1]?.credentials?.model_mapping).toEqual({
      'gpt-5.2': 'gpt-5.2'
    })
  })

  it('preserves model mappings when editing the whitelist', async () => {
    const account = buildAccount()
    account.credentials.model_mapping = {
      'gpt-5.2': 'gpt-5.2',
      'gpt-latest': 'gpt-5.2'
    }
    updateAccountMock.mockReset()
    checkMixedChannelRiskMock.mockReset()
    checkMixedChannelRiskMock.mockResolvedValue({ has_risk: false })
    updateAccountMock.mockResolvedValue(account)

    const wrapper = mountModal(account)

    expect(wrapper.get('[data-testid="model-whitelist-value"]').text()).toBe('gpt-5.2')

    await wrapper.get('[data-testid="rewrite-to-snapshot"]').trigger('click')
    await wrapper.get('form#edit-account-form').trigger('submit.prevent')

    expect(updateAccountMock).toHaveBeenCalledTimes(1)
    expect(updateAccountMock.mock.calls[0]?.[1]?.credentials?.model_mapping).toEqual({
      'gpt-5.2-2025-12-11': 'gpt-5.2-2025-12-11',
      'gpt-latest': 'gpt-5.2'
    })
  })

  it('submits OpenAI compact mode and compact-only model mapping', async () => {
    const account = buildAccount()
    account.extra = {
      openai_compact_mode: 'force_on'
    }
    account.credentials = {
      ...account.credentials,
      compact_model_mapping: {
        'gpt-5.4': 'gpt-5.4-openai-compact'
      }
    }
    updateAccountMock.mockReset()
    checkMixedChannelRiskMock.mockReset()
    checkMixedChannelRiskMock.mockResolvedValue({ has_risk: false })
    updateAccountMock.mockResolvedValue(account)

    const wrapper = mountModal(account)

    await wrapper.get('form#edit-account-form').trigger('submit.prevent')

    expect(updateAccountMock).toHaveBeenCalledTimes(1)
    expect(updateAccountMock.mock.calls[0]?.[1]?.extra?.openai_compact_mode).toBe('force_on')
    expect(updateAccountMock.mock.calls[0]?.[1]?.credentials?.compact_model_mapping).toEqual({
      'gpt-5.4': 'gpt-5.4-openai-compact'
    })
  })

  it('defaults, loads, and persists the OpenAI long-context billing setting', async () => {
    const account = buildAccount()
    account.extra = { openai_long_context_billing_enabled: true }
    updateAccountMock.mockReset()
    checkMixedChannelRiskMock.mockReset()
    checkMixedChannelRiskMock.mockResolvedValue({ has_risk: false })
    updateAccountMock.mockResolvedValue(account)

    const wrapper = mountModal(account)
    const toggle = wrapper.get('[data-testid="openai-long-context-billing-toggle"]')
    expect(toggle.attributes('aria-checked')).toBe('true')

    await toggle.trigger('click')
    await wrapper.get('form#edit-account-form').trigger('submit.prevent')
    await flushPromises()

    expect(updateAccountMock.mock.calls[0]?.[1]?.extra?.openai_long_context_billing_enabled).toBe(false)
  })

  it('does not expose or write long-context billing for a Spark shadow account', async () => {
    const account = buildOpenAIAccount('oauth')
    account.parent_account_id = 7
    account.extra = { openai_long_context_billing_enabled: true }
    updateAccountMock.mockReset()
    checkMixedChannelRiskMock.mockReset()
    checkMixedChannelRiskMock.mockResolvedValue({ has_risk: false })
    updateAccountMock.mockResolvedValue(account)

    const wrapper = mountModal(account)
    expect(wrapper.find('[data-testid="openai-long-context-billing-toggle"]').exists()).toBe(false)

    await wrapper.get('form#edit-account-form').trigger('submit.prevent')
    await flushPromises()

    expect(updateAccountMock.mock.calls[0]?.[1]?.extra).not.toHaveProperty(
      'openai_long_context_billing_enabled'
    )
  })

  it('loads valid fingerprint modes, rejects invalid values, and deletes off mode', async () => {
    const account = buildOpenAIAccount('oauth')
    account.extra = { codex_fingerprint_mode: 'unexpected' }
    updateAccountMock.mockReset()
    checkMixedChannelRiskMock.mockReset()
    checkMixedChannelRiskMock.mockResolvedValue({ has_risk: false })
    updateAccountMock.mockResolvedValue(account)

    const wrapper = mountModal(account)
    const select = wrapper.get('[data-testid="edit-codex-fingerprint-mode-select"]')
    expect((select.element as HTMLSelectElement).value).toBe('off')

    await select.setValue('session')
    await wrapper.get('form#edit-account-form').trigger('submit.prevent')
    await flushPromises()
    expect(updateAccountMock.mock.calls[0]?.[1]?.extra?.codex_fingerprint_mode).toBe('session')

    updateAccountMock.mockReset()
    await select.setValue('off')
    await wrapper.get('form#edit-account-form').trigger('submit.prevent')
    await flushPromises()
    expect(updateAccountMock.mock.calls[0]?.[1]?.extra).not.toHaveProperty('codex_fingerprint_mode')
  })

  it('only exposes fingerprint convergence for OpenAI OAuth accounts', () => {
    expect(mountModal(buildAccount()).find('[data-testid="edit-codex-fingerprint-mode-select"]').exists()).toBe(false)
  })

  it('submits OpenAI APIKey Responses support override mode', async () => {
    const account = buildAccount()
    account.extra = {
      openai_responses_mode: 'force_chat_completions',
      openai_responses_supported: false
    }
    updateAccountMock.mockReset()
    checkMixedChannelRiskMock.mockReset()
    checkMixedChannelRiskMock.mockResolvedValue({ has_risk: false })
    updateAccountMock.mockResolvedValue(account)

    const wrapper = mountModal(account)

    await wrapper.get('[data-testid="openai-responses-mode-select"]').setValue('force_responses')
    await wrapper.get('form#edit-account-form').trigger('submit.prevent')

    expect(updateAccountMock).toHaveBeenCalledTimes(1)
    expect(updateAccountMock.mock.calls[0]?.[1]?.extra?.openai_responses_mode).toBe('force_responses')
    expect(updateAccountMock.mock.calls[0]?.[1]?.extra?.openai_responses_supported).toBe(false)
  })

  it('submits the account upstream billing auto-probe setting', async () => {
    const account = buildAccount()
    updateAccountMock.mockReset()
    checkMixedChannelRiskMock.mockReset()
    checkMixedChannelRiskMock.mockResolvedValue({ has_risk: false })
    updateAccountMock.mockResolvedValue(account)

    const wrapper = mountModal(account)
    const toggle = wrapper.get('[data-testid="upstream-billing-auto-probe"]')
    expect(toggle.attributes('aria-checked')).toBe('false')

    await toggle.trigger('click')
    await wrapper.get('form#edit-account-form').trigger('submit.prevent')

    expect(updateAccountMock).toHaveBeenCalledTimes(1)
    expect(updateAccountMock.mock.calls[0]?.[1]?.upstream_billing_probe_enabled).toBe(true)
    expect(updateAccountMock.mock.calls[0]?.[1]?.extra).not.toHaveProperty(
      'upstream_billing_probe_enabled'
    )
  })

  it('exposes the upstream billing auto-probe toggle for non-OpenAI API-key accounts', async () => {
    // 探测已放宽到全部 API-key 平台：grok 账号同样能开启并保存。
    const account = buildAccount()
    account.platform = 'grok'
    account.name = 'grok-relay'
    account.credentials = { api_key: 'sk-grok', base_url: 'https://relay.example/v1' }
    updateAccountMock.mockReset()
    checkMixedChannelRiskMock.mockReset()
    checkMixedChannelRiskMock.mockResolvedValue({ has_risk: false })
    updateAccountMock.mockResolvedValue(account)

    const wrapper = mountModal(account)
    const toggle = wrapper.get('[data-testid="upstream-billing-auto-probe"]')
    expect(toggle.attributes('aria-checked')).toBe('false')

    await toggle.trigger('click')
    await wrapper.get('form#edit-account-form').trigger('submit.prevent')

    expect(updateAccountMock).toHaveBeenCalledTimes(1)
    expect(updateAccountMock.mock.calls[0]?.[1]?.upstream_billing_probe_enabled).toBe(true)
  })

  it('enabling rate sync also enables probing and stops submitting a manual rate', async () => {
    const account = buildAccount()
    updateAccountMock.mockReset()
    checkMixedChannelRiskMock.mockReset()
    checkMixedChannelRiskMock.mockResolvedValue({ has_risk: false })
    updateAccountMock.mockResolvedValue(account)

    const wrapper = mountModal(account)
    const syncToggle = wrapper.get('[data-testid="upstream-billing-rate-sync"]')
    const probeToggle = wrapper.get('[data-testid="upstream-billing-auto-probe"]')
    const rateInput = wrapper.get<HTMLInputElement>('[data-testid="account-rate-multiplier"]')
    expect(syncToggle.attributes('aria-checked')).toBe('false')
    expect(probeToggle.attributes('aria-checked')).toBe('false')
    expect(rateInput.element.disabled).toBe(false)
    expect(wrapper.text()).toContain('admin.accounts.billingRateMultiplierHint')
    expect(wrapper.text()).not.toContain('admin.accounts.upstreamBilling.syncRateManagedHint')

    await syncToggle.trigger('click')
    expect(syncToggle.attributes('aria-checked')).toBe('true')
    expect(probeToggle.attributes('aria-checked')).toBe('true')
    expect(rateInput.element.disabled).toBe(true)
    expect(wrapper.text()).toContain('admin.accounts.upstreamBilling.syncRateManagedHint')
    expect(wrapper.text()).not.toContain('admin.accounts.billingRateMultiplierHint')
    await wrapper.get('form#edit-account-form').trigger('submit.prevent')

    const payload = updateAccountMock.mock.calls[0]?.[1]
    expect(payload?.upstream_billing_probe_enabled).toBe(true)
    expect(payload?.upstream_billing_rate_sync_enabled).toBe(true)
    expect(payload).not.toHaveProperty('rate_multiplier')
  })

  it('disabling probing also disables rate sync and restores manual rate editing', async () => {
    const account = buildAccount()
    account.extra = {
      upstream_billing_probe_enabled: true,
      upstream_billing_rate_sync_enabled: true
    }
    updateAccountMock.mockReset()
    checkMixedChannelRiskMock.mockReset()
    checkMixedChannelRiskMock.mockResolvedValue({ has_risk: false })
    updateAccountMock.mockResolvedValue(account)

    const wrapper = mountModal(account)
    const syncToggle = wrapper.get('[data-testid="upstream-billing-rate-sync"]')
    const probeToggle = wrapper.get('[data-testid="upstream-billing-auto-probe"]')
    const rateInput = wrapper.get<HTMLInputElement>('[data-testid="account-rate-multiplier"]')
    expect(syncToggle.attributes('aria-checked')).toBe('true')
    expect(rateInput.element.disabled).toBe(true)

    await probeToggle.trigger('click')
    expect(probeToggle.attributes('aria-checked')).toBe('false')
    expect(syncToggle.attributes('aria-checked')).toBe('false')
    expect(rateInput.element.disabled).toBe(false)
    await wrapper.get('form#edit-account-form').trigger('submit.prevent')

    const payload = updateAccountMock.mock.calls[0]?.[1]
    expect(payload?.upstream_billing_probe_enabled).toBe(false)
    expect(payload?.upstream_billing_rate_sync_enabled).toBe(false)
    expect(payload?.rate_multiplier).toBe(1)
  })

  it('disabling only rate sync keeps automatic probing enabled', async () => {
    const account = buildAccount()
    account.rate_multiplier = 0.0655
    account.extra = {
      upstream_billing_probe_enabled: true,
      upstream_billing_rate_sync_enabled: true
    }
    updateAccountMock.mockReset()
    checkMixedChannelRiskMock.mockReset()
    checkMixedChannelRiskMock.mockResolvedValue({ has_risk: false })
    updateAccountMock.mockResolvedValue(account)

    const wrapper = mountModal(account)
    await wrapper.get('[data-testid="upstream-billing-rate-sync"]').trigger('click')
    expect(wrapper.get('[data-testid="upstream-billing-auto-probe"]').attributes('aria-checked')).toBe(
      'true'
    )
    const rateInput = wrapper.get<HTMLInputElement>('[data-testid="account-rate-multiplier"]')
    expect(rateInput.attributes('step')).toBe('0.0001')
    expect(rateInput.element.validity.valid).toBe(true)
    const form = wrapper.get<HTMLFormElement>('form#edit-account-form')
    const submitButton = wrapper.get<HTMLButtonElement>('button[type="submit"][form="edit-account-form"]')
    form.element.requestSubmit(submitButton.element)
    await flushPromises()

    const payload = updateAccountMock.mock.calls[0]?.[1]
    expect(payload?.upstream_billing_probe_enabled).toBe(true)
    expect(payload?.upstream_billing_rate_sync_enabled).toBe(false)
    expect(payload?.rate_multiplier).toBe(0.0655)
  })

  it('clears OpenAI APIKey Responses override when set back to auto', async () => {
    const account = buildAccount()
    account.extra = {
      openai_responses_mode: 'force_chat_completions',
      openai_responses_supported: true
    }
    updateAccountMock.mockReset()
    checkMixedChannelRiskMock.mockReset()
    checkMixedChannelRiskMock.mockResolvedValue({ has_risk: false })
    updateAccountMock.mockResolvedValue(account)

    const wrapper = mountModal(account)

    await wrapper.get('[data-testid="openai-responses-mode-select"]').setValue('auto')
    await wrapper.get('form#edit-account-form').trigger('submit.prevent')

    expect(updateAccountMock).toHaveBeenCalledTimes(1)
    expect(updateAccountMock.mock.calls[0]?.[1]?.extra).not.toHaveProperty('openai_responses_mode')
    expect(updateAccountMock.mock.calls[0]?.[1]?.extra?.openai_responses_supported).toBe(true)
  })

  it('submits OpenAI APIKey endpoint capability overrides', async () => {
    const account = buildAccount()
    account.extra = {
      openai_responses_supported: true
    }
    updateAccountMock.mockReset()
    checkMixedChannelRiskMock.mockReset()
    checkMixedChannelRiskMock.mockResolvedValue({ has_risk: false })
    updateAccountMock.mockResolvedValue(account)

    const wrapper = mountModal(account)

    await wrapper.get('[data-testid="openai-endpoint-capability-chat_completions"]').setValue(false)
    await wrapper.get('form#edit-account-form').trigger('submit.prevent')

    expect(updateAccountMock).toHaveBeenCalledTimes(1)
    expect(updateAccountMock.mock.calls[0]?.[1]?.credentials?.openai_capabilities).toEqual(['embeddings'])
    expect(updateAccountMock.mock.calls[0]?.[1]?.extra).not.toHaveProperty('openai_responses_mode')
    expect(updateAccountMock.mock.calls[0]?.[1]?.extra?.openai_responses_supported).toBe(true)
    expect(wrapper.get('[data-testid="openai-responses-mode-select"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-testid="openai-responses-mode-not-applicable"]').exists()).toBe(true)
  })

  it.each([
    { stored: ['embeddings', 'live'], expected: ['embeddings', 'seedance', 'live'] },
    { stored: { embeddings: true, live: false }, expected: { embeddings: true, seedance: true, live: false } },
  ])('adds Seedance without discarding stored capabilities (%j)', async ({ stored, expected }) => {
    const account = buildAccount()
    account.credentials.openai_capabilities = stored
    updateAccountMock.mockReset().mockResolvedValue(account)
    checkMixedChannelRiskMock.mockReset().mockResolvedValue({ has_risk: false })
    const wrapper = mountModal(account)
    await wrapper.get('[data-testid="openai-endpoint-capability-seedance"]').setValue(true)
    await wrapper.get('form#edit-account-form').trigger('submit.prevent')
    expect(updateAccountMock.mock.calls[0]?.[1]?.credentials?.openai_capabilities).toEqual(expected)
  })

  it.each([['2.5', 2.5], ['', null]])('saves and clears the optional APIMart video multiplier: %s', async (input, expected) => {
    const account = buildAccount()
    account.credentials.base_url = 'https://api.apimart.ai/v1'
    account.credentials.apimart_video_cost_multiplier = 1.75
    updateAccountMock.mockReset().mockResolvedValue(account)
    checkMixedChannelRiskMock.mockReset().mockResolvedValue({ has_risk: false })
    const wrapper = mountModal(account)
    const field = wrapper.get<HTMLInputElement>('[data-testid="apimart-video-multiplier"]')
    expect(field.element.value).toBe('1.75')
    await field.setValue(input)
    await wrapper.get('form#edit-account-form').trigger('submit.prevent')
    expect(updateAccountMock.mock.calls[0]?.[1]?.credentials?.apimart_video_cost_multiplier).toEqual(expected)
    wrapper.unmount()
  })

  it('disables V2 without changing Ark or other stored extras', async () => {
    const account = buildAccount()
    account.extra = { ...account.extra, globalaiopc_v2_enabled: true, keep_me: true }
    account.credentials.openai_capabilities = ['embeddings', 'seedance']
    updateAccountMock.mockReset().mockResolvedValue(account)
    checkMixedChannelRiskMock.mockReset().mockResolvedValue({ has_risk: false })
    const wrapper = mountModal(account)
    const enabled = wrapper.get<HTMLInputElement>('[data-testid="globalaiopc-v2-enabled"]')
    expect(enabled.element.checked).toBe(true)
    await enabled.setValue(false)
    await wrapper.get('form#edit-account-form').trigger('submit.prevent')
    expect(updateAccountMock.mock.calls[0]?.[1]?.extra).toMatchObject({ globalaiopc_v2_enabled: false, keep_me: true })
    expect(updateAccountMock.mock.calls[0]?.[1]?.credentials?.openai_capabilities).toEqual(['embeddings', 'seedance'])
  })

  it('does not offer V2 for a user-owned API Key', () => {
    expect(mountModal({ ...buildAccount(), owner_user_id: 42 }).find('[data-testid="globalaiopc-v2-enabled"]').exists()).toBe(false)
  })

  it('retains an existing two-endpoint Seedance selection when editing another field', async () => {
    const account = buildAccount()
    account.credentials.openai_capabilities = ['chat_completions', 'seedance']
    updateAccountMock.mockReset().mockResolvedValue(account)
    checkMixedChannelRiskMock.mockReset().mockResolvedValue({ has_risk: false })
    const wrapper = mountModal(account)
    expect(wrapper.get<HTMLInputElement>('[data-testid="openai-endpoint-capability-seedance"]').element.checked).toBe(true)
    await wrapper.get('form#edit-account-form').trigger('submit.prevent')
    expect(updateAccountMock.mock.calls[0]?.[1]?.credentials?.openai_capabilities).toEqual(['chat_completions', 'seedance'])
  })

  it('omits OpenAI endpoint capability override when both defaults are selected', async () => {
    const account = buildAccount()
    account.credentials = {
      ...account.credentials,
      openai_capabilities: ['embeddings']
    }
    updateAccountMock.mockReset()
    checkMixedChannelRiskMock.mockReset()
    checkMixedChannelRiskMock.mockResolvedValue({ has_risk: false })
    updateAccountMock.mockResolvedValue(account)

    const wrapper = mountModal(account)

    await wrapper.get('[data-testid="openai-endpoint-capability-chat_completions"]').setValue(true)
    await wrapper.get('form#edit-account-form').trigger('submit.prevent')

    expect(updateAccountMock).toHaveBeenCalledTimes(1)
    expect(updateAccountMock.mock.calls[0]?.[1]?.credentials).not.toHaveProperty('openai_capabilities')
  })

  it('submits account-level Codex image generation bridge override', async () => {
    const account = buildAccount()
    account.extra = {
      codex_image_generation_bridge: false,
      codex_image_generation_bridge_enabled: true
    }
    updateAccountMock.mockReset()
    checkMixedChannelRiskMock.mockReset()
    checkMixedChannelRiskMock.mockResolvedValue({ has_risk: false })
    updateAccountMock.mockResolvedValue(account)

    const wrapper = mountModal(account)

    await wrapper.get('button[data-testid="codex-image-bridge-enabled"]').trigger('click')
    await wrapper.get('form#edit-account-form').trigger('submit.prevent')

    expect(updateAccountMock).toHaveBeenCalledTimes(1)
    expect(updateAccountMock.mock.calls[0]?.[1]?.extra?.codex_image_generation_bridge).toBe(true)
    expect(updateAccountMock.mock.calls[0]?.[1]?.extra).not.toHaveProperty('codex_image_generation_bridge_enabled')
  })

  for (const accountType of ['apikey', 'oauth', 'setup-token'] as const) {
    it(`loads and clears Codex image tool strip policy for OpenAI ${accountType}`, async () => {
      const account = buildOpenAIAccount(accountType)
      account.extra = {
        codex_image_generation_explicit_tool_policy: 'strip',
        unknown_policy_neighbor: `${accountType}-keep`
      }
      updateAccountMock.mockReset()
      checkMixedChannelRiskMock.mockReset()
      checkMixedChannelRiskMock.mockResolvedValue({ has_risk: false })
      updateAccountMock.mockResolvedValue(account)

      const wrapper = mountModal(account)

      expect(wrapper.get('[data-testid="codex-image-tool-policy-strip"]').attributes('aria-pressed')).toBe('true')
      await wrapper.get('[data-testid="codex-image-tool-policy-allow"]').trigger('click')
      await wrapper.get('form#edit-account-form').trigger('submit.prevent')

      expect(updateAccountMock).toHaveBeenCalledTimes(1)
      expect(updateAccountMock.mock.calls[0]?.[1]?.extra?.unknown_policy_neighbor).toBe(`${accountType}-keep`)
      expect(updateAccountMock.mock.calls[0]?.[1]?.extra).not.toHaveProperty('codex_image_generation_explicit_tool_policy')
    })

    it(`defaults to allow and saves Codex image tool strip policy for OpenAI ${accountType}`, async () => {
      const account = buildOpenAIAccount(accountType)
      account.extra = {
        codex_image_generation_explicit_tool_policy: 'unexpected',
        unknown_policy_neighbor: `${accountType}-keep`,
        openai: {
          codex_image_generation_explicit_tool_policy: 'strip',
          nested_policy_neighbor: `${accountType}-nested-keep`
        }
      }
      updateAccountMock.mockReset()
      checkMixedChannelRiskMock.mockReset()
      checkMixedChannelRiskMock.mockResolvedValue({ has_risk: false })
      updateAccountMock.mockResolvedValue(account)

      const wrapper = mountModal(account)

      expect(wrapper.get('[data-testid="codex-image-tool-policy-allow"]').attributes('aria-pressed')).toBe('true')
      await wrapper.get('[data-testid="codex-image-tool-policy-strip"]').trigger('click')
      await wrapper.get('form#edit-account-form').trigger('submit.prevent')

      expect(updateAccountMock).toHaveBeenCalledTimes(1)
      expect(updateAccountMock.mock.calls[0]?.[1]?.extra).toEqual(expect.objectContaining({
        codex_image_generation_explicit_tool_policy: 'strip',
        unknown_policy_neighbor: `${accountType}-keep`,
        openai: {
          nested_policy_neighbor: `${accountType}-nested-keep`
        }
      }))
    })
  }

  it('loads a nested-only Codex image tool strip policy', () => {
    const account = buildOpenAIAccount('oauth')
    account.extra = {
      openai: {
        codex_image_generation_explicit_tool_policy: 'strip'
      }
    }

    const wrapper = mountModal(account)

    expect(wrapper.get('[data-testid="codex-image-tool-policy-strip"]').attributes('aria-pressed')).toBe('true')
  })

  it('clears top-level and nested Codex image tool policies while preserving neighboring extra keys', async () => {
    const account = buildOpenAIAccount('setup-token')
    account.extra = {
      codex_image_generation_explicit_tool_policy: 'strip',
      top_level_neighbor: 'top-keep',
      openai: {
        codex_image_generation_explicit_tool_policy: 'strip',
        nested_neighbor: 'nested-keep'
      }
    }
    updateAccountMock.mockReset()
    checkMixedChannelRiskMock.mockReset()
    checkMixedChannelRiskMock.mockResolvedValue({ has_risk: false })
    updateAccountMock.mockResolvedValue(account)

    const wrapper = mountModal(account)

    await wrapper.get('[data-testid="codex-image-tool-policy-allow"]').trigger('click')
    await wrapper.get('form#edit-account-form').trigger('submit.prevent')

    const submittedExtra = updateAccountMock.mock.calls[0]?.[1]?.extra
    expect(submittedExtra).not.toHaveProperty('codex_image_generation_explicit_tool_policy')
    expect(submittedExtra).toEqual(expect.objectContaining({
      top_level_neighbor: 'top-keep',
      openai: {
        nested_neighbor: 'nested-keep'
      }
    }))
  })

  it('prefers an unknown top-level Codex image tool policy over nested strip', () => {
    const account = buildOpenAIAccount('apikey')
    account.extra = {
      codex_image_generation_explicit_tool_policy: 'unexpected',
      openai: {
        codex_image_generation_explicit_tool_policy: 'strip'
      }
    }

    const wrapper = mountModal(account)

    expect(wrapper.get('[data-testid="codex-image-tool-policy-allow"]').attributes('aria-pressed')).toBe('true')
    expect(wrapper.get('[data-testid="codex-image-tool-policy-strip"]').attributes('aria-pressed')).toBe('false')
  })

  it('normalizes a top-level REMOVE Codex image tool policy alias and saves canonical strip', async () => {
    const account = buildOpenAIAccount('oauth')
    account.extra = {
      codex_image_generation_explicit_tool_policy: ' REMOVE ',
      unknown_policy_neighbor: 'keep'
    }
    updateAccountMock.mockReset()
    checkMixedChannelRiskMock.mockReset()
    checkMixedChannelRiskMock.mockResolvedValue({ has_risk: false })
    updateAccountMock.mockResolvedValue(account)

    const wrapper = mountModal(account)

    expect(wrapper.get('[data-testid="codex-image-tool-policy-strip"]').attributes('aria-pressed')).toBe('true')
    await wrapper.get('form#edit-account-form').trigger('submit.prevent')

    expect(updateAccountMock.mock.calls[0]?.[1]?.extra).toEqual(expect.objectContaining({
      codex_image_generation_explicit_tool_policy: 'strip',
      unknown_policy_neighbor: 'keep'
    }))
  })

  it('normalizes a nested Drop Codex image tool policy alias and saves canonical strip', async () => {
    const account = buildOpenAIAccount('setup-token')
    account.extra = {
      openai: {
        codex_image_generation_explicit_tool_policy: 'Drop',
        nested_neighbor: 'keep'
      }
    }
    updateAccountMock.mockReset()
    checkMixedChannelRiskMock.mockReset()
    checkMixedChannelRiskMock.mockResolvedValue({ has_risk: false })
    updateAccountMock.mockResolvedValue(account)

    const wrapper = mountModal(account)

    expect(wrapper.get('[data-testid="codex-image-tool-policy-strip"]').attributes('aria-pressed')).toBe('true')
    await wrapper.get('form#edit-account-form').trigger('submit.prevent')

    expect(updateAccountMock.mock.calls[0]?.[1]?.extra).toEqual(expect.objectContaining({
      codex_image_generation_explicit_tool_policy: 'strip',
      openai: {
        nested_neighbor: 'keep'
      }
    }))
  })

  it('keeps setup-token Codex image policy controls isolated from other OpenAI settings', () => {
    const wrapper = mountModal(buildOpenAIAccount('setup-token'))

    expect(wrapper.get('[data-testid="codex-image-tool-policy-allow"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="codex-image-bridge-inherit"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="openai-responses-mode-select"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="openai-image-input-object-url-toggle"]').exists()).toBe(false)
  })

  it('submits OpenAI APIKey image input object URL marker', async () => {
    const account = buildAccount()
    updateAccountMock.mockReset()
    checkMixedChannelRiskMock.mockReset()
    checkMixedChannelRiskMock.mockResolvedValue({ has_risk: false })
    updateAccountMock.mockResolvedValue(account)

    const wrapper = mountModal(account)

    await wrapper.get('[data-testid="openai-image-input-object-url-toggle"]').trigger('click')
    await wrapper.get('[data-testid="openai-image-upload-limit-bytes"]').setValue('1048576')
    await wrapper.get('form#edit-account-form').trigger('submit.prevent')

    expect(updateAccountMock).toHaveBeenCalledTimes(1)
    expect(updateAccountMock.mock.calls[0]?.[1]?.extra).toEqual(expect.objectContaining({
      image_input_transport: 'object_url',
      image_upload_limit_bytes: 1048576,
      image_url_fields_supported: true
    }))
  })

  it('clears OpenAI APIKey image input object URL marker when disabled', async () => {
    const account = buildAccount()
    account.extra = {
      image_input_transport: 'object_url',
      image_upload_limit_bytes: 1048576,
      image_url_fields_supported: true
    }
    updateAccountMock.mockReset()
    checkMixedChannelRiskMock.mockReset()
    checkMixedChannelRiskMock.mockResolvedValue({ has_risk: false })
    updateAccountMock.mockResolvedValue(account)

    const wrapper = mountModal(account)

    await wrapper.get('[data-testid="openai-image-input-object-url-toggle"]').trigger('click')
    await wrapper.get('form#edit-account-form').trigger('submit.prevent')

    expect(updateAccountMock).toHaveBeenCalledTimes(1)
    expect(updateAccountMock.mock.calls[0]?.[1]?.extra).not.toHaveProperty('image_input_transport')
    expect(updateAccountMock.mock.calls[0]?.[1]?.extra).not.toHaveProperty('image_upload_limit_bytes')
    expect(updateAccountMock.mock.calls[0]?.[1]?.extra).not.toHaveProperty('image_url_fields_supported')
  })

  it('moves a shared OpenAI OAuth account to the selected capacity pool', async () => {
    const account = {
      ...buildAccount(),
      id: 9,
      name: 'openai oauth Account',
      type: 'oauth',
      owner_user_id: 10,
      share_mode: 'public',
      share_status: 'active',
      credentials: {
        access_token: 'token',
        refresh_token: 'refresh'
      },
      extra: {}
    } as any
    updateAccountMock.mockReset()
    checkMixedChannelRiskMock.mockReset()

    updateAccountMock.mockResolvedValue(account)

    const wrapper = mountModal(account)

    expect(wrapper.getComponent(ShareDisplayCard).exists()).toBe(true)

    await wrapper.get('[data-testid="share-display-target-pool"]').setValue('plus')
    await wrapper.get('[data-testid="share-display-5h-limit"]').setValue('500')
    await wrapper.get('[data-testid="share-display-5h-used"]').setValue('95.17')
    await wrapper.get('[data-testid="share-display-7d-limit"]').setValue('2160')
    await wrapper.get('[data-testid="share-display-7d-used"]').setValue('95.17')
    await wrapper.get('form#edit-account-form').trigger('submit.prevent')

    expect(updateAccountMock).toHaveBeenCalledTimes(1)
    expect(updateAccountMock).toHaveBeenCalledWith(9, expect.objectContaining({
      extra: expect.objectContaining({
        share_display_tier: 'plus',
        share_display_percent_only: true,
        share_display_account_count: 1,
        share_display_5h_limit: 500,
        share_display_5h_used: 95.17,
        share_display_7d_limit: 2160,
        share_display_7d_used: 95.17
      })
    }))
  })

  it('rehydrates OpenAI OAuth capacity pool settings from flattened response fields', async () => {
    const account = {
      ...buildAccount(),
      id: 10,
      name: 'openai oauth Account',
      type: 'oauth',
      credentials: {
        access_token: 'token',
        refresh_token: 'refresh'
      },
      share_display_tier: 'plus',
      share_display_percent_only: true,
      share_display_account_count: 2,
      share_display_5h_limit: 500,
      share_display_5h_used: 95.17,
      share_display_7d_limit: 2160,
      share_display_7d_used: 95.17,
      extra: {}
    } as any
    updateAccountMock.mockReset()
    checkMixedChannelRiskMock.mockReset()
    updateAccountMock.mockResolvedValue(account)

    const wrapper = mountModal(account)

    expect((wrapper.get('[data-testid="share-display-target-pool"]').element as HTMLSelectElement).value).toBe('plus')
    expect((wrapper.get('[data-testid="share-display-account-count"]').element as HTMLInputElement).value).toBe('2')
    expect((wrapper.get('[data-testid="share-display-5h-limit"]').element as HTMLInputElement).value).toBe('500')
    expect((wrapper.get('[data-testid="share-display-5h-used"]').element as HTMLInputElement).value).toBe('95.17')
    expect((wrapper.get('[data-testid="share-display-7d-limit"]').element as HTMLInputElement).value).toBe('2160')
    expect((wrapper.get('[data-testid="share-display-7d-used"]').element as HTMLInputElement).value).toBe('95.17')

    await wrapper.get('form#edit-account-form').trigger('submit.prevent')

    expect(updateAccountMock).toHaveBeenCalledWith(10, expect.objectContaining({
      extra: expect.objectContaining({
        share_display_tier: 'plus',
        share_display_account_count: 2,
        share_display_5h_limit: 500,
        share_display_5h_used: 95.17,
        share_display_7d_limit: 2160,
        share_display_7d_used: 95.17
      })
    }))
  })

  it('allows saving apikey account when backend redacted api_key but credentials_status reports it exists', async () => {
    // 新前端 + 新后端：响应已脱敏，credentials 里没有 api_key，credentials_status.has_api_key=true
    const account = buildAccount()
    account.credentials = {
      base_url: 'https://api.openai.com',
      model_mapping: { 'gpt-5.2': 'gpt-5.2' }
    }
    account.credentials_status = { has_api_key: true }
    updateAccountMock.mockReset()
    checkMixedChannelRiskMock.mockReset()
    checkMixedChannelRiskMock.mockResolvedValue({ has_risk: false })
    updateAccountMock.mockResolvedValue(account)

    const wrapper = mountModal(account)

    await wrapper.get('form#edit-account-form').trigger('submit.prevent')

    expect(updateAccountMock).toHaveBeenCalledTimes(1)
    // 用户未输入新 key 时，payload 不应带 api_key，由后端合并保留旧值
    expect(updateAccountMock.mock.calls[0]?.[1]?.credentials).not.toHaveProperty('api_key')
  })

  it('allows saving apikey account against legacy backend without credentials_status', async () => {
    // 新前端 + 旧后端：credentials_status 缺失，但 credentials.api_key 仍是明文，应允许保存
    const account = buildAccount()
    account.credentials = {
      ...account.credentials,
      api_key: 'sk-test'
    }
    delete account.credentials_status
    // 显式确保没有 credentials_status
    expect(account.credentials_status).toBeUndefined()
    updateAccountMock.mockReset()
    checkMixedChannelRiskMock.mockReset()
    checkMixedChannelRiskMock.mockResolvedValue({ has_risk: false })
    updateAccountMock.mockResolvedValue(account)

    const wrapper = mountModal(account)

    await wrapper.get('form#edit-account-form').trigger('submit.prevent')

    expect(updateAccountMock).toHaveBeenCalledTimes(1)
    // 旧后端响应未脱敏，原 api_key 会随 currentCredentials 一起传回去（旧行为，等价于无操作）
    expect(updateAccountMock.mock.calls[0]?.[1]?.credentials?.api_key).toBe('sk-test')
  })

  it('blocks apikey save when neither credentials_status nor legacy api_key indicates existence', async () => {
    const account = buildAccount()
    account.credentials = {
      base_url: 'https://api.openai.com'
    }
    delete account.credentials_status
    // 既没有 credentials_status 也没有旧的 api_key
    updateAccountMock.mockReset()
    checkMixedChannelRiskMock.mockReset()
    checkMixedChannelRiskMock.mockResolvedValue({ has_risk: false })

    const wrapper = mountModal(account)

    await wrapper.get('form#edit-account-form').trigger('submit.prevent')

    expect(updateAccountMock).not.toHaveBeenCalled()
  })

  it('allows saving Vertex SA account when backend redacted service_account_json but credentials_status reports it exists', async () => {
    // 新前端 + 新后端：响应已脱敏，credentials 里没有 service_account_json，credentials_status.has_service_account_json=true
    const account = buildVertexAccount()
    account.credentials = {
      project_id: 'demo-project',
      client_email: 'sa@example.iam.gserviceaccount.com',
      location: 'us-central1',
      tier_id: 'vertex'
    }
    account.credentials_status = { has_service_account_json: true }
    updateAccountMock.mockReset()
    checkMixedChannelRiskMock.mockReset()
    checkMixedChannelRiskMock.mockResolvedValue({ has_risk: false })
    updateAccountMock.mockResolvedValue(account)

    const wrapper = mountModal(account)

    await wrapper.get('form#edit-account-form').trigger('submit.prevent')

    expect(updateAccountMock).toHaveBeenCalledTimes(1)
    expect(updateAccountMock.mock.calls[0]?.[1]?.credentials?.project_id).toBe('demo-project')
  })

  it('allows saving Vertex SA account against legacy backend without credentials_status', async () => {
    // 新前端 + 旧后端：credentials_status 缺失，但 credentials.service_account_json 仍是明文，应允许保存
    const account = buildVertexAccount()
    expect(account.credentials_status).toBeUndefined()
    expect(account.credentials.service_account_json).toBeTruthy()
    updateAccountMock.mockReset()
    checkMixedChannelRiskMock.mockReset()
    checkMixedChannelRiskMock.mockResolvedValue({ has_risk: false })
    updateAccountMock.mockResolvedValue(account)

    const wrapper = mountModal(account)

    await wrapper.get('form#edit-account-form').trigger('submit.prevent')

    expect(updateAccountMock).toHaveBeenCalledTimes(1)
  })

  it('blocks Vertex SA save when neither credentials_status nor legacy json indicates existence', async () => {
    const account = buildVertexAccount()
    account.credentials = {
      project_id: 'demo-project',
      client_email: 'sa@example.iam.gserviceaccount.com',
      location: 'us-central1',
      tier_id: 'vertex'
    }
    // 既没有 credentials_status 也没有旧的 service_account_json
    updateAccountMock.mockReset()
    checkMixedChannelRiskMock.mockReset()
    checkMixedChannelRiskMock.mockResolvedValue({ has_risk: false })

    const wrapper = mountModal(account)

    await wrapper.get('form#edit-account-form').trigger('submit.prevent')

    expect(updateAccountMock).not.toHaveBeenCalled()
  })

  it('round-trips MiniMax adaptive URLs and clears them when selecting a fixed protocol', async () => {
    const account = buildAccount()
    account.platform = 'minimax'
    const urls = { chat_completions: 'https://custom.example/chat', anthropic: 'https://custom.example/messages', responses: 'https://custom.example/responses' }
    account.credentials = { account_mode: 'coding', api_protocol: 'adaptive', base_url: urls.chat_completions, api_base_urls: urls }
    account.credentials_status = { has_api_key: true }
    checkMixedChannelRiskMock.mockResolvedValue({ has_risk: false })
    updateAccountMock.mockResolvedValue(account)
    const wrapper = mountModal(account)
    await flushPromises()
    for (const [protocol, url] of Object.entries(urls)) {
      expect((wrapper.get(`[data-testid="adaptive-url-${protocol}"]`).element as HTMLInputElement).value).toBe(url)
    }
    const newChat = 'https://custom.example/new-chat'
    await wrapper.get('[data-testid="adaptive-url-chat_completions"]').setValue(newChat)
    await wrapper.get('form#edit-account-form').trigger('submit.prevent')
    await flushPromises()
    expect(updateAccountMock.mock.lastCall?.[1]?.credentials).toMatchObject({ account_mode: 'coding', api_protocol: 'adaptive', base_url: newChat, api_base_urls: { ...urls, chat_completions: newChat } })
    await wrapper.findAll('[data-testid="cn-edit-api-protocol"]').find(b => b.text().includes('responses'))!.trigger('click')
    await wrapper.get('form#edit-account-form').trigger('submit.prevent')
    await flushPromises()
    expect(updateAccountMock.mock.lastCall?.[1]?.credentials).toMatchObject({ api_protocol: 'responses' })
    expect(updateAccountMock.mock.lastCall?.[1]?.credentials).not.toHaveProperty('api_base_urls')
  })

  it('rehydrates and persists CN mode/protocol while preserving a custom Base URL', async () => {
    const account = buildAccount()
    account.name = 'Kimi account'
    account.platform = 'kimi'
    account.credentials = {
      base_url: 'https://api.kimi.com/coding',
      api_key: 'kimi-key',
      account_mode: 'coding',
      api_protocol: 'anthropic'
    }
    account.credentials_status = { has_api_key: true }
    updateAccountMock.mockReset()
    checkMixedChannelRiskMock.mockReset()
    checkMixedChannelRiskMock.mockResolvedValue({ has_risk: false })
    updateAccountMock.mockResolvedValue(account)

    const wrapper = mountModal(account)
    await flushPromises()
    const baseUrl = wrapper.findAll('input').find(input =>
      (input.element as HTMLInputElement).value === 'https://api.kimi.com/coding'
    )
    expect(baseUrl).toBeDefined()
    await baseUrl!.setValue('https://gateway.example.test/kimi')
    await wrapper.findAll('[data-testid="cn-edit-account-mode"]')[0].trigger('click')
    await wrapper.findAll('[data-testid="cn-edit-api-protocol"]')[0].trigger('click')
    await wrapper.get('form#edit-account-form').trigger('submit.prevent')
    await flushPromises()

    expect(updateAccountMock).toHaveBeenCalledTimes(1)
    expect(updateAccountMock.mock.calls[0]?.[1]?.credentials).toEqual(expect.objectContaining({
      base_url: 'https://gateway.example.test/kimi',
      account_mode: 'payg',
      api_protocol: 'chat_completions'
    }))
  })
})
