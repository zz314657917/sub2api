<template>
  <AppLayout>
    <div class="flex h-[calc(100vh-5rem)] min-h-[640px] overflow-hidden rounded-lg border border-[#d8cec2] bg-[#faf9f5]/90 shadow-sm dark:border-dark-700 dark:bg-dark-900">
      <aside
        class="ticket-list-panel"
        :class="selectedTicketId && !showMobileList ? 'hidden md:flex' : 'flex'"
      >
        <div class="border-b border-gray-200 p-4 dark:border-dark-700">
          <div class="mb-4 flex items-center justify-between gap-3">
            <div>
              <h1 class="text-lg font-semibold text-gray-900 dark:text-white">{{ t('tickets.title') }}</h1>
              <p class="mt-1 text-sm text-gray-500 dark:text-dark-400">{{ t('tickets.description') }}</p>
            </div>
            <button class="btn btn-primary shrink-0 px-3" @click="showCreateForm = !showCreateForm">
              <Icon name="plus" size="sm" />
              <span class="hidden sm:inline">{{ t('tickets.newTicket') }}</span>
            </button>
          </div>

          <form v-if="showCreateForm" class="mb-4 space-y-3 rounded-lg border border-[#d8cec2] bg-[#fffaf5] p-3 dark:border-dark-700 dark:bg-dark-800" @submit.prevent="handleCreateTicket">
            <input v-model.trim="createForm.title" class="input" :placeholder="t('tickets.titlePlaceholder')" />
            <textarea v-model.trim="createForm.content" class="input min-h-[96px]" :placeholder="t('tickets.contentPlaceholder')"></textarea>
            <div class="flex justify-end gap-2">
              <button type="button" class="btn btn-secondary btn-sm" @click="showCreateForm = false">{{ t('common.cancel') }}</button>
              <button type="submit" class="btn btn-primary btn-sm" :disabled="creating">{{ creating ? t('common.saving') : t('tickets.newTicket') }}</button>
            </div>
          </form>

          <div class="space-y-3">
            <div class="relative">
              <Icon name="search" size="sm" class="absolute left-3 top-1/2 -translate-y-1/2 text-gray-400" />
              <input v-model="filters.search" class="input pl-9" :placeholder="t('tickets.searchPlaceholder')" @input="handleSearchInput" />
            </div>
            <div class="grid grid-cols-[1fr_auto_auto] gap-2">
              <select v-model="filters.status" class="input" @change="reloadFromFirstPage">
                <option value="">{{ t('tickets.allStatus') }}</option>
                <option value="open">{{ t('tickets.open') }}</option>
                <option value="pending_admin">{{ t('tickets.pending_admin') }}</option>
                <option value="pending_user">{{ t('tickets.pending_user') }}</option>
                <option value="closed">{{ t('tickets.closed') }}</option>
              </select>
              <button
                type="button"
                class="btn px-3"
                :class="filters.unread_only ? 'btn-primary' : 'btn-secondary'"
                :title="t('tickets.unreadOnly')"
                @click="toggleUnreadOnly"
              >
                <Icon name="eye" size="sm" />
              </button>
              <button type="button" class="btn btn-secondary px-3" :title="t('tickets.refresh')" @click="loadTickets">
                <Icon name="refresh" size="sm" :class="{ 'animate-spin': loading }" />
              </button>
            </div>
          </div>
        </div>

        <div class="min-h-0 flex-1 overflow-y-auto">
          <button
            v-for="ticket in tickets"
            :key="ticket.id"
            type="button"
            class="ticket-list-item"
            :class="{ 'ticket-list-item-active': ticket.id === selectedTicketId }"
            @click="selectTicket(ticket.id)"
          >
            <div class="ticket-list-main">
              <div class="ticket-list-content">
                <div class="ticket-list-title-row">
                  <span class="ticket-title">{{ ticket.title }}</span>
                  <span v-if="isInvoiceClaimTicket(ticket)" class="invoice-claim-pill">{{ t('tickets.invoiceClaimPending') }}</span>
                  <span v-if="ticket.user_unread_count > 0" class="unread-pill">{{ ticket.user_unread_count }}</span>
                </div>
                <p class="ticket-list-preview">{{ formatTicketPreview(ticket.last_message_preview) }}</p>
              </div>
              <span v-if="!isSystemTicket(ticket)" :class="statusClass(ticket.status, ticket.ticket_type)">{{ statusLabel(ticket) }}</span>
            </div>
            <div class="mt-3 flex items-center justify-between text-xs text-gray-400 dark:text-dark-500">
              <span>#{{ ticket.id }}</span>
              <span>{{ formatRelativeTime(ticket.last_message_at || ticket.updated_at) }}</span>
            </div>
          </button>

          <div v-if="!loading && tickets.length === 0" class="flex h-full min-h-[260px] flex-col items-center justify-center px-6 text-center text-gray-500 dark:text-dark-400">
            <Icon name="ticket" size="xl" class="mb-3 text-gray-300 dark:text-dark-600" />
            <p>{{ t('tickets.noTickets') }}</p>
          </div>
        </div>

        <div class="border-t border-gray-200 p-3 dark:border-dark-700">
          <Pagination
            :total="pagination.total"
            :page="pagination.page"
            :page-size="pagination.page_size"
            :show-page-size-selector="false"
            @update:page="handlePageChange"
            @update:page-size="handlePageSizeChange"
          />
        </div>
      </aside>

      <section class="min-w-0 flex-1 flex-col" :class="detailPanelClass">
        <div v-if="selectedTicket" class="flex flex-wrap items-center justify-between gap-3 border-b border-gray-200 p-4 dark:border-dark-700">
          <div class="min-w-0">
            <button type="button" class="mb-2 inline-flex items-center gap-1 text-sm text-primary-600 md:hidden" @click="showMobileList = true">
              <Icon name="chevronLeft" size="sm" />
              {{ t('tickets.title') }}
            </button>
            <h2 class="truncate text-lg font-semibold text-gray-900 dark:text-white">{{ selectedTicket.title }}</h2>
            <p class="mt-1 text-xs text-gray-500 dark:text-dark-400">#{{ selectedTicket.id }} · {{ formatDateTime(selectedTicket.created_at) }}</p>
          </div>
          <div class="flex shrink-0 items-center gap-2">
            <button v-if="selectedTicket.user_unread_count > 0" class="btn btn-secondary btn-sm" :disabled="acting" @click="handleMarkRead">
              <Icon name="check" size="sm" />
              {{ t('tickets.markRead') }}
            </button>
            <button v-if="!selectedIsSystem && selectedTicket.status !== 'closed'" class="btn btn-secondary btn-sm" :disabled="acting" @click="handleCloseTicket">
              <Icon name="lock" size="sm" />
              {{ t('tickets.close') }}
            </button>
          </div>
        </div>

        <div v-if="selectedTicket" ref="messageListRef" class="min-h-0 flex-1 space-y-4 overflow-y-auto bg-[#f5f0e8]/45 p-4 dark:bg-dark-950">
          <div
            v-for="message in messages"
            :key="message.id"
            class="flex"
            :class="message.sender_type === 'user' ? 'justify-end' : 'justify-start'"
          >
            <div :class="messageBubbleClass(message.sender_type)">
              <div class="message-meta">
                <span>{{ senderLabel(message.sender_type) }}</span>
                <span>{{ formatDateTime(message.created_at) }}</span>
              </div>
              <p class="whitespace-pre-wrap break-words text-sm leading-6">{{ message.event_type === 'group_changed' ? message.content : formatMessageContent(message.content) }}</p>
              <SystemTicketMetadataDetails :message="message" />
              <button
                v-if="systemInvoiceActionForMessage(message)"
                type="button"
                class="system-action-link mt-3"
                :disabled="invoiceDownloadingId === systemInvoiceActionForMessage(message)!.invoiceId"
                @click="downloadInvoiceFromTicket(systemInvoiceActionForMessage(message)!)"
              >
                <Icon :name="systemInvoiceActionForMessage(message)!.icon" size="sm" />
                {{ invoiceDownloadingId === systemInvoiceActionForMessage(message)!.invoiceId ? t('common.processing') : systemInvoiceActionForMessage(message)!.label }}
              </button>
              <button
                v-if="systemActionForMessage(message)"
                type="button"
                class="system-action-link mt-3"
                @click="openSystemAction(systemActionForMessage(message)!.path)"
              >
                <Icon :name="systemActionForMessage(message)!.icon" size="sm" />
                {{ systemActionForMessage(message)!.label }}
                <Icon name="arrowRight" size="xs" />
              </button>
            </div>
          </div>
          <div v-if="!detailLoading && messages.length === 0" class="flex h-full items-center justify-center text-sm text-gray-500 dark:text-dark-400">
            {{ t('tickets.noMessages') }}
          </div>
        </div>

        <form v-if="selectedTicket && !selectedIsSystem" class="border-t border-[#d8cec2] bg-[#faf9f5] p-4 dark:border-dark-700 dark:bg-dark-900" @submit.prevent="handleSendMessage">
          <div class="flex gap-3">
            <textarea
              v-model.trim="replyContent"
              class="input min-h-[76px] flex-1 resize-none"
              :placeholder="selectedTicket.status === 'closed' ? t('tickets.closed') : t('tickets.messagePlaceholder')"
              :disabled="selectedTicket.status === 'closed'"
            ></textarea>
            <button class="btn btn-primary self-end" :disabled="sending || selectedTicket.status === 'closed'">
              <Icon name="mail" size="sm" />
              {{ sending ? t('common.saving') : t('tickets.send') }}
            </button>
          </div>
        </form>

        <div v-else-if="selectedTicket" class="border-t border-[#d8cec2] bg-[#faf9f5] p-4 text-sm text-gray-500 dark:border-dark-700 dark:bg-dark-900 dark:text-dark-400">
          {{ t('tickets.systemReadOnly') }}
        </div>

        <div v-else class="flex flex-1 flex-col items-center justify-center bg-[#f5f0e8]/45 p-6 text-center text-gray-500 dark:bg-dark-950 dark:text-dark-400">
          <Icon name="ticket" size="xl" class="mb-3 text-gray-300 dark:text-dark-600" />
          <p>{{ t('tickets.noTicketSelected') }}</p>
        </div>
      </section>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import Pagination from '@/components/common/Pagination.vue'
