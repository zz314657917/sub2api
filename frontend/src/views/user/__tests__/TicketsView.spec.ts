import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { reactive } from 'vue'

import TicketsView from '../TicketsView.vue'

const push = vi.fn()
const query = reactive<{ thread?: string }>({})

const { list, get, getDefaultSystemTicket, createMessage, close, markRead } = vi.hoisted(() => ({
  list: vi.fn(),
  get: vi.fn(),
  getDefaultSystemTicket: vi.fn(),
  createMessage: vi.fn(),
  close: vi.fn(),
  markRead: vi.fn(),
}))

const { downloadInvoice, getInvoiceClaimSummary } = vi.hoisted(() => ({
  downloadInvoice: vi.fn(),
  getInvoiceClaimSummary: vi.fn(),
}))

const { showError, showSuccess } = vi.hoisted(() => ({
  showError: vi.fn(),
  showSuccess: vi.fn(),
}))

vi.mock('@/api/tickets', () => ({
  ticketsAPI: {
    list,
    get,
    getDefaultSystemTicket,
    create: vi.fn(),
    createMessage,
    markRead,
    close,
  },
}))

vi.mock('@/api/payment', () => ({
  paymentAPI: {
    downloadInvoice,
    getInvoiceClaimSummary,
  },
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    showError,
    showSuccess,
  }),
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string, params?: { id?: string }) => params?.id ? `${key}:${params.id}` : key,
    }),
  }
})

vi.mock('vue-router', () => ({
  useRouter: () => ({ push }),
  useRoute: () => ({ query }),
}))

vi.mock('@/utils/format', () => ({
  formatDateTime: (value: string) => value,
  formatRelativeTime: (value: string) => value,
}))

function mountView() {
  return mount(TicketsView, {
    global: {
      stubs: {
        AppLayout: { template: '<div><slot /></div>' },
        Icon: { template: '<span />' },
        Pagination: { template: '<div />' },
      },
    },
  })
}

function supportTicket(overrides: Record<string, unknown> = {}) {
  return {
    id: 7,
    user_id: 1,
    title: '支付已确认',
    status: 'pending_user',
    ticket_type: 'support',
    last_message_preview: '管理员回复',
    last_message_at: '2026-06-01T12:00:00Z',
    user_unread_count: 1,
    admin_unread_count: 0,
    created_at: '2026-06-01T11:00:00Z',
    updated_at: '2026-06-01T12:00:00Z',
    ...overrides,
  }
}

function systemTicket(overrides: Record<string, unknown> = {}) {
  return supportTicket({
    id: 3,
    title: '系统通知',
    status: 'open',
    ticket_type: 'system',
    system_key: 'system',
    last_message_preview: '充值已到账',
    ...overrides,
  })
}

enableAutoUnmount(afterEach)

