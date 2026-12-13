import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { nextTick } from 'vue'

import type { ApiKey } from '@/types'
import { keysAPI } from '@/api'
import KeysView from '../KeysView.vue'

vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ user: {} }) }))

const keysViewSource = readFileSync(resolve(process.cwd(), 'src/views/user/KeysView.vue'), 'utf8')

const {
  listKeys,
  getPublicSettings,
  getDashboardApiKeysUsage,
  getAvailableGroups,
  getUserGroupRates,
  showError,
  showSuccess,
  copyToClipboard,
  isCurrentStep,
  nextStep,
  routerReplace,
} = vi.hoisted(() => ({
  listKeys: vi.fn(),
  getPublicSettings: vi.fn(),
  getDashboardApiKeysUsage: vi.fn(),
  getAvailableGroups: vi.fn(),
  getUserGroupRates: vi.fn(),
  showError: vi.fn(),
  showSuccess: vi.fn(),
  copyToClipboard: vi.fn(),
  isCurrentStep: vi.fn(),
  nextStep: vi.fn(),
  routerReplace: vi.fn(),
}))

const { listRiskAlerts, acknowledgeRiskAlert } = vi.hoisted(() => ({
  listRiskAlerts: vi.fn(),
  acknowledgeRiskAlert: vi.fn(),
}))

const messages: Record<string, string> = {
  'common.actions': 'Actions',
  'common.name': 'Name',
  'common.refresh': 'Refresh',
  'common.status': 'Status',
  'keys.apiKey': 'API Key',
  'keys.allGroups': 'All Groups',
  'keys.allStatus': 'All Status',
  'keys.columnSettings': 'Column Settings',
  'keys.createKey': 'Create API Key',
  'keys.created': 'Created',
  'keys.expiresAt': 'Expires',
  'keys.group': 'Group',
  'keys.currentConcurrency': 'Current Concurrency',
  'keys.lastUsedAt': 'Last Used',
  'keys.rateLimitColumn': 'Rate Limit',
  'keys.searchPlaceholder': 'Search name or key...',
  'keys.status.active': 'Active',
  'keys.status.expired': 'Expired',
  'keys.status.inactive': 'Inactive',
  'keys.status.quota_exhausted': 'Quota exhausted',
  'keys.usage': 'Usage',
}

vi.mock('@/api', () => ({
  keysAPI: {
    list: listKeys,
    listRiskAlerts,
    acknowledgeRiskAlert,
    create: vi.fn(),
    update: vi.fn(),
    delete: vi.fn(),
    toggleStatus: vi.fn(),
  },
  authAPI: {
    getPublicSettings,
  },
  usageAPI: {
    getDashboardApiKeysUsage,
    getDashboardSnapshotV2: vi.fn().mockResolvedValue({ groups: [] }),
  },
  channelMonitorUserAPI: {
    list: vi.fn().mockResolvedValue({ items: [] }),
  },
  userGroupsAPI: {
    getAvailable: getAvailableGroups,
    getUserGroupRates,
  },
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    showError,
    showSuccess,
  }),
}))

vi.mock('@/stores/onboarding', () => ({
  useOnboardingStore: () => ({
    isCurrentStep,
    nextStep,
  }),
}))

vi.mock('@/composables/useClipboard', () => ({
  useClipboard: () => ({
    copyToClipboard,
  }),
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string, params?: Record<string, unknown>) =>
        key.startsWith('keys.riskAlerts.') && params ? `${key} ${Object.values(params).join(' ')}` : messages[key] ?? key,
    }),
  }
})

vi.mock('vue-router', () => ({
  useRoute: () => ({
    path: '/keys',
    query: {},
  }),
  useRouter: () => ({
    replace: routerReplace,
  }),
}))