import SystemTicketMetadataDetails from '@/components/tickets/SystemTicketMetadataDetails.vue'
import { paymentAPI } from '@/api/payment'
import { ticketsAPI } from '@/api/tickets'
import { useAppStore } from '@/stores/app'
import { formatDateTime, formatRelativeTime } from '@/utils/format'
import type { SupportTicket, SupportTicketActionType, SupportTicketMessage, SupportTicketStatus } from '@/types'

const { t } = useI18n()
const router = useRouter()
const route = useRoute()
const wantsSystemThread = computed(() => route.query.thread === 'system')
let selectedFromSystemLink = false
let allowInitialAutoSelect = true
let detailRequest = 0
let listRequest = 0
const appStore = useAppStore()

const tickets = ref<SupportTicket[]>([])
const selectedTicketId = ref<number | null>(null)
const selectedTicket = ref<SupportTicket | null>(null)
const messages = ref<SupportTicketMessage[]>([])
const loading = ref(false)
const detailLoading = ref(false)
const creating = ref(false)
const sending = ref(false)
const acting = ref(false)
const invoiceDownloadingId = ref<number | null>(null)
const invoiceClaimTotal = ref(0)
const showCreateForm = ref(false)
const showMobileList = ref(true)
const replyContent = ref('')
const messageListRef = ref<HTMLElement | null>(null)
let searchTimer: ReturnType<typeof setTimeout> | null = null
const TICKET_UNREAD_BADGE_REFRESH_EVENT = 'sub2api:ticket-unread-updated'

