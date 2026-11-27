<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'
import { apiClient } from '@/api/client'
import { useAuthStore } from '@/stores/auth'

const route = useRoute()
const auth = useAuthStore()
const pending = ref(false)
const error = ref('')
const summaryScope = 'account-summary:read'
const modelKeyScope = 'model-key:provision'
const request = computed(() => {
  const { client_id, response_type, redirect_uri, code_challenge, code_challenge_method, state } = route.query
  if (window.self !== window.top || client_id !== 'luoyeai-desktop' || response_type !== 'code' ||
    code_challenge_method !== 'S256' || typeof code_challenge !== 'string' || !/^[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048]$/.test(code_challenge) ||
    typeof state !== 'string' || !/^[\w-]{22,128}$/.test(state) || typeof redirect_uri !== 'string') return null
  const port = Number(/^http:\/\/127\.0\.0\.1:(\d{4,5})\/luoyeai\/callback$/.exec(redirect_uri)?.[1])
  if (!Number.isInteger(port) || port < 1024 || port > 65535 || redirect_uri !== `http://127.0.0.1:${port}/luoyeai/callback`) return null
  const scope = route.query.scope
  if (scope !== undefined && typeof scope !== 'string') return null
  const scopes = scope === undefined ? [] : scope.split(' ')
  if (scopes.some(s => s !== summaryScope && s !== modelKeyScope) || new Set(scopes).size !== scopes.length) return null
  return { params: { client_id, redirect_uri, response_type, code_challenge, code_challenge_method, state }, summary: scopes.includes(summaryScope), modelKey: scopes.includes(modelKeyScope) }
})

async function decide(choice: 'login' | 'model' | 'deny') {
  const req = request.value
  if (!req || pending.value) return
  pending.value = true
  error.value = ''
  const callback = new URL(req.params.redirect_uri)
  callback.searchParams.set('state', req.params.state)
  try {
    if (choice !== 'deny') {
      const scope = [req.summary && summaryScope, req.modelKey && choice === 'model' && modelKeyScope].filter(Boolean).join(' ')
      const params = { ...req.params, ...(scope ? { scope } : {}) }
      const { data } = await apiClient.post<{code: string; state: string}>('/api/v1/desktop/authorize', params, { baseURL: window.location.origin })
      if (data?.state !== req.params.state || !/^dsc_[A-Za-z0-9_-]{43}$/.test(data.code)) throw new Error('Invalid response')
      callback.searchParams.set('code', data.code)
    } else {
      callback.searchParams.set('error', 'access_denied')
    }
    window.location.replace(callback.href)
  } catch {
    error.value = '授权未完成，请返回桌面端重新发起登录。'
    pending.value = false
  }
}
</script>

<template>
  <main class="mx-auto mt-16 max-w-lg space-y-5 rounded-xl border p-6">
    <h1 class="text-xl font-bold">授权落叶 AI 桌面端</h1>
    <template v-if="request">
      <p>当前账号：{{ auth.user?.email || auth.user?.username }}</p>
      <p>登录后，桌面端可以查看你的基本资料、阅读你可见的公告并标记已读，但不会获得网站登录凭据或管理权限。</p>
      <p v-if="request.summary">登录还将允许桌面端查看你的账户积分、当前并发数和并发上限，以及按网站时区统计的今日 tokens 和请求数。</p>
      <p v-if="request.modelKey">选择「登录并配置模型」后，桌面端可以领取专用模型密钥。通过这把密钥调用模型会消耗当前账号的额度；你可以在网站的密钥管理中单独停用它。选择「只登录」不会授予领取密钥的权限。</p>
      <p>仅当你刚刚在本机桌面端发起登录时才同意。</p>
      <div class="flex flex-wrap gap-4">
        <button v-if="request.modelKey" type="button" class="btn btn-primary" :disabled="pending" @click="decide('model')">登录并配置模型</button>
        <button type="button" class="btn" :class="request.modelKey ? 'btn-secondary' : 'btn-primary'" :disabled="pending" @click="decide('login')">{{ request.modelKey ? '只登录' : '同意并返回桌面端' }}</button>
        <button type="button" class="btn btn-secondary" :disabled="pending" @click="decide('deny')">拒绝</button>
      </div>
      <p v-if="error" role="alert">{{ error }}</p>
    </template>
    <p v-else role="alert">授权链接无效，请在本机落叶 AI 桌面端重新发起登录。</p>
  </main>
</template>
