<template>
  <div class="mt-4 grid gap-4 border-t border-gray-200 pt-4 dark:border-dark-400 sm:grid-cols-2">
    <div class="min-w-0">
      <label class="input-label">{{ t('admin.groups.form.maxReasoningEffort') }}</label>
      <Select
        v-model="maxEffort"
        :options="effortOptions"
        :aria-label="t('admin.groups.form.maxReasoningEffort')"
        :data-testid="`${mode}-max-reasoning-effort`"
        :searchable="false"
      />
      <p class="input-hint">{{ t('admin.groups.form.maxReasoningEffortHint') }}</p>
    </div>
    <div class="min-w-0">
      <label class="input-label">{{ t('admin.groups.form.maxReasoningEffortOverLimit') }}</label>
      <Select
        v-model="overLimit"
        :options="overLimitOptions"
        :aria-label="t('admin.groups.form.maxReasoningEffortOverLimit')"
        :data-testid="`${mode}-max-reasoning-effort-over-limit`"
        :searchable="false"
        :disabled="!maxEffort"
      />
      <p class="input-hint">{{ t('admin.groups.form.maxReasoningEffortOverLimitHint') }}</p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Select from '@/components/common/Select.vue'
import type { GroupReasoningEffortPolicy } from '@/types'
import { reasoningEfforts } from '@/views/admin/groupsReasoningEffort'

type Policy = Required<GroupReasoningEffortPolicy>
defineProps<{ mode: 'create' | 'edit' }>()
const maxEffort = defineModel<Policy['max_reasoning_effort']>('maxEffort', { required: true })
const overLimit = defineModel<Policy['max_reasoning_effort_over_limit']>('overLimit', { required: true })
const { t } = useI18n()
const effortOptions = computed(() => [
  { value: '', label: t('admin.groups.form.maxReasoningEffortUnlimited') },
  ...reasoningEfforts.map(value => ({ value, label: value })),
])
const overLimitOptions = computed(() => [
  { value: 'downgrade', label: t('admin.groups.form.maxReasoningEffortOverLimitDowngrade') },
  { value: 'deny', label: t('admin.groups.form.maxReasoningEffortOverLimitDeny') },
])
</script>
