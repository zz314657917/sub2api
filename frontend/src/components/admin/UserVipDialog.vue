<template>
  <BaseDialog :show="true" :title="`${text('会员管理', 'Manage membership')} · ${userLabel}`" width="medium" :close-on-escape="!busy" @close="close">
    <p v-if="loading" role="status">{{ t('common.loading') }}</p>
    <p v-if="error" class="mb-3 text-sm text-red-600 dark:text-red-400" role="alert">{{ error }}</p>
    <button v-if="!loading && !status" type="button" class="btn btn-secondary" @click="load">{{ t('common.refresh') }}</button>
    <div v-if="status" class="space-y-5">
      <p class="text-sm text-gray-600 dark:text-gray-300">
        {{ status.enabled ? `${text('当前等级', 'Effective tier')}: VIP ${status.effective_level}` : text('会员计划未启用；授予不会生效，且到期时间不会顺延。', 'Membership is off. Grants have no effect while it is off, and their expiration dates do not move.') }}
      </p>
      <section class="space-y-2">
        <h4 class="font-semibold">{{ text('有效管理员授予', 'Active admin grants') }}</h4>
        <p v-if="!status.active_grants.length" class="text-sm text-gray-500">{{ text('没有有效授予。', 'No active grants.') }}</p>
        <div v-for="grant in status.active_grants" :key="grant.grant_id" class="rounded-lg border border-gray-200 p-3 dark:border-dark-600">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <p class="font-medium">
              VIP {{ grant.level }}
              <span v-if="grant.permanent"> · {{ text('长期有效，直到撤销', 'Valid until revoked') }}</span>
              <span v-else-if="grant.expires_at"> · {{ text('到期', 'Expires') }} {{ dateTime(grant.expires_at) }}</span>
            </p>
            <button type="button" class="btn btn-secondary btn-sm" :disabled="busy" @click="selectRevoke(grant.grant_id)">{{ text('撤销…', 'Revoke…') }}</button>
          </div>
          <p class="break-words text-sm text-gray-500 dark:text-gray-400">{{ grant.reason }}</p>
          <form v-if="revoking === grant.grant_id" class="mt-3 space-y-2" @submit.prevent="submitRevoke(grant.grant_id)">
            <label class="block"><span class="input-label">{{ text('撤销原因', 'Reason for revoking') }}</span>
              <input v-model="revokeReason" class="input" required maxlength="500" :disabled="busy" />
            </label>
            <div class="flex flex-wrap gap-2">
              <button type="submit" class="btn btn-danger btn-sm" :disabled="busy || !revokeReason.trim()">{{ text('确认撤销此授予', 'Confirm revocation') }}</button>
              <button type="button" class="btn btn-secondary btn-sm" :disabled="busy" @click="revoking = null">{{ t('common.cancel') }}</button>
            </div>
          </form>
        </div>
      </section>
      <form class="space-y-3 border-t border-gray-200 pt-4 dark:border-dark-600" @submit.prevent="submitGrant">
        <h4 class="font-semibold">{{ text('授予会员等级', 'Grant a membership tier') }}</h4>
        <div class="grid gap-3 sm:grid-cols-2">
          <label class="block"><span class="input-label">{{ text('等级', 'Tier') }}</span>
            <select v-model.number="level" class="input" :disabled="busy">
              <option v-for="tier in status.tiers" :key="tier.level" :value="tier.level">VIP {{ tier.level }}</option>
            </select>
          </label>
          <label class="block"><span class="input-label">{{ text('有效期', 'Validity') }}</span>
            <select v-model="validity" class="input" :disabled="busy">
              <option value="dated">{{ text('指定日期', 'Until a specified date') }}</option>
              <option value="permanent">{{ text('长期有效，直到撤销', 'Valid until revoked') }}</option>
            </select>
          </label>
          <label v-if="validity === 'dated'" class="block sm:col-span-2"><span class="input-label">{{ text('有效期至（本机时区）', 'Expires at (your local time)') }}</span>
            <input v-model="expires" type="datetime-local" class="input" required :disabled="busy" />
          </label>
        </div>
        <label class="block"><span class="input-label">{{ text('授予原因', 'Reason for granting') }}</span>
          <input v-model="reason" class="input" required maxlength="500" :disabled="busy" />
        </label>
        <p class="text-xs text-gray-500 dark:text-gray-400">{{ text('授予和撤销不会改变余额或普通订阅。', 'Grants do not change the balance or regular subscriptions.') }}</p>
        <button type="submit" class="btn btn-primary" :disabled="busy || (validity === 'dated' && !expires) || !reason.trim()">{{ text('确认授予', 'Confirm grant') }}</button>
      </form>
    </div>
  </BaseDialog>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { membershipAPI } from '@/api/membership'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
