<template>
  <BaseDialog :show="show" :title="t('welfare.draw.settings')" width="medium" @close="emit('close')">
    <div class="space-y-5">
      <form v-if="enabled" class="space-y-3" @submit.prevent="openRound">
        <div class="grid gap-3 sm:grid-cols-2">
          <label class="text-sm">{{ t('welfare.draw.minimumLabel') }}
            <input v-model.number="params.minimum_net_recharge" class="input mt-1" type="number" min="0.01" max="1000000000" step="0.01" required />
          </label>
          <label class="text-sm">{{ t('welfare.draw.capacity') }}
            <input v-model.number="params.capacity" class="input mt-1" type="number" min="1" max="1000" step="1" required />
          </label>
          <label class="text-sm">{{ t('welfare.draw.winners') }}
            <input v-model.number="params.winner_count" class="input mt-1" type="number" min="1" :max="params.capacity" step="1" required />
          </label>
          <label class="text-sm">{{ t('welfare.draw.reward') }}
            <input v-model.number="params.reward_amount" class="input mt-1" type="number" min="0.01" max="10000" step="0.01" required />
          </label>
        </div>
        <div class="flex items-center justify-between gap-4">
          <span class="text-sm">{{ t('welfare.draw.spendEnable') }}</span>
          <Toggle v-model="spendEnabled" :aria-label="t('welfare.draw.spendEnable')" />
        </div>
        <label v-if="spendEnabled" class="block text-sm sm:max-w-xs">{{ t('welfare.draw.spendLabel') }}
          <input v-model.number="spendMinimum" class="input mt-1" type="number" min="0.01" max="1000000000" step="0.01" required />
        </label>
        <div class="flex flex-wrap items-center justify-between gap-3">
          <p class="text-sm">{{ t('welfare.draw.total', { amount: total }) }}</p>
          <button type="submit" class="btn btn-primary" :disabled="!canOpen">{{ t('welfare.draw.open') }}</button>
        </div>
      </form>
      <p v-else class="text-sm text-gray-600 dark:text-gray-300">{{ t('welfare.draw.pausedSettings') }}</p>

      <section class="space-y-3 border-t border-gray-200 pt-4 dark:border-dark-600">
        <div class="flex items-center justify-between gap-4">
          <h4 class="text-sm font-semibold">{{ t('welfare.draw.rounds') }}</h4>
          <button type="button" class="btn btn-secondary" :disabled="loading || writing" @click="refreshRounds">{{ t('common.refresh') }}</button>
        </div>
        <p v-if="actionError" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ actionError }}</p>
        <p v-if="listError" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ listError }}</p>
        <p v-if="overviewError" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ overviewError }}</p>
        <p v-if="loading" role="status" class="text-sm">{{ t('common.loading') }}</p>
        <ul v-if="rounds.length" class="space-y-2 text-sm">
          <li v-for="round in rounds" :key="round.id" class="flex flex-wrap items-center justify-between gap-2 rounded bg-gray-50 p-3 dark:bg-dark-800">
            <div class="min-w-0 space-y-1">
              <p class="font-medium">
                {{ t('welfare.draw.progress', { id: round.id, count: round.joined_count, capacity: round.capacity }) }} ·
                {{ t(round.canceled_at ? 'welfare.draw.canceledStatus' : round.settled_at ? 'welfare.draw.settledStatus' : 'welfare.draw.openStatus') }}
              </p>
              <p>{{ t('welfare.draw.minimumValue', { minimum: round.minimum_net_recharge }) }}</p>
              <p v-if="round.minimum_yesterday_spend != null">{{ t('welfare.draw.spendValue', { minimum: round.minimum_yesterday_spend }) }}</p>
              <p>{{ t('welfare.draw.total', { amount: (round.winner_count * round.reward_amount).toFixed(2) }) }}</p>
            </div>
            <button v-if="isOpen(round)" type="button" class="btn btn-secondary" :disabled="!ready || loading || writing" @click="cancelRound(round)">{{ t('welfare.draw.cancelRound') }}</button>
          </li>
        </ul>
        <p v-else-if="ready" class="text-sm">{{ t('welfare.draw.noRound') }}</p>
      </section>
    </div>
    <template #footer>
      <button type="button" class="btn btn-secondary" @click="emit('close')">{{ t('common.close') }}</button>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminRechargeDrawAPI } from '@/api/welfare'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Toggle from '@/components/common/Toggle.vue'