const filters = reactive({
  search: '',
  status: '' as SupportTicketStatus | '',
  unread_only: false,
})

const createForm = reactive({
  title: '',
  content: '',
})

const pagination = reactive({
  page: 1,
  page_size: 20,
  total: 0,
  pages: 0,
})

const currentListParams = computed(() => ({
  page: pagination.page,
  page_size: pagination.page_size,
  status: filters.status,
  search: filters.search.trim() || undefined,
  unread_only: filters.unread_only,
  read_only: wantsSystemThread.value || undefined,
}))

const selectedIsSystem = computed(() => selectedTicket.value?.ticket_type === 'system')
const detailPanelClass = computed(() => (selectedTicketId.value && !showMobileList.value ? 'flex' : 'hidden md:flex'))

type SystemActionEntry = {
  path: string
  label: string
  icon: InstanceType<typeof Icon>['$props']['name']
}

type SystemInvoiceActionEntry = {
  invoiceId: number
  fileName: string
  label: string
  icon: InstanceType<typeof Icon>['$props']['name']
}

function isSystemTicket(ticket: SupportTicket) {
  return ticket.ticket_type === 'system'
}

function isInvoiceClaimTicket(ticket: SupportTicket) {
  return isSystemTicket(ticket) && ticket.system_key === 'system' && invoiceClaimTotal.value > 0
}

