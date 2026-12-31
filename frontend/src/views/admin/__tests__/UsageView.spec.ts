import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent, ref } from 'vue'
import { saveAs } from 'file-saver'
import * as XLSX from 'xlsx'

import UsageView from '../UsageView.vue'

const { list, exportList, listErrorLogs, getStats, getSnapshotV2, getModelStats, getById, aoaToSheet, sheetAddAoa, routeQuery } = vi.hoisted(() => {
  vi.stubGlobal('localStorage', {
    getItem: vi.fn(() => null),
    setItem: vi.fn(),
    removeItem: vi.fn(),
  })

  return {
    list: vi.fn(),
    exportList: vi.fn(),
    listErrorLogs: vi.fn(),
    getStats: vi.fn(),
    getSnapshotV2: vi.fn(),
    getModelStats: vi.fn(),
    getById: vi.fn(),
    aoaToSheet: vi.fn(),
    sheetAddAoa: vi.fn(),
    routeQuery: {} as Record<string, string>,
  }
})

const messages: Record<string, string> = {
  'admin.dashboard.timeRange': 'Time Range',
  'admin.dashboard.day': 'Day',
  'admin.dashboard.hour': 'Hour',
  'admin.usage.failedToLoadUser': 'Failed to load user',
  'usage.latency': 'Latency Health',
  'common.yes': 'Yes',
  'common.no': 'No',
}

const formatLocalDate = (date: Date): string => {
  const year = date.getFullYear()
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  return `${year}-${month}-${day}`
}

vi.mock('@/api/admin', () => ({
  adminAPI: {
    usage: {
      list,
      getStats,
    },
    dashboard: {
      getSnapshotV2,
      getModelStats,
    },
    users: {
      getById,
    },
  },
}))

vi.mock('@/api/admin/usage', () => ({
  adminUsageAPI: {
    list: exportList,
  },
}))

vi.mock('file-saver', () => ({
  saveAs: vi.fn(),
}))

vi.mock('xlsx', () => ({
  utils: {
    aoa_to_sheet: aoaToSheet.mockImplementation(() => ({})),
    sheet_add_aoa: sheetAddAoa,
    book_new: vi.fn(() => ({})),
    book_append_sheet: vi.fn(),
  },
  write: vi.fn(() => new Uint8Array()),
}))

vi.mock('@/api/admin/ops', () => ({
  listErrorLogs,
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    showError: vi.fn(),
    showWarning: vi.fn(),
    showSuccess: vi.fn(),
    showInfo: vi.fn(),
  }),
}))

vi.mock('@/utils/format', () => ({
  formatReasoningEffort: (value: string | null | undefined) => value ?? '-',
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => messages[key] ?? key,
    }),
  }
})

vi.mock('vue-router', () => ({
  useRoute: () => ({
    query: routeQuery
  })
}))

