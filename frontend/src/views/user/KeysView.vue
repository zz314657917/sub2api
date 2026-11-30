<template>
  <AppLayout>
    <TablePageLayout>
      <template #filters>
        <div class="flex flex-col gap-3">
          <KeyRiskAlerts v-if="authStore.user?.key_risk_alerts_enabled !== false" ref="riskAlertsRef" />
          <div class="flex flex-col justify-between gap-3 lg:flex-row lg:items-center">
            <div class="flex flex-1 flex-wrap items-center gap-3">
              <SearchInput
                v-model="filterSearch"
                :placeholder="t('keys.searchPlaceholder')"
                class="w-full sm:w-64"
                @search="onFilterChange"
              />
              <Select
                :model-value="filterGroupId"
                class="w-40"
                :options="groupFilterOptions"
                @update:model-value="onGroupFilterChange"
              />
              <Select
                :model-value="filterStatus"
                class="w-40"
                :options="statusFilterOptions"
                @update:model-value="onStatusFilterChange"
              />
            </div>

            <div class="flex w-full flex-shrink-0 flex-wrap items-center justify-end gap-3 lg:w-auto">
              <a
                href="/downloads/luoyeai-windows-x64.exe"
                download="LuoyeAI-0.9.1-Windows-x64-Setup.exe"
                class="btn btn-secondary"
              >
                <Icon name="download" size="md" class="mr-2" />
                {{ t('keys.downloadLuoyeAi') }}
              </a>
              <button
                @click="loadApiKeys"
                :disabled="loading"
                class="btn btn-secondary"
                :title="t('common.refresh')"
              >
                <Icon name="refresh" size="md" :class="loading ? 'animate-spin' : ''" />
              </button>
              <button @click="openCreateModal" class="btn btn-primary" data-tour="keys-create-btn">
                <Icon name="plus" size="md" class="mr-2" />
                {{ t('keys.createKey') }}
              </button>
            </div>
          </div>
          <EndpointPopover
            v-if="publicSettings?.api_base_url || (publicSettings?.custom_endpoints?.length ?? 0) > 0"
            :api-base-url="publicSettings?.api_base_url || ''"
            :custom-endpoints="publicSettings?.custom_endpoints || []"
          />
        </div>
      </template>

      <template #table>
        <DataTable
          :columns="columns"
          :data="apiKeys"
          :loading="loading"
          :server-side-sort="true"
          default-sort-key="created_at"
          default-sort-order="desc"
          @sort="handleSort"
        >
          <template #cell-key="{ value, row }">
            <div class="flex items-center gap-2">
              <code class="code text-xs">
                {{ maskApiKey(value) }}
              </code>
              <button
                @click="copyToClipboard(value, row.id)"
                class="rounded-lg p-1 transition-colors hover:bg-gray-100 dark:hover:bg-dark-700"
                :class="
                  copiedKeyId === row.id
                    ? 'text-[#a9583e] dark:text-[#f0b89e]'
                    : 'text-gray-400 hover:text-gray-600 dark:hover:text-gray-300'
                "
                :title="copiedKeyId === row.id ? t('keys.copied') : t('keys.copyToClipboard')"
              >
                <Icon
                  v-if="copiedKeyId === row.id"
                  name="check"
                  size="sm"
                  :stroke-width="2"
                />
                <Icon v-else name="clipboard" size="sm" />
              </button>
            </div>
          </template>

          <template #cell-name="{ value, row }">
            <div class="flex flex-col gap-1">
              <div class="flex items-center gap-1.5">
                <span class="font-medium text-gray-900 dark:text-white">{{ value }}</span>
                <span
                  v-if="row.is_default"
                  class="inline-flex items-center rounded-md bg-[#f3e7df] px-1.5 py-0.5 text-xs font-medium text-[#a9583e] dark:bg-[#cc785c]/15 dark:text-[#f0b89e]"
                  :title="t('keys.defaultKeyHint')"
                >
                  {{ t('keys.defaultKeyBadge') }}
                </span>
                <span
                  v-if="apiKeySupportsUnifiedAccess(row)"
                  class="inline-flex items-center gap-1 rounded-md bg-[#fffaf5] px-1.5 py-0.5 text-xs font-medium text-[#a9583e] ring-1 ring-[#d8cec2] dark:bg-[#cc785c]/10 dark:text-[#f0b89e] dark:ring-[#cc785c]/30"
                  :title="t('keys.unifiedKeyHint')"
                >
                  <Icon name="sparkles" size="xs" />
                  {{ t('keys.unifiedKeyBadge') }}
                </span>
                <Icon
                  v-if="row.ip_whitelist?.length > 0 || row.ip_blacklist?.length > 0"
                  name="shield"
                  size="sm"
                  class="text-[#a9583e] dark:text-[#f0b89e]"
                  :title="t('keys.ipRestrictionEnabled')"
                />
              </div>
              <span v-if="row.is_default" class="text-xs text-gray-500 dark:text-dark-400">
                {{ t('keys.defaultKeyStudioNote') }}
              </span>
              <div
                v-if="apiKeyCapabilityItems(row).length > 0"
                class="flex flex-wrap gap-1"
              >
                <span
                  v-for="item in apiKeyCapabilityItems(row)"
                  :key="item.key"
                  class="inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 text-[11px] font-medium"
                  :class="item.enabled
                    ? 'bg-gray-100 text-gray-700 dark:bg-dark-700 dark:text-gray-200'
                    : 'bg-amber-50 text-amber-700 dark:bg-amber-900/20 dark:text-amber-300'"
                >
                  <Icon :name="item.icon" size="xs" />
                  {{ item.label }}
                </span>
              </div>
            </div>
          </template>

          <template #cell-group="{ row }">
            <div class="group/dropdown relative">
              <div class="flex flex-col items-start gap-1.5">
                <button
                  v-if="!isSmartRoutingKey(row)"
                  :ref="(el) => setGroupButtonRef(row.id, el)"
                  @click="openGroupSelector(row)"
                  class="-mx-2 -my-1 flex cursor-pointer items-center gap-2 rounded-lg px-2 py-1 transition-all duration-200 hover:bg-gray-100 dark:hover:bg-dark-700"
                  :title="groupPricingEnabled ? undefined : t('keys.clickToChangeGroup')"
                >
                  <GroupPricingPopover
                    v-if="row.group"
                    :group-name="row.group.name"
                    :platform="row.group.platform"
                    :models="groupModelsFor(row.group.id)"
                    :loading="groupPricingLoading"
                    :rate-multiplier="userGroupRates[row.group.id] ?? row.group.rate_multiplier"
                    :disabled="!groupPricingEnabled || groupSelectorKeyId === row.id"
                    @open="ensureGroupPricing"
                  >
                    <GroupBadge
                      :name="row.group.name"
                      :platform="row.group.platform"
                      :subscription-type="row.group.subscription_type"
                      :rate-multiplier="row.group.rate_multiplier"
                      :user-rate-multiplier="userGroupRates[row.group.id]"
                      :peak-rate-enabled="row.group.peak_rate_enabled"
                      :peak-start="row.group.peak_start"
                      :peak-end="row.group.peak_end"
                      :peak-rate-multiplier="row.group.peak_rate_multiplier"
                    />
                  </GroupPricingPopover>
                  <span v-else class="text-sm text-gray-400 dark:text-dark-500">{{
                    t('keys.noGroup')
                  }}</span>
                  <span class="text-xs text-gray-500 dark:text-gray-400">{{ t('keys.selectGroup') }}</span>
                  <svg
                    class="h-3.5 w-3.5 text-gray-400 opacity-60 transition-opacity group-hover/dropdown:opacity-100"
                    fill="none"
                    stroke="currentColor"
                    viewBox="0 0 24 24"
                    stroke-width="2"
                  >
                    <path
                      stroke-linecap="round"
                      stroke-linejoin="round"
                      d="M8.25 15L12 18.75 15.75 15m-7.5-6L12 5.25 15.75 9"
                    />
                  </svg>
                </button>
                <button
                  v-else
                  type="button"
                  class="-mx-2 -my-1 inline-flex items-center gap-1.5 rounded-lg px-2 py-1 text-xs font-medium text-[#a9583e] transition-colors hover:bg-[#f3e7df] dark:text-[#f0b89e] dark:hover:bg-[#cc785c]/15"
                  :title="t('keys.clickToEditSmartRouting')"
                  @click="editKey(row)"
                >
                  <span
                    class="inline-flex items-center gap-1.5 rounded-md bg-[#fffaf5] px-2 py-0.5 ring-1 ring-[#d8cec2] dark:bg-[#cc785c]/10 dark:ring-[#cc785c]/30"
                  >
                    <Icon name="sparkles" size="xs" />
                    {{ t('keys.multiGroupRouteCount', { count: row.multi_group_routes.length }) }}
                  </span>
                </button>
                <div
                  v-if="smartRoutePreviewGroups(row).length > 0"
                  class="flex max-w-[20rem] flex-wrap gap-1"
                >
                  <GroupPricingPopover
                    v-for="item in smartRoutePreviewGroups(row)"
                    :key="`${row.id}-${item.index}-${item.route.group_id}`"
                    :group-name="item.group.name"
                    :platform="item.group.platform"
                    :models="groupModelsFor(item.group.id)"
                    :loading="groupPricingLoading"
                    :rate-multiplier="userGroupRates[item.group.id] ?? item.group.rate_multiplier"
                    :disabled="!groupPricingEnabled"
                    @open="ensureGroupPricing"
                  >
                    <GroupBadge
                      :name="item.group.name"
                      :platform="item.group.platform"
                      :subscription-type="item.group.subscription_type"
                      :rate-multiplier="item.group.rate_multiplier"
                      :user-rate-multiplier="userGroupRates[item.group.id]"
                      :peak-rate-enabled="item.group.peak_rate_enabled"
                      :peak-start="item.group.peak_start"
                      :peak-end="item.group.peak_end"
                      :peak-rate-multiplier="item.group.peak_rate_multiplier"
                    />
                  </GroupPricingPopover>
                  <span
                    v-if="smartRouteOverflowCount(row) > 0"
                    class="inline-flex items-center rounded-md bg-gray-100 px-2 py-0.5 text-xs font-medium text-gray-500 dark:bg-dark-700 dark:text-gray-300"
                  >
                    +{{ smartRouteOverflowCount(row) }}
                  </span>
                </div>
                <span
                  v-if="accountShareEnabled && row.account_pool_strategy && row.account_pool_strategy !== 'shared_only'"
                  class="inline-flex items-center rounded-md bg-[#fffaf5] px-2 py-0.5 text-xs font-medium text-[#a9583e] ring-1 ring-[#d8cec2] dark:bg-[#cc785c]/10 dark:text-[#f0b89e] dark:ring-[#cc785c]/30"
                >
                  {{ accountPoolStrategyLabel(row.account_pool_strategy) }}
                </span>
              </div>
            </div>
          </template>

          <template #cell-current_concurrency="{ value }">
            <span
              :class="[
                'inline-flex min-w-8 items-center justify-center rounded px-2 py-1 text-sm font-semibold tabular-nums',
                (value ?? 0) > 0
                  ? 'bg-emerald-50 text-emerald-700 ring-1 ring-emerald-200 dark:bg-emerald-900/25 dark:text-emerald-300 dark:ring-emerald-800'
                  : 'bg-gray-100 text-gray-500 dark:bg-dark-700 dark:text-dark-400'
              ]"
            >
              {{ value ?? 0 }}
            </span>
          </template>

          <template #cell-usage="{ row }">
            <div class="text-sm" :aria-busy="usageLoading">
              <div class="flex items-center gap-1.5">
                <span class="text-gray-500 dark:text-gray-400">{{ t('keys.today') }}:</span>
                <span class="font-medium text-gray-900 dark:text-white">
                  {{ usageStats[row.id] ? formatCreditAmount(usageStats[row.id]!.today_actual_cost, { minimumFractionDigits: 4, maximumFractionDigits: 4 }) : (usageLoading ? '…' : '--') }}
                </span>
              </div>
              <div class="mt-0.5 flex items-center gap-1.5">
                <span class="text-gray-500 dark:text-gray-400">{{ t('keys.total') }}:</span>
                <span class="font-medium text-gray-900 dark:text-white">
                  {{ usageStats[row.id] ? formatCreditAmount(usageStats[row.id]!.total_actual_cost, { minimumFractionDigits: 4, maximumFractionDigits: 4 }) : (usageLoading ? '…' : '--') }}
                </span>
              </div>
              <!-- Quota progress (if quota is set) -->
              <div v-if="row.quota > 0" class="mt-1.5">
                <div class="flex items-center gap-1.5">
                  <span class="text-gray-500 dark:text-gray-400">{{ t('keys.quota') }}:</span>
                  <span :class="[
                    'font-medium',
                    row.quota_used >= row.quota ? 'text-red-500' :
                    row.quota_used >= row.quota * 0.8 ? 'text-yellow-500' :
                    'text-gray-900 dark:text-white'
                  ]">
                    {{ formatCreditAmount(row.quota_used || 0) }} / {{ formatCreditAmount(row.quota || 0) }}
                  </span>
                </div>
                <div class="mt-1 h-1.5 w-full overflow-hidden rounded-full bg-gray-200 dark:bg-dark-600">
                  <div
                    :class="[
                      'h-full rounded-full transition-all',
                      row.quota_used >= row.quota ? 'bg-red-500' :
                      row.quota_used >= row.quota * 0.8 ? 'bg-yellow-500' :
                      'bg-primary-500'
                    ]"
                    :style="{ width: Math.min((row.quota_used / row.quota) * 100, 100) + '%' }"
                  />
                </div>
              </div>
            </div>
          </template>

          <template #cell-rate_limit="{ row }">
            <div v-if="row.rate_limit_5h > 0 || row.rate_limit_1d > 0 || row.rate_limit_7d > 0" class="space-y-1.5 min-w-[140px]">
              <!-- 5h window -->
              <div v-if="row.rate_limit_5h > 0">
                <div class="flex items-center justify-between text-xs">
                  <span class="text-gray-500 dark:text-gray-400">5h</span>
                  <span :class="[
                    'font-medium tabular-nums',
                    row.usage_5h >= row.rate_limit_5h ? 'text-red-500' :
                    row.usage_5h >= row.rate_limit_5h * 0.8 ? 'text-yellow-500' :
                    'text-gray-700 dark:text-gray-300'
                  ]">
                    {{ formatCreditAmount(row.usage_5h || 0) }}/{{ formatCreditAmount(row.rate_limit_5h || 0) }}
                  </span>
                </div>
                <div class="h-1 w-full overflow-hidden rounded-full bg-gray-200 dark:bg-dark-600">
                  <div
                    :class="[
                      'h-full rounded-full transition-all',
                      row.usage_5h >= row.rate_limit_5h ? 'bg-red-500' :
                      row.usage_5h >= row.rate_limit_5h * 0.8 ? 'bg-yellow-500' :
                      'bg-[#cc785c]'
                    ]"
                    :style="{ width: Math.min((row.usage_5h / row.rate_limit_5h) * 100, 100) + '%' }"
                  />
                </div>
                <div class="text-[10px] text-gray-400 dark:text-gray-500 tabular-nums">
                  已用 {{ formatCreditAmount(row.usage_5h || 0) }} · {{ Math.min(Math.round(((row.usage_5h || 0) / row.rate_limit_5h) * 100), 100) }}%
                </div>
                <div v-if="row.reset_5h_at && formatResetTime(row.reset_5h_at)" class="text-[10px] text-gray-400 dark:text-gray-500 tabular-nums">
                  ⟳ {{ formatResetTime(row.reset_5h_at) }}
                </div>
              </div>
              <!-- 1d window -->
              <div v-if="row.rate_limit_1d > 0">
                <div class="flex items-center justify-between text-xs">
                  <span class="text-gray-500 dark:text-gray-400">1d</span>
                  <span :class="[
                    'font-medium tabular-nums',
                    row.usage_1d >= row.rate_limit_1d ? 'text-red-500' :
                    row.usage_1d >= row.rate_limit_1d * 0.8 ? 'text-yellow-500' :
                    'text-gray-700 dark:text-gray-300'
                  ]">
                    {{ formatCreditAmount(row.usage_1d || 0) }}/{{ formatCreditAmount(row.rate_limit_1d || 0) }}
                  </span>
                </div>
                <div class="h-1 w-full overflow-hidden rounded-full bg-gray-200 dark:bg-dark-600">
                  <div
                    :class="[
                      'h-full rounded-full transition-all',
                      row.usage_1d >= row.rate_limit_1d ? 'bg-red-500' :
                      row.usage_1d >= row.rate_limit_1d * 0.8 ? 'bg-yellow-500' :
                      'bg-[#cc785c]'
                    ]"
                    :style="{ width: Math.min((row.usage_1d / row.rate_limit_1d) * 100, 100) + '%' }"
                  />
                </div>
                <div class="text-[10px] text-gray-400 dark:text-gray-500 tabular-nums">
                  已用 {{ formatCreditAmount(row.usage_1d || 0) }} · {{ Math.min(Math.round(((row.usage_1d || 0) / row.rate_limit_1d) * 100), 100) }}%
                </div>
                <div v-if="row.reset_1d_at && formatResetTime(row.reset_1d_at)" class="text-[10px] text-gray-400 dark:text-gray-500 tabular-nums">
                  ⟳ {{ formatResetTime(row.reset_1d_at) }}
                </div>
              </div>
              <!-- 7d window -->
              <div v-if="row.rate_limit_7d > 0">
                <div class="flex items-center justify-between text-xs">
                  <span class="text-gray-500 dark:text-gray-400">7d</span>
                  <span :class="[
                    'font-medium tabular-nums',
                    row.usage_7d >= row.rate_limit_7d ? 'text-red-500' :
                    row.usage_7d >= row.rate_limit_7d * 0.8 ? 'text-yellow-500' :
                    'text-gray-700 dark:text-gray-300'
                  ]">
                    {{ formatCreditAmount(row.usage_7d || 0) }}/{{ formatCreditAmount(row.rate_limit_7d || 0) }}
                  </span>
                </div>
                <div class="h-1 w-full overflow-hidden rounded-full bg-gray-200 dark:bg-dark-600">
                  <div
                    :class="[
                      'h-full rounded-full transition-all',
                      row.usage_7d >= row.rate_limit_7d ? 'bg-red-500' :
                      row.usage_7d >= row.rate_limit_7d * 0.8 ? 'bg-yellow-500' :
                      'bg-[#cc785c]'
                    ]"
                    :style="{ width: Math.min((row.usage_7d / row.rate_limit_7d) * 100, 100) + '%' }"
                  />
                </div>
                <div class="text-[10px] text-gray-400 dark:text-gray-500 tabular-nums">
                  已用 {{ formatCreditAmount(row.usage_7d || 0) }} · {{ Math.min(Math.round(((row.usage_7d || 0) / row.rate_limit_7d) * 100), 100) }}%
                </div>
                <div v-if="row.reset_7d_at && formatResetTime(row.reset_7d_at)" class="text-[10px] text-gray-400 dark:text-gray-500 tabular-nums">
                  ⟳ {{ formatResetTime(row.reset_7d_at) }}
                </div>
              </div>
              <!-- Reset button -->
              <button
                v-if="row.usage_5h > 0 || row.usage_1d > 0 || row.usage_7d > 0"
                @click.stop="confirmResetRateLimitFromTable(row)"
                class="mt-0.5 inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-xs text-gray-500 transition-colors hover:bg-gray-100 hover:text-primary-600 dark:hover:bg-dark-700 dark:hover:text-primary-400"
                :title="t('keys.resetRateLimitUsage')"
              >
                <Icon name="refresh" size="xs" />
                {{ t('keys.resetUsage') }}
              </button>
            </div>
            <span v-else class="text-sm text-gray-400 dark:text-dark-500">-</span>
          </template>

          <template #cell-expires_at="{ value }">
            <span v-if="value" :class="[
              'text-sm',
              new Date(value) < new Date() ? 'text-red-500 dark:text-red-400' : 'text-gray-500 dark:text-dark-400'
            ]">
              {{ formatDateTime(value) }}
            </span>
            <span v-else class="text-sm text-gray-400 dark:text-dark-500">{{ t('keys.noExpiration') }}</span>
          </template>

          <template #cell-status="{ value }">
            <span :class="[
              'badge',
              value === 'active' ? 'badge-success' :
              value === 'quota_exhausted' ? 'badge-warning' :
              value === 'expired' ? 'badge-danger' :
              'badge-gray'
            ]">
              {{ t('keys.status.' + value) }}
            </span>
          </template>

          <template #cell-last_used_at="{ value }">
            <span v-if="value" class="text-sm text-gray-500 dark:text-dark-400">
              {{ formatDateTime(value) }}
            </span>
            <span v-else class="text-sm text-gray-400 dark:text-dark-500">-</span>
          </template>

          <template #cell-created_at="{ value }">
            <span class="text-sm text-gray-500 dark:text-dark-400">{{ formatDateTime(value) }}</span>
          </template>

          <template #cell-actions="{ row }">
            <div class="flex items-center gap-1">
              <!-- Use Key Button -->
              <button
                @click="openUseKeyModal(row)"
                class="flex flex-col items-center gap-0.5 rounded-lg p-1.5 text-gray-500 transition-colors hover:bg-[#f3e7df] hover:text-[#a9583e] dark:hover:bg-[#cc785c]/12 dark:hover:text-[#f0b89e]"
              >
                <Icon name="terminal" size="sm" />
                <span class="text-xs">{{ t('keys.useKey') }}</span>
              </button>
              <!-- Import to CC Switch Button -->
              <button
                v-if="!publicSettings?.hide_ccs_import_button"
                @click="importToCcswitch(row)"
                class="flex flex-col items-center gap-0.5 rounded-lg p-1.5 text-gray-500 transition-colors hover:bg-[#f3e7df] hover:text-[#a9583e] dark:hover:bg-[#cc785c]/12 dark:hover:text-[#f0b89e]"
              >
                <Icon name="upload" size="sm" />
                <span class="text-xs">{{ t('keys.importToCcSwitch') }}</span>
              </button>
              <!-- Import to Cockpit Tools Button -->
              <button
                @click="importToCockpitTools(row)"
                class="flex flex-col items-center gap-0.5 rounded-lg p-1.5 text-gray-500 transition-colors hover:bg-[#f3e7df] hover:text-[#a9583e] dark:hover:bg-[#cc785c]/12 dark:hover:text-[#f0b89e]"
                :title="t('keys.importToCockpitToolsHint')"
              >
                <Icon name="upload" size="sm" />
                <span class="text-xs">{{ t('keys.importToCockpitTools') }}</span>
              </button>
              <!-- Toggle Status Button -->
              <button
                @click="toggleKeyStatus(row)"
                :class="[
                  'flex flex-col items-center gap-0.5 rounded-lg p-1.5 transition-colors',
                  row.status === 'active'
                    ? 'text-gray-500 hover:bg-yellow-50 hover:text-yellow-600 dark:hover:bg-yellow-900/20 dark:hover:text-yellow-400'
                    : 'text-gray-500 hover:bg-[#f3e7df] hover:text-[#a9583e] dark:hover:bg-[#cc785c]/12 dark:hover:text-[#f0b89e]'
                ]"
              >
                <Icon v-if="row.status === 'active'" name="ban" size="sm" />
                <Icon v-else name="checkCircle" size="sm" />
                <span class="text-xs">{{ row.status === 'active' ? t('keys.disable') : t('keys.enable') }}</span>
              </button>
              <!-- Edit Button -->
              <button
                @click="editKey(row)"
                class="flex flex-col items-center gap-0.5 rounded-lg p-1.5 text-gray-500 transition-colors hover:bg-gray-100 hover:text-primary-600 dark:hover:bg-dark-700 dark:hover:text-primary-400"
              >
                <Icon name="edit" size="sm" />
                <span class="text-xs">{{ t('common.edit') }}</span>
              </button>
              <!-- Delete Button -->
              <button
                @click="confirmDelete(row)"
                :disabled="row.is_default"
                :title="row.is_default ? t('keys.defaultKeyDeleteDisabled') : t('common.delete')"
                :class="[
                  'flex flex-col items-center gap-0.5 rounded-lg p-1.5 transition-colors',
                  row.is_default
                    ? 'cursor-not-allowed text-gray-300 dark:text-dark-500'
                    : 'text-gray-500 hover:bg-red-50 hover:text-red-600 dark:hover:bg-red-900/20 dark:hover:text-red-400'
                ]"
              >
                <Icon name="trash" size="sm" />
                <span class="text-xs">{{ t('common.delete') }}</span>
              </button>
            </div>
          </template>

          <template #empty>
            <EmptyState
              :title="t('keys.noKeysYet')"
              :description="t('keys.createFirstKey')"
              :action-text="t('keys.createKey')"
              @action="openCreateModal"
            />
          </template>
        </DataTable>
      </template>

      <template #pagination>
        <Pagination
          v-if="pagination.total > 0"
          :page="pagination.page"
          :total="pagination.total"
          :page-size="pagination.page_size"
          @update:page="handlePageChange"
          @update:pageSize="handlePageSizeChange"
        />
      </template>
    </TablePageLayout>

    <!-- Create/Edit Modal -->
    <BaseDialog
      :show="showCreateModal || showEditModal"
      :title="showEditModal ? t('keys.editKey') : t('keys.createKey')"
      :width="formData.enable_multi_group_routing ? 'full' : 'wide'"
      @close="closeModals"
    >
      <form
        id="key-form"
        :class="[
          'grid gap-5',
          formData.enable_multi_group_routing && 'lg:grid-cols-[minmax(0,1fr)_minmax(32rem,44rem)] lg:items-start'
        ]"
        @submit.prevent="handleSubmit"
      >
        <section class="rounded-xl border border-gray-200 bg-white p-4 dark:border-dark-700 dark:bg-dark-900/40 lg:col-start-1">
          <div class="mb-4 flex items-start gap-3">
            <div class="flex h-10 w-10 flex-shrink-0 items-center justify-center rounded-full bg-[#f3e7df] text-[#a9583e] dark:bg-[#cc785c]/12 dark:text-[#f0b89e]">
              <Icon name="key" size="md" />
            </div>
            <div>
              <h4 class="text-sm font-semibold text-gray-900 dark:text-white">
                {{ t('keys.basicInfo') }}
              </h4>
              <p class="mt-1 text-xs leading-5 text-gray-500 dark:text-gray-400">
                {{ t('keys.basicInfoHint') }}
              </p>
            </div>
          </div>

          <div class="space-y-4">
            <div>
              <label class="input-label">{{ t('keys.nameLabel') }}</label>
              <input
                v-model="formData.name"
                type="text"
                required
                class="input"
                :placeholder="t('keys.namePlaceholder')"
                data-tour="key-form-name"
              />
            </div>

            <fieldset v-if="!showEditModal" data-tour="key-form-provider">
              <legend class="input-label">{{ t('keys.providerLabel') }}</legend>
              <div class="grid grid-cols-2 gap-2 sm:grid-cols-4">
                <label
                  v-for="provider in createProviderOptions"
                  :key="provider.value"
                  class="relative min-w-0"
                  :class="provider.count === 0 ? 'cursor-not-allowed' : 'cursor-pointer'"
                >
                  <input type="radio" name="key-provider" :value="provider.value" :checked="createProvider === provider.value" :disabled="provider.count === 0" class="peer sr-only" @change="selectCreateProvider(provider.value)" />
                  <span class="flex h-full flex-col items-center gap-2 rounded-xl border border-gray-200 bg-white px-2 py-3 text-center transition-colors peer-checked:border-primary-500 peer-checked:bg-primary-50/60 peer-checked:ring-1 peer-checked:ring-primary-500 peer-focus-visible:outline peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-primary-500 peer-disabled:opacity-40 dark:border-dark-600 dark:bg-dark-800 dark:peer-checked:border-primary-500 dark:peer-checked:bg-primary-500/10" :class="provider.count > 0 && 'hover:border-primary-300 dark:hover:border-primary-700'">
                    <span class="flex h-8 items-center justify-center gap-1.5" aria-hidden="true">
                      <span v-for="platform in KEY_GROUP_PROVIDER_ICONS[provider.value]" :key="platform" class="flex h-8 w-8 items-center justify-center rounded-lg" :class="platformBadgeLightClass(platform)">
                        <PlatformIcon :platform="platform" size="lg" />
                      </span>
                    </span>
                    <span class="text-sm font-semibold text-gray-800 dark:text-gray-100">{{ provider.label }}</span>
                  </span>
                </label>
              </div>
              <p class="mt-2 text-xs leading-5 text-gray-500 dark:text-gray-400" aria-live="polite">{{ groups.length === 0 ? t('common.noGroupsAvailable') : t(`keys.providerHints.${createProvider}`) }}</p>
            </fieldset>

            <div v-if="!selectedKey?.is_cafe_managed">
              <label class="input-label" for="key-form-group">
                {{
                  formData.enable_multi_group_routing
                    ? t('keys.defaultGroupLabel')
                    : t('keys.groupLabel')
                }}
              </label>
              <Select
                :key="showEditModal ? 'edit' : createProvider"
                id="key-form-group"
                :aria-label="t('keys.groupLabel')"
                :model-value="formData.group_id"
                :options="formGroupOptions"
                :placeholder="t('keys.selectGroup')"
                :empty-text="t('common.noGroupsAvailable')"
                :searchable="true"
                :search-placeholder="t('keys.searchGroup')"
                data-tour="key-form-group"
                @update:model-value="handleDefaultGroupChanged"
              >
                <template #selected="{ option }">
                  <GroupBadge
                    v-if="option"
                    :name="(option as unknown as GroupOption).label"
                    :platform="(option as unknown as GroupOption).platform"
                    :subscription-type="(option as unknown as GroupOption).subscriptionType"
                    :rate-multiplier="(option as unknown as GroupOption).rate"
                    :user-rate-multiplier="(option as unknown as GroupOption).userRate"
                    :peak-rate-enabled="(option as unknown as GroupOption).peakRateEnabled"
                    :peak-start="(option as unknown as GroupOption).peakStart"
                    :peak-end="(option as unknown as GroupOption).peakEnd"
                    :peak-rate-multiplier="(option as unknown as GroupOption).peakRateMultiplier"
                  />
                  <span v-else class="text-gray-400">{{ t('keys.selectGroup') }}</span>
                </template>
                <template #option="{ option, selected }">
                  <GroupPricingPopover
                    class="flex-1"
                  placement="side"
                    :group-name="(option as unknown as GroupOption).label"
                    :platform="(option as unknown as GroupOption).platform"
                    :models="groupModelsFor((option as unknown as GroupOption).value)"
                    :loading="groupPricingLoading"
                    :rate-multiplier="(option as unknown as GroupOption).userRate ?? (option as unknown as GroupOption).rate"
                    :disabled="!groupPricingEnabled"
                    @open="ensureGroupPricing"
                  >
                    <GroupOptionItem
                      :name="(option as unknown as GroupOption).label"
                      :platform="(option as unknown as GroupOption).platform"
                      :subscription-type="(option as unknown as GroupOption).subscriptionType"
                      :rate-multiplier="(option as unknown as GroupOption).rate"
                      :user-rate-multiplier="(option as unknown as GroupOption).userRate"
                      :peak-rate-enabled="(option as unknown as GroupOption).peakRateEnabled"
                      :peak-start="(option as unknown as GroupOption).peakStart"
                      :peak-end="(option as unknown as GroupOption).peakEnd"
                      :peak-rate-multiplier="(option as unknown as GroupOption).peakRateMultiplier"
                      :description="(option as unknown as GroupOption).description"
                      :health="groupHealthFor((option as unknown as GroupOption).value, (option as unknown as GroupOption).label)"
                      :selected="selected"
                    />
                  </GroupPricingPopover>
                </template>
              </Select>
              <div
                v-if="selectedFormGroupHealth"
                class="mt-2 rounded-lg bg-gray-50 px-3 py-2 dark:bg-dark-800/60"
                data-testid="selected-group-health"
              >
                <GroupHealthStrip :health="selectedFormGroupHealth" :points="30" />
              </div>
              <p
                v-if="formData.enable_multi_group_routing"
                class="mt-2 text-xs leading-5 text-gray-500 dark:text-gray-400"
              >
                {{ t('keys.defaultGroupHint') }}
              </p>
            </div>

          </div>
        </section>

        <aside
          v-if="!selectedKey?.is_cafe_managed"
          :class="[
            'key-route-panel flex min-h-0 flex-col rounded-xl border border-gray-200 bg-gray-50/70 dark:border-dark-700 dark:bg-dark-800/40',
            formData.enable_multi_group_routing
              ? 'p-4 lg:sticky lg:top-0 lg:col-start-2 lg:row-start-1 lg:row-span-3'
              : 'px-4 py-3'
          ]"
        >
          <div class="flex items-center justify-between gap-3">
            <div class="key-route-heading flex min-w-0 items-center gap-2">
              <label class="input-label mb-0 flex-shrink-0">{{ t('keys.multiGroupRouting') }}</label>
              <span
                v-if="formData.enable_multi_group_routing"
                class="inline-flex h-5 min-w-5 flex-shrink-0 items-center justify-center rounded-full bg-primary-50 px-1.5 text-[11px] font-semibold text-primary-600 dark:bg-primary-900/30 dark:text-primary-300"
              >
                {{ formData.multi_group_routes.length }}
              </span>
              <span
                class="hidden min-w-0 truncate text-xs text-gray-500 dark:text-gray-400 sm:inline"
                :title="t('keys.multiGroupRoutingHint')"
              >
                {{ t('keys.multiGroupRoutingHint') }}
              </span>
            </div>
            <div class="flex flex-shrink-0 items-center gap-2">
              <button
                v-if="formData.enable_multi_group_routing"
                type="button"
                :class="[
                  'inline-flex h-9 items-center gap-1.5 rounded-lg border border-gray-200 px-2.5 text-sm transition-colors dark:border-dark-600',
                  canAddMultiGroupRoute
                    ? 'text-gray-600 hover:border-gray-300 hover:bg-white hover:text-gray-900 dark:text-gray-300 dark:hover:border-dark-500 dark:hover:bg-dark-700 dark:hover:text-white'
                    : 'cursor-not-allowed text-gray-300 opacity-60 dark:text-dark-500'
                ]"
                :disabled="!canAddMultiGroupRoute"
                :title="canAddMultiGroupRoute ? t('keys.addRoute') : t('keys.allRouteGroupsAdded')"
                @click="addMultiGroupRoute"
              >
                <Icon name="plus" size="sm" />
                <span class="hidden sm:inline">{{ t('keys.addRoute') }}</span>
              </button>
              <button
                type="button"
                :aria-label="t('keys.multiGroupRouting')"
                :aria-pressed="formData.enable_multi_group_routing"
                @click="toggleMultiGroupRouting"
                :class="[
                  'relative inline-flex h-6 w-11 flex-shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors duration-200 ease-in-out focus:outline-none',
                  formData.enable_multi_group_routing
                    ? 'bg-primary-600'
                    : 'bg-gray-200 dark:bg-dark-600'
                ]"
              >
                <span
                  :class="[
                    'pointer-events-none inline-block h-5 w-5 transform rounded-full bg-white shadow ring-0 transition duration-200 ease-in-out',
                    formData.enable_multi_group_routing ? 'translate-x-5' : 'translate-x-0'
                  ]"
                />
              </button>
            </div>
          </div>

          <div v-if="formData.enable_multi_group_routing" class="mt-3 min-h-0">
            <dl class="mb-3 grid grid-cols-2 gap-2" data-testid="key-route-summary">
              <div class="min-w-0 rounded-lg border border-gray-200 bg-white px-3 py-2 dark:border-dark-700 dark:bg-dark-900/40">
                <dt class="text-[11px] text-gray-500 dark:text-gray-400">{{ t('keys.routeSummary.fallbackGroup') }}</dt>
                <dd class="mt-0.5 truncate text-sm font-semibold text-gray-900 dark:text-white" :title="selectedFormGroup?.label">
                  {{ selectedFormGroup?.label ?? t('keys.routeSummary.notSet') }}
                </dd>
              </div>
              <div class="min-w-0 rounded-lg border border-gray-200 bg-white px-3 py-2 dark:border-dark-700 dark:bg-dark-900/40">
                <dt class="text-[11px] text-gray-500 dark:text-gray-400">{{ t('keys.routeSummary.activeRoutes') }}</dt>
                <dd class="mt-0.5 text-sm font-semibold tabular-nums text-gray-900 dark:text-white">
                  {{ enabledRouteCount }} / {{ formData.multi_group_routes.length }}
                </dd>
              </div>
            </dl>
            <div class="mb-3 rounded-lg border border-gray-200 bg-white p-3 dark:border-dark-700 dark:bg-dark-900/40">
              <div class="flex flex-wrap items-center gap-2">
                <label class="inline-flex items-center gap-2 text-sm font-medium text-gray-700 dark:text-gray-200">
                  <input
                    type="checkbox"
                    :checked="hasFirstResponseTimeout"
                    :aria-label="t('keys.firstResponseTimeoutEnable')"
                    @change="toggleFirstResponseTimeout"
                  />
                  {{ t('keys.firstResponseTimeoutEnable') }}
                </label>
                <label class="inline-flex items-center gap-1 text-sm text-gray-600 dark:text-gray-300">
                  <span class="sr-only">{{ t('keys.firstResponseTimeoutBulkSeconds') }}</span>
                  <input
                    v-model.number="formData.first_response_timeout_seconds"
                    type="number"
                    min="1"
                    max="600"
                    step="1"
                    :disabled="!hasFirstResponseTimeout"
                    class="h-8 w-16 rounded-md border border-gray-300 bg-white px-2 text-center tabular-nums dark:border-dark-600 dark:bg-dark-800"
                    :aria-label="t('keys.firstResponseTimeoutBulkSeconds')"
                  />
                  <span>{{ t('keys.seconds') }}</span>
                </label>
                <button
                  type="button"
                  :disabled="!hasFirstResponseTimeout"
                  class="rounded-md border border-gray-200 px-2 py-1 text-xs text-gray-600 transition-colors hover:bg-gray-50 disabled:cursor-not-allowed disabled:opacity-50 dark:border-dark-600 dark:text-gray-300 dark:hover:bg-dark-700"
                  @click="applyFirstResponseTimeoutToRoutes"
                >
                  {{ t('keys.firstResponseTimeoutApplyAll') }}
                </button>
              </div>
              <p class="mt-2 text-xs leading-5 text-gray-500 dark:text-gray-400">
                {{ t('keys.firstResponseTimeoutHint') }}
              </p>
              <details class="mt-1 text-xs leading-5 text-gray-500 dark:text-gray-400">
                <summary class="w-fit cursor-pointer rounded focus-visible:outline focus-visible:outline-2 focus-visible:outline-primary-500">
                  {{ t('keys.firstResponseTimeoutRules') }}
                </summary>
                <p class="mt-1">{{ t('keys.firstResponseTimeoutLimitHint') }}</p>
                <p class="mt-1">{{ t('keys.firstResponseTimeoutScopeHint') }}</p>
              </details>
            </div>
            <VueDraggable
              v-model="formData.multi_group_routes"
              :animation="200"
              handle=".route-drag-handle"
              class="key-route-list divide-y divide-gray-200 overflow-hidden rounded-lg border border-gray-200 bg-white lg:max-h-[calc(100vh-20rem)] lg:overflow-y-auto lg:overscroll-contain dark:divide-dark-700 dark:border-dark-700 dark:bg-dark-900/40"
              @end="handleRouteOrderChanged"
            >
              <div
                v-for="(route, index) in formData.multi_group_routes"
                :key="route.client_id"
                class="key-route-row flex flex-wrap items-center gap-2 p-2.5 transition-colors hover:bg-gray-50 dark:hover:bg-dark-800/70"
              >
                <button
                  type="button"
                  class="route-drag-handle inline-flex h-8 w-8 flex-shrink-0 cursor-grab items-center justify-center rounded-lg text-gray-400 transition-colors hover:bg-gray-100 hover:text-gray-600 active:cursor-grabbing dark:text-gray-500 dark:hover:bg-dark-700 dark:hover:text-gray-300"
                  :title="t('keys.dragRoute')"
                >
                  <Icon name="menu" size="sm" />
                </button>
                <span class="flex h-7 w-7 flex-shrink-0 items-center justify-center rounded-full bg-primary-50 text-xs font-semibold text-primary-600 dark:bg-primary-900/30 dark:text-primary-300">
                  {{ index + 1 }}
                </span>

                <div class="min-w-[12rem] flex-1">
                  <Select
                    :model-value="route.group_id"
                    :options="getRouteGroupOptions(route)"
                    :dropdown-min-width="420"
                    :placeholder="t('keys.selectGroup')"
                    :searchable="true"
                    :search-placeholder="t('keys.searchGroup')"
                    class="w-full"
                    @update:model-value="updateRouteGroup(route, $event)"
                  >
                    <template #selected="{ option }">
                      <span
                        v-if="option && (option as unknown as GroupOption).unavailable"
                        class="flex min-w-0 items-center gap-2 text-amber-700 dark:text-amber-300"
                      >
                        <Icon name="exclamationCircle" size="sm" class="flex-shrink-0" />
                        <span class="truncate text-sm font-medium">{{ (option as unknown as GroupOption).label }}</span>
                      </span>
                      <GroupBadge
                        v-else-if="option"
                        :name="(option as unknown as GroupOption).label"
                        :platform="(option as unknown as GroupOption).platform"
                        :subscription-type="(option as unknown as GroupOption).subscriptionType"
                        :rate-multiplier="(option as unknown as GroupOption).rate"
                        :user-rate-multiplier="(option as unknown as GroupOption).userRate"
                        :peak-rate-enabled="(option as unknown as GroupOption).peakRateEnabled"
                        :peak-start="(option as unknown as GroupOption).peakStart"
                        :peak-end="(option as unknown as GroupOption).peakEnd"
                        :peak-rate-multiplier="(option as unknown as GroupOption).peakRateMultiplier"
                      />
                      <span v-else class="text-gray-400">{{ t('keys.selectGroup') }}</span>
                    </template>
                    <template #option="{ option, selected }">
                      <span
                        v-if="(option as unknown as GroupOption).unavailable"
                        class="flex min-w-0 items-center gap-2 text-amber-700 dark:text-amber-300"
                      >
                        <Icon name="exclamationCircle" size="sm" class="flex-shrink-0" />
                        <span class="truncate text-sm font-medium">{{ (option as unknown as GroupOption).label }}</span>
                      </span>
                      <GroupPricingPopover
                        v-else
                        class="flex-1"
                        placement="side"
                        :group-name="(option as unknown as GroupOption).label"
                        :platform="(option as unknown as GroupOption).platform"
                        :models="groupModelsFor((option as unknown as GroupOption).value)"
                        :loading="groupPricingLoading"
                        :rate-multiplier="(option as unknown as GroupOption).userRate ?? (option as unknown as GroupOption).rate"
                        :disabled="!groupPricingEnabled"
                        @open="ensureGroupPricing"
                      >
                        <GroupOptionItem
                          :name="(option as unknown as GroupOption).label"
                          :platform="(option as unknown as GroupOption).platform"
                          :subscription-type="(option as unknown as GroupOption).subscriptionType"
                          :rate-multiplier="(option as unknown as GroupOption).rate"
                          :user-rate-multiplier="(option as unknown as GroupOption).userRate"
                          :peak-rate-enabled="(option as unknown as GroupOption).peakRateEnabled"
                          :peak-start="(option as unknown as GroupOption).peakStart"
                          :peak-end="(option as unknown as GroupOption).peakEnd"
                          :peak-rate-multiplier="(option as unknown as GroupOption).peakRateMultiplier"
                          :description="(option as unknown as GroupOption).description"
                          :health="groupHealthFor((option as unknown as GroupOption).value, (option as unknown as GroupOption).label)"
                          :selected="selected"
                        />
                      </GroupPricingPopover>
                    </template>
                  </Select>
                </div>

                <label class="flex flex-shrink-0 items-center gap-1 text-xs text-gray-500 dark:text-gray-400">
                  <span class="sr-only">{{ t('keys.firstResponseTimeoutRouteSeconds') }}</span>
                  <span>{{ t('keys.firstResponseTimeoutPrefix') }}</span>
                  <input
                    v-model.number="route.first_response_timeout_seconds"
                    type="number"
                    min="0"
                    max="600"
                    step="1"
                    class="h-8 w-14 rounded-md border border-gray-300 bg-white px-1 text-center tabular-nums dark:border-dark-600 dark:bg-dark-800"
                    :aria-label="t('keys.firstResponseTimeoutRouteSeconds')"
                  />
                  <span>{{ route.first_response_timeout_seconds === 0 ? t('keys.firstResponseTimeoutDisabled') : t('keys.firstResponseTimeoutSuffix') }}</span>
                </label>

                <label
                  class="inline-flex h-8 w-8 flex-shrink-0 cursor-pointer items-center justify-center rounded-lg border border-gray-200 text-gray-300 transition-colors hover:bg-gray-50 focus-within:ring-2 focus-within:ring-primary-500/30 dark:border-dark-600 dark:text-dark-500 dark:hover:bg-dark-700"
                  :class="route.enabled ? 'border-primary-200 text-primary-600 dark:border-primary-800 dark:text-primary-300' : ''"
                  :title="t('keys.routeEnabled')"
                >
                  <input
                    v-model="route.enabled"
                    type="checkbox"
                    class="sr-only"
                    :aria-label="t('keys.routeEnabled')"
                  />
                  <Icon name="check" size="sm" />
                </label>
                <button
                  type="button"
                  class="inline-flex h-8 w-8 flex-shrink-0 items-center justify-center rounded-lg border border-gray-200 text-gray-500 transition-colors hover:border-red-200 hover:bg-red-50 hover:text-red-600 dark:border-dark-600 dark:text-gray-400 dark:hover:border-red-900/60 dark:hover:bg-red-900/20 dark:hover:text-red-300"
                  :title="t('keys.removeRoute')"
                  @click="removeMultiGroupRoute(index)"
                >
                  <Icon name="trash" size="sm" />
                </button>
              </div>
            </VueDraggable>
          </div>
        </aside>

        <section v-if="!selectedKey?.is_cafe_managed" class="rounded-xl border border-gray-200 bg-white p-4 dark:border-dark-700 dark:bg-dark-900/40 lg:col-start-1">
          <div class="mb-4 flex items-start gap-3">
            <div class="flex h-10 w-10 flex-shrink-0 items-center justify-center rounded-full bg-[#fffaf5] text-[#a9583e] ring-1 ring-[#d8cec2] dark:bg-[#cc785c]/12 dark:text-[#f0b89e] dark:ring-[#cc785c]/30">
              <Icon name="creditCard" size="md" />
            </div>
            <div>
              <h4 class="text-sm font-semibold text-gray-900 dark:text-white">
                {{ t('keys.quotaSettings') }}
              </h4>
              <p class="mt-1 text-xs leading-5 text-gray-500 dark:text-gray-400">
                {{ t('keys.quotaSettingsHint') }}
              </p>
            </div>
          </div>

          <div class="space-y-4">
            <div>
              <div class="mb-2 flex items-center justify-between gap-3">
                <label class="input-label mb-0">{{ t('keys.quotaLimit') }}</label>
                <div class="inline-flex items-center gap-2 text-sm text-gray-600 dark:text-gray-300">
                  <span>{{ t('keys.unlimitedQuota') }}</span>
                  <button
                    type="button"
                    :aria-pressed="!formData.enable_quota"
                    @click="formData.enable_quota = !formData.enable_quota"
                    :class="[
                      'relative inline-flex h-7 w-12 flex-shrink-0 rounded-full border-2 border-transparent transition-colors duration-200 ease-in-out focus:outline-none',
                      formData.enable_quota ? 'bg-gray-300 dark:bg-dark-600' : 'bg-primary-600'
                    ]"
                  >
                    <span
                      :class="[
                        'pointer-events-none inline-block h-6 w-6 transform rounded-full bg-white shadow ring-0 transition duration-200 ease-in-out',
                        formData.enable_quota ? 'translate-x-0' : 'translate-x-5'
                      ]"
                    />
                  </button>
                </div>
              </div>
              <div class="relative max-w-sm">
                <span class="absolute left-3 top-1/2 -translate-y-1/2 text-gray-500">{{ CREDIT_SYMBOL }}</span>
                <input
                  v-model.number="formData.quota"
                  type="number"
                  step="0.01"
                  min="0"
                  class="input pl-7"
                  :disabled="!formData.enable_quota"
                  :placeholder="t('keys.quotaAmountPlaceholder')"
                />
              </div>
              <p class="input-hint">{{ t('keys.quotaAmountHint') }}</p>
            </div>

            <div v-if="showEditModal && selectedKey && selectedKey.quota > 0">
              <label class="input-label">{{ t('keys.quotaUsed') }}</label>
              <div class="flex items-center gap-2">
                <div class="flex-1 rounded-lg bg-gray-100 px-3 py-2 dark:bg-dark-700">
                  <span class="font-medium text-gray-900 dark:text-white">
                    {{ formatCreditAmount(selectedKey.quota_used || 0, { minimumFractionDigits: 4, maximumFractionDigits: 4 }) }}
                  </span>
                  <span class="mx-2 text-gray-400">/</span>
                  <span class="text-gray-500 dark:text-gray-400">
                    {{ formatCreditAmount(selectedKey.quota || 0) }}
                  </span>
                </div>
                <button
                  type="button"
                  @click="confirmResetQuota"
                  class="btn btn-secondary text-sm"
                  :title="t('keys.resetQuotaUsed')"
                >
                  {{ t('keys.reset') }}
                </button>
              </div>
            </div>
          </div>
        </section>

        <details class="rounded-xl border border-gray-200 bg-white p-4 dark:border-dark-700 dark:bg-dark-900/40 lg:col-start-1" open>
          <summary class="flex cursor-pointer list-none items-center justify-between gap-3">
            <span class="flex items-start gap-3">
              <span class="flex h-10 w-10 flex-shrink-0 items-center justify-center rounded-full bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-300">
                <Icon name="cog" size="md" />
              </span>
              <span>
                <span class="block text-sm font-semibold text-gray-900 dark:text-white">
                  {{ t('keys.advancedSettings') }}
                </span>
                <span class="mt-1 block text-xs leading-5 text-gray-500 dark:text-gray-400">
                  {{ t('keys.advancedSettingsHint') }}
                </span>
              </span>
            </span>
            <Icon name="chevronDown" size="sm" class="text-gray-400" />
          </summary>

          <div class="mt-4 space-y-5">
            <fieldset v-if="!selectedKey?.is_cafe_managed" data-testid="key-openai-fast-policy">
              <legend id="key-openai-fast-policy-label" class="input-label">
                {{ t('keys.openaiFastPolicyLabel') }}
              </legend>
              <Select
                v-model="formData.openai_fast_policy"
                :options="openaiFastPolicyOptions"
                :searchable="false"
                aria-labelledby="key-openai-fast-policy-label"
                aria-describedby="key-openai-fast-policy-hint"
              />
              <p id="key-openai-fast-policy-hint" class="mt-2 text-xs leading-5 text-gray-500 dark:text-gray-400">
                {{ t('keys.openaiFastPolicyHint') }}
              </p>
            </fieldset>

            <div v-if="accountShareEnabled && !selectedKey?.is_cafe_managed" data-testid="account-pool-strategy">
              <label class="input-label">{{ t('keys.accountPoolStrategyLabel') }}</label>
              <Select
                v-model="formData.account_pool_strategy"
                :options="accountPoolStrategyOptions"
              />
              <p class="mt-2 text-xs leading-5 text-gray-500 dark:text-gray-400">
                {{ t('keys.accountPoolStrategyHint') }}
              </p>
            </div>

            <!-- Custom Key Section (only for create) -->
            <div v-if="!showEditModal" class="space-y-3">
          <div class="flex items-center justify-between">
            <label class="input-label mb-0">{{ t('keys.customKeyLabel') }}</label>
            <button
              type="button"
              @click="formData.use_custom_key = !formData.use_custom_key"
              :class="[
                'relative inline-flex h-5 w-9 flex-shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors duration-200 ease-in-out focus:outline-none',
                formData.use_custom_key ? 'bg-primary-600' : 'bg-gray-200 dark:bg-dark-600'
              ]"
            >
              <span
                :class="[
                  'pointer-events-none inline-block h-4 w-4 transform rounded-full bg-white shadow ring-0 transition duration-200 ease-in-out',
                  formData.use_custom_key ? 'translate-x-4' : 'translate-x-0'
                ]"
              />
            </button>
          </div>
          <div v-if="formData.use_custom_key">
            <input
              v-model="formData.custom_key"
              type="text"
              class="input font-mono"
              :placeholder="t('keys.customKeyPlaceholder')"
              :class="{ 'border-red-500 dark:border-red-500': customKeyError }"
            />
            <p v-if="customKeyError" class="mt-1 text-sm text-red-500">{{ customKeyError }}</p>
            <p v-else class="input-hint">{{ t('keys.customKeyHint') }}</p>
          </div>
            </div>

            <div v-if="showEditModal">
              <label class="input-label">{{ t('keys.statusLabel') }}</label>
              <Select
                v-model="formData.status"
                :options="statusOptions"
                :placeholder="t('keys.selectStatus')"
              />
            </div>

            <!-- IP Restriction Section -->
            <div class="space-y-3">
          <div class="flex items-center justify-between">
            <label class="input-label mb-0">{{ t('keys.ipRestriction') }}</label>
            <button
              type="button"
              @click="formData.enable_ip_restriction = !formData.enable_ip_restriction"
              :class="[
                'relative inline-flex h-5 w-9 flex-shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors duration-200 ease-in-out focus:outline-none',
                formData.enable_ip_restriction ? 'bg-primary-600' : 'bg-gray-200 dark:bg-dark-600'
              ]"
            >
              <span
                :class="[
                  'pointer-events-none inline-block h-4 w-4 transform rounded-full bg-white shadow ring-0 transition duration-200 ease-in-out',
                  formData.enable_ip_restriction ? 'translate-x-4' : 'translate-x-0'
                ]"
              />
            </button>
          </div>

          <div v-if="formData.enable_ip_restriction" class="space-y-4 pt-2">
            <div>
              <label class="input-label">{{ t('keys.ipWhitelist') }}</label>
              <textarea
                v-model="formData.ip_whitelist"
                rows="3"
                class="input font-mono text-sm"
                :placeholder="t('keys.ipWhitelistPlaceholder')"
              />
              <p class="input-hint">{{ t('keys.ipWhitelistHint') }}</p>
            </div>

            <div>
              <label class="input-label">{{ t('keys.ipBlacklist') }}</label>
              <textarea
                v-model="formData.ip_blacklist"
                rows="3"
                class="input font-mono text-sm"
                :placeholder="t('keys.ipBlacklistPlaceholder')"
              />
              <p class="input-hint">{{ t('keys.ipBlacklistHint') }}</p>
            </div>
          </div>
            </div>

            <!-- Rate Limit Section -->
            <div v-if="!selectedKey?.is_cafe_managed" class="space-y-3">
          <div class="flex items-center justify-between">
            <label class="input-label mb-0">{{ t('keys.rateLimitSection') }}</label>
            <button
              type="button"
              @click="formData.enable_rate_limit = !formData.enable_rate_limit"
              :class="[
                'relative inline-flex h-5 w-9 flex-shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors duration-200 ease-in-out focus:outline-none',
                formData.enable_rate_limit ? 'bg-primary-600' : 'bg-gray-200 dark:bg-dark-600'
              ]"
            >
              <span
                :class="[
                  'pointer-events-none inline-block h-4 w-4 transform rounded-full bg-white shadow ring-0 transition duration-200 ease-in-out',
                  formData.enable_rate_limit ? 'translate-x-4' : 'translate-x-0'
                ]"
              />
            </button>
          </div>

          <div v-if="formData.enable_rate_limit" class="space-y-4 pt-2">
            <p class="input-hint -mt-2">{{ t('keys.rateLimitHint') }}</p>
            <!-- 5-Hour Limit -->
            <div>
              <label class="input-label">{{ t('keys.rateLimit5h') }}</label>
              <div class="relative">
                <span class="absolute left-3 top-1/2 -translate-y-1/2 text-gray-500">{{ CREDIT_SYMBOL }}</span>
                <input
                  v-model.number="formData.rate_limit_5h"
                  type="number"
                  step="0.01"
                  min="0"
                  class="input pl-7"
                  :placeholder="'0'"
                />
              </div>
              <!-- Usage info (edit mode only) -->
              <div v-if="showEditModal && selectedKey && selectedKey.rate_limit_5h > 0" class="mt-2">
                <div class="flex items-center gap-2">
                  <div class="flex-1 rounded-lg bg-gray-100 px-3 py-2 dark:bg-dark-700 text-sm">
                    <span :class="[
                      'font-medium',
                      selectedKey.usage_5h >= selectedKey.rate_limit_5h ? 'text-red-500' :
                      selectedKey.usage_5h >= selectedKey.rate_limit_5h * 0.8 ? 'text-yellow-500' :
                      'text-gray-900 dark:text-white'
                    ]">
                      {{ formatCreditAmount(selectedKey.usage_5h || 0, { minimumFractionDigits: 4, maximumFractionDigits: 4 }) }}
                    </span>
                    <span class="mx-2 text-gray-400">/</span>
                    <span class="text-gray-500 dark:text-gray-400">
                      {{ formatCreditAmount(selectedKey.rate_limit_5h || 0) }}
                    </span>
                  </div>
                </div>
                <div class="mt-1 h-1.5 w-full overflow-hidden rounded-full bg-gray-200 dark:bg-dark-600">
                  <div
                    :class="[
                      'h-full rounded-full transition-all',
                      selectedKey.usage_5h >= selectedKey.rate_limit_5h ? 'bg-red-500' :
                      selectedKey.usage_5h >= selectedKey.rate_limit_5h * 0.8 ? 'bg-yellow-500' :
                      'bg-[#cc785c]'
                    ]"
                    :style="{ width: Math.min((selectedKey.usage_5h / selectedKey.rate_limit_5h) * 100, 100) + '%' }"
                  />
                </div>
              </div>
            </div>

            <!-- Daily Limit -->
            <div>
              <label class="input-label">{{ t('keys.rateLimit1d') }}</label>
              <div class="relative">
                <span class="absolute left-3 top-1/2 -translate-y-1/2 text-gray-500">{{ CREDIT_SYMBOL }}</span>
                <input
                  v-model.number="formData.rate_limit_1d"
                  type="number"
                  step="0.01"
                  min="0"
                  class="input pl-7"
                  :placeholder="'0'"
                />
              </div>
              <!-- Usage info (edit mode only) -->
              <div v-if="showEditModal && selectedKey && selectedKey.rate_limit_1d > 0" class="mt-2">
                <div class="flex items-center gap-2">
                  <div class="flex-1 rounded-lg bg-gray-100 px-3 py-2 dark:bg-dark-700 text-sm">
                    <span :class="[
                      'font-medium',
                      selectedKey.usage_1d >= selectedKey.rate_limit_1d ? 'text-red-500' :
                      selectedKey.usage_1d >= selectedKey.rate_limit_1d * 0.8 ? 'text-yellow-500' :
                      'text-gray-900 dark:text-white'
                    ]">
                      {{ formatCreditAmount(selectedKey.usage_1d || 0, { minimumFractionDigits: 4, maximumFractionDigits: 4 }) }}
                    </span>
                    <span class="mx-2 text-gray-400">/</span>
                    <span class="text-gray-500 dark:text-gray-400">
                      {{ formatCreditAmount(selectedKey.rate_limit_1d || 0) }}
                    </span>
                  </div>
                </div>
                <div class="mt-1 h-1.5 w-full overflow-hidden rounded-full bg-gray-200 dark:bg-dark-600">
                  <div
                    :class="[
                      'h-full rounded-full transition-all',
                      selectedKey.usage_1d >= selectedKey.rate_limit_1d ? 'bg-red-500' :
                      selectedKey.usage_1d >= selectedKey.rate_limit_1d * 0.8 ? 'bg-yellow-500' :
                      'bg-[#cc785c]'
                    ]"
                    :style="{ width: Math.min((selectedKey.usage_1d / selectedKey.rate_limit_1d) * 100, 100) + '%' }"
                  />
                </div>
              </div>
            </div>

            <!-- 7-Day Limit -->
            <div>
              <label class="input-label">{{ t('keys.rateLimit7d') }}</label>
              <div class="relative">
                <span class="absolute left-3 top-1/2 -translate-y-1/2 text-gray-500">{{ CREDIT_SYMBOL }}</span>
                <input
                  v-model.number="formData.rate_limit_7d"
                  type="number"
                  step="0.01"
                  min="0"
                  class="input pl-7"
                  :placeholder="'0'"
                />
              </div>
              <!-- Usage info (edit mode only) -->
              <div v-if="showEditModal && selectedKey && selectedKey.rate_limit_7d > 0" class="mt-2">
                <div class="flex items-center gap-2">
                  <div class="flex-1 rounded-lg bg-gray-100 px-3 py-2 dark:bg-dark-700 text-sm">
                    <span :class="[
                      'font-medium',
                      selectedKey.usage_7d >= selectedKey.rate_limit_7d ? 'text-red-500' :
                      selectedKey.usage_7d >= selectedKey.rate_limit_7d * 0.8 ? 'text-yellow-500' :
                      'text-gray-900 dark:text-white'
                    ]">
                      {{ formatCreditAmount(selectedKey.usage_7d || 0, { minimumFractionDigits: 4, maximumFractionDigits: 4 }) }}
                    </span>
                    <span class="mx-2 text-gray-400">/</span>
                    <span class="text-gray-500 dark:text-gray-400">
                      {{ formatCreditAmount(selectedKey.rate_limit_7d || 0) }}
                    </span>
                  </div>
                </div>
                <div class="mt-1 h-1.5 w-full overflow-hidden rounded-full bg-gray-200 dark:bg-dark-600">
                  <div
                    :class="[
                      'h-full rounded-full transition-all',
                      selectedKey.usage_7d >= selectedKey.rate_limit_7d ? 'bg-red-500' :
                      selectedKey.usage_7d >= selectedKey.rate_limit_7d * 0.8 ? 'bg-yellow-500' :
                      'bg-[#cc785c]'
                    ]"
                    :style="{ width: Math.min((selectedKey.usage_7d / selectedKey.rate_limit_7d) * 100, 100) + '%' }"
                  />
                </div>
              </div>
            </div>

            <!-- Reset Rate Limit button (edit mode only) -->
            <div v-if="showEditModal && selectedKey && (selectedKey.rate_limit_5h > 0 || selectedKey.rate_limit_1d > 0 || selectedKey.rate_limit_7d > 0)">
              <button
                type="button"
                @click="confirmResetRateLimit"
                class="btn btn-secondary text-sm"
              >
                {{ t('keys.resetRateLimitUsage') }}
              </button>
            </div>
          </div>

          <div class="mt-5 border-t border-gray-200 pt-4 dark:border-dark-600">
            <div class="flex items-center justify-between">
              <div>
                <label class="input-label mb-0">Token 倍率上限保护</label>
                <p class="input-hint">实际 Token 倍率超过上限时拒绝请求；允许的请求仍按实际倍率计费。</p>
              </div>
              <button type="button" @click="formData.enable_token_multiplier_cap = !formData.enable_token_multiplier_cap" :class="['relative inline-flex h-5 w-9 flex-shrink-0 cursor-pointer rounded-full border-2 border-transparent', formData.enable_token_multiplier_cap ? 'bg-primary-600' : 'bg-gray-200 dark:bg-dark-600']">
                <span :class="['pointer-events-none inline-block h-4 w-4 transform rounded-full bg-white shadow transition', formData.enable_token_multiplier_cap ? 'translate-x-4' : 'translate-x-0']" />
              </button>
            </div>
            <div v-if="formData.enable_token_multiplier_cap" class="mt-3">
              <input v-model.number="formData.token_multiplier_cap" type="number" min="0" step="0.01" class="input" placeholder="例如 0.15" />
              <p class="input-hint">当前密钥最高 Token 倍率，建议填写大于 0 的数值。</p>
            </div>
          </div>
            </div>

            <!-- Expiration Section -->
            <div v-if="!selectedKey?.is_cafe_managed" class="space-y-3">
          <div class="flex items-center justify-between">
            <label class="input-label mb-0">{{ t('keys.expiration') }}</label>
            <button
              type="button"
              @click="formData.enable_expiration = !formData.enable_expiration"
              :class="[
                'relative inline-flex h-5 w-9 flex-shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors duration-200 ease-in-out focus:outline-none',
                formData.enable_expiration ? 'bg-primary-600' : 'bg-gray-200 dark:bg-dark-600'
              ]"
            >
              <span
                :class="[
                  'pointer-events-none inline-block h-4 w-4 transform rounded-full bg-white shadow ring-0 transition duration-200 ease-in-out',
                  formData.enable_expiration ? 'translate-x-4' : 'translate-x-0'
                ]"
              />
            </button>
          </div>

          <div v-if="formData.enable_expiration" class="space-y-4 pt-2">
            <!-- Quick select buttons (for both create and edit mode) -->
            <div class="flex flex-wrap gap-2">
              <button
                v-for="days in ['7', '30', '90']"
                :key="days"
                type="button"
                @click="setExpirationDays(parseInt(days))"
                :class="[
                  'rounded-lg px-3 py-1.5 text-sm transition-colors',
                  formData.expiration_preset === days
                    ? 'bg-primary-100 text-primary-700 dark:bg-primary-900/30 dark:text-primary-400'
                    : 'bg-gray-100 text-gray-600 hover:bg-gray-200 dark:bg-dark-700 dark:text-gray-400 dark:hover:bg-dark-600'
                ]"
              >
                {{ showEditModal ? t('keys.extendDays', { days }) : t('keys.expiresInDays', { days }) }}
              </button>
              <button
                type="button"
                @click="formData.expiration_preset = 'custom'"
                :class="[
                  'rounded-lg px-3 py-1.5 text-sm transition-colors',
                  formData.expiration_preset === 'custom'
                    ? 'bg-primary-100 text-primary-700 dark:bg-primary-900/30 dark:text-primary-400'
                    : 'bg-gray-100 text-gray-600 hover:bg-gray-200 dark:bg-dark-700 dark:text-gray-400 dark:hover:bg-dark-600'
                ]"
              >
                {{ t('keys.customDate') }}
              </button>
            </div>

            <!-- Date picker (always show for precise adjustment) -->
            <div>
              <label class="input-label">{{ t('keys.expirationDate') }}</label>
              <input
                v-model="formData.expiration_date"
                type="datetime-local"
                class="input"
              />
              <p class="input-hint">{{ t('keys.expirationDateHint') }}</p>
            </div>

            <!-- Current expiration display (only in edit mode) -->
            <div v-if="showEditModal && selectedKey?.expires_at" class="text-sm">
              <span class="text-gray-500 dark:text-gray-400">{{ t('keys.currentExpiration') }}: </span>
              <span class="font-medium text-gray-900 dark:text-white">
                {{ formatDateTime(selectedKey.expires_at) }}
              </span>
            </div>
          </div>
            </div>

            <div class="mt-5 border-t border-gray-200 pt-4 dark:border-dark-600">
              <div class="flex items-center justify-between gap-3">
                <div>
                  <label for="key-risk-mute" class="input-label mb-0">{{ t('keys.riskAlerts.muted') }}</label>
                  <p id="key-risk-mute-hint" class="input-hint">{{ t('keys.riskAlerts.mutedHint') }}</p>
                </div>
                <button
                  id="key-risk-mute"
                  type="button"
                  role="switch"
                  :aria-checked="formData.risk_alerts_muted"
                  aria-describedby="key-risk-mute-hint"
                  :class="['relative inline-flex h-5 w-9 flex-shrink-0 cursor-pointer rounded-full border-2 border-transparent', formData.risk_alerts_muted ? 'bg-primary-600' : 'bg-gray-200 dark:bg-dark-600']"
                  @click="formData.risk_alerts_muted = !formData.risk_alerts_muted"
                >
                  <span :class="['pointer-events-none inline-block h-4 w-4 transform rounded-full bg-white shadow transition', formData.risk_alerts_muted ? 'translate-x-4' : 'translate-x-0']" />
                </button>
              </div>
            </div>
          </div>
        </details>
      </form>
      <template #footer>
        <div class="flex justify-end gap-3">
          <button @click="closeModals" type="button" class="btn btn-secondary">
            {{ t('common.cancel') }}
          </button>
          <button
            form="key-form"
            type="submit"
            :disabled="submitting"
            class="btn btn-primary"
            data-tour="key-form-submit"
          >
            <svg
              v-if="submitting"
              class="-ml-1 mr-2 h-4 w-4 animate-spin"
              fill="none"
              viewBox="0 0 24 24"
            >
              <circle
                class="opacity-25"
                cx="12"
                cy="12"
                r="10"
                stroke="currentColor"
                stroke-width="4"
              ></circle>
              <path
                class="opacity-75"
                fill="currentColor"
                d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"
              ></path>
            </svg>
            {{
              submitting
                ? t('keys.saving')
                : showEditModal
                  ? t('common.update')
                  : t('common.create')
            }}
          </button>
        </div>
      </template>
    </BaseDialog>

    <!-- Delete Confirmation Dialog -->
    <ConfirmDialog
      :show="showDeleteDialog"
      :title="t('keys.deleteKey')"
      :message="t('keys.deleteConfirmMessage', { name: selectedKey?.name })"
      :confirm-text="t('common.delete')"
      :cancel-text="t('common.cancel')"
      :danger="true"
      @confirm="handleDelete"
      @cancel="showDeleteDialog = false"
    />

    <!-- Reset Quota Confirmation Dialog -->
    <ConfirmDialog
      :show="showResetQuotaDialog"
      :title="t('keys.resetQuotaTitle')"
      :message="t('keys.resetQuotaConfirmMessage', { name: selectedKey?.name, used: selectedKey?.quota_used?.toFixed(4) })"
      :confirm-text="t('keys.reset')"
      :cancel-text="t('common.cancel')"
      :danger="true"
      @confirm="resetQuotaUsed"
      @cancel="showResetQuotaDialog = false"
    />

    <!-- Reset Rate Limit Confirmation Dialog -->
    <ConfirmDialog
      :show="showResetRateLimitDialog"
      :title="t('keys.resetRateLimitTitle')"
      :message="t('keys.resetRateLimitConfirmMessage', { name: selectedKey?.name })"
      :confirm-text="t('keys.reset')"
      :cancel-text="t('common.cancel')"
      :danger="true"
      @confirm="resetRateLimitUsage"
      @cancel="showResetRateLimitDialog = false"
    />

    <!-- Use Key Modal -->
    <UseKeyModal
      :show="showUseKeyModal"
      :api-key="selectedKey?.key || ''"
      :base-url="publicSettings?.api_base_url || ''"
      :platform="selectedKey?.group?.platform || null"
      :allow-messages-dispatch="selectedKey?.group?.allow_messages_dispatch || false"
      :unified-access="selectedKey ? apiKeySupportsUnifiedAccess(selectedKey) : false"
      :unified-capabilities="selectedKey ? apiKeyUnifiedAccessCapabilities(selectedKey) : undefined"
      @close="closeUseKeyModal"
    />

    <!-- CCS Client Selection Dialog for Antigravity -->
    <BaseDialog
      :show="showCcsClientSelect"
      :title="t('keys.ccsClientSelect.title')"
      width="narrow"
      @close="closeCcsClientSelect"
    >
      <div class="space-y-4">
        <p class="text-sm text-gray-600 dark:text-gray-400">
          {{ t('keys.ccsClientSelect.description') }}
	        </p>
	        <div class="grid grid-cols-2 gap-3">
	          <button
	            @click="handleCcsClientSelect('claude')"
	            class="flex flex-col items-center gap-2 p-4 rounded-xl border-2 border-gray-200 dark:border-dark-600 hover:border-primary-500 dark:hover:border-primary-500 hover:bg-primary-50 dark:hover:bg-primary-900/20 transition-all"
	          >
	            <Icon name="terminal" size="xl" class="text-gray-600 dark:text-gray-400" />
	            <span class="font-medium text-gray-900 dark:text-white">{{
	              t('keys.ccsClientSelect.claudeCode')
	            }}</span>
	            <span class="text-xs text-gray-500 dark:text-gray-400">{{
	              t('keys.ccsClientSelect.claudeCodeDesc')
	            }}</span>
	          </button>
	          <button
	            @click="handleCcsClientSelect('gemini')"
	            class="flex flex-col items-center gap-2 p-4 rounded-xl border-2 border-gray-200 dark:border-dark-600 hover:border-primary-500 dark:hover:border-primary-500 hover:bg-primary-50 dark:hover:bg-primary-900/20 transition-all"
	          >
	            <Icon name="sparkles" size="xl" class="text-gray-600 dark:text-gray-400" />
	            <span class="font-medium text-gray-900 dark:text-white">{{
	              t('keys.ccsClientSelect.geminiCli')
	            }}</span>
	            <span class="text-xs text-gray-500 dark:text-gray-400">{{
	              t('keys.ccsClientSelect.geminiCliDesc')
	            }}</span>
	          </button>
	        </div>
	      </div>
      <template #footer>
        <div class="flex justify-end">
          <button @click="closeCcsClientSelect" class="btn btn-secondary">
            {{ t('common.cancel') }}
          </button>
        </div>
      </template>
    </BaseDialog>

    <!-- Cockpit Tools Install / Fallback Dialog -->
    <BaseDialog
      :show="showCockpitToolsInstallDialog"
      :title="t('keys.cockpitToolsInstall.title')"
      width="narrow"
      @close="closeCockpitToolsInstallDialog"
    >
      <div class="space-y-4">
        <p class="text-sm leading-6 text-gray-600 dark:text-gray-400">
          {{ t('keys.cockpitToolsInstall.description') }}
        </p>
        <div class="rounded-lg border border-[#d8cec2] bg-[#fffaf5] p-3 text-sm text-[#504f49] dark:border-[#cc785c]/30 dark:bg-[#cc785c]/10 dark:text-[#f0b89e]">
          {{ t('keys.cockpitToolsInstall.fallbackHint') }}
        </div>
      </div>
      <template #footer>
        <div class="flex flex-wrap justify-end gap-3">
          <button
            type="button"
            class="btn btn-secondary"
            @click="downloadPendingCockpitToolsImport"
          >
            <Icon name="download" size="sm" class="mr-2" />
            {{ t('keys.cockpitToolsInstall.downloadJson') }}
          </button>
          <a
            href="https://github.com/jlcodes99/cockpit-tools/releases/latest"
            target="_blank"
            rel="noopener noreferrer"
            class="btn btn-primary"
          >
            {{ t('keys.cockpitToolsInstall.downloadApp') }}
          </a>
        </div>
      </template>
    </BaseDialog>

    <!-- Group Selector Dropdown (Teleported to body to avoid overflow clipping) -->
    <Teleport to="body">
      <div
        v-if="groupSelectorKeyId !== null && dropdownPosition"
        ref="dropdownRef"
        data-pricing-anchor
        class="animate-in fade-in slide-in-from-top-2 fixed z-[100000020] w-max min-w-[380px] overflow-hidden rounded-xl bg-white shadow-lg ring-1 ring-black/5 duration-200 dark:bg-dark-800 dark:ring-white/10"
        style="pointer-events: auto !important;"
        :style="{
          top: dropdownPosition.top !== undefined ? dropdownPosition.top + 'px' : undefined,
          bottom: dropdownPosition.bottom !== undefined ? dropdownPosition.bottom + 'px' : undefined,
          left: dropdownPosition.left + 'px'
        }"
      >
        <!-- Search box -->
        <div class="border-b border-gray-100 p-2 dark:border-dark-700">
          <div class="relative">
            <svg class="absolute left-2.5 top-1/2 h-4 w-4 -translate-y-1/2 text-gray-400" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2">
              <path stroke-linecap="round" stroke-linejoin="round" d="M21 21l-6-6m2-5a7 7 0 11-14 0 7 7 0 0114 0z" />
            </svg>
            <input
              v-model="groupSearchQuery"
              type="text"
              class="w-full rounded-lg border border-gray-200 bg-gray-50 py-1.5 pl-8 pr-3 text-sm text-gray-900 placeholder-gray-400 outline-none focus:border-primary-300 focus:ring-1 focus:ring-primary-300 dark:border-dark-600 dark:bg-dark-700 dark:text-white dark:placeholder-gray-500 dark:focus:border-primary-600 dark:focus:ring-primary-600"
              :placeholder="t('keys.searchGroup')"
              @click.stop
            />
          </div>
        </div>
        <!-- Group list -->
        <div class="max-h-80 overflow-y-auto p-1.5">
          <button
            v-for="option in filteredGroupOptions"
            :key="option.value ?? 'null'"
            @click="changeGroup(selectedKeyForGroup!, option.value)"
            :class="[
              'flex w-full items-center justify-between rounded-lg px-3 py-2.5 text-sm transition-colors',
              'border-b border-gray-100 last:border-0 dark:border-dark-700',
              selectedKeyForGroup?.group_id === option.value ||
              (!selectedKeyForGroup?.group_id && option.value === null)
                ? 'bg-primary-50 dark:bg-primary-900/20'
                : 'hover:bg-gray-100 dark:hover:bg-dark-700'
            ]"
            :title="groupPricingEnabled ? undefined : option.description || undefined"
          >
            <GroupPricingPopover
              class="flex-1"
              placement="side"
              :group-name="option.label"
              :platform="option.platform"
              :models="groupModelsFor(option.value)"
              :loading="groupPricingLoading"
              :rate-multiplier="option.userRate ?? option.rate"
              :disabled="!groupPricingEnabled || option.value === null"
              @open="ensureGroupPricing"
            >
              <GroupOptionItem
                :name="option.label"
                :platform="option.platform"
                :subscription-type="option.subscriptionType"
                :rate-multiplier="option.rate"
                :user-rate-multiplier="option.userRate"
                :peak-rate-enabled="option.peakRateEnabled"
                :peak-start="option.peakStart"
                :peak-end="option.peakEnd"
                :peak-rate-multiplier="option.peakRateMultiplier"
                :description="option.description"
                :selected="
                  selectedKeyForGroup?.group_id === option.value ||
                  (!selectedKeyForGroup?.group_id && option.value === null)
                "
              />
            </GroupPricingPopover>
          </button>
          <!-- Empty state when search has no results -->
          <div v-if="filteredGroupOptions.length === 0" class="py-4 text-center text-sm text-gray-400 dark:text-gray-500">
            {{ t('keys.noGroupFound') }}
          </div>
        </div>
      </div>
    </Teleport>
  </AppLayout>
