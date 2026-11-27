<template>
  <section id="price-comparison" class="prices" aria-labelledby="prices-title">
    <div v-reveal.self class="prices-inner">
      <header><small>{{ copy.kicker }}</small><h2 id="prices-title">{{ copy.title }}</h2><p>{{ copy.description }}</p></header>
      <table aria-labelledby="prices-title">
        <thead><tr><th scope="col">{{ copy.group }}</th><th scope="col">{{ copy.reference }}</th><th scope="col">{{ copy.local }}</th><th scope="col">{{ copy.saving }}</th></tr></thead>
        <tbody><tr v-for="row in rows" :key="row.id">
          <th scope="row"><div class="model"><ModelIcon :model="row.id" size="22px" /><strong>{{ row.id }}</strong></div><span class="group">{{ copy[row.group.name] }} · {{ row.group.rate }}×</span></th>
          <td><small class="mobile">{{ copy.reference }}</small><span>{{ copy.input }} ${{ row.input }}</span><span>{{ copy.output }} ${{ row.output }}</span></td>
          <td><small class="mobile">{{ copy.local }}</small><span>{{ copy.input }} ¥{{ (row.input * row.group.rate).toFixed(2) }}</span><span>{{ copy.output }} ¥{{ (row.output * row.group.rate).toFixed(2) }}</span></td>
          <td class="saving">{{ copy.discount(((1 - row.group.rate / fx) * 100).toFixed(1)) }}</td>
        </tr></tbody>
      </table>
      <footer><p>{{ copy.note(fx) }}</p><RouterLink v-if="canOpenModels" to="/models">{{ copy.cta }} →</RouterLink></footer>
    </div>
  </section>
</template>
<script setup lang="ts">
import ModelIcon from '@/components/common/ModelIcon.vue'
import { vReveal } from './landingMotion'
import { useSectionCopy } from './sectionCopy'
import { useCanOpenModelPlaza } from './useCanOpenModelPlaza'

const canOpenModels = useCanOpenModelPlaza()
const copy = useSectionCopy('price')
const fx = 7
const gpt = { name: 'gpt', rate: 0.1 } as const
const claude = { name: 'claude', rate: 1 } as const
const rows = [
  { id: 'gpt-6.2-sol', group: gpt, input: 2, output: 10 },
  { id: 'gpt-6.2-astra', group: gpt, input: 8, output: 40 },
  { id: 'claude-sonnet-5-5', group: claude, input: 3, output: 15 },
  { id: 'claude-opus-5-5', group: claude, input: 4, output: 20 },
]
</script>
<style scoped>
.prices{scroll-margin-top:80px;background:#f5f0e8;color:#25231f;padding:68px 24px;border-top:1px solid #e6dfd8}.prices-inner{max-width:1152px;margin:auto}.prices header small,.prices a{color:#985038}.prices h2{margin:10px 0;font-size:clamp(28px,3vw,42px);line-height:1.3;font-weight:500;letter-spacing:-.04em}.prices p{color:#68645e;font-size:14px;line-height:1.8;margin:0}.prices table{margin:30px 0 18px;width:100%;border-collapse:collapse;text-align:left;font-variant-numeric:tabular-nums}.prices th,.prices td{padding:16px 10px;border-bottom:1px solid #dfd8cc}.prices thead th{font-size:12px;font-weight:500;color:#6c6860;background:#f1ede5}.model{display:flex;align-items:center;gap:9px}.model strong{font-weight:600}.group{display:block;font-weight:400;font-size:12px;color:#6d685f;margin-top:5px}.prices td span{display:block;font-size:14px;line-height:1.6}.saving{color:#87492e;font-weight:600}.mobile{display:none}.prices footer{display:flex;gap:20px;align-items:start;justify-content:space-between}.prices footer p,.prices a{font-size:13px}.prices a{white-space:nowrap;text-underline-offset:4px}.prices a:focus-visible{outline:2px solid #a9583e}
@media(max-width:680px){.prices{padding:46px 20px;scroll-margin-top:115px}.prices thead{position:absolute;width:1px;height:1px;overflow:hidden;clip-path:inset(50%)}.prices tbody,.prices table{display:block}.prices tr{display:grid;grid-template-columns:1fr 1fr;padding:15px 0;gap:9px;border-bottom:1px solid #dfd8cc}.prices tbody th,.prices td{border:0;padding:0}.prices tbody th,.prices .saving{grid-column:1/-1}.mobile{display:block;font-size:12px;color:#68645e}.prices footer{flex-direction:column;gap:12px}}
</style>