import type { VipAdminStatus, VipGrantInput, VipLevel } from '@/types/membership'

const props = defineProps<{ userId: number; userLabel: string }>()
const emit = defineEmits<{ close: [] }>()
const { locale, t } = useI18n()
const app = useAppStore()
const text = (zh: string, en: string) => locale.value.startsWith('zh') ? zh : en
const dateTime = (value: string) => new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(value))
const status = ref<VipAdminStatus | null>(null)
const loading = ref(true)
const busy = ref(false)
const error = ref('')
const level = ref<VipLevel>(2)
const validity = ref<'dated' | 'permanent'>('dated')
const expires = ref('')
const reason = ref('')
const revoking = ref<number | null>(null)
const revokeReason = ref('')
const controller = new AbortController()
const requestIds = new Map<string, string>()

function requestId(key: string) {
  const existing = requestIds.get(key)
  if (existing) return existing
  // getRandomValues also works when an admin opens the panel over HTTP.
  const id = Array.from(crypto.getRandomValues(new Uint8Array(16)), byte => byte.toString(16).padStart(2, '0')).join('')
  requestIds.set(key, id)
  return id
}

async function load() {
  loading.value = true
  status.value = null
  error.value = ''
  try {
    const result = await membershipAPI.getUserStatus(props.userId, controller.signal)
    if (!controller.signal.aborted) status.value = result
  } catch (err) {
    if (!controller.signal.aborted) error.value = extractApiErrorMessage(err, text('会员状态加载失败。', 'Could not load membership status.'))
  } finally {
    if (!controller.signal.aborted) loading.value = false
  }
}
onMounted(load)
onBeforeUnmount(() => controller.abort())

function close() { if (!busy.value) emit('close') }
function selectRevoke(id: number) { revoking.value = id; revokeReason.value = '' }

async function run(key: string, action: (id: string) => Promise<unknown>, done: () => void) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    await action(requestId(key))
    requestIds.delete(key)
    done()
    app.showSuccess(text('会员授予已更新。', 'Membership grants updated.'))
    await load()
  } catch (err) {
    error.value = extractApiErrorMessage(err, text('会员授予更新失败，请重试。', 'Could not update membership grants. Please retry.'))
  } finally {
    busy.value = false
  }
}
function submitGrant() {
  if (!status.value || !reason.value.trim()) return
  const fields = { level: level.value, reason: reason.value.trim() }
  let payload: VipGrantInput
  if (validity.value === 'permanent') {
    payload = { ...fields, permanent: true, expires_at: null }
  } else {
    const date = new Date(expires.value)
    if (!Number.isFinite(date.getTime()) || date.getTime() <= Date.now()) {
      error.value = text('请选择将来的到期时间。', 'Choose an expiration time in the future.')
      return
    }
    payload = { ...fields, expires_at: date.toISOString() }
  }
  return run(JSON.stringify(['grant', payload]), request_id => membershipAPI.grant(props.userId, { ...payload, request_id }), () => { validity.value = 'dated'; expires.value = ''; reason.value = '' })
}
function submitRevoke(grantId: number) {
  const value = revokeReason.value.trim()
  if (revoking.value !== grantId || !value) return
  return run(JSON.stringify(['revoke', grantId, value]), request_id => membershipAPI.revoke(props.userId, grantId, { reason: value, request_id }), () => { revoking.value = null; revokeReason.value = '' })
}
</script>
