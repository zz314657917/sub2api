<template>
  <fieldset class="space-y-2" data-testid="openai-image-size-tiers">
    <legend class="input-label">{{ t('admin.accounts.openaiImageSizeTiers.label') }}</legend>
    <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.accounts.openaiImageSizeTiers.hint') }}</p>
    <div class="flex flex-wrap gap-4 text-sm">
      <label v-for="tier in OPENAI_IMAGE_SIZE_TIERS" :key="tier" class="flex items-center gap-2">
        <input type="checkbox" :value="tier" :checked="selected.includes(tier)" :disabled="disabled" @change="toggle(tier, ($event.target as HTMLInputElement).checked)" />
        {{ tier }}
      </label>
      <button type="button" class="text-primary-600" :disabled="disabled" @click="emit('update:modelValue', [])">{{ t('admin.accounts.openaiImageSizeTiers.unrestricted') }}</button>
    </div>
  </fieldset>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { OPENAI_IMAGE_SIZE_TIERS, type OpenAIImageSizeTier } from './openaiImageSizeTiers'

const props = defineProps<{ modelValue: OpenAIImageSizeTier[]; disabled?: boolean }>()
const emit = defineEmits<{ (e: 'update:modelValue', value: OpenAIImageSizeTier[]): void }>()
const { t } = useI18n()
const selected = computed(() => props.modelValue)
function toggle(tier: OpenAIImageSizeTier, checked: boolean): void {
  const values = new Set(props.modelValue)
  if (checked) values.add(tier)
  else values.delete(tier)
  emit('update:modelValue', OPENAI_IMAGE_SIZE_TIERS.filter(value => values.has(value)))
}
</script>