function statusLabel(ticket: SupportTicket) {
  if (isSystemTicket(ticket)) return t('tickets.systemTicket')
  return t(`tickets.${ticket.status}`)
}

function statusClass(status: SupportTicketStatus, ticketType: SupportTicket['ticket_type'] = 'support') {
  return [
    'badge',
    ticketType === 'system' ? 'badge-warning' : status === 'closed' ? 'badge-gray' : status === 'pending_admin' ? 'badge-warning' : 'badge-success',
  ]
}

function senderLabel(senderType: SupportTicketMessage['sender_type']) {
  if (senderType === 'admin') return t('tickets.adminSender')
  if (senderType === 'system') return t('tickets.systemMessage')
  return t('tickets.userSender')
}

function messageBubbleClass(senderType: SupportTicketMessage['sender_type']) {
  return [
    'message-bubble',
    senderType === 'user'
      ? 'message-bubble-user'
      : senderType === 'admin'
        ? 'message-bubble-peer'
        : 'message-bubble-system',
  ]
}

function formatTicketPreview(preview: string | null | undefined): string {
  const text = (preview || '-').trim()
  return formatInlineArrows(text)
}

function formatMessageContent(content: string): string {
  return formatInlineArrows(content)
}

function formatInlineArrows(text: string): string {
  return text.replace(/\s*(?:->|→)\s*/g, '\u00a0→\u00a0')
}

function shouldAutoSelectInitialTicket(): boolean {
  if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return true
  return window.matchMedia('(min-width: 768px)').matches
}

function resolveSystemActionType(message: SupportTicketMessage): SupportTicketActionType | null {
  const rawActionType = message.metadata?.action_type
  const actionType = typeof rawActionType === 'string' ? rawActionType : message.event_type
  switch (actionType) {
    case 'payment_completed':
    case 'invoice_issued':
    case 'affiliate_first_api_reward':
    case 'affiliate_first_recharge_reward':
    case 'welfare_first_api_unclaimed':
    case 'group_changed':
      return actionType
    default:
      return null
  }
}

function systemActionForMessage(message: SupportTicketMessage): SystemActionEntry | null {
  if (message.sender_type !== 'system') return null
  switch (resolveSystemActionType(message)) {
    case 'payment_completed':
      return { path: '/orders', label: t('tickets.actions.paymentCompleted'), icon: 'clipboard' }
    case 'invoice_issued':
      return null
    case 'affiliate_first_api_reward':
    case 'affiliate_first_recharge_reward':
      return { path: '/affiliate', label: t('tickets.actions.affiliateReward'), icon: 'userPlus' }
    case 'welfare_first_api_unclaimed':
      return { path: '/welfare', label: t('tickets.actions.welfareReward'), icon: 'sparkles' }
    default:
      return null
  }
}

function systemInvoiceActionForMessage(message: SupportTicketMessage): SystemInvoiceActionEntry | null {
  if (message.sender_type !== 'system' || resolveSystemActionType(message) !== 'invoice_issued') return null
  const rawID = message.metadata?.invoice_request_id
  const invoiceId = typeof rawID === 'number' ? rawID : typeof rawID === 'string' ? Number(rawID) : 0
  if (!Number.isFinite(invoiceId) || invoiceId <= 0) return null
  const rawFileName = message.metadata?.file_name
  const fileName = typeof rawFileName === 'string' ? rawFileName.trim() : ''
  return { invoiceId, fileName, label: t('tickets.actions.invoiceIssued'), icon: 'download' }
}

function openSystemAction(path: string) {
  void router.push(path)
}