describe('user TicketsView', () => {
  beforeEach(() => {
    delete query.thread
    window.matchMedia = vi.fn().mockReturnValue({
      matches: true,
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
    }) as unknown as typeof window.matchMedia
    list.mockReset().mockResolvedValue({
      items: [
        supportTicket(),
      ],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1,
    })
    getDefaultSystemTicket.mockReset().mockRejectedValue({ status: 404 })
    get.mockReset().mockResolvedValue({
      ticket: supportTicket(),
      messages: [
        {
          id: 1,
          ticket_id: 7,
          sender_type: 'admin',
          sender_user_id: 99,
          content: '管理员回复',
          created_at: '2026-06-01T12:00:00Z',
        },
      ],
    })
    createMessage.mockReset().mockResolvedValue({ ticket: { id: 7 }, messages: [] })
    close.mockReset().mockResolvedValue(undefined)
    markRead.mockReset().mockResolvedValue(undefined)
    downloadInvoice.mockReset().mockResolvedValue({ data: new Blob(['pdf'], { type: 'application/pdf' }) })
    getInvoiceClaimSummary.mockReset().mockResolvedValue({ data: { claimable_count: 0 } })
    push.mockReset()
    showError.mockReset()
    showSuccess.mockReset()
    Object.defineProperty(URL, 'createObjectURL', {
      configurable: true,
      value: vi.fn(() => 'blob:invoice'),
    })
    Object.defineProperty(URL, 'revokeObjectURL', {
      configurable: true,
      value: vi.fn(),
    })
  })

  it('loads tickets and renders the selected conversation', async () => {
    const wrapper = mountView()
    await flushPromises()

    expect(list).toHaveBeenCalledWith(expect.objectContaining({ page: 1, page_size: 20 }))
    expect(get).toHaveBeenCalledWith(7)
    expect(wrapper.text()).toContain('支付已确认')
    expect(wrapper.text()).toContain('管理员回复')
  })

  it('marks an unread conversation as read when opened', async () => {
    const wrapper = mountView()
    await flushPromises()
    await flushPromises()

    expect(markRead).toHaveBeenCalledWith(7)
    expect(wrapper.find('.unread-pill').exists()).toBe(false)
  })

  it('keeps unread list state on mobile until the user opens a conversation', async () => {
    window.matchMedia = vi.fn().mockReturnValue({
      matches: false,
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
    }) as unknown as typeof window.matchMedia

    const wrapper = mountView()
    await flushPromises()

    expect(get).not.toHaveBeenCalled()
    expect(markRead).not.toHaveBeenCalled()
    expect(wrapper.find('.unread-pill').exists()).toBe(true)

    await wrapper.find('.ticket-list-item').trigger('click')
    await flushPromises()
    await flushPromises()

    expect(get).toHaveBeenCalledWith(7)
    expect(markRead).toHaveBeenCalledWith(7)
    expect(wrapper.find('.unread-pill').exists()).toBe(false)
  })

  it('sends a user reply and refreshes detail/list', async () => {
    const wrapper = mountView()
    await flushPromises()

    await wrapper.find('form.border-t textarea').setValue('收到，谢谢')
    await wrapper.find('form.border-t').trigger('submit')
    await flushPromises()

    expect(createMessage).toHaveBeenCalledWith(7, { content: '收到，谢谢' })
    expect(showSuccess).toHaveBeenCalledWith('tickets.sent')
    expect(get).toHaveBeenCalledTimes(2)
    expect(list).toHaveBeenCalledTimes(2)
  })

  it.each([true, false])('opens only the default system thread from a risk alert (desktop=%s)', async desktop => {
    query.thread = 'system'
    vi.mocked(window.matchMedia).mockReturnValue({ matches: desktop } as MediaQueryList)
    list.mockResolvedValue({
      items: [supportTicket(), systemTicket({ id: 9, system_key: 'other' })],
      total: 42, page: 1, page_size: 20, pages: 3,
    })
    getDefaultSystemTicket.mockResolvedValue({ ticket: systemTicket(), messages: [] })
    const wrapper = mountView()
    await flushPromises()
    expect(getDefaultSystemTicket).toHaveBeenCalledTimes(1)
    expect(list).toHaveBeenCalledTimes(1)
    expect(list).toHaveBeenCalledWith(expect.objectContaining({ page: 1, read_only: true }))
    expect(get).not.toHaveBeenCalled()
    expect(markRead.mock.calls).toEqual([[3]])
    expect(wrapper.get('section').classes()).toContain('flex')
    expect(wrapper.get('h2').text()).toBe('系统通知')
  })

  it('does not open or mark a support ticket as read when the system notification is not ready', async () => {
    query.thread = 'system'
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('button[title="tickets.refresh"]').trigger('click')
    await flushPromises()
    expect(get).not.toHaveBeenCalled()
    expect(markRead).not.toHaveBeenCalled()
    expect(getDefaultSystemTicket).toHaveBeenCalledTimes(1)
    expect(showError.mock.calls).toEqual([['keys.riskAlerts.ticketUnavailable']])
  })

  it('reacts to same-page query changes and keeps the deep-linked detail across list refresh', async () => {
    const wrapper = mountView()
    await flushPromises()
    getDefaultSystemTicket.mockResolvedValue({ ticket: systemTicket(), messages: [] })
    query.thread = 'system'
    await flushPromises()
    expect(wrapper.get('h2').text()).toBe('系统通知')
    await wrapper.get('button[title="tickets.refresh"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('h2').text()).toBe('系统通知')
    expect(getDefaultSystemTicket).toHaveBeenCalledTimes(1)
    expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ read_only: true }))
  })

  it('ignores a late deep-link response after the user explicitly opens another conversation', async () => {
    query.thread = 'system'
    let resolveSystem!: (detail: { ticket: ReturnType<typeof systemTicket>; messages: [] }) => void
    getDefaultSystemTicket.mockReturnValue(new Promise(resolve => { resolveSystem = resolve }))
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('.ticket-list-item').trigger('click')
    await flushPromises()
    resolveSystem({ ticket: systemTicket(), messages: [] })
    await flushPromises()
    expect(wrapper.get('h2').text()).toBe('支付已确认')
    expect(markRead.mock.calls).toEqual([[7]])
  })

  it('ignores a late error after removing the system query', async () => {
    query.thread = 'system'
    let rejectSystem!: (error: unknown) => void
    getDefaultSystemTicket.mockReturnValue(new Promise((_, reject) => { rejectSystem = reject }))
    const wrapper = mountView()
    await flushPromises()
    delete query.thread
    await flushPromises()
    rejectSystem({ status: 404 })
    await flushPromises()
    expect(wrapper.find('h2').exists()).toBe(false)
    expect(markRead).not.toHaveBeenCalled()
    expect(showError).not.toHaveBeenCalled()
  })

  it('renders system ticket as pinned read-only conversation', async () => {
    list.mockResolvedValue({
      items: [systemTicket(), supportTicket()],
      total: 2,
      page: 1,
      page_size: 20,
      pages: 1,
    })
    get.mockResolvedValue({
      ticket: systemTicket(),
      messages: [
        {
          id: 2,
          ticket_id: 3,
          sender_type: 'system',
          content: '充值已到账',
          event_type: 'payment_completed',
          event_key: 'payment_completed:order-1',
          metadata: { action_type: 'payment_completed', order_id: 'order-1' },
          created_at: '2026-06-01T12:00:00Z',
        },
      ],
    })

    const wrapper = mountView()
    await flushPromises()

    expect(get).toHaveBeenCalledWith(3)
    expect(wrapper.text()).toContain('系统通知')
    expect(wrapper.text()).toContain('充值已到账')
    expect(wrapper.find('form.border-t').exists()).toBe(false)
    expect(wrapper.text()).toContain('tickets.systemReadOnly')
    expect(wrapper.text()).toContain('tickets.actions.paymentCompleted')

    await wrapper.find('.system-action-link').trigger('click')
    expect(push).toHaveBeenCalledWith('/orders')
  })

  it('downloads issued invoices directly from system ticket messages', async () => {
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => undefined)
    getInvoiceClaimSummary
      .mockResolvedValueOnce({ data: { claimable_count: 1 } })
      .mockResolvedValue({ data: { claimable_count: 0 } })
    list.mockResolvedValue({
      items: [systemTicket()],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1,
    })
    get.mockResolvedValue({
      ticket: systemTicket(),
      messages: [
        {
          id: 4,
          ticket_id: 3,
          sender_type: 'system',
          content: '你的发票已开具。',
          event_type: 'invoice_issued',
          event_key: 'invoice_issued:7',
          metadata: { action_type: 'invoice_issued', invoice_request_id: 7, amount: 1999, currency: 'CNY', invoice_no: 'INV-001', file_name: 'invoice-7.pdf' },
          created_at: '2026-07-01T12:00:00Z',
        },
      ],
    })

    const wrapper = mountView()
    await flushPromises()

    expect(wrapper.text()).toContain('tickets.actions.invoiceIssued')
    expect(wrapper.text()).toContain('tickets.invoiceClaimPending')
    expect(wrapper.text()).toContain('tickets.metadata.invoiceAmount')
    expect(wrapper.text()).toContain('1999 CNY')
    expect(wrapper.text()).toContain('INV-001')
    await wrapper.find('.system-action-link').trigger('click')
    await flushPromises()

    expect(downloadInvoice).toHaveBeenCalledWith(7)
    expect(URL.createObjectURL).toHaveBeenCalled()
    expect(click).toHaveBeenCalled()
    expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:invoice')
    expect(list).toHaveBeenCalledTimes(2)
    expect(wrapper.text()).not.toContain('tickets.invoiceClaimPending')
  })

  it('does not mark non-default system tickets as invoice claim tickets', async () => {
    getInvoiceClaimSummary.mockResolvedValue({ data: { claimable_count: 1 } })
    list.mockResolvedValue({
      items: [systemTicket({ system_key: 'other-system' })],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1,
    })
    get.mockResolvedValue({
      ticket: systemTicket({ system_key: 'other-system' }),
      messages: [],
    })

    const wrapper = mountView()
    await flushPromises()

    expect(wrapper.text()).not.toContain('tickets.invoiceClaimPending')
  })

  it('renders named allowed groups and switches with historical ID fallbacks', async () => {
    list.mockResolvedValue({ items: [systemTicket()], total: 1, pages: 1 })
    const content = '可用分组：增加 Pro，移除 Basic；专属分组：Basic -> Pro。'
    get.mockResolvedValue({
      ticket: systemTicket(),
      messages: [{
        id: 3, sender_type: 'system', event_type: 'group_changed', content,
        metadata: { old_allowed_groups: [1, 3], new_allowed_groups: [2, 3], old_group_id: 1, new_group_id: 2, group_names: { '1': 'Basic', '2': 'Pro' } },
      }, {
        id: 4, sender_type: 'system', event_type: 'group_changed', content: '历史通知',
        metadata: { old_group_id: 9, new_group_id: 0 },
      }],
    })
    const wrapper = mountView()
    await flushPromises()
    const rows = wrapper.findAll('.metadata-row')
    expect(rows.map(row => row.get('dd').text())).toEqual([
      'Basic, tickets.metadata.groupId:3→Pro, tickets.metadata.groupId:3',
      'Basic→Pro',
      'tickets.metadata.groupId:9→tickets.metadata.unbound',
    ])
    expect(wrapper.get('.message-bubble p').text()).toBe(content)
  })

  it('renders group change metadata details for system messages', async () => {
    list.mockResolvedValue({
      items: [systemTicket()],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1,
    })
    get.mockResolvedValue({
      ticket: systemTicket(),
      messages: [
        {
          id: 3,
          ticket_id: 3,
          sender_type: 'system',
          content: '分组「PLUS共享号池」已更新。',
          event_type: 'group_changed',
          event_key: 'group_changed:1:20260601120000',
          metadata: {
            action_type: 'group_changed',
            group_id: 2,
            group_name: 'PLUS共享号池',
            group_rate_changes: [{ group_id: 2, old_rate_multiplier: 0.55, new_rate_multiplier: 0.45 }],
            old_rate_multiplier: 0.06,
            new_rate_multiplier: 0.08,
            old_rpm_limit: 60,
            new_rpm_limit: 120,
          },
          created_at: '2026-06-01T12:00:00Z',
        },
      ],
    })

    const wrapper = mountView()
    await flushPromises()

    expect(wrapper.text()).toContain('tickets.metadata.changeDetails')
    expect(wrapper.text()).toContain('PLUS共享号池 tickets.metadata.groupRate')
    expect(wrapper.text()).toContain('tickets.metadata.rateMultiplier')
    expect(wrapper.text()).toContain('0.06x')
    expect(wrapper.text()).toContain('0.08x')
    expect(wrapper.text()).toContain('tickets.metadata.rpmLimit')
    expect(wrapper.text()).toContain('120')
    expect(wrapper.find('.system-action-link').exists()).toBe(false)
  })
})