const AppLayoutStub = { template: '<div><slot /></div>' }
const UsageFiltersStub = defineComponent({
  emits: ['change'],
  setup(_, { expose }) {
    const userKeyword = ref('')
    let userSearchRevision = 0
    const setUserKeyword = (email: string) => {
      userKeyword.value = email
    }
    const simulateUserInput = (email: string) => {
      userSearchRevision += 1
      userKeyword.value = email
    }
    expose({
      getUserSearchRevision: () => userSearchRevision,
      setUserKeyword,
      simulateUserInput,
    })
    return { userKeyword }
  },
  template: '<div data-test="usage-filter-surface"><span data-test="user-filter-label">{{ userKeyword }}</span><slot name="after-reset" /></div>',
})
const UsageTableStub = {
  props: ['columns'],
  template: '<div data-test="usage-columns">{{ columns.map((column) => column.key).join(",") }}</div>',
}
const ModelDistributionChartStub = {
  props: ['metric'],
  emits: ['update:metric'],
  template: `
    <div data-test="model-chart">
      <span class="metric">{{ metric }}</span>
      <button class="switch-metric" @click="$emit('update:metric', 'actual_cost')">switch</button>
    </div>
  `,
}
const GroupDistributionChartStub = {
  props: ['metric'],
  emits: ['update:metric'],
  template: `
    <div data-test="group-chart">
      <span class="metric">{{ metric }}</span>
      <button class="switch-metric" @click="$emit('update:metric', 'actual_cost')">switch</button>
    </div>
  `,
}
const OpsErrorLogTableStub = defineComponent({
  props: ['rows', 'total', 'loading', 'page', 'pageSize', 'visibleColumnKeys'],
  emits: ['sort', 'openErrorDetail', 'userClick', 'update:page', 'update:pageSize'],
  template: `
    <div data-test="ops-error-table">
      <button data-test="sort-errors" @click="$emit('sort', 'status_code', 'asc')">sort</button>
      <button data-test="open-error" @click="$emit('openErrorDetail', 77)">open</button>
    </div>
  `,
})
const UserTokenRankingStub = defineComponent({
  props: ['startDate', 'endDate', 'filters', 'model'],
  emits: ['select-user'],
  setup(_, { expose }) {
    expose({ reload: vi.fn() })
  },
  template: '<button data-test="ranking-row" @click="$emit(\'select-user\', 9, \'ranked@test.com\')">ranked</button>',
})

const mountRouteFilteredUsageView = () => mount(UsageView, {
  global: {
    stubs: {
      AppLayout: AppLayoutStub,
      UsageStatsCards: true,
      UsageFilters: UsageFiltersStub,
      UsageTable: true,
      UsageExportProgress: true,
      UsageCleanupDialog: true,
      UserBalanceHistoryModal: true,
      Pagination: true,
      Select: true,
      DateRangePicker: true,
      Icon: true,
      TokenUsageTrend: true,
      ModelDistributionChart: true,
      GroupDistributionChart: true,
      EndpointDistributionChart: true,
      OpsErrorLogTable: OpsErrorLogTableStub,
      OpsErrorDetailModal: true,
      UserTokenRanking: UserTokenRankingStub,
    },
  },
})

describe('admin UsageView route filters', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    Object.keys(routeQuery).forEach((key) => delete routeQuery[key])
    list.mockReset().mockResolvedValue({ items: [], total: 0, pages: 0 })
    exportList.mockReset()
    listErrorLogs.mockReset().mockResolvedValue({ items: [], total: 0, pages: 0 })
    getStats.mockReset().mockResolvedValue({
      total_requests: 0,
      total_input_tokens: 0,
      total_output_tokens: 0,
      total_cache_tokens: 0,
      total_tokens: 0,
      total_cost: 0,
      total_actual_cost: 0,
      average_duration_ms: 0,
    })
    getSnapshotV2.mockReset().mockResolvedValue({ trend: [], models: [], groups: [] })
    getModelStats.mockReset().mockResolvedValue({ models: [] })
    getById.mockReset()
  })

  afterEach(() => {
    Object.keys(routeQuery).forEach((key) => delete routeQuery[key])
    vi.useRealTimers()
  })

  it('shows the routed user email while applying user_id to usage requests', async () => {
    routeQuery.user_id = '42'
    getById.mockResolvedValue({ id: 42, email: 'route-user@test.com' })

    const wrapper = mountRouteFilteredUsageView()
    await flushPromises()

    expect(getById).toHaveBeenCalledWith(42)
    expect(list).toHaveBeenCalledWith(expect.objectContaining({ user_id: 42 }), expect.anything())
    expect(wrapper.get('[data-test="user-filter-label"]').text()).toBe('route-user@test.com')
  })

  it('shows the routed user ID when its label lookup fails', async () => {
    routeQuery.user_id = '42'
    getById.mockRejectedValue(new Error('lookup failed'))

    const wrapper = mountRouteFilteredUsageView()
    await flushPromises()

    expect(wrapper.get('[data-test="user-filter-label"]').text()).toBe('42')
  })

  it('does not overwrite newer user input after the routed user lookup completes', async () => {
    routeQuery.user_id = '42'
    let resolveLookup!: (user: { id: number; email: string }) => void
    getById.mockReturnValue(new Promise((resolve) => { resolveLookup = resolve }))

    const wrapper = mountRouteFilteredUsageView()
    await wrapper.vm.$nextTick()
    ;(wrapper.findComponent(UsageFiltersStub).vm as any).simulateUserInput('new-search@test.com')

    resolveLookup({ id: 42, email: 'route-user@test.com' })
    await flushPromises()

    expect((wrapper.vm as any).filters.user_id).toBe(42)
    expect(wrapper.get('[data-test="user-filter-label"]').text()).toBe('new-search@test.com')
  })
})

