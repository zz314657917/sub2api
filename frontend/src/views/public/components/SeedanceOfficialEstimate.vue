<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps<{ groupId: string; rowId: string; retailPrice?: string }>()
// Public 16:9, five-second estimates: no-reference yuan/second and the two
// official per-clip endpoints with reference video. Never use supplier prices.
const rows: Record<string, Record<string, [string, number, number]>> = {
  'seedance-2-5-special': {
    'flash-720p': ['0.99', 5.44, 21.17],
    'v1-720p': ['1.51', 8.16, 31.75],
    'v1-1080p': ['3.74', 20.12, 78.25],
  },
  'seedance-2-5-relay-special': {
    'sd-2-5-orelay-special-720p': ['1.51', 8.16, 31.75],
    'sd-2-5-orelay-special-1080p': ['3.74', 20.12, 78.25],
  },
  'seedance-2-0-special': {
    'sd-2-0-special-720p': ['0.99', 5.44, 12.10],
    'sd-2-0-special-1080p': ['2.48', 13.56, 30.13],
    'sd-2-0-special-4k': ['5.05', 27.99, 62.21],
    'sd-2-0-fast-special-720p': ['0.80', 4.28, 9.50],
    'sd-2-0-mini-special-720p': ['0.50', 2.72, 6.05],
  },
}
const price = computed(() => {
  const row = rows[props.groupId]?.[props.rowId.replace(/-ref$/, '')]
  if (!Array.isArray(row)) return '—'
  const [plain, low, high] = row
  const rates = props.rowId.endsWith('-ref') ? [(low / 5).toFixed(2), (high / 5).toFixed(2)] : [plain]
  if (props.retailPrice === undefined) return `${rates.join('–')} 元/秒`
  const match = /^(\d+(?:\.\d+)?)\s*积分\s*\/\s*秒$/.exec(props.retailPrice.trim())
  if (!match) return '—'
  const retail = Number(match[1]) // Plaza comparison only: one site credit equals one yuan.
  if (!Number.isFinite(retail)) return '—'
  const maxRate = Math.max(...rates.map(Number))
  const savings = Math.round((1 - retail / maxRate) * 100)
  if (savings <= 0) return '—'
  return `${rates.length > 1 ? '最高省' : '省'} ${savings}%`
})
</script>

<template>{{ price }}</template>
