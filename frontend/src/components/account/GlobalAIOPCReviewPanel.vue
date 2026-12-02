<template>
  <section class="card space-y-4 p-4">
    <header class="flex flex-wrap items-center justify-between gap-3">
      <div><h2 class="font-semibold">待对账任务</h2><p class="input-hint">包含受理结果未知、超时未绑定和终态账务异常的任务。请核对原账号账单，不重新创建任务。</p></div>
      <button type="button" class="btn btn-secondary" :disabled="busy" @click="load(0)">刷新待对账列表</button>
    </header>
    <p v-if="error" role="alert" class="text-sm text-red-600">{{ error }}</p>
    <p v-if="notice" role="status">{{ notice }}</p>
    <div v-if="receipt" class="rounded-lg bg-gray-50 p-3 text-sm dark:bg-dark-700" aria-label="本次办理回执">
      <b>本次办理回执 · 流水 #{{ receipt.id }}</b>
      <p>原始观察积分：{{ receipt.amount ?? '未提供' }} · 账单结算积分：{{ receipt.settled_amount ?? '未落账' }} · 用户授权上限：{{ receipt.snapshot?.max_credits ?? '未提供' }} 积分</p>
      <p>客户实收：{{ receipt.charged_cost ?? '未落账' }} · 平台承担零售价差：{{ receipt.absorbed_cost ?? '未落账' }}（站内余额）</p>
    </div>
    <p v-if="busy" role="status">正在处理…</p>
    <form v-if="selected" class="space-y-3 rounded-lg border border-amber-400 p-3" @submit.prevent="submit">
      <h3 class="font-semibold">处理流水 #{{ selected.id }} · 原账号 #{{ selected.account_id }}</h3>
      <p class="text-sm">原生任务：{{ selected.task_id || '尚未绑定' }} · 预留站内余额：{{ selected.reserved_cost }} · 上游积分：{{ selected.amount ?? '未提供' }}</p>
      <label class="block">操作
        <select v-model="action" class="input max-w-md" :disabled="busy" @change="clearEvidence">
          <option value="">请选择，默认不处理</option><option value="settle" :disabled="observedOverCap === true">按已核对的实扣积分结算</option>
          <option value="absorb_overage" :disabled="observedOverCap === false">平台承担超额，客户最多收取预留余额</option>
          <option value="refund">已确认未扣款或已全额退款，释放预留余额</option>
          <option v-if="!selected.task_id" value="bind">绑定原账号已有的原生任务并恢复查询</option>
        </select>
      </label>
      <template v-if="action">
        <label class="block">外部账单 / 凭证编号
          <input v-model.trim="evidence" class="input max-w-md" maxlength="128" required :disabled="busy" autocomplete="off" data-testid="evidence-ref" />
        </label>
        <p class="input-hint">只填写可复核的编号（字母、数字、点、下划线、冒号或短横线）。不要粘贴完整账单、API Key 或下载链接。</p>
        <label v-if="action === 'settle' || action === 'absorb_overage'" class="block">账单实扣积分（零须明确填写 0）<input v-model.trim="value" class="input max-w-md" inputmode="decimal" required :readonly="observed !== null" :disabled="busy" data-testid="review-amount" /></label>
        <p v-if="action === 'settle' || action === 'absorb_overage'" class="input-hint">有效的原始观察积分不可修改；缺失或无效时，按原账号账单填写。用户授权上限：{{ selected.snapshot?.max_credits ?? '未提供' }} 积分。</p>
        <p v-if="action === 'absorb_overage'" class="text-sm text-amber-700 dark:text-amber-300">此操作保留完整的账单实扣积分，仅向客户收取预留余额，超出部分的零售价差由平台承担。</p>
        <label v-if="action === 'bind'" class="block">原账号上查到的原生任务 ID<input v-model.trim="value" class="input max-w-md" maxlength="128" required :disabled="busy" data-testid="review-bind-id" /></label>
        <label class="flex items-center gap-2 text-sm"><input v-model="confirmed" type="checkbox" :disabled="busy" data-testid="review-confirm" />我已核对原账号、任务及账单凭证，确认执行此操作</label>
      </template>
      <div class="flex flex-wrap gap-2">
        <button type="submit" :disabled="!confirmed || busy || !action" class="btn btn-primary">确认办理</button><button type="button" class="btn btn-secondary" :disabled="busy" @click="selected = null">取消</button>
      </div>
    </form>
    <p v-if="!rows.length && !busy && loaded" class="input-hint">本页没有待对账任务。</p>
    <ul class="divide-y dark:divide-dark-600">
      <li v-for="row in rows" :key="row.id" class="flex flex-wrap items-center justify-between gap-3 py-3">
        <div class="space-y-1 text-sm"><b>流水 #{{ row.id }} · {{ stateLabel[row.state] || row.state }}</b>
          <p class="break-all">原生任务：{{ row.task_id || '尚未绑定' }} · 原账号 #{{ row.account_id }} · 用户 #{{ row.user_id }} / Key #{{ row.api_key_id }} / 分组 #{{ row.group_id }}</p>
          <p>{{ row.snapshot?.model_key }} {{ row.snapshot?.sku }} · 原始观察积分：{{ row.amount ?? '未提供' }} · 用户授权上限：{{ row.snapshot?.max_credits ?? '未提供' }} 积分</p>
          <p>预留：{{ row.reserved_cost }} · 客户实收：{{ row.charged_cost ?? '未落账' }} · 平台承担零售价差：{{ row.absorbed_cost ?? '未落账' }}（站内余额）</p>
          <p class="input-hint">{{ row.created_at }} · {{ row.reason || '尚无终态凭据' }}</p>
        </div>
        <button type="button" class="btn btn-secondary" :disabled="busy" @click="edit(row)">处理</button>
      </li>
    </ul>
    <div class="flex gap-2"><button v-if="cursor" type="button" :disabled="busy" class="btn btn-secondary" @click="load(0)">返回首页</button>
      <button v-if="nextCursor" type="button" :disabled="busy" class="btn btn-secondary" @click="load(nextCursor)">下一页</button></div>
    <TotpStepUpDialog :controller="stepUp" />
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'
import { isStepUpCancelled, useStepUp } from '@/composables/useStepUp'
import { videoAdmin, type ReviewTask, type ReviewAction } from '@/api/admin/globalaiopcVideo'
import { extractApiErrorMessage } from '@/utils/apiError'
const stepUp = useStepUp()
onBeforeUnmount(stepUp.onCancel)
const emit = defineEmits<{ busy: [boolean] }>()
const rows = ref<ReviewTask[]>([]), selected = ref<ReviewTask | null>(null)
const action = ref<ReviewAction['action'] | ''>(''), evidence = ref(''), value = ref(''), confirmed = ref(false)
const stateLabel: Record<string, string> = { review: '待核账', unknown: '受理未知', submitting: '提交未确认' }
const receipt = ref<ReviewTask | null>(null)
// Compare integral 1e-8 credits, not IEEE-754 numbers near the authorization cap.
function creditUnits(raw?: string | null): bigint | null {
  if (raw == null || !/^(0|[1-9]\d{0,11})(\.\d{1,8})?$/.test(raw)) return null
  const [whole, fraction = ''] = raw.split('.')
  return BigInt(whole + fraction.padEnd(8, '0'))
}
const observed = computed(() => creditUnits(selected.value?.amount))
const cap = computed(() => creditUnits(selected.value?.snapshot?.max_credits))
const observedOverCap = computed(() => observed.value === null || cap.value === null ? null : observed.value > cap.value)
const busy = ref(false), loaded = ref(false), error = ref(''), notice = ref(''), cursor = ref(0), nextCursor = ref(0)
watch(busy, b => emit('busy', b), { flush: 'sync' })
function clearEvidence() {
  confirmed.value = false; evidence.value = ''; error.value = ''; receipt.value = null
  value.value = (action.value === 'settle' || action.value === 'absorb_overage') && observed.value !== null ? selected.value!.amount! : ''
}
function edit(row: ReviewTask) { selected.value = row; action.value = ''; clearEvidence(); notice.value = '' }
async function load(after: number) {
  if (busy.value) return
  busy.value = true; loaded.value = false; selected.value = null; rows.value = []; nextCursor.value = 0; error.value = ''
  try { const page = await videoAdmin.reviews(after); rows.value = page.items; cursor.value = after; nextCursor.value = page.next_after_id; loaded.value = true }
  catch (err) { error.value = extractApiErrorMessage(err, '读取待对账任务失败') }
  finally { busy.value = false }
}
async function submit() {
  if (!selected.value || busy.value || !confirmed.value || !action.value) return
  error.value = ''; notice.value = ''
  if (!/^[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}$/.test(evidence.value)) { error.value = '请填写有效的外部凭证编号，不得填写链接或说明。'; return }
  let body: ReviewAction
  if (action.value === 'settle' || action.value === 'absorb_overage') {
    const credits = creditUnits(value.value)
    if (credits === null) { error.value = '请输入有效的非负实扣积分（最多 8 位小数）。'; return }
    if (observed.value !== null && credits !== observed.value) { error.value = '不能改写原始观察积分。'; return }
    if (cap.value === null) { error.value = '未取得冻结的授权上限，无法办理结算。'; return }
    if (action.value === 'settle' && credits > cap.value) { error.value = '账单超出授权上限，请核证后选择平台承担超额。'; return }
    if (action.value === 'absorb_overage' && credits <= cap.value) { error.value = '账单未超出授权上限，不能办理超额承担。'; return }
    body = { action: action.value, evidence_ref: evidence.value, amount: value.value }
  } else if (action.value === 'bind') {
    if (selected.value.task_id || !/^[A-Za-z0-9_.-]{1,128}$/.test(value.value) || /^\.+$/.test(value.value)) {
      error.value = '任务 ID 限 1–128 位，只能包含字母、数字、点、下划线或短横线，不能全部为点。'
      return
    }
    body = { action: 'bind', evidence_ref: evidence.value, task_id: value.value }
  } else body = { action: 'refund', evidence_ref: evidence.value }
  busy.value = true
  const id = selected.value.id
  try { receipt.value = await stepUp.run(() => videoAdmin.reconcile(id, body)); notice.value = '对账操作已办理。' }
  catch (err) { error.value = isStepUpCancelled(err) ? '已取消验证，未办理对账。' : extractApiErrorMessage(err, '办理结果未确认，请先刷新并核对流水。'); confirmed.value = false; return }
  finally { busy.value = false }
  await load(0)
}
onMounted(() => load(0))
</script>