async function downloadInvoiceFromTicket(action: SystemInvoiceActionEntry) {
  invoiceDownloadingId.value = action.invoiceId
  try {
    const res = await paymentAPI.downloadInvoice(action.invoiceId)
    const blob = res.data
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = action.fileName || invoiceFileName(action.invoiceId, blob.type)
    document.body.appendChild(link)
    link.click()
    link.remove()
    URL.revokeObjectURL(url)
    await loadTickets()
    notifyTicketUnreadBadgeChanged()
  } catch (error: any) {
    appStore.showError(error.message || t('tickets.invoiceDownloadFailed'))
  } finally {
    invoiceDownloadingId.value = null
  }
}

function invoiceFileName(invoiceId: number, contentType?: string): string {
  const ext = contentType === 'application/pdf' ? '.pdf' : ''
  return `invoice-${invoiceId}${ext}`
}

function notifyTicketUnreadBadgeChanged() {
  window.dispatchEvent(new Event(TICKET_UNREAD_BADGE_REFRESH_EVENT))
}

function applyTicketReadState(ticketId: number) {
  tickets.value = tickets.value.map((ticket) => (
    ticket.id === ticketId ? { ...ticket, user_unread_count: 0 } : ticket
  ))
  if (selectedTicket.value?.id === ticketId) {
    selectedTicket.value = { ...selectedTicket.value, user_unread_count: 0 }
  }
}

async function markTicketRead(ticketId: number, silent = false) {
  try {
    await ticketsAPI.markRead(ticketId)
    applyTicketReadState(ticketId)
    notifyTicketUnreadBadgeChanged()
    if (!silent) appStore.showSuccess(t('tickets.readSuccess'))
  } catch (error: any) {
    if (!silent) {
      appStore.showError(error.message || t('tickets.readFailed'))
    }
  }
}

async function loadTickets() {
  const request = ++listRequest
  loading.value = true
  try {
    const [response] = await Promise.all([
      ticketsAPI.list(currentListParams.value),
      refreshInvoiceClaimSummary(request),
    ])
    if (request !== listRequest) return
    tickets.value = response.items
    pagination.total = response.total
    pagination.pages = response.pages
    if (selectedFromSystemLink) return
    if (!selectedTicketId.value && allowInitialAutoSelect && response.items.length > 0 && shouldAutoSelectInitialTicket()) {
      await selectTicket(response.items[0].id, false)
    } else if (selectedTicketId.value && !response.items.some((item) => item.id === selectedTicketId.value)) {
      clearSelection()
    } else if (selectedTicket.value) {
      selectedTicket.value = response.items.find((item) => item.id === selectedTicketId.value) ?? selectedTicket.value
    }
  } catch (error: any) {
    if (request === listRequest) appStore.showError(error.message || t('tickets.loadFailed'))
  } finally {
    if (request === listRequest) loading.value = false
  }
}

async function refreshInvoiceClaimSummary(request: number) {
  try {
    const response = await paymentAPI.getInvoiceClaimSummary()
    if (request === listRequest) invoiceClaimTotal.value = Math.max(0, Number(response.data.claimable_count) || 0)
  } catch {
    if (request === listRequest) invoiceClaimTotal.value = 0
  }
}

function clearSelection() {
  ++detailRequest
  selectedFromSystemLink = false
  selectedTicketId.value = null
  selectedTicket.value = null
  messages.value = []
  detailLoading.value = false
  showMobileList.value = true
}

async function loadDetail(ticketId: number | 'system') {
  const request = ++detailRequest
  detailLoading.value = true
  try {
    const detail = await (ticketId === 'system' ? ticketsAPI.getDefaultSystemTicket() : ticketsAPI.get(ticketId))
    if (request !== detailRequest) return
    selectedTicketId.value = detail.ticket.id
    selectedTicket.value = detail.ticket
    messages.value = detail.messages
    if (ticketId === 'system') showMobileList.value = false
    await nextTick()
    if (request !== detailRequest) return
    messageListRef.value?.scrollTo?.({ top: messageListRef.value.scrollHeight })
    if (detail.ticket.user_unread_count > 0) {
      await markTicketRead(detail.ticket.id, true)
    }
  } catch (error: any) {
    if (request !== detailRequest) return
    appStore.showError(ticketId === 'system' ? t('keys.riskAlerts.ticketUnavailable') : error.message || t('tickets.detailLoadFailed'))
  } finally {
    if (request === detailRequest) detailLoading.value = false
  }
}

async function selectTicket(ticketId: number, closeMobileList = true) {
  if (selectedTicketId.value !== ticketId) clearSelection()
  selectedFromSystemLink = false
  selectedTicketId.value = ticketId
  if (closeMobileList) showMobileList.value = false
  await loadDetail(ticketId)
}

