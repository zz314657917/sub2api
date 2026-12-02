<template>
  <BaseDialog :show="true" :title="t('admin.accounts.upstreamBilling.apimartAudit')" width="wide" @close="$emit('close')">
    <p v-if="failed" role="alert">{{ t('admin.accounts.upstreamBilling.failed') }}</p>
    <p v-else-if="busy">{{ t('common.loading') }}</p>
    <p v-else-if="rows.length === 0">{{ t('admin.accounts.upstreamBilling.apimartEmpty') }}</p>
    <ul v-else class="divide-y text-sm dark:divide-gray-700">
      <li v-for="row in rows" :key="row.id" class="space-y-1 py-2">
        <b>#{{ row.id }} · {{ row.kind }} · {{ row.status }}</b>
        <p>{{ row.reason }} · {{ new Date(row.created_at).toLocaleString() }}</p>
        <p>{{ t('admin.accounts.upstreamBilling.apimartAmounts', { original: row.original_amount, adjustment: row.adjustment ?? '—', cost: row.upstream_usd ?? '—' }) }}</p>
      </li>
    </ul>
    <template #footer>
      <button type="button" class="btn btn-secondary" :disabled="busy" @click="load(0)">{{ t('common.refresh') }}</button>
      <button v-if="rows.length === 20" type="button" class="btn btn-secondary" :disabled="busy" @click="load(rows[rows.length-1].id)">{{ t('admin.accounts.upstreamBilling.apimartNext') }}</button>
    </template>
  </BaseDialog>
</template>
<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { listAPIMartActuals, type APIMartAuditRow } from '@/api/admin/accounts'
const props = defineProps<{ accountId: number }>()
defineEmits<{close: []}>()
const { t } = useI18n()
const rows = ref<APIMartAuditRow[]>([]), busy = ref(false), failed = ref(false)
let generation = 0
async function load(before: number) {
  const run = ++generation
  busy.value = true; failed.value = false; rows.value = []
  try { const page = await listAPIMartActuals(props.accountId, before); if (run === generation) rows.value = page }
  catch { if (run === generation) failed.value = true }
  finally { if (run === generation) busy.value = false }
}
watch(() => props.accountId, () => load(0), { immediate: true })
</script>
