import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, shallowMount } from '@vue/test-utils'
import HomeView from '../views/HomeView.vue'

const state = vi.hoisted(() => ({
  path: '/home',
  auth: { isAuthenticated: false, isAdmin: false, user: { username: 'QA', balance: 17 }, checkAuth: vi.fn(), refreshUser: vi.fn().mockResolvedValue(undefined) },
  app: { cachedPublicSettings: { api_base_url: '', home_content: '', registration_enabled: true, home_announcement_text: '', home_announcement_url: '' }, publicSettingsLoaded: true },
  stats: vi.fn().mockResolvedValue({ total_tokens: 1234, total_requests: 56, total_actual_cost: 7.8 }), copy: vi.fn()
}))
vi.mock('@/stores', () => ({ useAuthStore: () => state.auth, useAppStore: () => state.app }))
vi.mock('@/views/auth/LoginView.vue', () => ({ default: { name: 'LoginView', template: '<form />' } }))
vi.mock('@/views/auth/RegisterView.vue', () => ({ default: { name: 'RegisterView', template: '<form />' } }))
vi.mock('../views/public/components/PublicTopNav.vue', () => ({ default: { template: '<nav />' } }))
vi.mock('../views/public/components/PublicRevealBackdrop.vue', () => ({ default: { template: '<div />' } }))
vi.mock('vue-router', () => ({ useRoute: () => ({ path: state.path }) }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('@/api/usage', () => ({ usageAPI: { getDashboardStats: state.stats } }))
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({ copied: false, copyToClipboard: state.copy }) }))

const wrappers: ReturnType<typeof shallowMount>[] = []
function render(loggedIn = false, admin = false, authMode: 'login' | 'register' = 'register') {
  state.auth.isAuthenticated = loggedIn
  state.auth.isAdmin = admin
  const wrapper = shallowMount(HomeView, {
    props: { authMode }, global: { stubs: { AuthAccessPanel: false, RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' } } }
  })
  wrappers.push(wrapper)
  return wrapper
}
beforeEach(() => {
  vi.clearAllMocks(); state.path = '/home'
  Object.assign(state.app.cachedPublicSettings, { api_base_url: '', home_content: '', registration_enabled: true, home_announcement_text: '', home_announcement_url: '' })
})
afterEach(() => wrappers.splice(0).forEach(wrapper => wrapper.unmount()))

describe('homepage account and public settings', () => {
  it('keeps guest access inline, does not call private stats, and expands auth on request', async () => {
    const w = render()
    expect(w.find('.home-account-column').exists()).toBe(false)
    expect(w.get('#home-auth-panel').classes()).not.toContain('is-mobile-open')
    await w.get('.home-mimo-actions button').trigger('click')
    expect(w.get('#home-auth-panel').classes()).toContain('is-mobile-open')
    expect(state.stats).not.toHaveBeenCalled()
    expect(w.find('.home-announcement').exists()).toBe(false)
  })

  it.each([false, true])('shows account statistics and correct workspace links (admin=%s)', async admin => {
    const w = render(true, admin); await flushPromises()
    const card = w.get('.home-account-workbench')
    expect(card.get('.home-account-user-chip').text()).toBe('QA')
    expect(card.get('.home-account-balance-card strong').text()).toBe('✪ 17.00')
    expect(card.findAll('.home-account-stat-card strong').map(n => n.text())).toEqual(['1,234', '56', '✪ 7.80'])
    expect(card.findAll('a').map(link => link.attributes('href'))).toEqual(['/purchase', admin ? '/admin/dashboard' : '/dashboard'])
    expect(w.find('#home-auth-panel').exists()).toBe(false)
    expect(w.find('.home-mimo-actions a, .home-mimo-actions button').exists()).toBe(false)
    expect(state.stats).toHaveBeenCalledOnce()
  })

  it.each([['https://example.test/v1/', 'https://example.test/v1'], ['/gateway/', `${window.location.origin}/gateway`], ['', window.location.origin]])('displays and copies exactly the configured API entry: %s', async (input, expected) => {
    state.app.cachedPublicSettings.api_base_url = input
    const w = render()
    expect(w.get('.home-command-pill code').text()).toBe(expected)
    await w.get('.home-command-pill').trigger('click')
    expect(state.copy).toHaveBeenCalledWith(expected, 'home.apiEntryCopied')
  })

  it.each([['#faq', 'a'], ['https://example.test/news', 'a'], ['invalid:news', 'span']])('restricts announcement links: %s', (url, tag) => {
    Object.assign(state.app.cachedPublicSettings, { home_announcement_text: 'News', home_announcement_url: url })
    const node = render().get('.home-announcement')
    expect(node.element.tagName.toLowerCase()).toBe(tag)
    expect(node.attributes('href')).toBe(tag === 'a' ? url : undefined)
  })

  it('does not invite registration when disabled, including a direct register URL', () => {
    state.app.cachedPublicSettings.registration_enabled = false
    state.path = '/register'
    const w = render()
    expect(w.findComponent({ name: 'LoginView' }).exists()).toBe(true)
    expect(w.findComponent({ name: 'RegisterView' }).exists()).toBe(false)
    expect(w.findAll('[role="tab"]').some(tab => tab.text() === 'auth.signUp')).toBe(false)
    expect(w.get('.home-mimo-actions button').text()).toBe('home.login')
    expect(state.stats).not.toHaveBeenCalled()
  })

  it('keeps dashboard links usable when the account metrics fail', async () => {
    const log = vi.spyOn(console, 'error').mockImplementation(() => {})
    try {
      state.stats.mockRejectedValueOnce(new Error('stats unavailable'))
      const w = render(true); await flushPromises()
      expect(w.get('.home-account-workbench-state.is-error').text()).toBe('home.accountWorkbench.loadFailed')
      expect(w.get('.home-account-workbench-link.is-dashboard').attributes('href')).toBe('/dashboard')
    } finally { log.mockRestore() }
  })

  it.each(['<p>Configured home</p>', 'https://example.test/home'])('renders custom HTML or URL separately and does not fetch workspace stats', content => {
    state.app.cachedPublicSettings.home_content = content
    const w = render(true)
    expect(w.find('.home-page-root').exists()).toBe(false)
    if (content.startsWith('https:')) expect(w.get('iframe').attributes('src')).toBe(content)
    else expect(w.get('p').text()).toBe('Configured home')
    expect(state.stats).not.toHaveBeenCalled()
  })

  it.each([['/login', 'login'], ['/register', 'register']] as const)('keeps %s accessible even with a configured custom home', (route, mode) => {
    state.path = route; state.app.cachedPublicSettings.home_content = '<p>Configured home</p>'
    const w = render(false, false, mode)
    expect(w.get('#home-auth-panel').classes()).toContain('is-mobile-open')
    expect(w.getComponent({ name: 'AuthAccessPanel' }).props('initialMode')).toBe(mode)
  })
})