const createApiKey = (): ApiKey => ({
  id: 1,
  user_id: 1,
  key: 'sk-test-key',
  name: 'test-key',
  group_id: null,
  status: 'active',
  ip_whitelist: [],
  ip_blacklist: [],
  last_used_at: null,
  quota: 0,
  quota_used: 0,
  expires_at: null,
  created_at: '2026-06-27T00:00:00Z',
  updated_at: '2026-06-27T00:00:00Z',
  current_concurrency: 3,
  rate_limit_5h: 0,
  rate_limit_1d: 0,
  rate_limit_7d: 0,
  usage_5h: 0,
  usage_1d: 0,
  usage_7d: 0,
  window_5h_start: null,
  window_1d_start: null,
  window_7d_start: null,
  reset_5h_at: null,
  reset_1d_at: null,
  reset_7d_at: null,
})

const AppLayoutStub = {
  template: '<div><slot /></div>',
}

const TablePageLayoutStub = {
  template: `
    <div>
      <slot name="filters" />
      <slot name="actions" />
      <slot name="table" />
      <slot name="pagination" />
    </div>
  `,
}

const DataTableStub = {
  props: ['columns', 'data', 'loading'],
  emits: ['sort'],
  template: `
    <div :data-loading="String(loading)">
      <div data-test="columns">{{ columns.map((col) => col.key).join(',') }}</div>
      <div v-for="row in data" :key="row.id">
        <slot name="cell-name" :value="row.name" :row="row" />
        <div data-test="current-concurrency">
          <slot name="cell-current_concurrency" :value="row.current_concurrency" :row="row" />
        </div>
        <slot name="cell-actions" :row="row" />
        <div data-test="usage"><slot name="cell-usage" :row="row" /></div>
      </div>
      <slot name="empty" />
    </div>
  `,
}

const SelectStub = {
  props: ['modelValue', 'options'],
  emits: ['update:modelValue'],
  template: '<select :value="modelValue" @change="$emit(\'update:modelValue\', $event.target.value)"></select>',
}

const SearchInputStub = {
  props: ['modelValue'],
  emits: ['update:modelValue', 'search'],
  template: '<input :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)" />',
}

const IconStub = {
  props: ['name'],
  template: '<span data-test="icon">{{ name }}</span>',
}

const mountedWrappers: VueWrapper[] = []

const mountView = async () => {
  const wrapper = mount(KeysView, {
    global: {
      stubs: {
        AppLayout: AppLayoutStub,
        TablePageLayout: TablePageLayoutStub,
        DataTable: DataTableStub,
        Pagination: true,
        BaseDialog: {
          props: ['show'],
          emits: ['close'],
          template: '<div v-if="show" role="dialog"><button data-test="close-dialog" @click="$emit(\'close\')">Close</button><slot /><slot name="footer" /></div>',
        },
        ConfirmDialog: true,
        EmptyState: true,
        Select: SelectStub,
        SearchInput: SearchInputStub,
        Icon: IconStub,
        RouterLink: { name: 'RouterLink', props: ['to'], template: '<a><slot /></a>' },
        UseKeyModal: true,
        EndpointPopover: true,
        GroupBadge: true,
        GroupOptionItem: true,
        Teleport: true,
      },
    },
  })
  await flushPromises()
  await nextTick()
  mountedWrappers.push(wrapper)
  return wrapper
}

afterEach(() => {
  mountedWrappers.splice(0).forEach((wrapper) => wrapper.unmount())
})

const visibleColumnKeys = (wrapper: VueWrapper) =>
  wrapper.get('[data-test="columns"]').text().split(',').filter(Boolean)

function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (reason: unknown) => void
  const promise = new Promise<T>((res, rej) => { resolve = res; reject = rej })
  return { promise, resolve, reject }
}

const refreshKeys = (wrapper: VueWrapper) =>
  wrapper.get('button[title="Refresh"]').trigger('click')

