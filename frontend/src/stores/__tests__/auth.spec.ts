import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { setActivePinia, createPinia } from 'pinia'
import { useAuthStore } from '@/stores/auth'

// Mock authAPI
const mockLogin = vi.fn()
const mockLogin2FA = vi.fn()
const mockLogout = vi.fn()
const mockGetCurrentUser = vi.fn()
const mockRegister = vi.fn()
const mockRefreshToken = vi.fn()

vi.mock('@/api', () => ({
  authAPI: {
    login: (...args: any[]) => mockLogin(...args),
    login2FA: (...args: any[]) => mockLogin2FA(...args),
    logout: (...args: any[]) => mockLogout(...args),
    getCurrentUser: (...args: any[]) => mockGetCurrentUser(...args),
    register: (...args: any[]) => mockRegister(...args),
    refreshToken: (...args: any[]) => mockRefreshToken(...args),
  },
  isTotp2FARequired: (response: any) => response?.requires_2fa === true,
}))

const fakeUser = {
  id: 1,
  username: 'testuser',
  email: 'test@example.com',
  role: 'user' as const,
  balance: 100,
  concurrency: 5,
  status: 'active' as const,
  allowed_groups: null,
  created_at: '2024-01-01',
  updated_at: '2024-01-01',
}

const fakeAdminUser = {
  ...fakeUser,
  id: 2,
  username: 'admin',
  email: 'admin@example.com',
  role: 'admin' as const,
}

const fakeAuthResponse = {
  access_token: 'test-token-123',
  refresh_token: 'refresh-token-456',
  expires_in: 3600,
  token_type: 'Bearer',
  user: { ...fakeUser },
}

function delayedProfile() {
  type Profile = {
    data: (typeof fakeUser | typeof fakeAdminUser) & { run_mode?: 'standard' | 'simple' }
    config?: { headers: { Authorization: string } }
  }
  let resolve!: (profile: Profile) => void
  let reject!: (error: unknown) => void
  mockGetCurrentUser.mockReturnValueOnce(new Promise<Profile>((ok, fail) => {
    resolve = ok
    reject = fail
  }))
  return { resolve, reject }
}