watch(wantsSystemThread, (wanted) => {
  if (wanted) {
    clearSelection()
    selectedFromSystemLink = true
    allowInitialAutoSelect = false // A cancelled or unavailable deep link never falls through to another conversation.
    void loadDetail('system')
  } else if (selectedFromSystemLink) {
    clearSelection()
  }
}, { immediate: true, flush: 'sync' })

function reloadFromFirstPage() {
  pagination.page = 1
  void loadTickets()
}

function handleSearchInput() {
  if (searchTimer) clearTimeout(searchTimer)
  searchTimer = setTimeout(reloadFromFirstPage, 300)
}

function toggleUnreadOnly() {
  filters.unread_only = !filters.unread_only
  reloadFromFirstPage()
}

function handlePageChange(page: number) {
  pagination.page = page
  void loadTickets()
}

function handlePageSizeChange(pageSize: number) {
  pagination.page_size = pageSize
  pagination.page = 1
  void loadTickets()
}

async function handleCreateTicket() {
  if (!createForm.title.trim()) {
    appStore.showError(t('tickets.titleRequired'))
    return
  }
  if (!createForm.content.trim()) {
    appStore.showError(t('tickets.contentRequired'))
    return
  }
  creating.value = true
  try {
    const ticket = await ticketsAPI.create({
      title: createForm.title.trim(),
      content: createForm.content.trim(),
    })
    appStore.showSuccess(t('tickets.created'))
    createForm.title = ''
    createForm.content = ''
    showCreateForm.value = false
    await loadTickets()
    await selectTicket(ticket.id)
  } catch (error: any) {
    appStore.showError(error.message || t('tickets.createFailed'))
  } finally {
    creating.value = false
  }
}

async function handleSendMessage() {
  if (selectedIsSystem.value) {
    appStore.showError(t('tickets.systemReadOnly'))
    return
  }
  if (!selectedTicketId.value || !replyContent.value.trim()) {
    appStore.showError(t('tickets.contentRequired'))
    return
  }
  const ticketId = selectedTicketId.value
  const request = detailRequest
  sending.value = true
  try {
    await ticketsAPI.createMessage(ticketId, { content: replyContent.value.trim() })
    appStore.showSuccess(t('tickets.sent'))
    if (request === detailRequest) {
      replyContent.value = ''
      await loadDetail(ticketId)
    }
    await loadTickets()
  } catch (error: any) {
    appStore.showError(error.message || t('tickets.sendFailed'))
  } finally {
    sending.value = false
  }
}

async function handleMarkRead() {
  if (!selectedTicketId.value) return
  acting.value = true
  try {
    await markTicketRead(selectedTicketId.value)
    await loadTickets()
  } finally {
    acting.value = false
  }
}

async function handleCloseTicket() {
  if (selectedIsSystem.value) return
  if (!selectedTicketId.value) return
  const ticketId = selectedTicketId.value
  const request = detailRequest
  acting.value = true
  try {
    await ticketsAPI.close(ticketId)
    appStore.showSuccess(t('tickets.closedSuccess'))
    if (request === detailRequest) await loadDetail(ticketId)
    await loadTickets()
  } catch (error: any) {
    appStore.showError(error.message || t('tickets.closeFailed'))
  } finally {
    acting.value = false
  }
}

onMounted(() => {
  void loadTickets()
})

onUnmounted(() => {
  ++detailRequest
  ++listRequest
  if (searchTimer) clearTimeout(searchTimer)
})
</script>

<style scoped>
.ticket-list-panel {
  width: 100%;
  min-width: 0;
  flex-direction: column;
  border-right: 1px solid rgb(229 231 235);
}

@media (min-width: 768px) {
  .ticket-list-panel {
    width: 22rem;
    flex: 0 0 22rem;
  }
}

.dark .ticket-list-panel {
  border-right-color: var(--console-border);
}

.ticket-list-item {
  display: block;
  width: 100%;
  border-bottom: 1px solid rgb(229 231 235);
  padding: 1rem;
  text-align: left;
  transition: background-color 0.15s ease;
}

.ticket-list-main {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 0.75rem;
  align-items: start;
}

.ticket-list-content {
  min-width: 0;
}