describe('user KeysView column settings', () => {
  beforeEach(() => {
    localStorage.clear()
    listRiskAlerts.mockReset().mockResolvedValue({ items: [] })
    acknowledgeRiskAlert.mockReset().mockResolvedValue(undefined)

    listKeys.mockReset()
    getPublicSettings.mockReset()
    getDashboardApiKeysUsage.mockReset()
    getAvailableGroups.mockReset()
    getUserGroupRates.mockReset()
    showError.mockReset()
    showSuccess.mockReset()
    copyToClipboard.mockReset()
    isCurrentStep.mockReset()
    nextStep.mockReset()
    routerReplace.mockReset()
    vi.mocked(keysAPI.create).mockReset()
    vi.mocked(keysAPI.update).mockReset()

    listKeys.mockResolvedValue({
      items: [createApiKey()],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1,
    })
    getPublicSettings.mockResolvedValue({})
    getDashboardApiKeysUsage.mockResolvedValue({ stats: {} })
    getAvailableGroups.mockResolvedValue([])
    getUserGroupRates.mockResolvedValue({})
    isCurrentStep.mockReturnValue(false)
  })

  it('keeps keys usable and leaves no alert placeholder while alerts load or fail', async () => {
    const pending = deferred<{ items: [] }>()
    listRiskAlerts.mockReturnValueOnce(pending.promise)
    const wrapper = await mountView()
    const filters = wrapper.getComponent(SearchInputStub).element.parentElement?.parentElement?.parentElement
    expect(filters?.firstElementChild?.contains(wrapper.getComponent(SearchInputStub).element)).toBe(true)
    expect(wrapper.text()).toContain('test-key')
    pending.reject(new Error('unavailable'))
    await flushPromises()
    expect(wrapper.find('[aria-controls="key-risk-alert-details"]').exists()).toBe(false)
    expect(wrapper.get('[data-tour="keys-create-btn"]').isVisible()).toBe(true)
    expect(showError).not.toHaveBeenCalled()
  })

  it('expands alerts above the filters, links the system thread, and dismisses only the acknowledged event', async () => {
    const base = { api_key_id: 70, detected_at: '2026-11-28T00:00:00Z', source_count: 3 }
    const first = { ...base, id: 13, key_name: 'Reporting', ip: '192.0.2.9', key: 'sk-do-not-render' }
    const second = { ...base, id: 14, api_key_id: 71, key_name: 'Importer' }
    listRiskAlerts.mockResolvedValueOnce({ items: [first, second] }).mockResolvedValue({ items: [second] })
    const wrapper = await mountView()
    const toggle = wrapper.get('button[aria-controls="key-risk-alert-details"]')
    expect(toggle.element.parentElement?.parentElement?.firstElementChild).toBe(toggle.element.parentElement)
    expect(toggle.attributes('aria-expanded')).toBe('false')
    expect(toggle.text()).toContain('keys.riskAlerts.summary 2')
    expect(wrapper.find('#key-risk-alert-details').exists()).toBe(false)
    await toggle.trigger('click')
    expect(toggle.attributes('aria-expanded')).toBe('true')
    const details = wrapper.get('#key-risk-alert-details')
    expect(details.get('time').attributes('datetime')).toBe(base.detected_at)
    expect(details.text()).toContain('keys.riskAlerts.sources 3')
    expect(details.html()).not.toContain(first.key)
    expect(details.html()).not.toContain(first.ip)
    expect(wrapper.getComponent({ name: 'RouterLink' }).props('to')).toEqual({ path: '/tickets', query: { thread: 'system' } })

    const ack = details.get('li button')
    acknowledgeRiskAlert.mockRejectedValueOnce(new Error('private error detail'))
    await ack.trigger('click')
    await flushPromises()
    expect(showError).toHaveBeenCalledWith('keys.riskAlerts.ackFailed')
    expect(details.findAll('li')).toHaveLength(2)
    const saving = deferred<void>()
    acknowledgeRiskAlert.mockReturnValueOnce(saving.promise)
    await ack.trigger('click')
    expect(ack.attributes('disabled')).toBeDefined()
    expect(details.text()).toContain(first.key_name)
    saving.resolve()
    await flushPromises()
    expect(acknowledgeRiskAlert.mock.calls).toEqual([[13], [13]])
    expect(toggle.text()).toContain('keys.riskAlerts.summary 1')
    expect(details.text()).not.toContain(first.key_name)
    expect(details.text()).toContain(second.key_name)

    const refreshed = await mountView()
    await refreshed.get('button[aria-controls="key-risk-alert-details"]').trigger('click')
    expect(refreshed.get('#key-risk-alert-details').text()).not.toContain(first.key_name)
    await refreshed.get('#key-risk-alert-details li button').trigger('click')
    await flushPromises()
    expect(refreshed.find('#key-risk-alert-details').exists()).toBe(false)
    expect(refreshed.getComponent(SearchInputStub).isVisible()).toBe(true)
  })

  it('offers a credential-free Windows client download without replacing Create Key', async () => {
    const wrapper = await mountView()
    const download = wrapper.get('a[href="/downloads/luoyeai-windows-x64.exe"]')
    expect(download.attributes('download')).toBe('LuoyeAI-0.9.1-Windows-x64-Setup.exe')
    expect(download.text()).toContain('keys.downloadLuoyeAi')
    expect(download.attributes('href')).not.toContain('sk-test-key')
    expect(wrapper.get('[data-tour="keys-create-btn"]').text()).toContain('Create API Key')
    expect(download.element.parentElement?.classList.contains('flex-wrap')).toBe(true)
  })

  it('includes the current concurrency column', async () => {
    const wrapper = await mountView()

    expect(visibleColumnKeys(wrapper)).toContain('current_concurrency')
  })

  it('renders the list while usage is pending and distinguishes pending from zero', async () => {
    const usage = deferred<{ stats: Record<string, unknown> }>()
    getDashboardApiKeysUsage.mockReturnValueOnce(usage.promise)
    const wrapper = await mountView()
    expect(wrapper.findComponent(DataTableStub).props('loading')).toBe(false)
    expect(wrapper.text()).toContain('test-key')
    expect(wrapper.get('[data-test="usage"]').text()).toContain('…')
    expect(wrapper.get('[data-test="usage"]').text()).not.toContain('0.0000')
    usage.resolve({ stats: { '1': { today_actual_cost: 0, total_actual_cost: 0 } } })
    await flushPromises()
    expect(wrapper.get('[data-test="usage"]').text()).toContain('0.0000')
    expect(wrapper.get('[data-test="usage"]').text()).not.toContain('…')
  })

  it('retains cached usage during refresh and after usage failure', async () => {
    getDashboardApiKeysUsage.mockResolvedValueOnce({ stats: { '1': { today_actual_cost: 12, total_actual_cost: 34 } } })
    const wrapper = await mountView()
    const pending = deferred<{ stats: Record<string, unknown> }>()
    getDashboardApiKeysUsage.mockReturnValueOnce(pending.promise)
    await refreshKeys(wrapper)
    await flushPromises()
    expect(wrapper.findComponent(DataTableStub).props('loading')).toBe(false)
    expect(wrapper.get('[data-test="usage"]').text()).toContain('12.0000')
    const log = vi.spyOn(console, 'error').mockImplementation(() => {})
    pending.reject(new Error('usage unavailable'))
    await flushPromises()
    expect(wrapper.get('[data-test="usage"]').text()).toContain('34.0000')
    log.mockRestore()
  })

  it('blocks stale usage success and finally after a new request', async () => {
    const oldUsage = deferred<{ stats: Record<string, unknown> }>()
    const currentUsage = deferred<{ stats: Record<string, unknown> }>()
    getDashboardApiKeysUsage.mockReturnValueOnce(oldUsage.promise).mockReturnValueOnce(currentUsage.promise)
    const wrapper = await mountView()
    await refreshKeys(wrapper)
    await flushPromises()
    oldUsage.resolve({ stats: { '1': { today_actual_cost: 99, total_actual_cost: 99 } } })
    await flushPromises()
    expect(wrapper.get('[data-test="usage"]').text()).toContain('…')
    expect(wrapper.get('[data-test="usage"]').text()).not.toContain('99.0000')
    currentUsage.resolve({ stats: { '1': { today_actual_cost: 7, total_actual_cost: 8 } } })
    await flushPromises()
    expect(wrapper.get('[data-test="usage"]').text()).toContain('7.0000')
  })

  it('ignores stale usage errors and ends pending state on empty results', async () => {
    const oldUsage = deferred<never>()
    getDashboardApiKeysUsage.mockReturnValueOnce(oldUsage.promise)
    const wrapper = await mountView()
    listKeys.mockResolvedValueOnce({ items: [], total: 0, pages: 0 })
    await refreshKeys(wrapper)
    await flushPromises()
    const log = vi.spyOn(console, 'error').mockImplementation(() => {})
    oldUsage.reject(new Error('stale error'))
    await flushPromises()
    expect(wrapper.findAll('[data-test="usage"]')).toHaveLength(0)
    expect(wrapper.findComponent(DataTableStub).props('loading')).toBe(false)
    expect(log).not.toHaveBeenCalled()
    expect(showError).not.toHaveBeenCalled()
    log.mockRestore()
  })

  it('ignores stale list failure/finally and aborts the active request on unmount', async () => {
    const wrapper = await mountView()
    const first = deferred<never>()
    const second = deferred<{ items: ApiKey[]; total: number; pages: number }>()
    listKeys.mockReturnValueOnce(first.promise).mockReturnValueOnce(second.promise)
    // Two filter/sort requests can overlap even when refresh is disabled.
    wrapper.findComponent(DataTableStub).vm.$emit('sort', 'name', 'asc')
    await nextTick()
    wrapper.findComponent(DataTableStub).vm.$emit('sort', 'name', 'desc')
    await nextTick()
    first.reject(new Error('stale list failure'))
    await flushPromises()
    expect(showError).not.toHaveBeenCalled()
    expect(wrapper.findComponent(DataTableStub).props('loading')).toBe(true)
    const signal = listKeys.mock.calls.at(-1)![3].signal as AbortSignal
    wrapper.unmount()
    expect(signal.aborted).toBe(true)
    second.resolve({ items: [createApiKey()], total: 1, pages: 1 })
    await flushPromises()
    expect(getDashboardApiKeysUsage).toHaveBeenCalledTimes(1)
  })

  it('shows unknown usage after a current list failure cancels prior usage', async () => {
    const usage = deferred<{ stats: Record<string, unknown> }>()
    getDashboardApiKeysUsage.mockReturnValueOnce(usage.promise)
    const wrapper = await mountView()
    listKeys.mockRejectedValueOnce(new Error('list failed'))
    await refreshKeys(wrapper)
    await flushPromises()
    expect(showError).toHaveBeenCalledTimes(1)
    expect(wrapper.findComponent(DataTableStub).props('loading')).toBe(false)
    expect(wrapper.get('[data-test="usage"]').text()).toContain('--')
    usage.resolve({ stats: { '1': { today_actual_cost: 99, total_actual_cost: 99 } } })
    await flushPromises()
    expect(wrapper.get('[data-test="usage"]').text()).not.toContain('99.0000')
  })

  it('keeps the new page when an old list succeeds late', async () => {
    const wrapper = await mountView()
    const oldList = deferred<{ items: ApiKey[]; total: number; pages: number }>()
    const newUsage = deferred<{ stats: Record<string, unknown> }>()
    listKeys.mockReturnValueOnce(oldList.promise)
    listKeys.mockResolvedValueOnce({ items: [{ ...createApiKey(), id: 2, name: 'page-two' }], total: 2, pages: 2 })
    getDashboardApiKeysUsage.mockReturnValueOnce(newUsage.promise)
    wrapper.findComponent(DataTableStub).vm.$emit('sort', 'name', 'asc')
    await nextTick()
    wrapper.findComponent(DataTableStub).vm.$emit('sort', 'name', 'desc')
    await flushPromises()
    expect(wrapper.text()).toContain('page-two')
    oldList.resolve({ items: [createApiKey()], total: 1, pages: 1 })
    await flushPromises()
    expect(wrapper.text()).toContain('page-two')
    expect(wrapper.get('[data-test="usage"]').text()).toContain('…')
    newUsage.resolve({ stats: { '2': { today_actual_cost: 2, total_actual_cost: 3 } } })
    await flushPromises()
    expect(wrapper.get('[data-test="usage"]').text()).toContain('2.0000')
  })

  it('aborts pending usage on unmount and ignores its eventual rejection', async () => {
    const pending = deferred<never>()
    getDashboardApiKeysUsage.mockReturnValueOnce(pending.promise)
    const wrapper = await mountView()
    const signal = getDashboardApiKeysUsage.mock.calls[0][1].signal as AbortSignal
    wrapper.unmount()
    expect(signal.aborted).toBe(true)
    const log = vi.spyOn(console, 'error').mockImplementation(() => {})
    pending.reject(new Error('late usage rejection'))
    await flushPromises()
    expect(log).not.toHaveBeenCalled()
    log.mockRestore()
  })

  it('renders the current concurrency value', async () => {
    const wrapper = await mountView()

    expect(wrapper.get('[data-test="current-concurrency"]').text()).toBe('3')
  })
})

