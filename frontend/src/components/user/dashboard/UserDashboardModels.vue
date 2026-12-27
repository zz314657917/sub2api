<template>
  <section v-if="loading || error || models.length" class="model-breakdown">
    <header class="mb-3 flex flex-wrap items-baseline justify-between gap-1">
      <h3 class="text-sm font-semibold">{{ t('dashboard.console.modelDetails') }}</h3>
      <small v-if="startDate && endDate">{{ startDate }} — {{ endDate }}</small>
    </header>
    <div v-if="!snapshotLoaded && loading" role="status">
      <LoadingSpinner size="sm" />
    </div>
    <div v-else-if="!snapshotLoaded && error" role="alert" class="text-xs">
      {{ t('dashboard.console.loadError') }}
      <button class="dashboard-inline-link" type="button" @click="$emit('retry')">
        {{ t('dashboard.console.retry') }}
      </button>
    </div>
    <p v-else-if="snapshotLoaded && (loading || error)" class="dashboard-panel-subtitle" role="status">
      {{ t(error ? 'dashboard.console.refreshFailed' : 'dashboard.console.refreshing') }}
      <button v-if="error" class="dashboard-inline-link" type="button" @click="$emit('retry')">
        {{ t('dashboard.console.retry') }}
      </button>
    </p>
    <div v-if="models.length" class="model-table-scroll" tabindex="0" role="region" :aria-label="t('dashboard.console.modelDetails')">
      <table>
        <thead><tr><th>{{ t('dashboard.console.model') }}</th><th>{{ t('dashboard.console.share') }}</th><th>Token</th><th>{{ t('dashboard.console.actualSpend') }}</th></tr></thead>
        <tbody><tr v-for="row in rows" :key="row.model">
          <th :title="row.model">{{ displayModelLabel(row.model) }}</th>
          <td><span class="share"><i aria-hidden="true"><b :style="{ width: `${row.pct}%` }" /></i>{{ total ? `${Number(row.pct.toFixed(1))}%` : '—' }}</span></td>
          <td :title="row.total_tokens.toLocaleString(locale)">{{ short.format(row.total_tokens) }}</td>
          <td>{{ formatCreditAmount(row.actual_cost, { maximumFractionDigits: 4 }) }}</td>
        </tr></tbody>
      </table>
    </div>
  </section>
</template>
<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import { displayModelLabel } from '@/utils/modelDisplay'
import { formatCreditAmount } from '@/utils/credits'
import type { ModelStat } from '@/types'
const props = defineProps<{ models: ModelStat[]; loading: boolean; error: boolean; startDate?: string; endDate?: string; snapshotLoaded?: boolean }>()
defineEmits<{ retry: [] }>()
const { t, locale } = useI18n()
const short = computed(() => new Intl.NumberFormat(locale.value, { notation: 'compact', maximumFractionDigits: 1 }))
const total = computed(() => props.models.reduce((sum, m) => sum + m.total_tokens, 0))
const rows = computed(() => [...props.models].sort((a, b) => b.total_tokens - a.total_tokens || b.actual_cost - a.actual_cost).map(m => ({ ...m, pct: total.value ? m.total_tokens * 100 / total.value : 0 })))
</script>
<style scoped>
.model-breakdown { container-type: inline-size; border-top: 1px solid var(--console-border); margin-top: 1.5rem; padding-top: 1.25rem; }
small, thead { color: var(--console-muted-strong); }
.model-table-scroll { max-height: 20rem; overflow: auto; }
table { width: 100%; table-layout: fixed; border-collapse: separate; border-spacing: 0; font-size: .8rem; }
thead th { position: sticky; top: 0; z-index: 1; background: var(--console-surface, #faf9f5); }
th, td { padding: .65rem .2rem; text-align: right; border-bottom: 1px solid var(--console-border); font-variant-numeric: tabular-nums; }
th:first-child { text-align: left; width: 36%; overflow-wrap: anywhere; }
thead th { font-size: .72rem; font-weight: 500; }
tbody tr:last-child > * { border-bottom: 0; }
.share { display: flex; align-items: center; justify-content: flex-end; gap: .5rem; }
.share i { flex: 1; height: 3px; background: var(--console-border); }
.share b { display: block; height: 100%; background: var(--console-accent); }
@container (max-width: 430px) { .share i { display: none; } th:first-child { width: 32%; } }
</style>
