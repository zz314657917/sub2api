import { flushPromises, shallowMount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import OpsErrorDetailModal from '../OpsErrorDetailModal.vue'

const api = vi.hoisted(() => ({
  getRequestErrorDetail: vi.fn(),
  getUpstreamErrorDetail: vi.fn(),
  listRequestErrorUpstreamErrors: vi.fn(),
}))
vi.mock('@/api/admin/ops', () => ({ opsAPI: api }))
vi.mock('@/stores', () => ({ useAppStore: () => ({ showError: vi.fn() }) }))
vi.mock('vue-i18n', async (importOriginal) => ({
  ...(await importOriginal<typeof import('vue-i18n')>()),
  useI18n: () => ({ t: (key: string) => key }),
}))

const provider = {
  id: 2,
  created_at: '2026-11-20T00:00:00Z',
  phase: 'upstream',
  type: 'upstream_error',
  error_owner: 'provider',
  status_code: 400,
  upstream_status_code: 400,
  account_id: 7,
  account_name: 'provider-account',
  account_notes: 'provider-note',
  user_id: 42,
  user_email: 'requester@example.test',
}

async function render(kind: 'request' | 'upstream', detail: Partial<typeof provider>) {
  const get = kind === 'request' ? api.getRequestErrorDetail : api.getUpstreamErrorDetail
  get.mockResolvedValue(detail)
  const wrapper = shallowMount(OpsErrorDetailModal, {
    props: { show: true, errorId: 2, errorType: kind },
    global: { stubs: { BaseDialog: { template: '<div><slot /></div>' }, Icon: true } },
  })
  await flushPromises()
  const summary = Object.fromEntries(wrapper.findAll('.grid > div').map((field) => {
    const label = field.element.firstElementChild?.textContent?.trim()
    return [label, field.element.lastElementChild?.textContent?.replace(/\s+/g, ' ').trim()]
  }))
  wrapper.unmount()
  expect(get).toHaveBeenCalledWith(2)
  return summary
}

const user = 'admin.ops.errorDetail.user'
const account = 'admin.ops.errorDetail.account'

describe('OpsErrorDetailModal requester and account summary', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    api.listRequestErrorUpstreamErrors.mockResolvedValue({ items: [] })
  })

  it('shows the requester email and provider account for a request error', async () => {
    const summary = await render('request', provider)
    expect(summary[user]).toBe('requester@example.test')
    expect(summary[account]).toBe('provider-account (#7) provider-note')
    expect(api.listRequestErrorUpstreamErrors).toHaveBeenCalledOnce()
    expect(api.getUpstreamErrorDetail).not.toHaveBeenCalled()
  })

  it('falls back to requester and account IDs, preserving notes', async () => {
    const summary = await render('request', { ...provider, user_email: '', account_name: '' })
    expect(summary[user]).toBe('42')
    expect(summary[account]).toBe('7 provider-note')
  })

  it('shows a named provider even without an account ID and hides a missing requester', async () => {
    const summary = await render('request', { ...provider, user_email: '', user_id: undefined, account_id: undefined, account_notes: '' })
    expect(summary[user]).toBeUndefined()
    expect(summary[account]).toBe('provider-account')
  })

  it('keeps ordinary request details user-only', async () => {
    const summary = await render('request', { ...provider, phase: 'request', error_owner: 'client' })
    expect(summary[user]).toBe('requester@example.test')
    expect(summary[account]).toBeUndefined()
  })

  it('keeps upstream-only details account-only without fetching request data', async () => {
    const summary = await render('upstream', provider)
    expect(summary[account]).toBe('provider-account (#7) provider-note')
    expect(summary[user]).toBeUndefined()
    expect(api.listRequestErrorUpstreamErrors).not.toHaveBeenCalled()
    expect(api.getRequestErrorDetail).not.toHaveBeenCalled()
  })
})