</template>

<script setup lang="ts">
import { ref, computed, watch, nextTick, onMounted, onUnmounted, type ComponentPublicInstance } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { VueDraggable } from 'vue-draggable-plus'
import { keysAPI, authAPI, usageAPI, userGroupsAPI } from '@/api'
import AppLayout from '@/components/layout/AppLayout.vue'
import TablePageLayout from '@/components/layout/TablePageLayout.vue'
import DataTable from '@/components/common/DataTable.vue'
import Pagination from '@/components/common/Pagination.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import EmptyState from '@/components/common/EmptyState.vue'
import Select from '@/components/common/Select.vue'
import SearchInput from '@/components/common/SearchInput.vue'
import Icon from '@/components/icons/Icon.vue'
import UseKeyModal from '@/components/keys/UseKeyModal.vue'
import KeyRiskAlerts from '@/components/keys/KeyRiskAlerts.vue'
import EndpointPopover from '@/components/keys/EndpointPopover.vue'
import GroupBadge from '@/components/common/GroupBadge.vue'
import GroupOptionItem from '@/components/common/GroupOptionItem.vue'
import GroupHealthStrip from '@/components/common/GroupHealthStrip.vue'
import GroupPricingPopover from '@/components/keys/GroupPricingPopover.vue'
import { useGroupHealth } from '@/composables/useGroupHealth'
import { useGroupModelPricing } from '@/composables/useGroupModelPricing'
import { getPersistedPageSize } from '@/composables/usePersistedPageSize'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { useOnboardingStore } from '@/stores/onboarding'
import { useClipboard } from '@/composables/useClipboard'
import type {
  AccountPoolStrategy,
  OpenAIFastPolicy,
  ApiKey,
  ApiKeyMultiGroupRoute,
  Group,
  PublicSettings,
  SubscriptionType,
  GroupPlatform,
  GroupRoutingScope
} from '@/types'
import type { Column } from '@/components/common/types'
import type { BatchApiKeyUsageStats } from '@/api/usage'
import { formatDateTime } from '@/utils/format'
import { CREDIT_SYMBOL, formatCreditAmount } from '@/utils/credits'
import { maskApiKey } from '@/utils/maskApiKey'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import { platformBadgeLightClass } from '@/utils/platformColors'
import { KEY_GROUP_PROVIDERS, KEY_GROUP_PROVIDER_ICONS, getKeyGroupProvider, type KeyGroupProvider } from '@/utils/keyGroupProviders'
import {
  buildCcSwitchImportDeeplink,
  buildCcSwitchUsageScript,
  type CcSwitchClientType
} from '@/utils/ccswitchImport'
import {
  apiKeySupportsUnifiedAccess,
  apiKeyUnifiedAccessCapabilities
} from '@/utils/apiKeyCapabilities'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()

