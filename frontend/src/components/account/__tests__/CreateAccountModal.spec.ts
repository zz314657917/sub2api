import { defineComponent } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const { createAccount, importCodexSession, authStoreMock } = vi.hoisted(() => ({
  createAccount: vi.fn(),
  importCodexSession: vi.fn(),
  authStoreMock: {
    isSimpleMode: true
  }
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ cachedPublicSettings: {}, showError: vi.fn(), showSuccess: vi.fn(), showWarning: vi.fn() }),
}))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => authStoreMock }))
vi.mock('@/api/admin', () => ({
  adminAPI: {
    accounts: {
      create: createAccount,
      checkMixedChannelRisk: vi.fn().mockResolvedValue({ has_risk: false }),
      importCodexSession,
    },
    settings: { getWebSearchEmulationConfig: vi.fn().mockResolvedValue({ enabled: false, providers: [] }), getSettings: vi.fn().mockResolvedValue({}) },
    tlsFingerprintProfiles: { list: vi.fn().mockResolvedValue([]) },
  },
}))
vi.mock('@/api/admin/accounts', () => ({ getAntigravityDefaultModelMapping: vi.fn().mockResolvedValue([]) }))
vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return { ...actual, useI18n: () => ({ t: (key: string) => key }) }
})

import CreateAccountModal from '../CreateAccountModal.vue'

const BaseDialogStub = defineComponent({
  props: { show: Boolean, width: { type: String, default: 'normal' } },
  template: '<div v-if="show"><slot /><slot name="footer" /></div>'
})
const OAuthAuthorizationFlowStub = defineComponent({
  emits: ['import-codex-session'],
  template: '<button data-testid="import-codex-session" @click="$emit(\'import-codex-session\', \'session-json\')">session</button>',
})
const SelectStub = defineComponent({
  props: { modelValue: { type: String, default: '' }, options: { type: Array, default: () => [] } },
  emits: ['update:modelValue'],
  template: `
    <select v-bind="$attrs" :value="modelValue" @change="$emit('update:modelValue', $event.target.value)">
      <option v-for="option in options" :key="option.value" :value="option.value">{{ option.label }}</option>
    </select>
  `,
})
const GroupSelectorStub = defineComponent({
  name: 'GroupSelector',
  template: '<div data-testid="group-selector" />'
})

function mountModal() {
  return mount(CreateAccountModal, {
    props: { show: true, proxies: [], groups: [] },
    global: {
      stubs: {
        BaseDialog: BaseDialogStub, OAuthAuthorizationFlow: OAuthAuthorizationFlowStub, ConfirmDialog: true, Select: SelectStub, PlatformIcon: true, Icon: true,
        ProxySelector: true, GroupSelector: GroupSelectorStub, ModelWhitelistSelector: true, AccountCapabilitySelector: true,
        QuotaLimitCard: true, ShareDisplayCard: true,
      },
    },
  })
}

describe('CreateAccountModal Gemini Vertex API key', () => {
  it.each(['', 'demo-project'])('supports Express and project auth (%s)', async (projectId) => {
    createAccount.mockReset().mockResolvedValue({ id: 44 })
    const wrapper = mountModal()
    await wrapper.findAll('[data-tour="account-form-platform"] button').find(button => button.text() === 'Gemini')!.trigger('click')
    await wrapper.findAll('button').find(button => button.text().includes('admin.accounts.vertexLabel'))!.trigger('click')
    await wrapper.get('[data-testid="vertex-auth-mode-apikey"]').setValue(true)
    await wrapper.get('[data-tour="account-form-name"]').setValue('Gemini Vertex')
    await wrapper.get('[data-testid="vertex-api-key-input"]').setValue(' vertex-fixture ')
    if (projectId) {
      await wrapper.get('[data-testid="vertex-api-key-project-id-input"]').setValue(projectId)
    }
    await wrapper.get('#create-account-form').trigger('submit.prevent')
    await flushPromises()
    expect(createAccount).toHaveBeenCalledWith(expect.objectContaining({
      platform: 'gemini',
      type: 'service_account',
      credentials: { auth_mode: 'apikey', api_key: 'vertex-fixture', location: 'global', tier_id: 'vertex', ...(projectId && { project_id: projectId }) }
    }))
    wrapper.unmount()
  })
})

