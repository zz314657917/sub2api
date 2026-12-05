<template>
  <form class="card space-y-4 p-4" @submit.prevent="submit">
    <div>
      <h3 class="font-semibold">设置 SKU 售价：{{ sku.display_name || sku.model_key }}</h3>
      <p class="input-hint break-all">{{ sku.model_key }} · {{ sku.sku }} · {{ sku.resolution || '未指定分辨率' }}</p>
    </div>
    <div class="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
      <label>售价算法
        <select v-model="mode" class="input" :disabled="busy || !!fixedMultiplier">
          <option v-if="sku.official_discount_eligible" value="official_discount">官方价折扣</option>
          <option value="cost_multiplier">采购成本倍率</option>
        </select>
      </label>
      <label>每积分兑换站内余额<input v-model.trim="creditRate" class="input" inputmode="decimal" data-testid="credit-rate" :readonly="!!fixedMultiplier" :disabled="busy" required /></label>
      <label>单任务安全上限（积分）<input v-model.trim="maxCredits" class="input" inputmode="decimal" data-testid="max-credits" :disabled="busy" :required="!autoMaxCredits" /></label>
      <template v-if="mode === 'official_discount'">
        <label>已核对的采购折扣<input v-model.trim="purchase" class="input" inputmode="decimal" data-testid="purchase-discount" placeholder="例如 0.7 即七折" :disabled="busy" required /></label>
        <label>对客折扣<input v-model.trim="customer" class="input" inputmode="decimal" data-testid="customer-discount" :disabled="busy" required /></label>
      </template>
      <label v-else>采购成本倍率<input v-model.trim="multiplier" class="input" inputmode="decimal" data-testid="cost-multiplier" :readonly="!!fixedMultiplier" :disabled="busy" required /></label>
    </div>
    <p v-if="autoMaxCredits" class="input-hint">创建任务时按请求的时长（duration）冻结本单预计金额，不按整个安全上限冻结。本站安全上限为 {{ autoMaxCredits }} 积分，可手动调低；留空保存时，后台会填入本站安全上限。</p>
    <p v-else class="input-hint">此 SKU 不支持自动填写安全上限，请手动填写积分数。</p>
    <p class="input-hint" v-if="mode === 'official_discount'">售价 = 实扣积分 × 兑换率 × 对客折扣 ÷ 采购折扣。普通 Seedance 2.5 建议九折、2.0 建议八折，标准 4K 独立核价。建议不代表采购价。</p>
    <p class="input-hint" v-else>售价 = 实扣积分 × 兑换率 × 成本倍率。积分线路不使用公开价或官方折扣。</p>
    <label class="flex items-center gap-2 text-sm"><input v-model="confirmed" type="checkbox" data-testid="sale-confirmed" :disabled="busy || !sku.configured" />已核对本账号成功任务的实扣积分、兑换率和此 SKU 售价，允许出售</label>
    <p v-if="!sku.configured" class="input-hint">上游尚未配置此 SKU，不能开售。</p>
    <p v-if="validation" role="alert" class="text-sm text-red-600">{{ validation }}</p>
    <div class="flex flex-wrap gap-2">
      <button type="submit" class="btn btn-primary" :disabled="busy" data-testid="save-rule">{{ confirmed ? '保存并允许出售' : '保存为禁止出售' }}</button>
      <button v-if="rule?.confirmed" type="button" class="btn btn-secondary" :disabled="busy" @click="disableSale">直接禁止出售</button>
      <button type="button" class="btn btn-secondary" :disabled="busy" @click="$emit('cancel')">取消</button>
    </div>
  </form>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import type { SaleRule, VideoSKU } from '@/api/admin/globalaiopcVideo'
const props = defineProps<{ sku: VideoSKU; rule?: SaleRule; busy: boolean }>()
const emit = defineEmits<{ save: [SaleRule]; cancel: [] }>()
const fixedMultiplier = props.sku.fixed_cost_multiplier
const mode = ref<SaleRule['mode']>(!fixedMultiplier && props.sku.official_discount_eligible ? (props.rule?.mode ?? 'official_discount') : 'cost_multiplier')
function suggestedDiscount(sku: VideoSKU) {
  const name = `${sku.model_key} ${sku.child_model_key || ''} ${sku.display_name}`
  if (!sku.official_discount_eligible || !/seedance/i.test(name) || /4k|2160|3840/i.test(`${name} ${sku.resolution} ${sku.sku}`)) return ''
  if (/2[.\-_ ]5(?!\d)/.test(name)) return '0.9'
  if (/2[.\-_ ]0(?!\d)/.test(name)) return '0.8'
  return ''
}
const creditRate = ref(fixedMultiplier ? '1' : props.rule?.credit_rate ?? '')
const validPositive = (v: string) => /^(0|[1-9]\d{0,11})(\.\d{1,8})?$/.test(v) && /[1-9]/.test(v)
const autoMaxCredits = props.sku.auto_max_credits && validPositive(props.sku.auto_max_credits) ? props.sku.auto_max_credits : ''
const maxCredits = ref(props.rule?.max_credits ?? autoMaxCredits)
const purchase = ref(props.rule?.purchase_discount ?? '')
const customer = ref(props.rule?.customer_discount ?? suggestedDiscount(props.sku))
const multiplier = ref(fixedMultiplier ?? props.rule?.cost_multiplier ?? '')
// An edited price must be checked anew before it can be sold.
const confirmed = ref(false)
const validation = ref('')
function creditUnits(value: string) {
  const [whole, fraction = ''] = value.split('.')
  return BigInt(whole + fraction.padEnd(8, '0'))
}
const validDiscount = (v: string) => validPositive(v) && /^(?:0+\.\d+|0*1(?:\.0+)?)$/.test(v)
function disableSale() {
  if (props.busy || !props.rule) return
  emit('save', { ...props.rule, sku: props.sku.sku, sku_revision: props.sku.revision, confirmed: false })
}
function submit() {
  if (props.busy) return
  validation.value = ''
  if (!validPositive(creditRate.value)) validation.value = '兑换率须大于零，且最多 8 位小数。'
  else if ((!autoMaxCredits || maxCredits.value !== '') && !validPositive(maxCredits.value)) validation.value = '安全上限须大于零，且最多 8 位小数。'
  else if (autoMaxCredits && maxCredits.value && creditUnits(maxCredits.value) > creditUnits(autoMaxCredits)) validation.value = `安全上限不能超过 ${autoMaxCredits} 积分。`
  else if (mode.value === 'official_discount' && (![purchase.value, customer.value].every(validDiscount) || !props.sku.official_discount_eligible)) validation.value = '采购折扣及对客折扣须大于零、不超过 1，且最多 8 位小数。'
  else if (mode.value === 'cost_multiplier' && !validPositive(multiplier.value)) validation.value = '成本倍率须大于零，且最多 8 位小数。'
  else if (confirmed.value && !props.sku.configured) validation.value = '上游未配置此 SKU。'
  if (validation.value) return
  emit('save', { sku: props.sku.sku, sku_revision: props.sku.revision, mode: mode.value, credit_rate: creditRate.value, max_credits: maxCredits.value,
    ...(mode.value === 'official_discount' ? { purchase_discount: purchase.value, customer_discount: customer.value } : { cost_multiplier: multiplier.value }), confirmed: confirmed.value })
}
</script>