// Helper to format date for datetime-local input
const formatDateTimeLocal = (isoDate: string): string => {
  const date = new Date(isoDate)
  const pad = (n: number) => n.toString().padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`
}

const INVALID_FILE_CHARS_REGEX = new RegExp(`[<>:"/\\\\|?*\\u0000-\\u001F]`, 'g')
let routeClientIdSeed = 0

interface GroupOption {
  [key: string]: unknown
  value: number
  label: string
  description: string | null
  rate: number
  userRate: number | null
  peakRateEnabled: boolean
  peakStart: string
  peakEnd: string
  peakRateMultiplier: number
  subscriptionType: SubscriptionType
  platform: GroupPlatform
  status: Group['status']
  routingScope: GroupRoutingScope
  allowImageGeneration: boolean
  imageRateIndependent: boolean
  imageRate: number
  disabled?: boolean
  unavailable?: boolean
}

interface ApiKeyMultiGroupRouteForm {
  client_id: string
  group_id: number | null
  priority: number
  enabled: boolean
  first_response_timeout_seconds: number
}

const appStore = useAppStore()
const authStore = useAuthStore()
const onboardingStore = useOnboardingStore()
const { copyToClipboard: clipboardCopy } = useClipboard()

const columns = computed<Column[]>(() => [
  { key: 'name', label: t('common.name'), sortable: true },
  { key: 'key', label: t('keys.apiKey'), sortable: false },
  { key: 'group', label: t('keys.group'), sortable: false },
  { key: 'current_concurrency', label: t('keys.currentConcurrency'), sortable: false },
  { key: 'usage', label: t('keys.usage'), sortable: false },
  { key: 'rate_limit', label: t('keys.rateLimitColumn'), sortable: false },
  { key: 'expires_at', label: t('keys.expiresAt'), sortable: true },
  { key: 'status', label: t('common.status'), sortable: true },
  { key: 'last_used_at', label: t('keys.lastUsedAt'), sortable: true },
  { key: 'created_at', label: t('keys.created'), sortable: true },
  { key: 'actions', label: t('common.actions'), sortable: false }
])

const apiKeys = ref<ApiKey[]>([])
const groups = ref<Group[]>([])
const editingRouteGroupsByID = ref(new Map<number, Group>())
const loading = ref(false)
const submitting = ref(false)
const now = ref(new Date())
let resetTimer: ReturnType<typeof setInterval> | null = null
const usageStats = ref<Record<string, BatchApiKeyUsageStats>>({})
const usageLoading = ref(false)
const userGroupRates = ref<Record<number, number>>({})
const { load: loadGroupHealth, healthFor: groupHealthFor } = useGroupHealth()
let groupHealthLoaded = false
const ensureGroupHealth = () => {
  if (groupHealthLoaded) return
  groupHealthLoaded = true
  void loadGroupHealth()
}

const pagination = ref({
  page: 1,
  page_size: getPersistedPageSize(),
  total: 0,
  pages: 0
})
const sortState = ref({
  sort_by: 'created_at',
  sort_order: 'desc' as 'asc' | 'desc'
})

// Filter state
const filterSearch = ref('')
const filterStatus = ref('')
const filterGroupId = ref<string | number>('')

const showCreateModal = ref(false)
const showEditModal = ref(false)
const showDeleteDialog = ref(false)
const showResetQuotaDialog = ref(false)
const showResetRateLimitDialog = ref(false)
const showUseKeyModal = ref(false)
const showCcsClientSelect = ref(false)
const showCockpitToolsInstallDialog = ref(false)
const pendingCcsRow = ref<ApiKey | null>(null)
const pendingCockpitToolsRow = ref<ApiKey | null>(null)
const selectedKey = ref<ApiKey | null>(null)
const copiedKeyId = ref<number | null>(null)
const groupSelectorKeyId = ref<number | null>(null)
const publicSettings = ref<PublicSettings | null>(null)
// Fail closed: hide account-pool controls until the server explicitly enables sharing.
const accountShareEnabled = computed(() => publicSettings.value?.account_share_enabled === true)
// Group model pricing comes from the "available channels" API, which is empty when that feature is off.
const groupPricingEnabled = computed(() => publicSettings.value?.available_channels_enabled === true)
const {
  ensureLoaded: ensureGroupPricing,
  modelsFor: groupModelsFor,
  loading: groupPricingLoading
} = useGroupModelPricing()
const dropdownRef = ref<HTMLElement | null>(null)
const dropdownPosition = ref<{ top?: number; bottom?: number; left: number } | null>(null)
const groupButtonRefs = ref<Map<number, HTMLElement>>(new Map())
let abortController: AbortController | null = null

const postCreateRedirect = computed(() => sanitizeInternalRedirect(route.query.redirect))

// Get the currently selected key for group change
const selectedKeyForGroup = computed(() => {
  if (groupSelectorKeyId.value === null) return null
  return apiKeys.value.find((k) => k.id === groupSelectorKeyId.value) || null
})

const isSmartRoutingKey = (key: ApiKey) => (key.multi_group_routes?.length ?? 0) > 0
const SMART_ROUTE_PREVIEW_LIMIT = 3

interface SmartRoutePreviewGroup {
  route: ApiKeyMultiGroupRoute
  group: Group
  index: number
}

const smartRouteGroups = (key: ApiKey): SmartRoutePreviewGroup[] => {
  const groupsById = new Map((key.route_groups || []).map((group) => [group.id, group]))
  return [...(key.multi_group_routes || [])]
    .map((route, index) => ({ route, index }))
    .filter((item) => item.route.enabled)
    .sort((a, b) => {
      const priorityA = a.route.priority > 0 ? a.route.priority : 100
      const priorityB = b.route.priority > 0 ? b.route.priority : 100
      return priorityA === priorityB ? a.index - b.index : priorityA - priorityB
    })
    .map(({ route, index }) => ({ route, index, group: groupsById.get(route.group_id) }))
    .filter((item): item is SmartRoutePreviewGroup => Boolean(item.group))
}

const smartRoutePreviewGroups = (key: ApiKey) => smartRouteGroups(key).slice(0, SMART_ROUTE_PREVIEW_LIMIT)

const smartRouteOverflowCount = (key: ApiKey) => {
  return Math.max(0, smartRouteGroups(key).length - SMART_ROUTE_PREVIEW_LIMIT)
}

const apiKeyCapabilityItems = (key: ApiKey) => {
  const capabilities = apiKeyUnifiedAccessCapabilities(key)
  const unifiedAccess = apiKeySupportsUnifiedAccess(key)
  if (!unifiedAccess && !isSmartRoutingKey(key)) {
    return []
  }
  return [
    {
      key: 'chat',
      label: t('keys.capabilities.chat'),
      icon: 'chat' as const,
      enabled: capabilities.chat
    },
    {
      key: 'image',
      label: t('keys.capabilities.image'),
      icon: 'image' as const,
      enabled: capabilities.image
    },
    {
      key: 'video',
      label: capabilities.video
        ? t('keys.capabilities.video')
        : t('keys.capabilities.videoDisabled'),
      icon: 'sparkles' as const,
      enabled: capabilities.video
    }
  ].filter((item) => item.enabled || (item.key === 'video' && unifiedAccess))
}

const setGroupButtonRef = (keyId: number, el: Element | ComponentPublicInstance | null) => {
  if (el instanceof HTMLElement) {
    groupButtonRefs.value.set(keyId, el)
  } else {
    groupButtonRefs.value.delete(keyId)
  }
}

const riskAlertsRef = ref<InstanceType<typeof KeyRiskAlerts> | null>(null)

const formData = ref({
  risk_alerts_muted: false,
  name: '',
  group_id: null as number | null,
  enable_multi_group_routing: false,
  multi_group_routes: [] as ApiKeyMultiGroupRouteForm[],
  first_response_timeout_seconds: 30,
  account_pool_strategy: 'shared_only' as AccountPoolStrategy,
  openai_fast_policy: 'passthrough' as OpenAIFastPolicy,
  status: 'active' as 'active' | 'inactive',
  use_custom_key: false,
  custom_key: '',
  enable_ip_restriction: false,
  ip_whitelist: '',
  ip_blacklist: '',
  // Quota settings (empty = unlimited)
  enable_quota: false,
  quota: null as number | null,
  // Rate limit settings
  enable_rate_limit: false,
  rate_limit_5h: null as number | null,
  rate_limit_1d: null as number | null,
  rate_limit_7d: null as number | null,
  enable_token_multiplier_cap: false,
  token_multiplier_cap: null as number | null,
  enable_expiration: false,
  expiration_preset: '30' as '7' | '30' | '90' | 'custom',
  expiration_date: ''
})

// 自定义Key验证
const customKeyError = computed(() => {
  if (!formData.value.use_custom_key || !formData.value.custom_key) {
    return ''
  }
  const key = formData.value.custom_key
  if (key.length < 16) {
    return t('keys.customKeyTooShort')
  }
  // 检查字符：只允许字母、数字、下划线、连字符
  if (!/^[a-zA-Z0-9_-]+$/.test(key)) {
    return t('keys.customKeyInvalidChars')
  }
  return ''
})

const statusOptions = computed(() => [
  { value: 'active', label: t('common.active') },
  { value: 'inactive', label: t('common.inactive') }
])

const createRouteClientId = () => `route-${Date.now()}-${routeClientIdSeed++}`

const renumberMultiGroupRoutePriorities = () => {
  formData.value.multi_group_routes.forEach((route, index) => {
    route.priority = index + 1
  })
}

const createDefaultRoute = (
  groupId: number | null = formData.value.group_id,
): ApiKeyMultiGroupRouteForm => ({
  client_id: createRouteClientId(),
  group_id: groupId,
  priority: formData.value.multi_group_routes.length + 1,
  enabled: true,
  first_response_timeout_seconds: hasFirstResponseTimeout.value
    ? suggestedFirstResponseTimeout(formData.value.first_response_timeout_seconds)
    : 0
})

const isValidFirstResponseTimeout = (value: unknown): value is number => (
  typeof value === 'number' && Number.isInteger(value) && value >= 1 && value <= 600
)

const suggestedFirstResponseTimeout = (value: unknown) => (
  isValidFirstResponseTimeout(value) ? value : 30
)

const hasFirstResponseTimeout = computed(() => formData.value.multi_group_routes.some(
  (route) => route.first_response_timeout_seconds > 0
))

const applyFirstResponseTimeoutToRoutes = () => {
  const seconds = formData.value.first_response_timeout_seconds
  if (!isValidFirstResponseTimeout(seconds)) {
    appStore.showError(t('keys.firstResponseTimeoutInvalid'))
    return
  }
  formData.value.multi_group_routes.forEach((route) => {
    route.first_response_timeout_seconds = seconds
  })
}

const toggleFirstResponseTimeout = () => {
  if (hasFirstResponseTimeout.value) {
    formData.value.multi_group_routes.forEach((route) => {
      route.first_response_timeout_seconds = 0
    })
    return
  }
  applyFirstResponseTimeoutToRoutes()
}

const getNextRouteGroupId = () => {
  const used = new Set(
    formData.value.multi_group_routes.map((route) => route.group_id)
  )
  return groups.value.find((group) => !used.has(group.id))?.id ?? null
}

const toggleMultiGroupRouting = () => {
  formData.value.enable_multi_group_routing = !formData.value.enable_multi_group_routing
  if (formData.value.enable_multi_group_routing && formData.value.multi_group_routes.length === 0) {
    formData.value.multi_group_routes = [createDefaultRoute()]
  }
  renumberMultiGroupRoutePriorities()
}

const addMultiGroupRoute = () => {
  const groupId = getNextRouteGroupId()
  if (groupId === null || formData.value.multi_group_routes.some((route) => route.group_id === null)) {
    return
  }
  formData.value.multi_group_routes.push(createDefaultRoute(groupId))
  renumberMultiGroupRoutePriorities()
}

const removeMultiGroupRoute = (index: number) => {
  formData.value.multi_group_routes.splice(index, 1)
  renumberMultiGroupRoutePriorities()
}

const handleRouteOrderChanged = () => {
  renumberMultiGroupRoutePriorities()
}

const updateRouteGroup = (route: ApiKeyMultiGroupRouteForm, value: string | number | boolean | null) => {
  route.group_id = typeof value === 'number' ? value : null
}

const handleDefaultGroupChanged = (value: string | number | boolean | null) => {
  formData.value.group_id = typeof value === 'number' ? value : null
}

const normalizeRouteForm = (route: ApiKeyMultiGroupRoute): ApiKeyMultiGroupRouteForm => ({
  client_id: createRouteClientId(),
  group_id: route.group_id,
  priority: route.priority || 100,
  enabled: route.enabled,
  first_response_timeout_seconds: route.first_response_timeout_seconds || 0
})

const normalizeRouteForms = (routes: ApiKeyMultiGroupRoute[]): ApiKeyMultiGroupRouteForm[] => {
  const normalized = routes
    .map((route, index) => ({ route, index }))
    .sort((a, b) => {
      const priorityA = a.route.priority > 0 ? a.route.priority : 100
      const priorityB = b.route.priority > 0 ? b.route.priority : 100
      return priorityA === priorityB ? a.index - b.index : priorityA - priorityB
    })
    .map(({ route }) => normalizeRouteForm(route))
  normalized.forEach((route, index) => {
    route.priority = index + 1
  })
  return normalized
}

const buildMultiGroupRoutes = (): ApiKeyMultiGroupRoute[] => {
  return formData.value.multi_group_routes.map((route, index) => {
    const firstResponseTimeoutSeconds = route.first_response_timeout_seconds
    return {
      group_id: route.group_id as number,
      priority: index + 1,
      weight: 1,
      cooldown_seconds: 30,
      enabled: Boolean(route.enabled),
      ...(firstResponseTimeoutSeconds > 0
        ? { first_response_timeout_seconds: firstResponseTimeoutSeconds }
        : {})
    }
  })
}

const validateMultiGroupRoutes = (): ApiKeyMultiGroupRoute[] | null => {
  if (!formData.value.enable_multi_group_routing) {
    return []
  }
  if (formData.value.multi_group_routes.length === 0) {
    appStore.showError(t('keys.routeRequired'))
    return null
  }
  if (formData.value.multi_group_routes.some((route) => route.group_id === null)) {
    appStore.showError(t('keys.routeGroupRequired'))
    return null
  }
  if (formData.value.multi_group_routes.some((route) => (
    !Number.isInteger(route.first_response_timeout_seconds) ||
    route.first_response_timeout_seconds < 0 ||
    route.first_response_timeout_seconds > 600
  ))) {
    appStore.showError(t('keys.firstResponseTimeoutInvalid'))
    return null
  }
  const routeGroupIds = formData.value.multi_group_routes.map((route) => route.group_id)
  if (new Set(routeGroupIds).size !== routeGroupIds.length) {
    appStore.showError(t('keys.routeDuplicateGroup'))
    return null
  }
  return buildMultiGroupRoutes()
}

// Filter dropdown options
const groupFilterOptions = computed(() => [
  { value: '', label: t('keys.allGroups') },
  { value: 0, label: t('keys.noGroup') },
  ...groups.value.map((g) => ({ value: g.id, label: g.name }))
])

const statusFilterOptions = computed(() => [
  { value: '', label: t('keys.allStatus') },
  { value: 'active', label: t('keys.status.active') },
  { value: 'inactive', label: t('keys.status.inactive') },
  { value: 'quota_exhausted', label: t('keys.status.quota_exhausted') },
  { value: 'expired', label: t('keys.status.expired') }
])

const openaiFastPolicyOptions = computed(() => [
  { value: 'passthrough', label: t('keys.openaiFastPolicy.passthrough') },
  { value: 'force', label: t('keys.openaiFastPolicy.force') },
  { value: 'filter', label: t('keys.openaiFastPolicy.filter') }
])

const accountPoolStrategyOptions = computed(() => [
  { value: 'shared_only', label: t('keys.accountPoolStrategy.sharedOnly') },
  { value: 'private_first', label: t('keys.accountPoolStrategy.privateFirst') },
  { value: 'private_only', label: t('keys.accountPoolStrategy.privateOnly') }
])

const accountPoolStrategyLabel = (strategy: AccountPoolStrategy | string) => {
  switch (strategy) {
    case 'private_first':
      return t('keys.accountPoolStrategy.privateFirst')
    case 'private_only':
      return t('keys.accountPoolStrategy.privateOnly')
    default:
      return t('keys.accountPoolStrategy.sharedOnly')
  }
}

const onFilterChange = () => {
  pagination.value.page = 1
  loadApiKeys()
}

const onGroupFilterChange = (value: string | number | boolean | null) => {
  filterGroupId.value = value as string | number
  onFilterChange()
}

const onStatusFilterChange = (value: string | number | boolean | null) => {
  filterStatus.value = value as string
  onFilterChange()
}

// Convert groups to Select options format with rate multiplier and subscription type
const groupOptionFromGroup = (group: Group, overrides: Partial<GroupOption> = {}): GroupOption => ({
    value: group.id,
    label: group.name,
    description: group.description,
    rate: group.rate_multiplier,
    userRate: userGroupRates.value[group.id] ?? null,
    peakRateEnabled: group.peak_rate_enabled,
    peakStart: group.peak_start,
    peakEnd: group.peak_end,
    peakRateMultiplier: group.peak_rate_multiplier,
    subscriptionType: group.subscription_type,
    platform: group.platform,
    status: group.status,
    routingScope: group.routing_scope || 'inference',
    allowImageGeneration: group.allow_image_generation,
    imageRateIndependent: group.image_rate_independent,
    imageRate: group.image_rate_multiplier,
    ...overrides
})

const groupOptions = computed(() =>
  groups.value.map((group) => groupOptionFromGroup(group))
)

const selectedFormGroup = computed(() =>
  groupOptions.value.find((group) => group.value === formData.value.group_id) ?? null
)
const selectedFormGroupHealth = computed(() =>
  selectedFormGroup.value ? groupHealthFor(selectedFormGroup.value.value, selectedFormGroup.value.label) : null
)
const enabledRouteCount = computed(() =>
  formData.value.multi_group_routes.filter((route) => route.enabled && route.group_id).length
)

const createProvider = ref<KeyGroupProvider>('anthropic')
const createProviderOptions = computed(() => KEY_GROUP_PROVIDERS.map((value) => ({
  value,
  label: t(`keys.providers.${value}`),
  count: groups.value.filter((group) => getKeyGroupProvider(group.platform) === value).length
})))

const formGroupOptions = computed(() => showEditModal.value
  ? groupOptions.value
  : groupOptions.value.filter((group) => getKeyGroupProvider(group.platform) === createProvider.value)
)

const selectCreateProvider = (provider: KeyGroupProvider) => {
  if (createProvider.value === provider) return
  createProvider.value = provider
  formData.value.group_id = null
}

watch([showCreateModal, createProviderOptions], ([isOpen, providers], [wasOpen]) => {
  if (!isOpen) return
  ensureGroupHealth()
  const selected = groups.value.find(group => group.id === formData.value.group_id)
  if (selected) {
    createProvider.value = getKeyGroupProvider(selected.platform)
  } else if (!wasOpen || !providers.some((provider) => provider.value === createProvider.value && provider.count > 0)) {
    selectCreateProvider(providers.find((provider) => provider.count > 0)?.value ?? 'anthropic')
  }
  if (!formGroupOptions.value.some((group) => group.value === formData.value.group_id)) {
    formData.value.group_id = null
  }
})

const unavailableRouteGroupOption = (groupId: number): GroupOption => {
  const group = editingRouteGroupsByID.value.get(groupId)
  if (group) {
    const reason = group.subscription_type === 'subscription'
      ? t('keys.routeSubscriptionExpired')
      : t('keys.routeGroupUnavailable')
    return groupOptionFromGroup(group, {
      label: `${group.name} · ${reason}`,
      description: t('keys.routeUnavailableHint'),
      disabled: true,
      unavailable: true
    })
  }
  return {
    value: groupId,
    label: t('keys.routeGroupUnavailableWithId', { id: groupId }),
    description: t('keys.routeUnavailableHint'),
    rate: 1,
    userRate: null,
    peakRateEnabled: false,
    peakStart: '',
    peakEnd: '',
    peakRateMultiplier: 1,
    subscriptionType: 'standard',
    platform: 'openai',
    status: 'inactive',
    routingScope: 'inference',
    allowImageGeneration: false,
    imageRateIndependent: false,
    imageRate: 1,
    disabled: true,
    unavailable: true
  }
}

const selectedRouteGroupIds = computed(() => new Set(
  formData.value.multi_group_routes
    .map((route) => route.group_id)
    .filter((groupId): groupId is number => groupId !== null)
))

const canAddMultiGroupRoute = computed(() => (
  !formData.value.multi_group_routes.some((route) => route.group_id === null) &&
  groupOptions.value.some((option) => !selectedRouteGroupIds.value.has(option.value))
))

const getRouteGroupOptions = (currentRoute: ApiKeyMultiGroupRouteForm) => {
  const groupIdsUsedByOtherRoutes = new Set(
    formData.value.multi_group_routes
      .filter((route) => route.client_id !== currentRoute.client_id)
      .map((route) => route.group_id)
      .filter((groupId): groupId is number => groupId !== null)
  )
  const options = groupOptions.value.filter((option) => (
    option.value === currentRoute.group_id || !groupIdsUsedByOtherRoutes.has(option.value)
  ))
  if (currentRoute.group_id !== null && !options.some((option) => option.value === currentRoute.group_id)) {
    return [unavailableRouteGroupOption(currentRoute.group_id), ...options]
  }
  return options
}

// Group dropdown search
const groupSearchQuery = ref('')
const filteredGroupOptions = computed(() => {
  const query = groupSearchQuery.value.trim().toLowerCase()
  if (!query) return groupOptions.value
  return groupOptions.value.filter((opt) => {
    return opt.label.toLowerCase().includes(query) ||
      (opt.description && opt.description.toLowerCase().includes(query))
  })
})

const copyToClipboard = async (text: string, keyId: number) => {
  const success = await clipboardCopy(text, t('keys.copied'))
  if (success) {
    copiedKeyId.value = keyId
    setTimeout(() => {
      copiedKeyId.value = null
    }, 800)
  }
}

const isAbortError = (error: unknown) => {
  if (!error || typeof error !== 'object') return false
  const { name, code } = error as { name?: string; code?: string }
  return name === 'AbortError' || code === 'ERR_CANCELED'
}

const loadApiKeys = async () => {
  abortController?.abort()
  const controller = new AbortController()
  abortController = controller
  const { signal } = controller
  loading.value = true
  usageLoading.value = false
  try {
    // Build filters
    const filters: {
      search?: string
      status?: string
      group_id?: number | string
      sort_by?: string
      sort_order?: 'asc' | 'desc'
    } = {}
    if (filterSearch.value) filters.search = filterSearch.value
    if (filterStatus.value) filters.status = filterStatus.value
    if (filterGroupId.value !== '') filters.group_id = filterGroupId.value
    filters.sort_by = sortState.value.sort_by
    filters.sort_order = sortState.value.sort_order

    const response = await keysAPI.list(pagination.value.page, pagination.value.page_size, filters, {
      signal
    })
    if (signal.aborted || abortController !== controller) return
    apiKeys.value = response.items
    pagination.value.total = response.total
    pagination.value.pages = response.pages

    // Load usage stats for all API keys in the list
    if (response.items.length > 0) {
      const keyIds = response.items.map((k) => k.id)
      usageLoading.value = true
      void usageAPI.getDashboardApiKeysUsage(keyIds, { signal }).then((usageResponse) => {
        if (signal.aborted || abortController !== controller) return
        usageStats.value = { ...usageStats.value, ...usageResponse.stats }
      }).catch((error: unknown) => {
        if (signal.aborted || abortController !== controller || isAbortError(error)) return
        console.error('Failed to load usage stats:', error)
      }).finally(() => {
        if (!signal.aborted && abortController === controller) usageLoading.value = false
      })
    }
  } catch (error) {
    if (signal.aborted || abortController !== controller || isAbortError(error)) {
      return
    }
    appStore.showError(t('keys.failedToLoad'))
  } finally {
    if (!signal.aborted && abortController === controller) {
      loading.value = false
    }
  }
}

const loadGroups = async () => {
  try {
    groups.value = await userGroupsAPI.getAvailable()
  } catch (error) {
    console.error('Failed to load groups:', error)
  }
}

const loadUserGroupRates = async () => {
  try {
    userGroupRates.value = await userGroupsAPI.getUserGroupRates()
  } catch (error) {
    console.error('Failed to load user group rates:', error)
  }
}

const loadPublicSettings = async () => {
  try {
    publicSettings.value = await authAPI.getPublicSettings()
  } catch (error) {
    console.error('Failed to load public settings:', error)
  }
}

const openUseKeyModal = (key: ApiKey) => {
  selectedKey.value = key
  showUseKeyModal.value = true
}

const closeUseKeyModal = () => {
  showUseKeyModal.value = false
  selectedKey.value = null
}

const handlePageChange = (page: number) => {
  pagination.value.page = page
  loadApiKeys()
}

const handlePageSizeChange = (pageSize: number) => {
  pagination.value.page_size = pageSize
  pagination.value.page = 1
  loadApiKeys()
}

const handleSort = (key: string, order: 'asc' | 'desc') => {
  sortState.value.sort_by = key
  sortState.value.sort_order = order
  pagination.value.page = 1
  loadApiKeys()
}

const editKey = (key: ApiKey) => {
  selectedKey.value = key
  editingRouteGroupsByID.value = new Map((key.route_groups || []).map((group) => [group.id, group]))
  const hasIPRestriction = (key.ip_whitelist?.length > 0) || (key.ip_blacklist?.length > 0)
  const hasExpiration = !!key.expires_at
  const multiGroupRoutes = normalizeRouteForms(key.multi_group_routes || [])
  formData.value = {
    risk_alerts_muted: key.risk_alerts_muted === true,
    name: key.name,
    group_id: key.group_id,
    enable_multi_group_routing: multiGroupRoutes.length > 0,
    multi_group_routes: multiGroupRoutes,
    first_response_timeout_seconds: multiGroupRoutes.find((route) => route.first_response_timeout_seconds > 0)?.first_response_timeout_seconds || 30,
    account_pool_strategy: key.account_pool_strategy || 'shared_only',
    openai_fast_policy: key.openai_fast_policy || 'passthrough',
    status: key.status === 'quota_exhausted' || key.status === 'expired' ? 'inactive' : key.status,
    use_custom_key: false,
    custom_key: '',
    enable_ip_restriction: hasIPRestriction,
    ip_whitelist: (key.ip_whitelist || []).join('\n'),
    ip_blacklist: (key.ip_blacklist || []).join('\n'),
    enable_quota: key.quota > 0,
    quota: key.quota > 0 ? key.quota : null,
    enable_rate_limit: (key.rate_limit_5h > 0) || (key.rate_limit_1d > 0) || (key.rate_limit_7d > 0),
    rate_limit_5h: key.rate_limit_5h || null,
    rate_limit_1d: key.rate_limit_1d || null,
    rate_limit_7d: key.rate_limit_7d || null,
    enable_token_multiplier_cap: (key.token_multiplier_cap || 0) > 0,
    token_multiplier_cap: key.token_multiplier_cap > 0 ? key.token_multiplier_cap : null,
    enable_expiration: hasExpiration,
    expiration_preset: 'custom',
    expiration_date: key.expires_at ? formatDateTimeLocal(key.expires_at) : ''
  }
  ensureGroupHealth()
  showEditModal.value = true
}

const toggleKeyStatus = async (key: ApiKey) => {
  const newStatus = key.status === 'active' ? 'inactive' : 'active'
  try {
    await keysAPI.toggleStatus(key.id, newStatus)
    appStore.showSuccess(
      newStatus === 'active' ? t('keys.keyEnabledSuccess') : t('keys.keyDisabledSuccess')
    )
    loadApiKeys()
  } catch (error) {
    appStore.showError(t('keys.failedToUpdateStatus'))
  }
}

const openGroupSelector = (key: ApiKey) => {
  if (isSmartRoutingKey(key)) {
    groupSelectorKeyId.value = null
    dropdownPosition.value = null
    return
  }

  if (groupSelectorKeyId.value === key.id) {
    groupSelectorKeyId.value = null
    dropdownPosition.value = null
  } else {
    const buttonEl = groupButtonRefs.value.get(key.id)
    if (buttonEl) {
      const rect = buttonEl.getBoundingClientRect()
      const dropdownEstHeight = 400 // estimated max dropdown height
      const spaceBelow = window.innerHeight - rect.bottom
      const spaceAbove = rect.top

      if (spaceBelow < dropdownEstHeight && spaceAbove > spaceBelow) {
        // Not enough space below, pop upward
        dropdownPosition.value = {
          bottom: window.innerHeight - rect.top + 4,
          left: rect.left
        }
      } else {
        // Default: pop downward
        dropdownPosition.value = {
          top: rect.bottom + 4,
          left: rect.left
        }
      }
    }
    groupSelectorKeyId.value = key.id
    groupSearchQuery.value = ''
  }
}

const changeGroup = async (key: ApiKey, newGroupId: number | null) => {
  groupSelectorKeyId.value = null
  dropdownPosition.value = null
  if (key.group_id === newGroupId) return

  try {
    await keysAPI.update(key.id, { group_id: newGroupId })
    appStore.showSuccess(t('keys.groupChangedSuccess'))
    loadApiKeys()
  } catch (error) {
    appStore.showError(t('keys.failedToChangeGroup'))
  }
}

const closeGroupSelector = (event: MouseEvent) => {
  const target = event.target as HTMLElement
  // Check if click is inside the dropdown or the trigger button
  if (!target.closest('.group\\/dropdown') && !dropdownRef.value?.contains(target)) {
    groupSelectorKeyId.value = null
    dropdownPosition.value = null
  }
}

const confirmDelete = (key: ApiKey) => {
  if (key.is_default) {
    appStore.showInfo(t('keys.defaultKeyDeleteDisabled'))
    return
  }
  selectedKey.value = key
  showDeleteDialog.value = true
}

const openCreateModal = () => {
  selectedKey.value = null
  showEditModal.value = false
  closeModals()
  showCreateModal.value = true
}

const handleSubmit = async () => {
  // Validate group_id is required
  if (formData.value.group_id === null && !selectedKey.value?.is_cafe_managed) {
    appStore.showError(t('keys.groupRequired'))
    return
  }
  const multiGroupRoutes = selectedKey.value?.is_cafe_managed ? [] : validateMultiGroupRoutes()
  if (multiGroupRoutes === null) {
    return
  }

  // Validate custom key if enabled
  if (!showEditModal.value && formData.value.use_custom_key) {
    if (!formData.value.custom_key) {
      appStore.showError(t('keys.customKeyRequired'))
      return
    }
    if (customKeyError.value) {
      appStore.showError(customKeyError.value)
      return
    }
  }

  // Parse IP lists only if IP restriction is enabled
  const parseIPList = (text: string): string[] =>
    text.split('\n').map(ip => ip.trim()).filter(ip => ip.length > 0)
  const ipWhitelist = formData.value.enable_ip_restriction ? parseIPList(formData.value.ip_whitelist) : []
  const ipBlacklist = formData.value.enable_ip_restriction ? parseIPList(formData.value.ip_blacklist) : []

  // Calculate quota value (null/empty/0 = unlimited, stored as 0)
  const quota = formData.value.enable_quota && formData.value.quota && formData.value.quota > 0
    ? formData.value.quota
    : 0

  // Calculate expiration
  let expiresInDays: number | undefined
  let expiresAt: string | null | undefined
  if (formData.value.enable_expiration && formData.value.expiration_date) {
    if (!showEditModal.value) {
      // Create mode: calculate days from date
      const expDate = new Date(formData.value.expiration_date)
      const now = new Date()
      const diffDays = Math.ceil((expDate.getTime() - now.getTime()) / (1000 * 60 * 60 * 24))
      expiresInDays = diffDays > 0 ? diffDays : 1
    } else {
      // Edit mode: use custom date directly
      expiresAt = new Date(formData.value.expiration_date).toISOString()
    }
  } else if (showEditModal.value) {
    // Edit mode: if expiration disabled or date cleared, send empty string to clear
    expiresAt = ''
  }

  // Calculate rate limit values (send 0 when toggle is off)
  const rateLimitData = formData.value.enable_rate_limit ? {
    rate_limit_5h: formData.value.rate_limit_5h && formData.value.rate_limit_5h > 0 ? formData.value.rate_limit_5h : 0,
    rate_limit_1d: formData.value.rate_limit_1d && formData.value.rate_limit_1d > 0 ? formData.value.rate_limit_1d : 0,
    rate_limit_7d: formData.value.rate_limit_7d && formData.value.rate_limit_7d > 0 ? formData.value.rate_limit_7d : 0,
  } : { rate_limit_5h: 0, rate_limit_1d: 0, rate_limit_7d: 0 }

  submitting.value = true
  try {
    if (showEditModal.value && selectedKey.value) {
      const key = selectedKey.value
      if (key.is_cafe_managed) {
        await keysAPI.update(key.id, {
          ...(formData.value.risk_alerts_muted !== (key.risk_alerts_muted === true) ? { risk_alerts_muted: formData.value.risk_alerts_muted } : {}),
          ...(formData.value.name !== key.name ? { name: formData.value.name } : {}),
          ...(formData.value.status !== (key.status === 'active' ? 'active' : 'inactive') ? { status: formData.value.status } : {}),
          ...(JSON.stringify(ipWhitelist) !== JSON.stringify(key.ip_whitelist || []) ? { ip_whitelist: ipWhitelist } : {}),
          ...(JSON.stringify(ipBlacklist) !== JSON.stringify(key.ip_blacklist || []) ? { ip_blacklist: ipBlacklist } : {})
        })
      } else {
        await keysAPI.update(key.id, {
        name: formData.value.name,
        ...(formData.value.risk_alerts_muted !== (key.risk_alerts_muted === true) ? { risk_alerts_muted: formData.value.risk_alerts_muted } : {}),
        group_id: formData.value.group_id,
        multi_group_routes: multiGroupRoutes,
        account_pool_strategy: formData.value.account_pool_strategy,
        ...(formData.value.openai_fast_policy !== (selectedKey.value.openai_fast_policy || 'passthrough')
          ? { openai_fast_policy: formData.value.openai_fast_policy }
          : {}),
        status: formData.value.status,
        ip_whitelist: ipWhitelist,
        ip_blacklist: ipBlacklist,
        quota: quota,
        expires_at: expiresAt,
        rate_limit_5h: rateLimitData.rate_limit_5h,
        rate_limit_1d: rateLimitData.rate_limit_1d,
        rate_limit_7d: rateLimitData.rate_limit_7d,
        token_multiplier_cap: formData.value.enable_token_multiplier_cap && formData.value.token_multiplier_cap && formData.value.token_multiplier_cap > 0 ? formData.value.token_multiplier_cap : 0,
        })
      }
      void riskAlertsRef.value?.refresh(formData.value.risk_alerts_muted ? selectedKey.value.id : undefined)
      appStore.showSuccess(t('keys.keyUpdatedSuccess'))
    } else {
      const customKey = formData.value.use_custom_key ? formData.value.custom_key : undefined
      const createArgs: Parameters<typeof keysAPI.create> = [
        formData.value.name,
        formData.value.group_id,
        customKey,
        ipWhitelist,
        ipBlacklist,
        quota,
        expiresInDays,
        rateLimitData,
        multiGroupRoutes,
        formData.value.account_pool_strategy,
        formData.value.enable_token_multiplier_cap && formData.value.token_multiplier_cap && formData.value.token_multiplier_cap > 0 ? formData.value.token_multiplier_cap : 0
      ]
      createArgs.push(
        formData.value.openai_fast_policy !== 'passthrough' ? formData.value.openai_fast_policy : undefined,
        formData.value.risk_alerts_muted
      )
      await keysAPI.create(...createArgs)
      void riskAlertsRef.value?.refresh()
      appStore.showSuccess(t('keys.keyCreatedSuccess'))
      // Only advance tour if active, on submit step, and creation succeeded
      if (onboardingStore.isCurrentStep('[data-tour="key-form-submit"]')) {
        onboardingStore.nextStep(500)
      }
      if (postCreateRedirect.value) {
        closeModals()
        await router.push(postCreateRedirect.value)
        return
      }
    }
    closeModals()
    loadApiKeys()
  } catch (error: any) {
    const errorMsg = error.response?.data?.detail || t('keys.failedToSave')
    appStore.showError(errorMsg)
    // Don't advance tour on error
  } finally {
    submitting.value = false
  }
}

function sanitizeInternalRedirect(value: unknown): string {
  const raw = Array.isArray(value) ? value[0] : value
  if (typeof raw !== 'string') {
    return ''
  }
  const trimmed = raw.trim()
  if (!trimmed || !trimmed.startsWith('/') || trimmed.startsWith('//')) {
    return ''
  }
  return trimmed
}

/**
 * 处理删除 API Key 的操作
 * 优化：错误处理改进，优先显示后端返回的具体错误消息（如权限不足等），
 * 若后端未返回消息则显示默认的国际化文本
 */
const handleDelete = async () => {
  if (!selectedKey.value) return
  if (selectedKey.value.is_default) {
    appStore.showInfo(t('keys.defaultKeyDeleteDisabled'))
    showDeleteDialog.value = false
    return
  }

  try {
    await keysAPI.delete(selectedKey.value.id)
    appStore.showSuccess(t('keys.keyDeletedSuccess'))
    showDeleteDialog.value = false
    loadApiKeys()
  } catch (error: any) {
    // 优先使用后端返回的错误消息，提供更具体的错误信息给用户
    const errorMsg = error?.message || t('keys.failedToDelete')
    appStore.showError(errorMsg)
  }
}

const closeModals = () => {
  showCreateModal.value = false
  showEditModal.value = false
  selectedKey.value = null
  editingRouteGroupsByID.value = new Map()
  formData.value = {
    risk_alerts_muted: false,
    name: '',
    group_id: null,
    enable_multi_group_routing: false,
    multi_group_routes: [],
    first_response_timeout_seconds: 30,
    account_pool_strategy: 'shared_only',
    openai_fast_policy: 'passthrough',
    status: 'active',
    use_custom_key: false,
    custom_key: '',
    enable_ip_restriction: false,
    ip_whitelist: '',
    ip_blacklist: '',
    enable_quota: false,
    quota: null,
    enable_rate_limit: false,
    rate_limit_5h: null,
    rate_limit_1d: null,
    rate_limit_7d: null,
    enable_token_multiplier_cap: false,
    token_multiplier_cap: null,
    enable_expiration: false,
    expiration_preset: '30',
    expiration_date: ''
  }
}

// Show reset quota confirmation dialog
const confirmResetQuota = () => {
  showResetQuotaDialog.value = true
}

// Set expiration date based on quick select days
const setExpirationDays = (days: number) => {
  formData.value.expiration_preset = days.toString() as '7' | '30' | '90'
  const expDate = new Date()
  expDate.setDate(expDate.getDate() + days)
  formData.value.expiration_date = formatDateTimeLocal(expDate.toISOString())
}

// Reset quota used for an API key
const resetQuotaUsed = async () => {
  const targetKey = selectedKey.value
  if (!targetKey) return
  showResetQuotaDialog.value = false
  try {
    const updatedKey = await keysAPI.update(targetKey.id, { reset_quota: true })
    appStore.showSuccess(t('keys.quotaResetSuccess'))
    targetKey.quota_used = updatedKey.quota_used
    const statusChanged = targetKey.status !== updatedKey.status
    targetKey.status = updatedKey.status
    if (statusChanged && selectedKey.value?.id === targetKey.id) {
      formData.value.status = updatedKey.status === 'active' ? 'active' : 'inactive'
    }
  } catch (error: any) {
    const errorMsg = error.response?.data?.detail || t('keys.failedToResetQuota')
    appStore.showError(errorMsg)
  }
}

// Show reset rate limit confirmation dialog (from edit modal)
const confirmResetRateLimit = () => {
  showResetRateLimitDialog.value = true
}

// Show reset rate limit confirmation dialog (from table row)
const confirmResetRateLimitFromTable = (row: ApiKey) => {
  selectedKey.value = row
  showResetRateLimitDialog.value = true
}

// Reset rate limit usage for an API key
const resetRateLimitUsage = async () => {
  if (!selectedKey.value) return
  showResetRateLimitDialog.value = false
  try {
    await keysAPI.update(selectedKey.value.id, { reset_rate_limit_usage: true })
    appStore.showSuccess(t('keys.rateLimitResetSuccess'))
    // Refresh key data
    await loadApiKeys()
    // Update the editing key with fresh data
    const refreshedKey = apiKeys.value.find(k => k.id === selectedKey.value!.id)
    if (refreshedKey) {
      selectedKey.value = refreshedKey
    }
  } catch (error: any) {
    const errorMsg = error.response?.data?.detail || t('keys.failedToResetRateLimit')
    appStore.showError(errorMsg)
  }
}

const importToCcswitch = (row: ApiKey) => {
  const platform = row.group?.platform || 'anthropic'

  // For antigravity platform, show client selection dialog
  if (platform === 'antigravity') {
    pendingCcsRow.value = row
    showCcsClientSelect.value = true
    return
  }

  // For other platforms, execute directly
  executeCcsImport(row, platform === 'gemini' ? 'gemini' : 'claude')
}

const executeCcsImport = (row: ApiKey, clientType: CcSwitchClientType) => {
  const baseUrl = resolveApiBaseUrl()
  const platform = row.group?.platform || 'anthropic'
  const usageScript = buildCcSwitchUsageScript()
  const providerName = (publicSettings.value?.site_name || 'sub2api').trim() || 'sub2api'
  const deeplink = buildCcSwitchImportDeeplink({
    baseUrl,
    platform,
    clientType,
    providerName,
    apiKey: row.key,
    usageScript
  })

  try {
    window.open(deeplink, '_self')

    // Check if the protocol handler worked by detecting if we're still focused
    setTimeout(() => {
      if (document.hasFocus()) {
        // Still focused means the protocol handler likely failed
        appStore.showError(t('keys.ccSwitchNotInstalled'))
      }
    }, 100)
  } catch (error) {
    appStore.showError(t('keys.ccSwitchNotInstalled'))
  }
}

const handleCcsClientSelect = (clientType: CcSwitchClientType) => {
  if (pendingCcsRow.value) {
    executeCcsImport(pendingCcsRow.value, clientType)
  }
  showCcsClientSelect.value = false
  pendingCcsRow.value = null
}

const closeCcsClientSelect = () => {
  showCcsClientSelect.value = false
  pendingCcsRow.value = null
}

function resolveApiBaseUrl(): string {
  return (publicSettings.value?.api_base_url || window.location.origin).trim().replace(/\/+$/, '')
}

function sanitizeFileNameSegment(input: string | undefined, fallback: string): string {
  const normalized = (input || '')
    .trim()
    .replace(INVALID_FILE_CHARS_REGEX, '_')
    .replace(/\s+/g, '_')
    .replace(/_+/g, '_')
    .replace(/^_+|_+$/g, '')
  return normalized || fallback
}

function buildCockpitToolsCodexImportPayload(row: ApiKey) {
  const baseUrl = resolveApiBaseUrl()
  const siteName = (publicSettings.value?.site_name || 'Sub2API').trim() || 'Sub2API'
  const accountName = row.name?.trim() || siteName

  return {
    auth_mode: 'apikey',
    OPENAI_API_KEY: row.key,
    api_base_url: baseUrl,
    api_provider_mode: 'custom',
    api_provider_id: sanitizeFileNameSegment(siteName.toLowerCase(), 'sub2api'),
    api_provider_name: siteName,
    email: `api-key-${row.id}@sub2api.local`,
    account_name: accountName,
    account_note: t('keys.cockpitToolsImportNote', { siteName }),
    plan_type: 'API Key',
    created_at: Math.floor(Date.now() / 1000),
    last_used: Math.floor(Date.now() / 1000),
  }
}

function buildCockpitToolsImportDeeplink(row: ApiKey): string {
  const params = new URLSearchParams([
    ['provider', 'codex'],
    ['payload', JSON.stringify(buildCockpitToolsCodexImportPayload(row))],
    ['auto_import', 'true'],
    ['activate', 'true'],
    ['source', 'sub2api']
  ])
  return `cockpit-tools://import?${params.toString()}`
}

function downloadJsonFile(fileName: string, payload: unknown) {
  const blob = new Blob([JSON.stringify(payload, null, 2)], { type: 'application/json;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = fileName
  document.body.appendChild(link)
  link.click()
  document.body.removeChild(link)
  URL.revokeObjectURL(url)
}

function downloadCockpitToolsImportFile(row: ApiKey) {
  const name = sanitizeFileNameSegment(row.name, `key-${row.id}`)
  downloadJsonFile(
    `cockpit-tools-codex-${name}.json`,
    buildCockpitToolsCodexImportPayload(row)
  )
}

function downloadPendingCockpitToolsImport() {
  if (!pendingCockpitToolsRow.value) return
  downloadCockpitToolsImportFile(pendingCockpitToolsRow.value)
}

function closeCockpitToolsInstallDialog() {
  showCockpitToolsInstallDialog.value = false
  pendingCockpitToolsRow.value = null
}

function importToCockpitTools(row: ApiKey) {
  try {
    window.open(buildCockpitToolsImportDeeplink(row), '_self')
    setTimeout(() => {
      if (document.hasFocus()) {
        pendingCockpitToolsRow.value = row
        showCockpitToolsInstallDialog.value = true
      }
    }, 300)
  } catch (error) {
    appStore.showError(t('keys.cockpitToolsImportFailed'))
  }
}

function formatResetTime(resetAt: string | null): string {
  if (!resetAt) return ''
  const diff = new Date(resetAt).getTime() - now.value.getTime()
  if (diff <= 0) return t('keys.resetNow')
  const days = Math.floor(diff / 86400000)
  const hours = Math.floor((diff % 86400000) / 3600000)
  const mins = Math.floor((diff % 3600000) / 60000)
  if (days > 0) return `${days}d ${hours}h`
  if (hours > 0) return `${hours}h ${mins}m`
  return `${mins}m`
}

onMounted(() => {
  loadApiKeys()
  const groupsReady = loadGroups()
  loadUserGroupRates()
  loadPublicSettings()
  if (route.query.create === '1') {
    // A preselection is only a suggestion: never create a key or invent an unavailable group.
    const rawGroupId = route.query.group_id
    const targetId = typeof rawGroupId === 'string' && /^[1-9]\d*$/.test(rawGroupId)
      && Number.isSafeInteger(Number(rawGroupId)) ? Number(rawGroupId) : null
    openCreateModal()
    void groupsReady.then(async () => {
      await nextTick() // Let the provider/options watcher finish its normal initialization.
      if (!showCreateModal.value || formData.value.group_id !== null || targetId === null) return
      const target = groups.value.find(group => group.id === targetId && group.status === 'active')
      if (!target) return
      selectCreateProvider(getKeyGroupProvider(target.platform))
      await nextTick()
      if (showCreateModal.value && groups.value.some(group => group.id === targetId && group.status === 'active')) {
        formData.value.group_id = targetId
      }
    })
    router.replace({ path: route.path, query: { ...route.query, create: undefined, ...(rawGroupId !== undefined ? { group_id: undefined } : {}) } })
  }
  document.addEventListener('click', closeGroupSelector)
  resetTimer = setInterval(() => { now.value = new Date() }, 60000)
})

onUnmounted(() => {
  abortController?.abort()
  abortController = null
  document.removeEventListener('click', closeGroupSelector)
  if (resetTimer) clearInterval(resetTimer)
})
</script>