describe('user KeysView editor layout', () => {
  it('widens to a two-column dialog only when multi-group routing is enabled', () => {
    expect(keysViewSource).toContain(":width=\"formData.enable_multi_group_routing ? 'full' : 'wide'\"")
    expect(keysViewSource).toContain("'key-route-panel flex")
    expect(keysViewSource).toContain("formData.enable_multi_group_routing && 'lg:grid-cols-[minmax(0,1fr)_minmax(32rem,44rem)]")
    expect(keysViewSource).toContain('lg:col-start-2 lg:row-start-1 lg:row-span-3')
    expect(keysViewSource).toContain('data-testid="key-route-summary"')
    expect(keysViewSource).toContain('lg:max-h-[calc(100vh-20rem)] lg:overflow-y-auto')
    expect(keysViewSource).toContain('key-route-heading flex min-w-0 items-center')
    expect(keysViewSource).toContain("truncate text-xs text-gray-500")
    expect(keysViewSource).toContain('key-route-list divide-y')
    expect(keysViewSource).toContain('key-route-row flex flex-wrap')
    expect(keysViewSource).toContain(':options="getRouteGroupOptions(route)"')
    expect(keysViewSource).toContain(':disabled="!canAddMultiGroupRoute"')
    expect(keysViewSource).not.toContain("t('keys.routeConfig')")
    expect(keysViewSource).not.toContain('routingPresetOptions')
    expect(keysViewSource).not.toContain('v-model.number="route.weight"')
    expect(keysViewSource).not.toContain('v-model.number="route.cooldown_seconds"')
    expect(keysViewSource).not.toContain('v-model="route.image_only"')
    expect(keysViewSource).not.toContain('v-model="route.text_only"')
  })
})

