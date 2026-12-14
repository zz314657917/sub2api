<template>
  <section class="card space-y-3 p-4">
    <h2 class="font-medium">Seedance 定价倍率</h2>
    <p class="input-hint">所有 V2 账号共用这两项设置。留空使用默认倍率<span v-if="policy"> {{ policy.default_multiplier }}</span>。</p>
    <p v-if="error" role="alert" class="text-red-600">{{ error }}</p>
    <p v-if="notice" role="status" class="text-sm text-green-700 dark:text-green-300">{{ notice }}</p>
    <p v-if="!policy && busy" role="status">正在读取倍率…</p>
    <button v-if="!policy && !busy" type="button" class="btn btn-secondary" @click="load">重新读取</button>
    <form v-if="policy" class="space-y-3" @submit.prevent="save">
      <div class="grid gap-4 sm:grid-cols-2">
        <label v-for="field in fields" :key="field.key" class="block">
          <span class="font-medium">{{ field.label }}</span>
          <input v-model="draft[field.key]" type="text" inputmode="decimal" class="input mt-1" :aria-label="field.label" :disabled="busy" :placeholder="policy.default_multiplier" />
          <span class="input-hint">{{ field.hint }} 当前生效：{{ policy[field.key] || policy.default_multiplier }} 倍。</span>
        </label>
      </div>
      <button type="submit" class="btn btn-primary" :disabled="busy || !changed">{{ busy ? '正在保存…' : '保存倍率' }}</button>
    </form>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { videoAdmin, type SeedanceOverrides, type SeedancePolicy } from '@/api/admin/globalaiopcVideo'
import { extractApiErrorMessage } from '@/utils/apiError'

const emit = defineEmits<{ busy: [value: boolean]; saved: [] }>()
const fields = [
  { key: 'official_multiplier', label: '官方折扣版结算倍率', hint: '已核准线路按每个实际扣除的积分对应 1 个本站余额单位，再乘此倍率；不叠加分组或用户倍率。仅对新任务生效。' },
  { key: 'special_multiplier', label: '特价版按秒计费倍率', hint: '独立于官方折扣版。仅用于新任务；已创建的任务保留原倍率。' },
] as const
const policy = ref<SeedancePolicy | null>(null)
const draft = reactive<SeedanceOverrides>({ official_multiplier: '', special_multiplier: '' })
const busy = ref(false), error = ref(''), notice = ref('')
const changed = computed(() => !!policy.value && fields.some(({ key }) => draft[key] !== policy.value![key]))
function setBusy(value: boolean) { busy.value = value; emit('busy', value) }
function apply(value: SeedancePolicy) {
  policy.value = value
  for (const { key } of fields) draft[key] = value[key]
}
async function load() {
  setBusy(true); error.value = ''
  try { apply(await videoAdmin.seedancePolicy()) }
  catch (err) { error.value = extractApiErrorMessage(err, '读取 Seedance 倍率失败') }
  finally { setBusy(false) }
}
async function save() {
  if (!policy.value || busy.value || !changed.value) return
  const patch: Partial<SeedanceOverrides> = {}
  error.value = ''; notice.value = ''
  for (const { key, label } of fields) {
    const value = draft[key]
    if (value === policy.value[key]) continue
    if (value !== '' && (!/^(0|[1-9][0-9]{0,11})(\.[0-9]{1,8})?$/.test(value) || !/[1-9]/.test(value))) {
      error.value = `${label}须为正数，最多 12 位整数、8 位小数。留空可恢复默认倍率。`; return
    }
    patch[key] = value
  }
  setBusy(true)
  try { apply(await videoAdmin.updateSeedancePolicy(patch)); notice.value = '已保存倍率。'; emit('saved') }
  catch (err) { error.value = extractApiErrorMessage(err, '保存 Seedance 倍率失败') }
  finally { setBusy(false) }
}
onMounted(load)
</script>
