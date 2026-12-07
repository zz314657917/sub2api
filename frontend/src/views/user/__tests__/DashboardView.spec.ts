import { describe, expect, it, vi, beforeEach } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import { useAppStore } from '@/stores/app'
import type { PublicSettings } from '@/types'

import DashboardView from '../DashboardView.vue'

const mocks = vi.hoisted(() => ({
  push: vi.fn(),
  refreshUser: vi.fn(),
  getDashboardStats: vi.fn(),
  getDashboardTrend: vi.fn(),
  getDashboardModels: vi.fn(),
  queryUsageLogs: vi.fn(),
  getAccountUsageSummary: vi.fn(),
  getWelfareOverview: vi.fn()
}))

vi.mock('vue-router', () => ({
  useRouter: () => ({ push: mocks.push })
}))

vi.mock('vue-i18n', () => ({
  createI18n: () => ({
    global: {
      locale: { value: 'en' },
      setLocaleMessage: vi.fn(),
      t: (key: string) => key
    }
  }),
  useI18n: () => ({
    t: (key: string, params?: Record<string, unknown>) => {
      if (params?.count !== undefined && params?.total !== undefined) {
        return `${key}:${params.count}/${params.total}`
      }
      return key
    }
  })
}))

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({
    user: {
      id: 1,
      role: 'user',
      balance: 0
    },
    refreshUser: mocks.refreshUser
  })
}))

vi.mock('@/api/usage', () => ({
  usageAPI: {
    getDashboardStats: mocks.getDashboardStats,
    getDashboardTrend: mocks.getDashboardTrend,
    getDashboardModels: mocks.getDashboardModels,
    query: mocks.queryUsageLogs
  }
}))

vi.mock('@/api/user', () => ({
  userAPI: {
    getAccountUsageSummary: mocks.getAccountUsageSummary
  }
}))

vi.mock('@/api/welfare', () => ({
  welfareAPI: {
    getWelfareOverview: mocks.getWelfareOverview
  }
}))

const dataStubs = {
  AppLayout: defineComponent({ template: '<main><slot /></main>' }),
  Icon: true,
  UserDashboardChannelStatus: true,
  UserDashboardVip: true,
  UserDashboardActivity: true,
  LoadingSpinner: true,
  UserDashboardStats: false,
  RouterLink: true,
  UserDashboardPerformanceStats: true,
  UserDashboardCharts: defineComponent({
    name: 'UserDashboardCharts',
    props: ['trend', 'loading', 'error', 'startDate', 'endDate'],
    emits: ['dateRangeChange', 'update:startDate', 'update:endDate'],
    template: '<div><slot name="model-details" /><slot /></div>'
  }),
  UserDashboardModels: defineComponent({
    name: 'UserDashboardModels',
    props: ['models', 'loading', 'error'],
    template: '<div />'
  }),
  UserDashboardAccountUsage: defineComponent({
    name: 'UserDashboardAccountUsage',
    props: ['summary', 'loading'],
    template: '<div />'
  }),
  UserDashboardPlatformBreakdown: true,
  UserApiKeyOnboardingDialog: true
}


function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (reason?: unknown) => void
  const promise = new Promise<T>((yes, no) => {
    resolve = yes
    reject = no
  })
  return { promise, resolve, reject }
}

const makeStats = (overrides: Record<string, unknown> = {}) => ({
  total_api_keys: 1,
  active_api_keys: 1,
  total_requests: 10,
  total_input_tokens: 100,
  total_output_tokens: 50,
  total_cache_creation_tokens: 0,
  total_cache_read_tokens: 25,
  total_tokens: 175,
  total_cost: 1,
  total_actual_cost: 0.8,
  today_requests: 2,
  today_input_tokens: 20,
  today_output_tokens: 10,
  today_cache_creation_tokens: 0,
  today_cache_read_tokens: 5,
  today_tokens: 35,
  today_cost: 0.2,
  today_actual_cost: 0.16,
  average_duration_ms: 250,
  rpm: 1,
  tpm: 100,
  by_platform: [],
  ...overrides
})