import type { WelfareRechargeDrawRound } from '@/types'
import { extractApiErrorMessage } from '@/utils/apiError'

const props = defineProps<{ show: boolean; enabled: boolean; refreshOverview: () => Promise<void> }>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const params = reactive({ capacity: 60, winner_count: 6, reward_amount: 5, minimum_net_recharge: 500 })
const spendEnabled = ref(false)
const spendMinimum = ref(10)
const rounds = ref<WelfareRechargeDrawRound[]>([])
const loading = ref(false)
const writing = ref(false)
const ready = ref(false)
const listError = ref('')
const actionError = ref('')
const overviewError = ref('')
const isOpen = (round: WelfareRechargeDrawRound) => !round.canceled_at && !round.settled_at
const validAmount = (value: number, max: number) => value >= 0.01 && value <= max && value === Math.round(value * 100) / 100
const total = computed(() => (params.winner_count * params.reward_amount).toFixed(2))
const canOpen = computed(() => props.show && props.enabled && ready.value && !loading.value && !writing.value && !rounds.value.some(isOpen) &&
  Number.isInteger(params.capacity) && params.capacity >= 1 && params.capacity <= 1000 &&
  Number.isInteger(params.winner_count) && params.winner_count >= 1 && params.winner_count <= params.capacity &&
  validAmount(params.reward_amount, 10000) && validAmount(params.minimum_net_recharge, 1000000000) &&
  (!spendEnabled.value || validAmount(spendMinimum.value, 1000000000)))

async function loadRounds() {
  if (loading.value) return
  loading.value = true
  ready.value = false
  listError.value = ''
  try {
    rounds.value = await adminRechargeDrawAPI.listRounds()
    ready.value = true
  } catch (err) {
    listError.value = extractApiErrorMessage(err, t('welfare.draw.listFailed'))
  } finally {
    loading.value = false
  }
}

function refreshRounds() {
  if (!props.show || writing.value) return
  actionError.value = ''
  void loadRounds()
}

async function writeRound(action: () => Promise<void>, fallback: string) {
  writing.value = true
  actionError.value = ''
  overviewError.value = ''
  try {
    await action()
  } catch (error) {
    const reason = (error as { reason?: string } | null)?.reason
    actionError.value = reason === 'WELFARE_DRAW_CANCEL_SETTLED' ? t('welfare.draw.cancelSettled') : extractApiErrorMessage(error, fallback)
  } finally {
    try {
      await Promise.all([loadRounds(), props.refreshOverview().catch((err: unknown) => {
        overviewError.value = extractApiErrorMessage(err, t('welfare.loadFailed'))
      })])
    } finally {
      writing.value = false
    }
  }
}

async function openRound() {
  if (!canOpen.value || !window.confirm(t('welfare.draw.confirm', { amount: total.value }))) return
  await writeRound(async () => {
    await adminRechargeDrawAPI.openRound({ ...params, ...(spendEnabled.value ? { minimum_yesterday_spend: spendMinimum.value } : {}) })
    spendEnabled.value = false
    spendMinimum.value = 10
  }, t('welfare.draw.openFailed'))
}

async function cancelRound(round: WelfareRechargeDrawRound) {
  if (!props.show || !ready.value || loading.value || writing.value || !isOpen(round) ||
      !window.confirm(t('welfare.draw.confirmCancel', { id: round.id, count: round.joined_count }))) return
  await writeRound(async () => {
    await adminRechargeDrawAPI.cancelRound(round.id)
  }, t('welfare.draw.cancelFailed'))
}

watch(() => props.show, (show) => {
  if (show) refreshRounds()
}, { immediate: true })
</script>