describe('admin UsageView distribution metric toggles', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    list.mockReset()
    getStats.mockReset()
    getSnapshotV2.mockReset()
    getModelStats.mockReset()
    getById.mockReset()
    Object.keys(routeQuery).forEach((key) => delete routeQuery[key])

    list.mockResolvedValue({
      items: [],
      total: 0,
      pages: 0,
    })
    getStats.mockResolvedValue({
      total_requests: 0,
      total_input_tokens: 0,
      total_output_tokens: 0,
      total_cache_tokens: 0,
      total_tokens: 0,
      total_cost: 0,
      total_actual_cost: 0,
      average_duration_ms: 0,
    })
    getSnapshotV2.mockResolvedValue({
      trend: [],
      models: [],
      groups: [],
    })
    getModelStats.mockResolvedValue({ models: [] })
  })

  afterEach(() => {
    Object.keys(routeQuery).forEach((key) => delete routeQuery[key])
    vi.useRealTimers()
  })

  it('keeps model and group metric toggles independent without refetching chart data', async () => {
    const wrapper = mount(UsageView, {
      global: {
        stubs: {
          AppLayout: AppLayoutStub,
          UsageStatsCards: true,
          UsageFilters: UsageFiltersStub,
          UsageTable: UsageTableStub,
          UsageExportProgress: true,
          UsageCleanupDialog: true,
          UserBalanceHistoryModal: true,
          Pagination: true,
          Select: true,
          DateRangePicker: true,
          Icon: true,
          TokenUsageTrend: true,
          ModelDistributionChart: ModelDistributionChartStub,
          GroupDistributionChart: GroupDistributionChartStub,
          OpsErrorLogTable: OpsErrorLogTableStub,
          OpsErrorDetailModal: true,
          UserTokenRanking: UserTokenRankingStub,
        },
      },
    })

    vi.advanceTimersByTime(120)
    await flushPromises()

    const usageColumns = wrapper.find('[data-test="usage-columns"]').text()
    expect(usageColumns).toContain('latency')
    expect(usageColumns).toContain('tokens')
    expect(usageColumns).not.toContain('cache_read')
    expect(usageColumns).not.toContain('first_token')
    expect(usageColumns).not.toContain('duration')

    expect(getSnapshotV2).toHaveBeenCalledTimes(1)
    const now = new Date()
    const yesterday = new Date(now.getTime() - 24 * 60 * 60 * 1000)
    expect(getSnapshotV2).toHaveBeenCalledWith(expect.objectContaining({
      start_date: formatLocalDate(yesterday),
      end_date: formatLocalDate(now),
      granularity: 'hour'
    }))

    const modelChart = wrapper.find('[data-test="model-chart"]')
    const groupChart = wrapper.find('[data-test="group-chart"]')

    expect(modelChart.find('.metric').text()).toBe('tokens')
    expect(groupChart.find('.metric').text()).toBe('tokens')

    await modelChart.find('.switch-metric').trigger('click')
    await flushPromises()

    expect(modelChart.find('.metric').text()).toBe('actual_cost')
    expect(groupChart.find('.metric').text()).toBe('tokens')
    expect(getSnapshotV2).toHaveBeenCalledTimes(1)

    await groupChart.find('.switch-metric').trigger('click')
    await flushPromises()

    expect(modelChart.find('.metric').text()).toBe('actual_cost')
    expect(groupChart.find('.metric').text()).toBe('actual_cost')
    expect(getSnapshotV2).toHaveBeenCalledTimes(1)
  })

  it('elevates the filter surface only while the column settings menu is open', async () => {
    const wrapper = mount(UsageView, {
      global: {
        stubs: {
          AppLayout: AppLayoutStub,
          UsageStatsCards: true,
          UsageFilters: UsageFiltersStub,
          UsageTable: UsageTableStub,
          UsageExportProgress: true,
          UsageCleanupDialog: true,
          UserBalanceHistoryModal: true,
          Pagination: true,
          Select: true,
          DateRangePicker: true,
          Icon: true,
          TokenUsageTrend: true,
          ModelDistributionChart: ModelDistributionChartStub,
          GroupDistributionChart: GroupDistributionChartStub,
          OpsErrorLogTable: OpsErrorLogTableStub,
          OpsErrorDetailModal: true,
          UserTokenRanking: UserTokenRankingStub,
        },
      },
    })

    vi.advanceTimersByTime(120)
    await flushPromises()

    const filterSurface = wrapper.get('[data-test="usage-filter-surface"]')
    expect(filterSurface.classes()).not.toContain('z-[221]')

    await wrapper.get('[data-test="usage-column-settings"]').trigger('click')
    expect(filterSurface.classes()).toContain('z-[221]')

    await wrapper.get('[data-test="usage-column-settings"]').trigger('click')
    expect(filterSurface.classes()).not.toContain('z-[221]')
  })

  it('exports requested, sent, response, and mismatch audit fields without false or null assertions', async () => {
    exportList.mockResolvedValue({
      total: 3,
      items: [
        { created_at: '2026-09-17T00:00:00Z', model: 'gpt-5.2', upstream_model: 'gpt-5.2-latest', upstream_response_model: 'gpt-5.3', upstream_model_mismatch: true },
        { created_at: '2026-09-17T00:01:00Z', model: 'gpt-5.2', upstream_model: null, upstream_response_model: null, upstream_model_mismatch: false },
        { created_at: '2026-09-17T00:02:00Z', model: 'gpt-5.2', upstream_model: null, upstream_response_model: null, upstream_model_mismatch: null },
      ],
    })
    const wrapper = mountRouteFilteredUsageView()
    await flushPromises()

    await (wrapper.vm as any).exportToExcel()

    expect(aoaToSheet).toHaveBeenCalledTimes(1)
    expect(sheetAddAoa).toHaveBeenCalledTimes(1)
    const header = aoaToSheet.mock.calls[0][0][0] as string[]
    const rows = sheetAddAoa.mock.calls[0][1] as unknown[][]
    const firstRow = rows[0]
    const secondRow = rows[1]
    const thirdRow = rows[2]
    const requestedIndex = header.indexOf('usage.requestedModel')
    const sentIndex = header.indexOf('usage.sentModel')
    const responseIndex = header.indexOf('usage.responseModel')
    const mismatchIndex = header.indexOf('usage.responseModelMismatch')

    expect([requestedIndex, sentIndex, responseIndex, mismatchIndex]).not.toContain(-1)
    expect(firstRow[requestedIndex]).toBe('gpt-5.2')
    expect(firstRow[sentIndex]).toBe('gpt-5.2-latest')
    expect(firstRow[responseIndex]).toBe('gpt-5.3')
    expect(firstRow[mismatchIndex]).toBe('Yes')
    expect(secondRow[sentIndex]).toBe('gpt-5.2')
    expect(secondRow[responseIndex]).toBe('')
    expect(secondRow[mismatchIndex]).toBe('No')
    expect(thirdRow[responseIndex]).toBe('')
    expect(thirdRow[mismatchIndex]).toBe('')
    expect(XLSX.write).toHaveBeenCalledWith(expect.anything(), {
      bookType: 'xlsx', type: 'buffer', compression: true,
    })
    expect(saveAs).toHaveBeenCalledWith(expect.any(Blob), expect.stringMatching(/^usage_.*_to_.*\.xlsx$/))
    expect(vi.mocked(saveAs).mock.calls.at(-1)?.[0]).toHaveProperty(
      'type', 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet'
    )
  })

  it('exports a readable compressed workbook with the real SheetJS writer', async () => {
    const actual = await vi.importActual<typeof import('xlsx')>('xlsx')
    const createSheet = aoaToSheet.getMockImplementation()!
    const writeMock = vi.mocked(XLSX.write)
    const bookMock = vi.mocked(XLSX.utils.book_new)
    const appendMock = vi.mocked(XLSX.utils.book_append_sheet)
    aoaToSheet.mockImplementation(actual.utils.aoa_to_sheet)
    sheetAddAoa.mockImplementation(actual.utils.sheet_add_aoa)
    writeMock.mockImplementation(actual.write)
    bookMock.mockImplementation(actual.utils.book_new)
    appendMock.mockImplementation(actual.utils.book_append_sheet)
    const wrapper = mountRouteFilteredUsageView()
    try {
      exportList.mockResolvedValueOnce({
        total: 1,
        items: [{ model: 'requested-model', upstream_model: 'sent-model', upstream_response_model: 'actual-model', upstream_model_mismatch: true, total_cost: 0.01 }],
      })
      await flushPromises()
      await (wrapper.vm as any).exportToExcel()
      const [blob] = vi.mocked(saveAs).mock.calls.at(-1)!
      vi.useRealTimers() // jsdom FileReader schedules its read on the real event loop.
      const bytes = await new Promise<Uint8Array>((resolve, reject) => {
        const reader = new FileReader()
        reader.onload = () => resolve(new Uint8Array(reader.result as ArrayBuffer))
        reader.onerror = reject
        reader.readAsArrayBuffer(blob as Blob)
      })
      expect(Array.from(bytes.slice(0, 4))).toEqual([0x50, 0x4b, 0x03, 0x04])
      expect(Array.from(bytes.slice(8, 10))).toEqual([8, 0]) // ZIP deflate
      const book = actual.read(bytes, { type: 'array' })
      expect(book.SheetNames).toEqual(['Usage'])
      expect(actual.utils.sheet_to_json(book.Sheets.Usage!)).toEqual([expect.objectContaining({
        'usage.requestedModel': 'requested-model',
        'usage.sentModel': 'sent-model',
        'usage.responseModel': 'actual-model',
        'usage.responseModelMismatch': 'Yes',
      })])
    } finally {
      wrapper.unmount()
      aoaToSheet.mockImplementation(createSheet)
      sheetAddAoa.mockReset()
      writeMock.mockImplementation(() => new Uint8Array())
      bookMock.mockImplementation(() => ({} as XLSX.WorkBook))
      appendMock.mockReset()
    }
  })

  it('propagates response-model mismatch filtering to list, stats, model charts, and snapshots', async () => {
    const wrapper = mountRouteFilteredUsageView()
    await flushPromises()
    ;(wrapper.vm as any).filters.upstream_model_mismatch = false
    ;(wrapper.vm as any).applyFilters()
    await flushPromises()

    expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ upstream_model_mismatch: false }), expect.anything())
    expect(getStats).toHaveBeenLastCalledWith(expect.objectContaining({ upstream_model_mismatch: false }))
    expect(getModelStats).toHaveBeenLastCalledWith(expect.objectContaining({ upstream_model_mismatch: false, model_source: 'requested' }))
    vi.advanceTimersByTime(120)
    await flushPromises()
    expect(getSnapshotV2).toHaveBeenLastCalledWith(expect.objectContaining({ upstream_model_mismatch: false }))
  })
})