describe('useAuthStore', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
    vi.useFakeTimers()
    vi.clearAllMocks()
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  // --- login ---

  describe('login', () => {
    it('成功登录后设置 token 和 user', async () => {
      mockLogin.mockResolvedValue(fakeAuthResponse)
      const store = useAuthStore()

      await store.login({ email: 'test@example.com', password: '123456' })

      expect(store.token).toBe('test-token-123')
      expect(store.user).toEqual(fakeUser)
      expect(store.isAuthenticated).toBe(true)
      expect(localStorage.getItem('auth_token')).toBe('test-token-123')
      expect(localStorage.getItem('auth_user')).toBe(JSON.stringify(fakeUser))
    })

    it('登录失败时清除状态并抛出错误', async () => {
      mockLogin.mockRejectedValue(new Error('Invalid credentials'))
      const store = useAuthStore()

      await expect(store.login({ email: 'test@example.com', password: 'wrong' })).rejects.toThrow(
        'Invalid credentials'
      )

      expect(store.token).toBeNull()
      expect(store.user).toBeNull()
      expect(store.isAuthenticated).toBe(false)
    })

    it('需要 2FA 时返回响应但不设置认证状态', async () => {
      const twoFAResponse = { requires_2fa: true, temp_token: 'temp-123' }
      mockLogin.mockResolvedValue(twoFAResponse)
      const store = useAuthStore()

      const result = await store.login({ email: 'test@example.com', password: '123456' })

      expect(result).toEqual(twoFAResponse)
      expect(store.token).toBeNull()
      expect(store.isAuthenticated).toBe(false)
    })
  })

  // --- login2FA ---

  describe('login2FA', () => {
    it('2FA 验证成功后设置认证状态', async () => {
      mockLogin2FA.mockResolvedValue(fakeAuthResponse)
      const store = useAuthStore()

      const user = await store.login2FA('temp-123', '654321')

      expect(store.token).toBe('test-token-123')
      expect(store.user).toEqual(fakeUser)
      expect(user).toEqual(fakeUser)
      expect(mockLogin2FA).toHaveBeenCalledWith({
        temp_token: 'temp-123',
        totp_code: '654321',
      })
    })

    it('2FA 验证失败时清除状态并抛出错误', async () => {
      mockLogin2FA.mockRejectedValue(new Error('Invalid TOTP'))
      const store = useAuthStore()

      await expect(store.login2FA('temp-123', '000000')).rejects.toThrow('Invalid TOTP')
      expect(store.token).toBeNull()
      expect(store.isAuthenticated).toBe(false)
    })
  })

  it('applies current proactive credential rotation without changing the account', async () => {
    mockLogin.mockResolvedValue(fakeAuthResponse)
    mockRefreshToken.mockImplementationOnce(async () => {
      localStorage.setItem('auth_token', 'rotated')
      localStorage.setItem('refresh_token', 'rotated-refresh')
      return { access_token: 'rotated', refresh_token: 'rotated-refresh', expires_in: 3600 }
    })
    const store = useAuthStore()
    await store.login({ email: fakeUser.email, password: '123456' })
    await vi.advanceTimersByTimeAsync(3_480_000)
    expect(mockRefreshToken).toHaveBeenCalledTimes(1)
    expect(store.token).toBe('rotated')
    expect(store.user).toEqual(fakeUser)
  })

  it('ignores proactive credential rotation returning after a new login', async () => {
    mockLogin.mockResolvedValue(fakeAuthResponse)
    let resolve!: (value: { access_token: string; refresh_token: string; expires_in: number }) => void
    mockRefreshToken.mockReturnValueOnce(new Promise((ok) => { resolve = ok }))
    const store = useAuthStore()
    await store.login({ email: fakeUser.email, password: '123456' })
    await vi.advanceTimersByTimeAsync(3_480_000)
    expect(mockRefreshToken).toHaveBeenCalledTimes(1)
    mockLogin.mockResolvedValue({ ...fakeAuthResponse, user: fakeAdminUser })
    await store.login({ email: fakeAdminUser.email, password: '123456' })
    const expiry = localStorage.getItem('token_expires_at')
    resolve({ access_token: 'old-session-rotated', refresh_token: 'old-session-refresh', expires_in: 1800 })
    await Promise.resolve()
    expect(store.user).toEqual(fakeAdminUser)
    expect(store.token).toBe(fakeAuthResponse.access_token)
    expect(localStorage.getItem('token_expires_at')).toBe(expiry)
  })

  // --- logout ---

  describe('logout', () => {
    it('注销后清除所有状态和 localStorage', async () => {
      mockLogin.mockResolvedValue(fakeAuthResponse)
      mockLogout.mockResolvedValue(undefined)
      const store = useAuthStore()

      // 先登录
      await store.login({ email: 'test@example.com', password: '123456' })
      expect(store.isAuthenticated).toBe(true)

      // 注销
      await store.logout()

      expect(store.token).toBeNull()
      expect(store.user).toBeNull()
      expect(store.isAuthenticated).toBe(false)
      expect(localStorage.getItem('auth_token')).toBeNull()
      expect(localStorage.getItem('auth_user')).toBeNull()
      expect(localStorage.getItem('refresh_token')).toBeNull()
      expect(localStorage.getItem('token_expires_at')).toBeNull()
    })
  })

  // --- checkAuth ---

  describe('checkAuth', () => {
    it('从 localStorage 恢复持久化状态', () => {
      localStorage.setItem('auth_token', 'saved-token')
      localStorage.setItem('auth_user', JSON.stringify(fakeUser))

      // Mock refreshUser (getCurrentUser) 防止后台刷新报错
      mockGetCurrentUser.mockResolvedValue({ data: fakeUser })

      const store = useAuthStore()
      store.checkAuth()

      expect(store.token).toBe('saved-token')
      expect(store.user).toEqual(fakeUser)
      expect(store.isAuthenticated).toBe(true)
    })

    it('localStorage 无数据时保持未认证状态', () => {
      const store = useAuthStore()
      store.checkAuth()

      expect(store.token).toBeNull()
      expect(store.user).toBeNull()
      expect(store.isAuthenticated).toBe(false)
    })

    it('localStorage 中用户数据损坏时清除状态', () => {
      localStorage.setItem('auth_token', 'saved-token')
      localStorage.setItem('auth_user', 'invalid-json{{{')

      const store = useAuthStore()
      store.checkAuth()

      expect(store.token).toBeNull()
      expect(store.user).toBeNull()
      expect(localStorage.getItem('auth_token')).toBeNull()
    })

    it('恢复 refresh token 和过期时间', () => {
      const futureTs = String(Date.now() + 3600_000)
      localStorage.setItem('auth_token', 'saved-token')
      localStorage.setItem('auth_user', JSON.stringify(fakeUser))
      localStorage.setItem('refresh_token', 'saved-refresh')
      localStorage.setItem('token_expires_at', futureTs)

      mockGetCurrentUser.mockResolvedValue({ data: fakeUser })

      const store = useAuthStore()
      store.checkAuth()

      expect(store.isAuthenticated).toBe(true)
    })

    it('恢复持久化 pending auth session', () => {
      localStorage.setItem(
        'pending_auth_session',
        JSON.stringify({
          token: 'pending-token',
          token_field: 'pending_auth_token',
          provider: 'wechat',
          redirect: '/profile',
        })
      )

      const store = useAuthStore()
      store.checkAuth()

      expect(store.hasPendingAuthSession).toBe(true)
      expect(store.pendingAuthSession).toEqual({
        token: 'pending-token',
        token_field: 'pending_auth_token',
        provider: 'wechat',
        redirect: '/profile',
      })
    })
  })

  describe('pending auth session', () => {
    it('persists and clears pending auth session state', () => {
      const store = useAuthStore()

      store.setPendingAuthSession({
        token: 'pending-token',
        token_field: 'pending_auth_token',
        provider: 'wechat',
        redirect: '/profile',
      })

      expect(store.hasPendingAuthSession).toBe(true)
      expect(JSON.parse(localStorage.getItem('pending_auth_session') || 'null')).toEqual({
        token: 'pending-token',
        token_field: 'pending_auth_token',
        provider: 'wechat',
        redirect: '/profile',
      })

      store.clearPendingAuthSession()

      expect(store.hasPendingAuthSession).toBe(false)
      expect(localStorage.getItem('pending_auth_session')).toBeNull()
    })

    it('restores a persisted pending oauth session without requiring a token value', () => {
      const firstStore = useAuthStore()

      firstStore.setPendingAuthSession({
        token: '',
        token_field: 'pending_oauth_token',
        provider: 'oidc',
        redirect: '/welcome',
        adoption_required: true,
        suggested_display_name: 'OIDC Nick'
      })

      setActivePinia(createPinia())
      const restoredStore = useAuthStore()
      restoredStore.checkAuth()

      expect(restoredStore.isAuthenticated).toBe(false)
      expect(restoredStore.hasPendingAuthSession).toBe(true)
      expect(restoredStore.pendingAuthSession).toEqual({
        token: '',
        token_field: 'pending_oauth_token',
        provider: 'oidc',
        redirect: '/welcome',
        adoption_required: true,
        suggested_display_name: 'OIDC Nick',
        suggested_avatar_url: undefined
      })
    })

    it('preserves pending auth session when registration fails', async () => {
      const store = useAuthStore()
      store.setPendingAuthSession({
        token: 'pending-token',
        token_field: 'pending_auth_token',
        provider: 'oidc',
        redirect: '/register',
      })
      mockRegister.mockRejectedValue(new Error('Register failed'))

      await expect(
        store.register({ email: 'user@example.com', password: 'secret-123' })
      ).rejects.toThrow('Register failed')

      expect(store.hasPendingAuthSession).toBe(true)
      expect(store.pendingAuthSession).toEqual({
        token: 'pending-token',
        token_field: 'pending_auth_token',
        provider: 'oidc',
        redirect: '/register',
      })
    })
  })

  // --- isAdmin ---

  describe('isAdmin', () => {
    it('管理员用户返回 true', async () => {
      const adminResponse = { ...fakeAuthResponse, user: { ...fakeAdminUser } }
      mockLogin.mockResolvedValue(adminResponse)
      const store = useAuthStore()

      await store.login({ email: 'admin@example.com', password: '123456' })

      expect(store.isAdmin).toBe(true)
    })

    it('普通用户返回 false', async () => {
      mockLogin.mockResolvedValue(fakeAuthResponse)
      const store = useAuthStore()

      await store.login({ email: 'test@example.com', password: '123456' })

      expect(store.isAdmin).toBe(false)
    })

    it('未登录时返回 false', () => {
      const store = useAuthStore()
      expect(store.isAdmin).toBe(false)
    })
  })

  // --- refreshUser ---

  describe('refreshUser', () => {
    it('保留充值后应用的余额、模式和缓存，不接受晚到的定时刷新', async () => {
      mockLogin.mockResolvedValue(fakeAuthResponse)
      const store = useAuthStore()
      await store.login({ email: fakeUser.email, password: '123456' })
      const profile = delayedProfile()
      await vi.advanceTimersByTimeAsync(60_000)
      expect(mockGetCurrentUser).toHaveBeenCalledTimes(1)
      const paid = { ...fakeUser, balance: 120 }
      mockGetCurrentUser.mockResolvedValueOnce({ data: { ...paid, run_mode: 'standard' } })
      await store.refreshUser()
      profile.resolve({ data: { ...fakeUser, run_mode: 'simple' } })
      await Promise.resolve()
      expect(store.user).toEqual(paid)
      expect(store.isSimpleMode).toBe(false)
      expect(JSON.parse(localStorage.getItem('auth_user')!)).toEqual(paid)
    })

    it('较新的刷新失败时仍可应用较旧的成功数据', async () => {
      mockLogin.mockResolvedValue(fakeAuthResponse)
      const store = useAuthStore()
      await store.login({ email: fakeUser.email, password: '123456' })
      const profile = delayedProfile()
      const old = store.refreshUser()
      mockGetCurrentUser.mockRejectedValueOnce({ status: 503 })
      await expect(store.refreshUser()).rejects.toMatchObject({ status: 503 })
      profile.resolve({ data: { ...fakeUser, balance: 88 } })
      expect(await old).toMatchObject({ balance: 88 })
      expect(store.user?.balance).toBe(88)
    })

    it('忽略旧请求的 401，当前请求的 401 仍会清除本地会话', async () => {
      mockLogin.mockResolvedValue(fakeAuthResponse)
      const store = useAuthStore()
      await store.login({ email: fakeUser.email, password: '123456' })
      const profile = delayedProfile()
      const old = store.refreshUser()
      await store.refreshUser()
      profile.reject({ status: 401 })
      await expect(old).rejects.toMatchObject({ status: 401 })
      expect(store.isAuthenticated).toBe(true)
      mockGetCurrentUser.mockRejectedValueOnce({ status: 401 })
      await expect(store.refreshUser()).rejects.toMatchObject({ status: 401 })
      expect(store.isAuthenticated).toBe(false)
      expect(localStorage.getItem('auth_user')).toBeNull()
    })

    it('退出后的旧资料响应不能重新建立会话', async () => {
      mockLogin.mockResolvedValue(fakeAuthResponse)
      const store = useAuthStore()
      await store.login({ email: fakeUser.email, password: '123456' })
      const profile = delayedProfile()
      const old = store.refreshUser()
      await store.logout()
      profile.resolve({ data: fakeUser })
      await expect(old).rejects.toMatchObject({ code: 'AUTH_SESSION_CHANGED' })
      expect(store.user).toBeNull()
      expect(localStorage.getItem('auth_user')).toBeNull()
    })

    it.each(['success', '401'])('新登录不被旧 OAuth 恢复的 %s 覆盖，即使令牌字面相同', async (outcome) => {
      const profile = delayedProfile()
      const store = useAuthStore()
      const old = store.setToken(fakeAuthResponse.access_token)
      mockLogin.mockResolvedValue({ ...fakeAuthResponse, user: fakeAdminUser })
      await store.login({ email: fakeAdminUser.email, password: '123456' })
      if (outcome === '401') profile.reject({ status: 401 })
      else profile.resolve({ data: fakeUser })
      await expect(old).rejects.toBeDefined()
      expect(store.user).toEqual(fakeAdminUser)
      expect(localStorage.getItem('auth_token')).toBe(fakeAuthResponse.access_token)
    })

    it.each(['rotated', 'old-token', 'other-user'])('保留资料请求 Authorization 归属：%s', async (outcome) => {
      mockLogin.mockResolvedValue(fakeAuthResponse)
      const store = useAuthStore()
      await store.login({ email: fakeUser.email, password: '123456' })
      const profile = delayedProfile()
      const old = store.refreshUser()
      localStorage.setItem('auth_token', 'new-access')
      const owner = outcome === 'other-user' ? fakeAdminUser : fakeUser
      localStorage.setItem('auth_user', JSON.stringify(owner))
      profile.resolve({
        data: { ...owner, balance: 125 },
        config: { headers: { Authorization: `Bearer ${outcome === 'old-token' ? fakeAuthResponse.access_token : 'new-access'}` } }
      })
      if (outcome === 'rotated') {
        expect(await old).toMatchObject({ balance: 125 })
      } else {
        await expect(old).rejects.toMatchObject({ code: 'AUTH_SESSION_CHANGED' })
        expect(JSON.parse(localStorage.getItem('auth_user')!)).toEqual(owner)
      }
    })

    it('刷新用户数据并更新 localStorage', async () => {
      mockLogin.mockResolvedValue(fakeAuthResponse)
      const store = useAuthStore()
      await store.login({ email: 'test@example.com', password: '123456' })

      const updatedUser = { ...fakeUser, username: 'updated-name' }
      mockGetCurrentUser.mockResolvedValue({ data: updatedUser })

      const result = await store.refreshUser()

      expect(result).toEqual(updatedUser)
      expect(store.user).toEqual(updatedUser)
      expect(JSON.parse(localStorage.getItem('auth_user')!)).toEqual(updatedUser)
    })

    it('未认证时抛出错误', async () => {
      const store = useAuthStore()
      await expect(store.refreshUser()).rejects.toThrow('Not authenticated')
    })
  })

  // --- isSimpleMode ---

  describe('isSimpleMode', () => {
    it('run_mode 为 simple 时返回 true', async () => {
      const simpleResponse = {
        ...fakeAuthResponse,
        user: { ...fakeUser, run_mode: 'simple' as const },
      }
      mockLogin.mockResolvedValue(simpleResponse)
      const store = useAuthStore()

      await store.login({ email: 'test@example.com', password: '123456' })

      expect(store.isSimpleMode).toBe(true)
    })

    it('默认为 standard 模式', () => {
      const store = useAuthStore()
      expect(store.isSimpleMode).toBe(false)
    })
  })
})
