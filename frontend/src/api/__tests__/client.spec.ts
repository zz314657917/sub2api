import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import axios from 'axios'
import type { AxiosInstance } from 'axios'

// 需要在导入 client 之前设置 mock
vi.mock('@/i18n', () => ({
  getLocale: () => 'zh-CN',
}))

describe('API Client', () => {
  let apiClient: AxiosInstance
  let originalNavigatorLocks: PropertyDescriptor | undefined
  let originalWindowLocation: PropertyDescriptor | undefined

  const installLocationMock = (): ReturnType<typeof vi.fn> => {
    let href = 'http://localhost/'
    const setHref = vi.fn((value: string) => {
      href = value
    })
    Object.defineProperty(window, 'location', {
      configurable: true,
      value: {
        get href() { return href },
        set href(value: string) { setHref(value) },
        get pathname() { return '/' },
      },
    })
    return setHref
  }

  beforeEach(async () => {
    localStorage.clear()
    sessionStorage.clear()
    originalNavigatorLocks = Object.getOwnPropertyDescriptor(navigator, 'locks')
    originalWindowLocation = Object.getOwnPropertyDescriptor(window, 'location')
    // 每次测试重新导入以获取干净的模块状态
    vi.resetModules()
    const mod = await import('@/api/client')
    apiClient = mod.apiClient
  })

  afterEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllEnvs()
    if (originalNavigatorLocks) {
      Object.defineProperty(navigator, 'locks', originalNavigatorLocks)
    } else {
      Reflect.deleteProperty(navigator, 'locks')
    }
    if (originalWindowLocation) {
      Object.defineProperty(window, 'location', originalWindowLocation)
    }
  })

  // --- 请求拦截器 ---

  it.each([
    ['17', 17],
    ['0', 0],
    [' 60 ', 60],
    ['61', 61],
    ['0002', 2],
    ['9007199254740992', 9007199254740992],
    [undefined, undefined],
    ['', undefined],
    [' ', undefined],
    ['-1', undefined],
    ['1.5', undefined],
    ['1.0', undefined],
    ['+1', undefined],
    ['1e2', undefined],
    ['0x10', undefined],
    ['NaN', undefined],
    ['Infinity', undefined],
    ['9'.repeat(400), undefined],
    ['Wed, 21 Oct 2026 07:28:00 GMT', undefined],
  ])('UpstreamFive: preserves only finite integer Retry-After delta-seconds (%s)', async (retryAfter, expected) => {
    const adapter = vi.fn().mockRejectedValue({
      response: {
        status: 429,
        data: { code: 'RATE_LIMITED', message: 'Too many requests', metadata: { scope: 'user' } },
        headers: retryAfter === undefined ? {} : new axios.AxiosHeaders({ 'Retry-After': retryAfter }),
      },
      config: { url: '/usage', headers: {} },
    })
    apiClient.defaults.adapter = adapter
    const error = await apiClient.get('/usage').catch((err) => err)
    expect(error).toMatchObject({
      status: 429, code: 'RATE_LIMITED', message: 'Too many requests', metadata: { scope: 'user' },
    })
    expect(error.retry_after_seconds).toBe(expected)
    expect(adapter).toHaveBeenCalledTimes(1)
  })

  it.each([
    [{ 'retry-after': '2' }, 2],
    [{ 'Retry-After': '3' }, 3],
    // Axios normalizes numeric adapter headers to strings before the interceptor.
    [{ 'retry-after': 2 }, 2],
    [{ 'retry-after': ['2', '3'] }, undefined],
    [undefined, undefined],
  ])('UpstreamFive: accepts plain headers and handles absent or invalid header values (%j)', async (headers, expected) => {
    apiClient.defaults.adapter = vi.fn().mockRejectedValue({
      response: { status: 429, data: {}, headers },
      config: { url: '/usage', headers: {} },
    })
    const error = await apiClient.get('/usage').catch((err) => err)
    expect(error.status).toBe(429)
    expect(error.retry_after_seconds).toBe(expected)
  })

  describe('请求拦截器', () => {
    it('规范化相对 API base，避免在回调页拼出相对 v1 路径', async () => {
      vi.resetModules()
      vi.stubEnv('VITE_API_BASE_URL', 'api/v1')

      const mod = await import('@/api/client')

      expect(mod.apiClient.defaults.baseURL).toBe('/api/v1')
      expect(mod.buildApiUrl('/auth/oauth/github/callback?code=abc')).toBe(
        '/api/v1/auth/oauth/github/callback?code=abc'
      )
    })

    it('自动附加 Authorization 头', async () => {
      localStorage.setItem('auth_token', 'my-jwt-token')

      // 拦截实际请求
      const adapter = vi.fn().mockResolvedValue({
        status: 200,
        data: { code: 0, data: {} },
        headers: {},
        config: {},
        statusText: 'OK',
      })
      apiClient.defaults.adapter = adapter

      await apiClient.get('/test')

      const config = adapter.mock.calls[0][0]
      expect(config.headers.get('Authorization')).toBe('Bearer my-jwt-token')
    })

    it('无 token 时不附加 Authorization 头', async () => {
      const adapter = vi.fn().mockResolvedValue({
        status: 200,
        data: { code: 0, data: {} },
        headers: {},
        config: {},
        statusText: 'OK',
      })
      apiClient.defaults.adapter = adapter

      await apiClient.get('/test')

      const config = adapter.mock.calls[0][0]
      expect(config.headers.get('Authorization')).toBeFalsy()
    })

    it('GET 请求自动附加 timezone 参数', async () => {
      const adapter = vi.fn().mockResolvedValue({
        status: 200,
        data: { code: 0, data: {} },
        headers: {},
        config: {},
        statusText: 'OK',
      })
      apiClient.defaults.adapter = adapter

      await apiClient.get('/test')

      const config = adapter.mock.calls[0][0]
      expect(config.params).toHaveProperty('timezone')
    })

    it('annual report GET keeps only the requested year parameter', async () => {
      const adapter = vi.fn().mockResolvedValue({
        status: 200,
        data: { code: 0, data: {} },
        headers: {},
        config: {},
        statusText: 'OK',
      })
      apiClient.defaults.adapter = adapter

      await apiClient.get('/usage/annual-report', { params: { year: 2026 } })

      const config = adapter.mock.calls[0][0]
      expect(config.params).toEqual({ year: 2026 })
    })

    it('POST 请求不附加 timezone 参数', async () => {
      const adapter = vi.fn().mockResolvedValue({
        status: 200,
        data: { code: 0, data: {} },
        headers: {},
        config: {},
        statusText: 'OK',
      })
      apiClient.defaults.adapter = adapter

      await apiClient.post('/test', { foo: 'bar' })

      const config = adapter.mock.calls[0][0]
      expect(config.params?.timezone).toBeUndefined()
    })

    it('请求默认带 withCredentials 以支持跨域 cookie', async () => {
      const adapter = vi.fn().mockResolvedValue({
        status: 200,
        data: { code: 0, data: {} },
        headers: {},
        config: {},
        statusText: 'OK',
      })
      apiClient.defaults.adapter = adapter

      await apiClient.post('/auth/oauth/bind-token')

      const config = adapter.mock.calls[0][0]
      expect(config.withCredentials).toBe(true)
    })
  })

  // --- 响应拦截器 ---

  describe('响应拦截器', () => {
    it('code=0 时解包 data 字段', async () => {
      const adapter = vi.fn().mockResolvedValue({
        status: 200,
        data: { code: 0, data: { name: 'test' }, message: 'ok' },
        headers: {},
        config: {},
        statusText: 'OK',
      })
      apiClient.defaults.adapter = adapter

      const response = await apiClient.get('/test')
      expect(response.data).toEqual({ name: 'test' })
    })

    it('code!=0 时拒绝并返回结构化错误', async () => {
      const adapter = vi.fn().mockResolvedValue({
        status: 200,
        data: { code: 1001, message: '参数错误', data: null },
        headers: {},
        config: {},
        statusText: 'OK',
      })
      apiClient.defaults.adapter = adapter

      await expect(apiClient.get('/test')).rejects.toEqual(
        expect.objectContaining({
          code: 1001,
          message: '参数错误',
        })
      )
    })
  })

  // --- 401 Token 刷新 ---

  describe('401 Token 刷新', () => {
    it('有 refresh_token 时刷新并重试原请求', async () => {
      localStorage.setItem('auth_token', 'expired-token')
      localStorage.setItem('refresh_token', 'refresh-token')
      localStorage.setItem('token_expires_at', String(Date.now() - 1))
      localStorage.setItem('auth_user', JSON.stringify({ id: 7 }))

      const adapter = vi.fn()
        .mockRejectedValueOnce({
          response: {
            status: 401,
            data: { code: 'TOKEN_EXPIRED', message: 'Token expired' },
          },
          config: {
            url: '/test',
            headers: { Authorization: 'Bearer expired-token' },
          },
          code: 'ERR_BAD_REQUEST',
        })
        .mockResolvedValueOnce({
          status: 200,
          data: { code: 0, data: { ok: true } },
          headers: {},
          config: {},
          statusText: 'OK',
        })
      apiClient.defaults.adapter = adapter
      vi.spyOn(axios, 'post').mockResolvedValueOnce({
        data: {
          code: 0,
          message: 'ok',
          data: {
            access_token: 'new-token',
            refresh_token: 'new-refresh-token',
            expires_in: 3600,
            token_type: 'Bearer',
          },
        },
      })

      await expect(apiClient.get('/test')).resolves.toMatchObject({ data: { ok: true } })

      expect(adapter).toHaveBeenCalledTimes(2)
      expect(localStorage.getItem('auth_token')).toBe('new-token')
      expect(localStorage.getItem('refresh_token')).toBe('new-refresh-token')
      expect(adapter.mock.calls[1][0].headers.get('Authorization')).toBe('Bearer new-token')
    })

    it('刷新期间换号时旧请求不会清除新会话', async () => {
      localStorage.setItem('auth_token', 'user-a-access')
      localStorage.setItem('refresh_token', 'user-a-refresh')
      localStorage.setItem('token_expires_at', String(Date.now() - 1))
      localStorage.setItem('auth_user', JSON.stringify({ id: 7 }))
      const setHref = installLocationMock()

      apiClient.defaults.adapter = vi.fn().mockRejectedValueOnce({
        response: {
          status: 401,
          data: { code: 'TOKEN_EXPIRED', message: 'Token expired' },
        },
        config: {
          url: '/test',
          headers: { Authorization: 'Bearer user-a-access' },
        },
        code: 'ERR_BAD_REQUEST',
      })

      let rejectRefresh!: (reason: Error) => void
      vi.spyOn(axios, 'post').mockImplementationOnce(
        () => new Promise((_resolve, reject) => {
          rejectRefresh = reject
        })
      )

      const staleRequest = apiClient.get('/test')
      await vi.waitFor(() => expect(axios.post).toHaveBeenCalledTimes(1))

      localStorage.setItem('auth_token', 'user-b-access')
      localStorage.setItem('refresh_token', 'user-b-refresh')
      localStorage.setItem('token_expires_at', String(Date.now() + 3600_000))
      localStorage.setItem('auth_user', JSON.stringify({ id: 8 }))
      rejectRefresh(new Error('stale refresh failed'))

      await expect(staleRequest).rejects.toMatchObject({ code: 'AUTH_SESSION_CHANGED' })
      expect(localStorage.getItem('auth_token')).toBe('user-b-access')
      expect(localStorage.getItem('refresh_token')).toBe('user-b-refresh')
      expect(localStorage.getItem('auth_user')).toBe(JSON.stringify({ id: 8 }))
      expect(setHref).not.toHaveBeenCalled()
    })

    it('无 refresh_token 时 401 清除 localStorage', async () => {
      localStorage.setItem('auth_token', 'expired-token')
      // 不设置 refresh_token

      const setHref = installLocationMock()

      const adapter = vi.fn().mockRejectedValue({
        response: {
          status: 401,
          data: { code: 'TOKEN_EXPIRED', message: 'Token expired' },
        },
        config: {
          url: '/test',
          headers: { Authorization: 'Bearer expired-token' },
        },
        code: 'ERR_BAD_REQUEST',
      })
      apiClient.defaults.adapter = adapter

      await expect(apiClient.get('/test')).rejects.toBeDefined()

      expect(localStorage.getItem('auth_token')).toBeNull()
      expect(setHref).toHaveBeenCalledWith('/login')
    })

    it.each([
      ['network', undefined, 0],
      ['rate_limited', 429, 429],
      ['server_error', 500, 500],
      ['service_unavailable', 503, 503],
    ])('刷新暂时不可用时保留会话：%s', async (_name, refreshStatus, expectedStatus) => {
      localStorage.setItem('auth_token', 'old-access')
      localStorage.setItem('refresh_token', 'old-refresh')
      localStorage.setItem('auth_user', JSON.stringify({ id: 7 }))
      const expiresAt = String(Date.now() - 1)
      localStorage.setItem('token_expires_at', expiresAt)
      sessionStorage.setItem('keep_me', 'present')
      const setHref = installLocationMock()
      Object.defineProperty(navigator, 'locks', {
        configurable: true,
        value: { request: async (_lock: string, callback: () => Promise<unknown>) => callback() },
      })

      apiClient.defaults.adapter = vi.fn().mockRejectedValue({
        response: { status: 401, data: { code: 'TOKEN_EXPIRED' } },
        config: { url: '/protected', headers: { Authorization: 'Bearer old-access' } },
      })
      const refreshError = new axios.AxiosError('refresh unavailable', 'ERR_NETWORK')
      if (refreshStatus !== undefined) {
        Object.assign(refreshError, { response: { status: refreshStatus, data: { message: 'retry later' } } })
      }
      vi.spyOn(axios, 'post').mockRejectedValueOnce(refreshError)

      await expect(apiClient.get('/protected')).rejects.toMatchObject({
        code: 'TOKEN_REFRESH_UNAVAILABLE',
        status: expectedStatus,
      })
      expect(localStorage.getItem('auth_token')).toBe('old-access')
      expect(localStorage.getItem('refresh_token')).toBe('old-refresh')
      expect(localStorage.getItem('auth_user')).toBe(JSON.stringify({ id: 7 }))
      expect(localStorage.getItem('token_expires_at')).toBe(expiresAt)
      expect(sessionStorage.getItem('keep_me')).toBe('present')
      expect(sessionStorage.getItem('auth_expired')).toBeNull()
      expect(setHref).not.toHaveBeenCalled()
    })

    it.each([401, 403])('刷新返回 %i 时清理无效会话并返回 TOKEN_REFRESH_FAILED', async (refreshStatus) => {
      localStorage.setItem('auth_token', 'old-access')
      localStorage.setItem('refresh_token', 'old-refresh')
      localStorage.setItem('auth_user', JSON.stringify({ id: 7 }))
      localStorage.setItem('token_expires_at', String(Date.now() - 1))
      const setHref = installLocationMock()
      Object.defineProperty(navigator, 'locks', {
        configurable: true,
        value: { request: async (_lock: string, callback: () => Promise<unknown>) => callback() },
      })
      apiClient.defaults.adapter = vi.fn().mockRejectedValue({
        response: { status: 401, data: { code: 'TOKEN_EXPIRED' } },
        config: { url: '/protected', headers: { Authorization: 'Bearer old-access' } },
      })
      const refreshError = new axios.AxiosError('refresh rejected', 'ERR_BAD_REQUEST')
      Object.assign(refreshError, { response: { status: refreshStatus, data: {} } })
      vi.spyOn(axios, 'post').mockRejectedValueOnce(refreshError)

      await expect(apiClient.get('/protected')).rejects.toMatchObject({ code: 'TOKEN_REFRESH_FAILED' })
      expect(localStorage.getItem('auth_token')).toBeNull()
      expect(localStorage.getItem('refresh_token')).toBeNull()
      expect(localStorage.getItem('auth_user')).toBeNull()
      expect(localStorage.getItem('token_expires_at')).toBeNull()
      expect(sessionStorage.getItem('auth_expired')).toBe('1')
      expect(setHref).toHaveBeenCalledWith('/login')
    })

    it('刷新响应格式错误时清理无效会话并返回 TOKEN_REFRESH_FAILED', async () => {
      localStorage.setItem('auth_token', 'old-access')
      localStorage.setItem('refresh_token', 'old-refresh')
      localStorage.setItem('auth_user', JSON.stringify({ id: 7 }))
      localStorage.setItem('token_expires_at', String(Date.now() - 1))
      const setHref = installLocationMock()
      Object.defineProperty(navigator, 'locks', {
        configurable: true,
        value: { request: async (_lock: string, callback: () => Promise<unknown>) => callback() },
      })
      apiClient.defaults.adapter = vi.fn().mockRejectedValue({
        response: { status: 401, data: { code: 'TOKEN_EXPIRED' } },
        config: { url: '/protected', headers: { Authorization: 'Bearer old-access' } },
      })
      vi.spyOn(axios, 'post').mockResolvedValueOnce({ data: { code: 0, data: null } })

      await expect(apiClient.get('/protected')).rejects.toMatchObject({ code: 'TOKEN_REFRESH_FAILED' })
      expect(localStorage.getItem('auth_token')).toBeNull()
      expect(localStorage.getItem('refresh_token')).toBeNull()
      expect(localStorage.getItem('auth_user')).toBeNull()
      expect(localStorage.getItem('token_expires_at')).toBeNull()
      expect(setHref).toHaveBeenCalledWith('/login')
    })

    it('切换会话后的 Axios 网络刷新失败优先返回 AUTH_SESSION_CHANGED 并保留新会话', async () => {
      localStorage.setItem('auth_token', 'user-a-access')
      localStorage.setItem('refresh_token', 'user-a-refresh')
      localStorage.setItem('auth_user', JSON.stringify({ id: 7 }))
      localStorage.setItem('token_expires_at', String(Date.now() - 1))
      const setHref = installLocationMock()
      Object.defineProperty(navigator, 'locks', {
        configurable: true,
        value: { request: async (_lock: string, callback: () => Promise<unknown>) => callback() },
      })
      apiClient.defaults.adapter = vi.fn().mockRejectedValue({
        response: { status: 401, data: { code: 'TOKEN_EXPIRED' } },
        config: { url: '/protected', headers: { Authorization: 'Bearer user-a-access' } },
      })
      let rejectRefresh!: (error: Error) => void
      vi.spyOn(axios, 'post').mockImplementationOnce(() => new Promise((_resolve, reject) => { rejectRefresh = reject }))

      const request = apiClient.get('/protected')
      await vi.waitFor(() => expect(axios.post).toHaveBeenCalledTimes(1))
      localStorage.setItem('auth_token', 'user-b-access')
      localStorage.setItem('refresh_token', 'user-b-refresh')
      localStorage.setItem('auth_user', JSON.stringify({ id: 8 }))
      const newExpiresAt = String(Date.now() + 3600_000)
      localStorage.setItem('token_expires_at', newExpiresAt)
      rejectRefresh(new axios.AxiosError('offline', 'ERR_NETWORK'))

      await expect(request).rejects.toMatchObject({ code: 'AUTH_SESSION_CHANGED', status: 401 })
      expect(localStorage.getItem('auth_token')).toBe('user-b-access')
      expect(localStorage.getItem('refresh_token')).toBe('user-b-refresh')
      expect(localStorage.getItem('auth_user')).toBe(JSON.stringify({ id: 8 }))
      expect(localStorage.getItem('token_expires_at')).toBe(newExpiresAt)
      expect(sessionStorage.getItem('auth_expired')).toBeNull()
      expect(setHref).not.toHaveBeenCalled()
    })
  })

  // --- 网络错误 ---

  describe('网络错误', () => {
    it('网络错误返回 status 0 的错误', async () => {
      const adapter = vi.fn().mockRejectedValue({
        code: 'ERR_NETWORK',
        message: 'Network Error',
        config: { url: '/test' },
        // 没有 response
      })
      apiClient.defaults.adapter = adapter

      await expect(apiClient.get('/test')).rejects.toEqual(
        expect.objectContaining({
          status: 0,
          message: 'Network error. Please check your connection.',
        })
      )
    })
  })

  // --- 请求取消 ---

  describe('请求取消', () => {
    it('取消的请求保持原始取消错误', async () => {
      const source = axios.CancelToken.source()

      const adapter = vi.fn().mockRejectedValue(
        new axios.Cancel('Operation canceled')
      )
      apiClient.defaults.adapter = adapter

      await expect(
        apiClient.get('/test', { cancelToken: source.token })
      ).rejects.toBeDefined()
    })
  })
})