describe('CreateAccountModal Grok API key', () => {
  it('defaults to OAuth, then creates an API key account with the xAI URL and a trimmed key', async () => {
    createAccount.mockReset().mockResolvedValue({ id: 7 })
    const wrapper = mountModal()
    const grokButton = wrapper.findAll('[data-tour="account-form-platform"] button').find(button => button.text() === 'Grok')!
    await grokButton.trigger('click')

    const apiKeyType = wrapper.get('[data-testid="grok-account-type-api-key"]')
    expect(apiKeyType.attributes('aria-pressed')).toBe('false')
    expect(wrapper.find('input[type="password"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('admin.accounts.oauth.grok.oauthOnlyHint')

    await wrapper.get('[data-tour="account-form-name"]').setValue('Grok account')
    await wrapper.get('#create-account-form').trigger('submit.prevent')
    expect(wrapper.find('[data-testid="import-codex-session"]').exists()).toBe(true)
    expect(createAccount).not.toHaveBeenCalled()
    wrapper.unmount()

    const apiKeyModal = mountModal()
    await apiKeyModal.findAll('[data-tour="account-form-platform"] button').find(button => button.text() === 'Grok')!.trigger('click')
    await apiKeyModal.get('[data-testid="grok-account-type-api-key"]').trigger('click')
    await apiKeyModal.get('[data-tour="account-form-name"]').setValue('Grok API key')

    const baseUrl = apiKeyModal.get<HTMLInputElement>('input[placeholder="https://api.x.ai/v1"]')
    expect(baseUrl.element.value).toBe('https://api.x.ai/v1')
    await baseUrl.setValue('  ')
    const apiKey = apiKeyModal.get('input[type="password"]')
    await apiKey.setValue('  ')
    await apiKeyModal.get('#create-account-form').trigger('submit.prevent')
    expect(createAccount).not.toHaveBeenCalled()

    await apiKey.setValue('  xai-fixture  ')
    await apiKeyModal.get('#create-account-form').trigger('submit.prevent')
    await flushPromises()
    expect(createAccount).toHaveBeenCalledTimes(1)
    expect(createAccount).toHaveBeenCalledWith(expect.objectContaining({
      platform: 'grok',
      type: 'apikey',
      credentials: expect.objectContaining({ base_url: 'https://api.x.ai/v1', api_key: 'xai-fixture' }),
    }))
    apiKeyModal.unmount()
  })
})

describe('CreateAccountModal OpenAI billing default', () => {
  beforeEach(() => {
    createAccount.mockReset().mockResolvedValue({ id: 7 })
    importCodexSession.mockReset().mockResolvedValue({ created: 1, updated: 0, skipped: 0, failed: 0, errors: [], warnings: [] })
  })

  async function selectOpenAI(wrapper: ReturnType<typeof mountModal>) {
    await wrapper.findAll('[data-tour="account-form-platform"] button')[1].trigger('click')
  }

  async function openCodexImport(wrapper: ReturnType<typeof mountModal>, clicks = 0) {
    await selectOpenAI(wrapper)
    for (let index = 0; index < clicks; index += 1) {
      await wrapper.get('[data-testid="openai-long-context-billing-toggle"]').trigger('click')
    }
    await wrapper.get('[data-tour="account-form-name"]').setValue('Codex import')
    await wrapper.get('#create-account-form').trigger('submit.prevent')
    await flushPromises()
  }

  it.each([true, false])('requires a fresh opt-in for each custom OpenAI relay (opt-in: %s)', async (optIn) => {
    const wrapper = mountModal()
    await selectOpenAI(wrapper)
    const selector = '[data-testid="openai-ignore-default-service-tier-downgrade-toggle"]'
    const hint = '[data-testid="openai-ignore-default-service-tier-downgrade-custom-base-url-hint"]'
    expect(wrapper.find(selector).exists()).toBe(false)
    await wrapper.findAll('[data-tour="account-form-type"] button')[1].trigger('click')
    const toggle = wrapper.get(selector)
    expect(toggle.attributes('disabled')).toBeDefined()
    expect(wrapper.find(hint).exists()).toBe(false)
    const url = wrapper.get('input[placeholder="https://api.openai.com"]')
    await url.setValue('https://relay.example/v1')
    expect(wrapper.find(hint).exists()).toBe(true)
    await toggle.trigger('click')
    expect(toggle.attributes('aria-checked')).toBe('true')
    expect(wrapper.find(hint).exists()).toBe(false)
    await url.setValue('https://other.example/v1')
    expect(toggle.attributes('aria-checked')).toBe('false')
    if (optIn) await toggle.trigger('click')
    await wrapper.get('[data-tour="account-form-name"]').setValue('Relay')
    await wrapper.get('input[type="password"]').setValue('sk-test')
    await wrapper.get('#create-account-form').trigger('submit.prevent')
    await flushPromises()
    expect(createAccount).toHaveBeenCalledTimes(1)
    const extra = createAccount.mock.calls[0][0].extra
    if (optIn) expect(extra.openai_ignore_default_service_tier_downgrade).toBe(true)
    else expect(extra).not.toHaveProperty('openai_ignore_default_service_tier_downgrade')
    wrapper.unmount()
  })

  it('writes an explicit disabled long-context billing flag for a new OpenAI API key', async () => {
    const wrapper = mountModal()
    await flushPromises()
    await wrapper.get('[data-tour="account-form-name"]').setValue('OpenAI default off')
    await selectOpenAI(wrapper)
    await wrapper.findAll('[data-tour="account-form-type"] button')[1].trigger('click')
    await wrapper.get('input[type="password"]').setValue('sk-test')
    await wrapper.get('#create-account-form').trigger('submit.prevent')
    await flushPromises()

    expect(createAccount).toHaveBeenCalledWith(expect.objectContaining({
      platform: 'openai',
      extra: expect.objectContaining({ openai_long_context_billing_enabled: false }),
    }))
  })

  it.each([['', undefined], ['2', 2]])('only enables APIMart video cost pricing when explicitly set: %s', async (input, expected) => {
    const wrapper = mountModal()
    await selectOpenAI(wrapper)
    await wrapper.findAll('[data-tour="account-form-type"] button')[1].trigger('click')
    expect(wrapper.find('[data-testid="apimart-video-multiplier"]').exists()).toBe(false)
    await wrapper.get('input[placeholder="https://api.openai.com"]').setValue('https://api.apimart.ai/v1')
    const field = wrapper.get<HTMLInputElement>('[data-testid="apimart-video-multiplier"]')
    expect(field.element.value).toBe('')
    await field.setValue(input)
    await wrapper.get('[data-tour="account-form-name"]').setValue('APIMart')
    await wrapper.get('input[type="password"]').setValue('fixture-only')
    await wrapper.get('#create-account-form').trigger('submit.prevent')
    await flushPromises()
    expect(createAccount.mock.calls[0]?.[0].credentials.apimart_video_cost_multiplier).toBe(expected)
    wrapper.unmount()
  })

  it('enables standard V2 explicitly without enabling Ark', async () => {
    const wrapper = mountModal()
    await selectOpenAI(wrapper)
    await wrapper.findAll('[data-tour="account-form-type"] button')[1].trigger('click')
    const enabled = wrapper.get<HTMLInputElement>('[data-testid="globalaiopc-v2-enabled"]')
    expect(enabled.element.checked).toBe(false)
    await enabled.setValue(true)
    await wrapper.get('input[placeholder="https://api.openai.com"]').setValue('https://video.example.test')
    await wrapper.get('[data-tour="account-form-name"]').setValue('V2')
    await wrapper.get('input[type="password"]').setValue('test-fixture')
    await wrapper.get('#create-account-form').trigger('submit.prevent')
    await flushPromises()
    const account = createAccount.mock.calls[0]?.[0]
    expect(account.extra.globalaiopc_v2_enabled).toBe(true)
    expect(account.credentials.openai_capabilities).toBeUndefined()
  })

  it('adds Seedance only on opt-in and preserves the selected text endpoint', async () => {
    const wrapper = mountModal()
    await selectOpenAI(wrapper)
    await wrapper.findAll('[data-tour="account-form-type"] button')[1].trigger('click')
    const ark = wrapper.get<HTMLInputElement>('[data-testid="openai-endpoint-capability-seedance"]')
    expect(ark.element.checked).toBe(false)
    await ark.setValue(true)
    await wrapper.get('[data-testid="openai-endpoint-capability-embeddings"]').setValue(false)
    await wrapper.get('[data-tour="account-form-name"]').setValue('Seedance')
    await wrapper.get('input[type="password"]').setValue('ark-fixture')
    await wrapper.get('#create-account-form').trigger('submit.prevent')
    await flushPromises()
    expect(createAccount.mock.calls[0]?.[0].credentials.openai_capabilities).toEqual(['chat_completions', 'seedance'])
  })

  it('writes selected image tiers on creation without dropping existing OpenAI flags', async () => {
    const wrapper = mountModal()
    await flushPromises()
    await selectOpenAI(wrapper)
    await wrapper.findAll('[data-tour="account-form-type"] button')[1].trigger('click')
    await wrapper.get('[data-tour="account-form-name"]').setValue('Image tiers')
    await wrapper.get('input[type="password"]').setValue('sk-test')
    await wrapper.get('[data-testid="openai-image-size-tiers"] input[value="2K"]').setValue(true)
    await wrapper.get('#create-account-form').trigger('submit.prevent')
    await flushPromises()
    expect(createAccount).toHaveBeenCalledWith(expect.objectContaining({ extra: expect.objectContaining({ openai_image_size_tiers: ['2K'], openai_long_context_billing_enabled: false }) }))
  })

  it('writes an explicit enabled long-context billing flag after opt-in', async () => {
    const wrapper = mountModal()
    await flushPromises()
    await wrapper.get('[data-tour="account-form-name"]').setValue('OpenAI opt in')
    await selectOpenAI(wrapper)
    await wrapper.findAll('[data-tour="account-form-type"] button')[1].trigger('click')
    await wrapper.get('[data-testid="openai-long-context-billing-toggle"]').trigger('click')
    await wrapper.get('input[type="password"]').setValue('sk-test')
    await wrapper.get('#create-account-form').trigger('submit.prevent')
    await flushPromises()

    expect(createAccount).toHaveBeenCalledWith(expect.objectContaining({
      platform: 'openai',
      extra: expect.objectContaining({ openai_long_context_billing_enabled: true }),
    }))
  })

  it('does not inject the OpenAI setting for another platform', async () => {
    const wrapper = mountModal()
    await flushPromises()
    await wrapper.get('[data-tour="account-form-name"]').setValue('Anthropic account')
    await wrapper.findAll('[data-tour="account-form-type"] button')[1].trigger('click')
    await wrapper.get('input[type="password"]').setValue('sk-ant-test')
    await wrapper.get('#create-account-form').trigger('submit.prevent')
    await flushPromises()

    expect(createAccount).toHaveBeenCalledWith(expect.objectContaining({
      platform: 'anthropic',
      extra: expect.not.objectContaining({ openai_long_context_billing_enabled: expect.anything() }),
    }))
  })

  it('leaves Codex session import billing ownership to the backend until the toggle is touched', async () => {
    const wrapper = mountModal()
    await openCodexImport(wrapper)
    await wrapper.get('[data-testid="import-codex-session"]').trigger('click')
    await flushPromises()

    expect(importCodexSession).toHaveBeenCalledWith(expect.objectContaining({
      extra: expect.not.objectContaining({ openai_long_context_billing_enabled: expect.anything() }),
    }))
  })

  it('writes the chosen value for Codex session import after the toggle is touched', async () => {
    const wrapper = mountModal()
    await openCodexImport(wrapper, 1)
    await wrapper.get('[data-testid="import-codex-session"]').trigger('click')
    await flushPromises()

    expect(importCodexSession).toHaveBeenCalledWith(expect.objectContaining({
      extra: expect.objectContaining({ openai_long_context_billing_enabled: true }),
    }))
  })

  it('writes false for Codex session import after an opt-in is toggled back off', async () => {
    const wrapper = mountModal()
    await openCodexImport(wrapper, 2)
    await wrapper.get('[data-testid="import-codex-session"]').trigger('click')
    await flushPromises()

    expect(importCodexSession).toHaveBeenCalledWith(expect.objectContaining({
      extra: expect.objectContaining({ openai_long_context_billing_enabled: false }),
    }))
  })

  it('keeps the OAuth fingerprint mode absent by default and persists an explicit opt-in', async () => {
    const wrapper = mountModal()
    await selectOpenAI(wrapper)
    expect(wrapper.get('[data-testid="create-codex-fingerprint-mode-select"]').element).toBeInstanceOf(HTMLSelectElement)

    await wrapper.get('[data-testid="create-codex-fingerprint-mode-select"]').setValue('full')
    await wrapper.get('[data-tour="account-form-name"]').setValue('Codex fingerprint import')
    await wrapper.get('#create-account-form').trigger('submit.prevent')
    await flushPromises()
    await wrapper.get('[data-testid="import-codex-session"]').trigger('click')
    await flushPromises()

    expect(importCodexSession).toHaveBeenCalledWith(expect.objectContaining({
      extra: expect.objectContaining({ codex_fingerprint_mode: 'full' }),
    }))
  })

  it.each(['payg', 'coding'])('creates a MiniMax %s account with independent adaptive endpoints', async (mode) => {
    const wrapper = mountModal()
    const selectMiniMax = () => wrapper.findAll('[data-testid="cn-platform-selector"] button').find(b => b.text().includes('MiniMax'))!.trigger('click')
    await selectMiniMax()
    const chat = '[data-testid="adaptive-url-chat_completions"]'
    await wrapper.get(chat).setValue('https://previous.example/v1')
    await wrapper.get('[data-testid="cn-platform-selector"] button').trigger('click')
    expect(wrapper.find(chat).exists()).toBe(false)
    await selectMiniMax()
    expect((wrapper.get(chat).element as HTMLInputElement).value).toBe('https://api.minimaxi.com/v1')
    if (mode === 'coding') await wrapper.findAll('[data-testid="cn-account-mode"]')[1].trigger('click')
    await wrapper.get(chat).setValue('https://custom.example/chat')
    await wrapper.get('[data-testid="adaptive-url-responses"]').setValue('https://api.minimax.io/v1')
    await wrapper.get('[data-tour="account-form-name"]').setValue('MiniMax')
    await wrapper.get('input[type="password"]').setValue('test-key')
    await wrapper.get('#create-account-form').trigger('submit.prevent')
    await flushPromises()
    expect(createAccount).toHaveBeenCalledWith(expect.objectContaining({
      platform: 'minimax', type: 'apikey', credentials: expect.objectContaining({
        account_mode: mode, api_protocol: 'adaptive', base_url: 'https://custom.example/chat',
        api_base_urls: { chat_completions: 'https://custom.example/chat', anthropic: 'https://api.minimaxi.com/anthropic', responses: 'https://api.minimax.io/v1' },
      }),
    }))
  })

  it('creates a Kimi Coding Plan account with protocol-aware credentials', async () => {
    const wrapper = mountModal()
    await wrapper.get('[data-testid="cn-platform-selector"] button').trigger('click')
    await wrapper.findAll('[data-testid="cn-account-mode"]')[1].trigger('click')
    await wrapper.get('[data-tour="account-form-name"]').setValue('Kimi coding')
    await wrapper.get('input[type="password"]').setValue('kimi-key')
    await wrapper.get('#create-account-form').trigger('submit.prevent')
    await flushPromises()

    expect(createAccount).toHaveBeenCalledWith(expect.objectContaining({
      platform: 'kimi',
      type: 'apikey',
      credentials: expect.objectContaining({
        base_url: 'https://api.kimi.com/coding/v1',
        api_key: 'kimi-key',
        account_mode: 'coding',
        api_protocol: 'chat_completions',
      }),
    }))
  })

  it('keeps a custom Base URL when the mode changes', async () => {
    const wrapper = mountModal()
    await wrapper.get('[data-testid="cn-platform-selector"] button').trigger('click')
    const baseUrl = wrapper.get('input[placeholder="https://api.moonshot.cn/v1"]')
    await baseUrl.setValue('https://gateway.example.test/kimi')
    await wrapper.findAll('[data-testid="cn-account-mode"]')[1].trigger('click')

    expect((baseUrl.element as HTMLInputElement).value).toBe('https://gateway.example.test/kimi')
  })
})

describe('CreateAccountModal standard layout', () => {
  it('places account settings on the left and group controls on the right on wide screens', async () => {
    authStoreMock.isSimpleMode = false
    try {
      const wrapper = mountModal()
      await flushPromises()

      const form = wrapper.get('#create-account-form')
      const layout = wrapper.get('[data-testid="create-account-layout"]')
      const mainColumn = wrapper.get('[data-testid="create-account-main-column"]')
      const sideColumn = wrapper.get('[data-testid="create-account-side-column"]')
      const groupSelector = wrapper.get('[data-testid="group-selector"]')
      const availabilitySection = wrapper.get('[data-testid="account-time-availability-section"]')

      expect(layout.element.parentElement).toBe(form.element)
      expect(layout.classes()).toContain('grid')
      expect(layout.classes()).toContain('grid-cols-1')
      expect(layout.classes()).toContain('lg:grid-cols-[minmax(0,1fr)_minmax(28rem,36rem)]')
      expect(layout.element.children[0]).toBe(mainColumn.element)
      expect(layout.element.children[1]).toBe(sideColumn.element)
      expect(mainColumn.find('[data-tour="account-form-name"]').exists()).toBe(true)
      expect(groupSelector.element.parentElement).toBe(sideColumn.element)
      expect(availabilitySection.element.parentElement).toBe(sideColumn.element)
      expect(wrapper.findComponent(BaseDialogStub).props('width')).toBe('extra-wide')
    } finally {
      authStoreMock.isSimpleMode = true
    }
  })
})