.ticket-list-title-row {
  display: flex;
  min-width: 0;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.375rem;
}

.ticket-title {
  min-width: 0;
  max-width: 100%;
  overflow-wrap: anywhere;
  color: rgb(17 24 39);
  font-weight: 600;
  line-height: 1.375rem;
}

.ticket-list-preview {
  margin-top: 0.375rem;
  display: -webkit-box;
  overflow: hidden;
  color: rgb(107 114 128);
  font-size: 0.875rem;
  line-height: 1.35rem;
  overflow-wrap: anywhere;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
}

.ticket-list-item:hover,
.ticket-list-item-active {
  background: rgb(255 250 245);
  box-shadow: inset 3px 0 0 rgb(204 120 92);
}

.dark .ticket-list-item {
  border-bottom-color: var(--console-border);
}

.dark .ticket-title {
  color: white;
}

.dark .ticket-list-preview {
  color: var(--console-muted);
}

.dark .ticket-list-item:hover,
.dark .ticket-list-item-active {
  background: var(--console-accent-soft);
}

.unread-pill {
  display: inline-flex;
  flex: 0 0 auto;
  min-width: 1.25rem;
  height: 1.25rem;
  align-items: center;
  justify-content: center;
  border-radius: 999px;
  background: rgb(239 68 68);
  padding: 0 0.35rem;
  font-size: 0.75rem;
  font-weight: 700;
  color: white;
}

.invoice-claim-pill {
  display: inline-flex;
  flex: 0 0 auto;
  align-items: center;
  border-radius: 999px;
  background: linear-gradient(135deg, rgb(204 120 92), rgb(169 88 62));
  padding: 0.125rem 0.45rem;
  color: white;
  font-size: 0.6875rem;
  font-weight: 700;
  line-height: 1rem;
  box-shadow: 0 0 0 0 rgba(251, 146, 60, 0.36);
  animation: invoice-claim-pulse 1.15s ease-in-out infinite;
}

.dark .invoice-claim-pill {
  background: linear-gradient(135deg, rgb(249 115 22), rgb(234 179 8));
  color: rgb(255 251 235);
}

@keyframes invoice-claim-pulse {
  0%,
  100% {
    transform: scale(1);
    opacity: 1;
    box-shadow: 0 0 0 0 rgba(248, 113, 113, 0.45);
  }

  50% {
    transform: scale(1.1);
    opacity: 0.78;
    box-shadow: 0 0 0 0.32rem rgba(248, 113, 113, 0);
  }
}

@media (prefers-reduced-motion: reduce) {
  .invoice-claim-pill {
    animation: none;
  }
}

.message-bubble {
  width: fit-content;
  max-width: min(720px, 86%);
  border-radius: 0.5rem;
  padding: 0.75rem 1rem;
  box-shadow: 0 1px 2px rgba(15, 23, 42, 0.06);
}

.message-bubble-system {
  width: min(720px, 100%);
  max-width: 100%;
  border: 1px solid rgb(216 206 194);
  background: rgb(255 250 245);
  color: rgb(80 79 73);
}

.message-bubble-user {
  background: rgb(20 20 19);
  color: white;
}

.message-bubble-peer {
  background: white;
  color: rgb(17 24 39);
}

.message-meta {
  margin-bottom: 0.25rem;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 0.25rem 1rem;
  font-size: 0.75rem;
  line-height: 1rem;
  opacity: 0.75;
}

.dark .message-bubble-system {
  border-color: var(--console-border-strong);
  background: var(--console-accent-soft);
  color: var(--console-accent);
}

.dark .message-bubble-peer {
  background: var(--console-surface-soft);
  color: var(--console-text);
}

@media (max-width: 767px) {
  .message-bubble {
    max-width: 100%;
  }
}

.system-action-link {
  display: inline-flex;
  align-items: center;
  gap: 0.375rem;
  border-radius: 0.375rem;
  border: 1px solid rgb(204 120 92);
  background: rgb(255 250 245);
  padding: 0.375rem 0.625rem;
  color: rgb(169 88 62);
  font-size: 0.8125rem;
  font-weight: 600;
}

.dark .system-action-link {
  border-color: rgba(240, 184, 158, 0.35);
  background: rgba(204, 120, 92, 0.12);
  color: rgb(240 184 158);
}
</style>