describe('admin UsageView detail tabs', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    Object.keys(routeQuery).forEach((key) => delete routeQuery[key])
    list.mockReset().mockResolvedValue({ items: [], total: 0, pages: 0 })
    listErrorLogs.mockReset().mockResolvedValue({ items: [], total: 0, pages: 0 })
    getStats.mockReset().mockResolvedValue({ total_requests: 0, total_tokens: 0 })
    getSnapshotV2.mockReset().mockResolvedValue({ trend: [], groups: [] })
    getModelStats.mockReset().mockResolvedValue({ models: [] })
    getById.mockReset().mockResolvedValue({ id: 9, email: 'ranked@test.com' })
  })

  afterEach(() => {
    vi.clearAllTimers()
    vi.useRealTimers()
  })

  it.each([
    { hidden: ['tokens'], visible: true },
    { hidden: ['cache_read'], visible: true },
    { hidden: ['tokens', 'cache_read'], visible: false },
  ])('migrates the combined column from hidden columns $hidden', async ({ hidden, visible }) => {
    vi.mocked(localStorage.getItem).mockImplementation(key =>
      key === 'usage-hidden-columns' ? JSON.stringify([...hidden, 'user_agent']) : null
    )
    try {
      const wrapper = mountRouteFilteredUsageView()
      await flushPromises()
      const columns = (wrapper.vm as any).visibleColumns.map((column: { key: string }) => column.key)
      expect(columns.includes('tokens')).toBe(visible)
      expect(columns).not.toContain('cache_read')
      expect(columns).not.toContain('user_agent')
      expect(localStorage.setItem).toHaveBeenCalledWith('usage-hidden-columns:v2', expect.any(String))
    } finally {
      vi.mocked(localStorage.getItem).mockImplementation(() => null)
    }
  })

  it('keeps the combined column hidden after saving the new settings', async () => {
    vi.mocked(localStorage.getItem).mockImplementation(key =>
      key === 'usage-hidden-columns:v2' ? '["tokens","user_agent"]' : null
    )
    try {
      const wrapper = mountRouteFilteredUsageView()
      await flushPromises()
      expect((wrapper.vm as any).visibleColumns.map((column: { key: string }) => column.key)).not.toContain('tokens')
    } finally {
      vi.mocked(localStorage.getItem).mockImplementation(() => null)
    }
  })

  it('loads errors lazily and propagates server-side sorting', async () => {
    const wrapper = mountRouteFilteredUsageView()
    await flushPromises()
    expect(listErrorLogs).not.toHaveBeenCalled()

    const tabs = wrapper.findAll('[data-testid="usage-detail-tab"]')
    await tabs[1].trigger('click')
    await flushPromises()

    expect(listErrorLogs).toHaveBeenCalledWith(expect.objectContaining({
      page: 1,
      page_size: expect.any(Number),
      view: 'all',
      sort_by: 'created_at',
      sort_order: 'desc',
    }))

    await wrapper.get('[data-test="sort-errors"]').trigger('click')
    await flushPromises()
    expect(listErrorLogs).toHaveBeenLastCalledWith(expect.objectContaining({
      sort_by: 'status_code',
      sort_order: 'asc',
    }))
  })

  it('mounts ranking lazily and drills a ranked user into usage details', async () => {
    const wrapper = mountRouteFilteredUsageView()
    await flushPromises()
    expect(wrapper.find('[data-test="ranking-row"]').exists()).toBe(false)

    const tabs = wrapper.findAll('[data-testid="usage-detail-tab"]')
    await tabs[2].trigger('click')
    await wrapper.get('[data-test="ranking-row"]').trigger('click')
    await flushPromises()

    expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ user_id: 9 }), expect.anything())
    expect(wrapper.get('[data-test="user-filter-label"]').text()).toBe('ranked@test.com')
    expect(tabs[0].attributes('aria-selected')).toBe('true')
  })
})
