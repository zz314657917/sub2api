import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import DesktopAuthorizeView from '../DesktopAuthorizeView.vue'

const fixture = vi.hoisted(() => ({
  post: vi.fn(),
  query: {
    client_id: 'luoyeai-desktop', response_type: 'code', code_challenge_method: 'S256',
    code_challenge: 'A'.repeat(43), state: 's'.repeat(32),
    scope: undefined as string | undefined,
    redirect_uri: 'http://127.0.0.1:52701/luoyeai/callback'
  }
}))
vi.mock('@/api/client', () => ({ apiClient: { post: fixture.post } }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ user: { email: 'fixture@example.invalid' } }) }))
vi.mock('vue-router', () => ({ useRoute: () => ({ query: fixture.query }) }))

afterEach(() => { vi.unstubAllGlobals(); fixture.post.mockReset() })
function render() {
  const replace = vi.fn()
  vi.stubGlobal('location', { origin: 'https://ai.3zapi.com', replace })
  return { wrapper: mount(DesktopAuthorizeView), replace }
}
describe('desktop browser consent', () => {
  it('requires a click and returns only code and state to loopback', async () => {
    const code = `dsc_${'a'.repeat(43)}`
    fixture.post.mockResolvedValue({ data: { code, state: fixture.query.state, access_token: 'must-not-leave-site' } })
    const { wrapper, replace } = render()
    expect(wrapper.text()).toContain('fixture@example.invalid')
    expect(fixture.post).not.toHaveBeenCalled()
    await wrapper.get('button').trigger('click')
    expect(fixture.post).toHaveBeenCalledWith('/api/v1/desktop/authorize', fixture.query, { baseURL: 'https://ai.3zapi.com' })
    expect(replace).toHaveBeenCalledWith(`${fixture.query.redirect_uri}?state=${fixture.query.state}&code=${code}`)
    wrapper.unmount()
  })
  it('discloses the requested account summary and submits it only on approval', async () => {
    fixture.query.scope = 'account-summary:read'
    try {
      const { wrapper } = render()
      for (const label of ['账户积分', '当前并发数', '并发上限', '网站时区', 'tokens', '请求数']) expect(wrapper.text()).toContain(label)
      expect(fixture.post).not.toHaveBeenCalled()
      await wrapper.get('button').trigger('click')
      expect(fixture.post).toHaveBeenCalledWith('/api/v1/desktop/authorize', expect.objectContaining({ scope: 'account-summary:read' }), { baseURL: 'https://ai.3zapi.com' })
      wrapper.unmount()
    } finally { fixture.query.scope = undefined }
  })
  it.each([
    ['model-key:provision', '登录并配置模型', 'model-key:provision'],
    ['model-key:provision', '只登录', undefined],
    ['model-key:provision account-summary:read', '登录并配置模型', 'account-summary:read model-key:provision'],
    ['account-summary:read model-key:provision', '只登录', 'account-summary:read']
  ])('grants only the permissions selected for %s / %s', async (scope, choice, approved) => {
    fixture.query.scope = scope
    try {
      const code = `dsc_${'a'.repeat(43)}`
      fixture.post.mockResolvedValue({ data: { code, state: fixture.query.state, key: 'not-for-callback' } })
      const { wrapper, replace } = render()
      expect(wrapper.text()).toContain('消耗当前账号的额度')
      expect(wrapper.text().includes('账户积分')).toBe(scope?.includes('account-summary:read'))
      expect(fixture.post).not.toHaveBeenCalled()
      await wrapper.findAll('button').find(b => b.text() === choice)!.trigger('click')
      const sent = fixture.post.mock.calls[0][1]
      if (approved) expect(sent.scope).toBe(approved)
      else expect(sent).not.toHaveProperty('scope')
      expect(replace).toHaveBeenCalledWith(`${fixture.query.redirect_uri}?state=${fixture.query.state}&code=${code}`)
      wrapper.unmount()
    } finally { fixture.query.scope = undefined }
  })
  it.each(['unknown', 'model-key:provision model-key:provision', 'profile model-key:provision', 'account-summary:read  model-key:provision', ' model-key:provision'])('does not offer approval for invalid scope %s', (invalidScope) => {
    fixture.query.scope = invalidScope
    try {
      const { wrapper } = render()
      expect(wrapper.find('button').exists()).toBe(false)
      expect(fixture.post).not.toHaveBeenCalled()
      wrapper.unmount()
    } finally { fixture.query.scope = undefined }
  })
  it('rejects without requesting a code', async () => {
    const { wrapper, replace } = render()
    await wrapper.findAll('button')[1].trigger('click')
    expect(fixture.post).not.toHaveBeenCalled()
    expect(replace).toHaveBeenCalledWith(`${fixture.query.redirect_uri}?state=${fixture.query.state}&error=access_denied`)
    wrapper.unmount()
  })
  it('rejects noncanonical S256 challenges before consent', () => {
    const old = fixture.query.code_challenge
    try {
      fixture.query.code_challenge = 'A'.repeat(42) + 'B'
      const { wrapper } = render()
      expect(wrapper.find('button').exists()).toBe(false)
      wrapper.unmount()
    } finally { fixture.query.code_challenge = old }
  })
  it('does not offer approval or cancellation redirects for invalid callbacks', () => {
    const old = fixture.query.redirect_uri
    try {
      fixture.query.redirect_uri += '?target=invalid'
      const { wrapper, replace } = render()
      expect(wrapper.find('button').exists()).toBe(false)
      expect(replace).not.toHaveBeenCalled()
      expect(fixture.post).not.toHaveBeenCalled()
      wrapper.unmount()
    } finally { fixture.query.redirect_uri = old }
  })
})