describe('User DashboardView data loading', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    setActivePinia(createPinia())
    useAppStore().cachedPublicSettings = { account_share_enabled: true } as PublicSettings
    window.localStorage.clear()
    mocks.refreshUser.mockResolvedValue(undefined)
    mocks.getDashboardStats.mockResolvedValue(makeStats())
    mocks.getDashboardTrend.mockResolvedValue({ trend: [] })
    mocks.getDashboardModels.mockResolvedValue({ models: [] })
    mocks.queryUsageLogs.mockResolvedValue({ items: [] })
    mocks.getAccountUsageSummary.mockResolvedValue(null)
    mocks.getWelfareOverview.mockResolvedValue({ enabled: false })
  })

  it('keeps channel status independent of failed usage stats and respects the monitor switch', async () => {
    const appStore = useAppStore()
    appStore.cachedPublicSettings = { channel_monitor_enabled: false } as PublicSettings
    mocks.getDashboardStats.mockRejectedValue(new Error('usage unavailable'))
    const wrapper = mount(DashboardView, { props: { openChannelStatus: true }, global: { stubs: dataStubs } })
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('dashboard.console.loadError')
    expect(wrapper.findComponent({ name: 'UserDashboardChannelStatus' }).exists()).toBe(false)
    appStore.cachedPublicSettings = { channel_monitor_enabled: true } as PublicSettings
    await flushPromises()
    expect(wrapper.get('.dashboard-monitor-entry').findComponent({ name: 'UserDashboardChannelStatus' }).exists()).toBe(true)
    wrapper.unmount()
  })

  it.each([true, false, undefined])(
    'shows detailed statistics immediately and loads account usage only if sharing is enabled (%s)',
    async (enabled) => {
      const appStore = useAppStore()
      appStore.cachedPublicSettings =
        enabled === undefined ? null : ({ account_share_enabled: enabled } as PublicSettings)
      const wrapper = mount(DashboardView, { global: { stubs: dataStubs } })
      await flushPromises()
      const chart = wrapper.getComponent({ name: 'UserDashboardCharts' })
      const account = () => wrapper.findComponent({ name: 'UserDashboardAccountUsage' })
      expect(chart.findComponent({ name: 'UserDashboardModels' }).exists()).toBe(true)
      expect(wrapper.get('.dashboard-report-body').findComponent({ name: 'UserDashboardModels' }).exists()).toBe(true)
      expect(wrapper.find('details').exists()).toBe(false)
      expect(wrapper.get('#dashboard-detailed-stats').exists()).toBe(true)
      expect(account().exists()).toBe(enabled === true)
      expect(mocks.getAccountUsageSummary).toHaveBeenCalledTimes(enabled === true ? 1 : 0)
      expect(mocks.refreshUser).toHaveBeenCalledTimes(1)
      expect(mocks.getDashboardStats).toHaveBeenCalledTimes(1)
      expect(mocks.getDashboardTrend).toHaveBeenCalledTimes(1)
      expect(mocks.getWelfareOverview).toHaveBeenCalledTimes(1)
      expect(mocks.getDashboardModels).toHaveBeenCalledTimes(1)

      chart.vm.$emit('update:startDate', '2026-10-01')
      chart.vm.$emit('update:endDate', '2026-10-30')
      chart.vm.$emit('dateRangeChange')
      await flushPromises()
      expect(account().exists()).toBe(enabled === true)
      expect(mocks.getAccountUsageSummary).toHaveBeenCalledTimes(enabled === true ? 2 : 0)

      // Enabling sharing after opening should use the current range, without a duplicate request.
      appStore.cachedPublicSettings = { account_share_enabled: true } as PublicSettings
      await flushPromises()
      expect(account().exists()).toBe(true)
      expect(mocks.getAccountUsageSummary).toHaveBeenCalledTimes(enabled === true ? 2 : 1)
      expect(mocks.getAccountUsageSummary).toHaveBeenCalledWith({
        start_date: '2026-10-01', end_date: '2026-10-30', timezone: Intl.DateTimeFormat().resolvedOptions().timeZone
      })
      appStore.cachedPublicSettings = { account_share_enabled: false } as PublicSettings
      chart.vm.$emit('dateRangeChange')
      await flushPromises()
      expect(account().exists()).toBe(false)
      expect(mocks.getAccountUsageSummary).toHaveBeenCalledTimes(enabled === true ? 2 : 1)
      expect(mocks.queryUsageLogs).not.toHaveBeenCalled()
      wrapper.unmount()
    }
  )

  it('ignores in-flight account results after sharing is disabled and reenabled', async () => {
    const obsolete = deferred<unknown>()
    const current = deferred<unknown>()
    mocks.getAccountUsageSummary.mockReturnValueOnce(obsolete.promise).mockReturnValueOnce(current.promise)
    const wrapper = mount(DashboardView, { global: { stubs: dataStubs } })
    await flushPromises()
    const appStore = useAppStore()
    appStore.cachedPublicSettings = { account_share_enabled: false } as PublicSettings
    await flushPromises()
    appStore.cachedPublicSettings = { account_share_enabled: true } as PublicSettings
    await flushPromises()
    obsolete.reject(new Error('obsolete failure'))
    await flushPromises()
    expect(mocks.getAccountUsageSummary).toHaveBeenCalledTimes(2)
    const account = wrapper.getComponent({ name: 'UserDashboardAccountUsage' })
    expect(account.props('summary')).toBeNull()
    expect(account.props('loading')).toBe(true)
    current.resolve({ total_accounts: 2 })
    await flushPromises()
    expect(account.props('summary')).toEqual({ total_accounts: 2 })
    expect(account.props('loading')).toBe(false)
    wrapper.unmount()
  })

  it('shows onboarding for unused default key and opens the key page', async () => {
    mocks.getDashboardStats.mockResolvedValue(
      makeStats({
        total_api_keys: 1,
        active_api_keys: 1,
        total_requests: 0
      })
    )

    const onboardingStub = defineComponent({
      name: 'UserApiKeyOnboardingDialog',
      props: {
        show: Boolean,
        hasApiKey: Boolean
      },
      emits: ['create'],
      template: `
        <button
          data-test="onboarding-primary"
          :data-show="String(show)"
          :data-has-api-key="String(hasApiKey)"
          @click="$emit('create')"
        >
          onboarding
        </button>
      `
    })

    const wrapper = mount(DashboardView, {
      global: {
        stubs: {
          ...dataStubs,
          UserDashboardStats: true,
          UserApiKeyOnboardingDialog: onboardingStub
        }
      }
    })

    await flushPromises()

    const onboarding = wrapper.get('[data-test="onboarding-primary"]')
    expect(onboarding.attributes('data-show')).toBe('true')
    expect(onboarding.attributes('data-has-api-key')).toBe('true')

    await onboarding.trigger('click')
    expect(mocks.push).toHaveBeenCalledWith({ path: '/keys' })
    expect(window.localStorage.getItem('sub2api:user-api-key-onboarding:skip:1')).toBeNull()
  })

  it('does not cover a monitor deep link with automatic onboarding', async () => {
    mocks.getDashboardStats.mockResolvedValue(makeStats({ total_requests: 0 }))
    const wrapper = mount(DashboardView, { props: { openChannelStatus: true }, global: { stubs: dataStubs } })
    await flushPromises()
    const dialog = wrapper.getComponent({ name: 'UserApiKeyOnboardingDialog' })
    const download = wrapper.get('a[href="/downloads/luoyeai-windows-x64.exe"]')
    expect(download.attributes('download')).toBe('LuoyeAI-0.9.1-Windows-x64-Setup.exe')
    const androidDownload = wrapper.get('a[href="/downloads/luoyeai-android-arm64.apk"]')
    expect(androidDownload.attributes('download')).toBe('LuoyeAI-0.1.8-Android-arm64.apk')
    expect(androidDownload.text()).toBe('dashboard.guide.androidDownload')
    androidDownload.element.addEventListener('click', e => e.preventDefault(), { once: true })
    await androidDownload.trigger('click')
    expect(dialog.props('show')).toBe(false)
    download.element.addEventListener('click', e => e.preventDefault(), { once: true })
    await download.trigger('click')
    expect(dialog.props('show')).toBe(false)
    await wrapper.get('[data-testid="quick-setup"]').trigger('click')
    expect(dialog.props('show')).toBe(true)
    wrapper.unmount()
  })

  it('can reopen quick setup after a skip and after requests have started', async () => {
    window.localStorage.setItem('sub2api:user-api-key-onboarding:skip:1', String(Date.now()))
    const onboardingStub = defineComponent({
      props: { show: Boolean },
      emits: ['skip'],
      template:
        '<button data-test="setup-state" :data-show="String(show)" @click="$emit(\'skip\')">close</button>'
    })
    const wrapper = mount(DashboardView, {
      global: {
        stubs: {
          ...dataStubs,
          UserApiKeyOnboardingDialog: onboardingStub
        }
      }
    })
    await flushPromises()
    expect(wrapper.get('[data-test="setup-state"]').attributes('data-show')).toBe('false')
    await wrapper.get('[data-testid="quick-setup"]').trigger('click')
    expect(wrapper.get('[data-test="setup-state"]').attributes('data-show')).toBe('true')
    await wrapper.get('[data-test="setup-state"]').trigger('click')
    expect(wrapper.get('[data-test="setup-state"]').attributes('data-show')).toBe('false')
    await wrapper.get('[data-testid="quick-setup"]').trigger('click')
    expect(wrapper.get('[data-test="setup-state"]').attributes('data-show')).toBe('true')
  })

  it('uses the same default seven calendar days and timezone for every range consumer', async () => {
    const wrapper = mount(DashboardView, { global: { stubs: dataStubs } })
    await flushPromises()
    const trendParams = mocks.getDashboardTrend.mock.calls[0][0]
    expect(trendParams.include_model_spend).toBe(1)
    const start = Date.parse(`${trendParams.start_date}T00:00:00Z`)
    const end = Date.parse(`${trendParams.end_date}T00:00:00Z`)
    expect((end - start) / 86400000 + 1).toBe(7)
    expect(trendParams.timezone).toBe(Intl.DateTimeFormat().resolvedOptions().timeZone)
    const expected = {
      start_date: trendParams.start_date,
      end_date: trendParams.end_date,
      timezone: trendParams.timezone
    }
    expect(mocks.getDashboardModels).toHaveBeenCalledWith(expected)
    expect(mocks.getAccountUsageSummary).toHaveBeenCalledWith(expected)
    wrapper.unmount()
  })

  it.each(['success', 'failure'])(
    'ignores late old-range %s for trend, models and shared summaries',
    async (outcome) => {
      const oldTrend = deferred<{ trend: unknown[] }>()
      const oldModels = deferred<{ models: unknown[] }>()
      const oldAccount = deferred<unknown>()
      mocks.getDashboardTrend
        .mockReturnValueOnce(oldTrend.promise)
        .mockResolvedValue({ trend: [{ date: 'latest', requests: 9 }] })
      mocks.getDashboardModels
        .mockReturnValueOnce(oldModels.promise)
        .mockResolvedValue({ models: [{ model: 'latest' }] })
      mocks.getAccountUsageSummary
        .mockReturnValueOnce(oldAccount.promise)
        .mockResolvedValue({ total_accounts: 22 })
      const wrapper = mount(DashboardView, { global: { stubs: dataStubs } })
      await flushPromises()
      const chart = wrapper.getComponent({ name: 'UserDashboardCharts' })
      chart.vm.$emit('update:startDate', '2026-10-01')
      chart.vm.$emit('update:endDate', '2026-10-30')
      chart.vm.$emit('dateRangeChange')
      await flushPromises()
      if (outcome === 'success') {
        oldTrend.resolve({ trend: [{ date: 'obsolete' }] })
        oldModels.resolve({ models: [{ model: 'obsolete' }] })
        oldAccount.resolve({ total_accounts: 1 })
      } else {
        const consoleSpy = vi.spyOn(console, 'error').mockImplementation(() => {})
        oldTrend.reject(new Error('old range failed'))
        oldModels.reject(new Error('old range failed'))
        oldAccount.reject(new Error('old range failed'))
        await flushPromises()
        consoleSpy.mockRestore()
      }
      await flushPromises()
      expect(chart.props('trend')).toEqual([{ date: 'latest', requests: 9 }])
      expect(chart.props('error')).toBe(false)
      expect(chart.props('loading')).toBe(false)
      expect(wrapper.findComponent({ name: 'UserDashboardModels' }).props('models')).toEqual([
        { model: 'latest' }
      ])
      expect(wrapper.findComponent({ name: 'UserDashboardModels' }).props('error')).toBe(false)
      expect(mocks.queryUsageLogs).not.toHaveBeenCalled()
      expect(wrapper.findComponent({ name: 'UserDashboardAccountUsage' }).props('summary')).toEqual(
        { total_accounts: 22 }
      )
      wrapper.unmount()
    }
  )
})
