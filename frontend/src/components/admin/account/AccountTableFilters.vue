<template>
  <div class="flex flex-wrap items-center gap-3">
    <SearchInput
      :model-value="searchQuery"
      :placeholder="t('admin.accounts.searchAccounts')"
      class="w-full sm:w-64"
      @update:model-value="$emit('update:searchQuery', $event)"
      @search="$emit('change')"
    />
    <Select :model-value="filters.platform" class="w-40" :options="pOpts" @update:model-value="updatePlatform" @change="$emit('change')" />
    <Select :model-value="filters.type" class="w-40" :options="tOpts" @update:model-value="updateType" @change="$emit('change')" />
    <Select :model-value="filters.status" class="w-40" :options="sOpts" @update:model-value="updateStatus" @change="$emit('change')" />
    <Select :model-value="filters.privacy_mode" class="w-40" :options="privacyOpts" @update:model-value="updatePrivacyMode" @change="$emit('change')" />
    <Select :model-value="filters.plan_type" class="w-40" :options="planTypeOpts" @update:model-value="updatePlanType" @change="$emit('change')" />
    <Select v-if="showOwnerFilter" :model-value="filters.owner_filter" class="w-40" :options="ownerOpts" @update:model-value="updateOwnerFilter" @change="$emit('change')" />
    <Select v-if="showShareModeFilter" :model-value="filters.share_mode" class="w-40" :options="shareModeOpts" @update:model-value="updateShareMode" @change="$emit('change')" />
    <Select v-if="showShareStatusFilter" :model-value="filters.share_status" class="w-44" :options="shareStatusOpts" @update:model-value="updateShareStatus" @change="$emit('change')" />
    <Select v-if="showGroupFilter" :model-value="filters.group" class="w-40" :options="gOpts" @update:model-value="updateGroup" @change="$emit('change')" />
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'; import { useI18n } from 'vue-i18n'; import Select from '@/components/common/Select.vue'; import SearchInput from '@/components/common/SearchInput.vue'
import type { AdminGroup } from '@/types'
const props = withDefaults(defineProps<{
  searchQuery: string
  filters: Record<string, any>
  groups?: AdminGroup[]
  showOwnerFilter?: boolean
  showShareModeFilter?: boolean
  showShareStatusFilter?: boolean
  showGroupFilter?: boolean
}>(), {
  showOwnerFilter: true,
  showShareModeFilter: true,
  showShareStatusFilter: true,
  showGroupFilter: true
})
const emit = defineEmits(['update:searchQuery', 'update:filters', 'change']); const { t } = useI18n()
const updatePlatform = (value: string | number | boolean | null) => { emit('update:filters', { ...props.filters, platform: value }) }
const updateType = (value: string | number | boolean | null) => { emit('update:filters', { ...props.filters, type: value }) }
const updateStatus = (value: string | number | boolean | null) => { emit('update:filters', { ...props.filters, status: value }) }
const updatePrivacyMode = (value: string | number | boolean | null) => { emit('update:filters', { ...props.filters, privacy_mode: value }) }
const updatePlanType = (value: string | number | boolean | null) => { emit('update:filters', { ...props.filters, plan_type: value }) }
const updateOwnerFilter = (value: string | number | boolean | null) => { emit('update:filters', { ...props.filters, owner_filter: value }) }
const updateShareMode = (value: string | number | boolean | null) => { emit('update:filters', { ...props.filters, share_mode: value }) }
const updateShareStatus = (value: string | number | boolean | null) => { emit('update:filters', { ...props.filters, share_status: value }) }
const updateGroup = (value: string | number | boolean | null) => { emit('update:filters', { ...props.filters, group: value }) }
const pOpts = computed(() => [{ value: '', label: t('admin.accounts.allPlatforms') }, { value: 'anthropic', label: 'Anthropic' }, { value: 'openai', label: 'OpenAI' }, { value: 'gemini', label: 'Gemini' }, { value: 'antigravity', label: 'Antigravity' }, { value: 'grok', label: 'Grok' }, { value: 'kimi', label: 'Kimi' }, { value: 'zhipu', label: 'Zhipu GLM' }, { value: 'deepseek', label: 'DeepSeek' }, { value: 'minimax', label: 'MiniMax' }])
const tOpts = computed(() => [{ value: '', label: t('admin.accounts.allTypes') }, { value: 'oauth', label: t('admin.accounts.oauthType') }, { value: 'setup-token', label: t('admin.accounts.setupToken') }, { value: 'apikey', label: t('admin.accounts.apiKey') }, { value: 'bedrock', label: 'AWS Bedrock' }])
const sOpts = computed(() => [{ value: '', label: t('admin.accounts.allStatus') }, { value: 'active', label: t('admin.accounts.status.active') }, { value: 'inactive', label: t('admin.accounts.status.inactive') }, { value: 'error', label: t('admin.accounts.status.error') }, { value: 'rate_limited', label: t('admin.accounts.status.rateLimited') }, { value: 'temp_unschedulable', label: t('admin.accounts.status.tempUnschedulable') }, { value: 'unschedulable', label: t('admin.accounts.status.unschedulable') }])
const privacyOpts = computed(() => [
  { value: '', label: t('admin.accounts.allPrivacyModes') },
  { value: '__unset__', label: t('admin.accounts.privacyUnset') },
  { value: 'training_off', label: 'Privacy' },
  { value: 'training_set_cf_blocked', label: 'CF' },
  { value: 'training_set_failed', label: 'Fail' }
])
const planTypeOpts = computed(() => [
  { value: '', label: t('admin.accounts.allPlanTypes') },
  { value: 'plus', label: 'Plus' },
  { value: 'pro', label: 'Pro' },
  { value: 'k12', label: 'K12' },
  { value: 'team', label: 'Team' },
  { value: 'free', label: 'Free' },
  { value: 'other', label: t('admin.accounts.planTypeOther') },
  { value: 'unrecognized', label: t('admin.accounts.planTypeUnrecognized') }
])
const ownerOpts = computed(() => [
  { value: '', label: t('admin.accounts.share.allOwners') },
  { value: 'system', label: t('admin.accounts.share.systemAccounts') },
  { value: 'user', label: t('admin.accounts.share.userAccounts') }
])
const shareModeOpts = computed(() => [
  { value: '', label: t('admin.accounts.share.allModes') },
  { value: 'private', label: t('admin.accounts.share.private') },
  { value: 'public', label: t('admin.accounts.share.public') }
])
const shareStatusOpts = computed(() => [
  { value: '', label: t('admin.accounts.share.allStatuses') },
  { value: 'not_shared', label: t('admin.accounts.share.notShared') },
  { value: 'pending_review', label: t('admin.accounts.share.pendingReview') },
  { value: 'active', label: t('admin.accounts.share.active') },
  { value: 'rejected', label: t('admin.accounts.share.rejected') },
  { value: 'suspended', label: t('admin.accounts.share.suspended') }
])
const gOpts = computed(() => [
  { value: '', label: t('admin.accounts.allGroups') },
  { value: 'ungrouped', label: t('admin.accounts.ungroupedGroup') },
  ...(props.groups || []).map(g => ({ value: String(g.id), label: g.name }))
])
</script>