describe('user KeysView create provider selection', () => {
  const availableGroups = [
    { id: 1, name: 'Misleading GPT name', platform: 'anthropic' },
    { id: 2, name: 'Misleading Claude name', platform: 'openai' },
    { id: 3, name: 'Shared group', platform: 'deepseek' },
    { id: 6, name: 'MiniMax', platform: 'minimax' },
    { id: 4, name: 'Shared group', platform: 'gemini' },
    { id: 5, name: 'Unknown named group', platform: 'unknown-platform' },
  ]

  const formSelect = (wrapper: VueWrapper) => wrapper.findComponent('[data-tour="key-form-group"]')
  const optionIds = (wrapper: VueWrapper) => formSelect(wrapper).props('options').map((option: { value: number }) => option.value)
  const openCreate = async () => {
    const wrapper = await mountView()
    await wrapper.get('[data-tour="keys-create-btn"]').trigger('click')
    return wrapper
  }

  beforeEach(() => {
    localStorage.clear()
    listKeys.mockReset()
    getPublicSettings.mockReset()
    getDashboardApiKeysUsage.mockReset()
    getAvailableGroups.mockReset()
    getUserGroupRates.mockReset()
    showError.mockReset()
    showSuccess.mockReset()
    copyToClipboard.mockReset()
    isCurrentStep.mockReset()
    nextStep.mockReset()
    routerReplace.mockReset()
    vi.mocked(keysAPI.create).mockReset()
    vi.mocked(keysAPI.update).mockReset()

    listKeys.mockResolvedValue({ items: [createApiKey()], total: 1, page: 1, page_size: 20, pages: 1 })
    getPublicSettings.mockResolvedValue({})
    getDashboardApiKeysUsage.mockResolvedValue({ stats: {} })
    getAvailableGroups.mockResolvedValue(availableGroups)
    getUserGroupRates.mockResolvedValue({})
    isCurrentStep.mockReturnValue(false)
  })

  it('filters only the create default group by platform, including unknown platforms', async () => {
    const wrapper = await openCreate()
    expect(wrapper.findAll('input[name="key-provider"]')).toHaveLength(4)
    expect(optionIds(wrapper)).toEqual([1])

    await wrapper.get('input[value="openai"]').setValue()
    expect(optionIds(wrapper)).toEqual([2])
    await wrapper.get('input[value="domestic"]').setValue()
    expect(optionIds(wrapper)).toEqual([3, 6])
    await wrapper.get('input[value="other"]').setValue()
    expect(optionIds(wrapper)).toEqual([4, 5])
  })

  it('clears a stale default group when switching provider and does not put provider in create payload', async () => {
    const wrapper = await openCreate()
    await wrapper.get('[data-tour="key-form-name"]').setValue('My key')
    await formSelect(wrapper).vm.$emit('update:modelValue', 1)
    await wrapper.get('input[value="domestic"]').setValue()
    expect(formSelect(wrapper).props('modelValue')).toBeNull()

    await formSelect(wrapper).vm.$emit('update:modelValue', 3)
    vi.mocked(keysAPI.create).mockResolvedValue(createApiKey())
    await wrapper.get('#key-form').trigger('submit')
    await flushPromises()
    expect(vi.mocked(keysAPI.create)).toHaveBeenCalledWith(
      'My key', 3, undefined, [], [], 0, undefined,
      { rate_limit_5h: 0, rate_limit_1d: 0, rate_limit_7d: 0 }, [], 'shared_only', 0, undefined, false
    )
  })

  it('selects the first non-empty provider after delayed group loading and disables empty providers', async () => {
    let resolveGroups!: (groups: typeof availableGroups) => void
    getAvailableGroups.mockReturnValue(new Promise((resolve) => { resolveGroups = resolve }))
    const wrapper = await openCreate()
    expect(wrapper.get<HTMLInputElement>('input[value="anthropic"]').element.disabled).toBe(true)
    resolveGroups([availableGroups[1]])
    await flushPromises()
    expect(wrapper.get<HTMLInputElement>('input[value="openai"]').element.checked).toBe(true)
    expect(optionIds(wrapper)).toEqual([2])
  })

  it('resets the create provider and default group when the dialog reopens', async () => {
    const wrapper = await openCreate()
    await wrapper.get('input[value="domestic"]').setValue()
    await formSelect(wrapper).vm.$emit('update:modelValue', 3)
    await wrapper.get('[data-test="close-dialog"]').trigger('click')
    await wrapper.get('[data-tour="keys-create-btn"]').trigger('click')

    expect(wrapper.get<HTMLInputElement>('input[value="anthropic"]').element.checked).toBe(true)
    expect(formSelect(wrapper).props('modelValue')).toBeNull()
    expect(optionIds(wrapper)).toEqual([1])
  })

  it('keeps existing create routes and their first-response timeouts when the default provider changes', async () => {
    const wrapper = await openCreate()
    await wrapper.get('[data-tour="key-form-name"]').setValue('Routed key')
    await formSelect(wrapper).vm.$emit('update:modelValue', 1)
    await wrapper.get('button[aria-label="keys.multiGroupRouting"]').trigger('click')
    await nextTick()
    const setupFormData = (wrapper.vm as any).$?.setupState.formData
    expect(setupFormData.enable_multi_group_routing).toBe(true)
    expect(setupFormData.multi_group_routes).toHaveLength(1)
    expect(wrapper.find('.key-route-row input[type="number"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('keys.firstResponseTimeoutApplyAll')
    const timeout = wrapper.get<HTMLInputElement>('input[aria-label="keys.firstResponseTimeoutBulkSeconds"]')
    expect(timeout.element.disabled).toBe(true)
    await wrapper.get('input[aria-label="keys.firstResponseTimeoutEnable"]').setValue(true)
    await timeout.setValue('12')
    await wrapper.get('input[value="domestic"]').setValue()
    await formSelect(wrapper).vm.$emit('update:modelValue', 3)
    expect(setupFormData.enable_multi_group_routing).toBe(true)
    expect(setupFormData.multi_group_routes).toHaveLength(1)
    expect(setupFormData.multi_group_routes[0].group_id).toBe(1)
    expect(timeout.element.value).toBe('12')

    vi.mocked(keysAPI.create).mockResolvedValue(createApiKey())
    await wrapper.get('#key-form').trigger('submit')
    await flushPromises()
    const createPayload = vi.mocked(keysAPI.create).mock.calls[0]
    expect(createPayload[1]).toBe(3)
    expect(createPayload[8]).toEqual([
      expect.objectContaining({ group_id: 1, priority: 1, first_response_timeout_seconds: 12 }),
    ])
  })

  it('keeps the usage entry without separate import actions', async () => {
    listKeys.mockResolvedValue({ items: [createApiKey()], total: 1, page: 1, page_size: 20, pages: 1 })
    const wrapper = await mountView()
    expect(wrapper.text()).toContain('keys.useKey')
    expect(wrapper.text()).not.toContain('keys.importToCcSwitch')
    expect(wrapper.text()).not.toContain('keys.importToCockpitTools')
  })

  it('keeps every authorized group and unifies mixed route timeouts when editing', async () => {
    const key = {
      ...createApiKey(),
      group_id: 1,
      route_groups: availableGroups.slice(0, 4),
      multi_group_routes: [
        { group_id: 1, priority: 1, weight: 1, cooldown_seconds: 30, enabled: true, first_response_timeout_seconds: 12 },
        { group_id: 4, priority: 2, weight: 1, cooldown_seconds: 30, enabled: true, first_response_timeout_seconds: 0 },
      ],
    }
    listKeys.mockResolvedValue({ items: [key], total: 1, page: 1, page_size: 20, pages: 1 })
    const wrapper = await mountView()
    ;(wrapper.vm as unknown as { editKey: (value: typeof key) => void }).editKey(key)
    await nextTick()
    expect(wrapper.find('[data-tour="key-form-provider"]').exists()).toBe(false)
    expect(optionIds(wrapper)).toEqual(availableGroups.map(group => group.id))
    await wrapper.get('#key-form').trigger('submit')
    await flushPromises()
    const [keyId, payload] = vi.mocked(keysAPI.update).mock.calls[0]
    expect(keyId).toBe(1)
    expect(payload).toMatchObject({ group_id: 1 })
    expect(payload.multi_group_routes).toEqual([
      expect.objectContaining({ group_id: 1, priority: 1, first_response_timeout_seconds: 12 }),
      expect.objectContaining({ group_id: 4, priority: 2, first_response_timeout_seconds: 12 }),
    ])
  })
})
