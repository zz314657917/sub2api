<template>
  <section class="usage" aria-labelledby="usage-title">
    <div class="usage-shell">
      <div class="usage-copy">
        <p class="usage-kicker">{{ copy.kicker }}</p>
        <h2 id="usage-title">{{ copy.title1 }}<br />{{ copy.title2 }}</h2>
        <p class="usage-description">{{ copy.description }}</p>
        <ul class="usage-points">
          <li v-for="[title, detail] in copy.points" :key="title"><strong>{{ title }}</strong><p>{{ detail }}</p></li>
        </ul>
        <RouterLink v-if="canOpenModels" to="/models" class="usage-link">{{ copy.cta }} <span aria-hidden="true">↗</span></RouterLink>
      </div>

      <div class="usage-panel" v-reveal>
        <div class="usage-bar">
          <div class="usage-keys" role="group" :aria-label="copy.filter">
            <button v-for="key in keys" :key="key" type="button" :aria-pressed="activeKey === key" @click="activeKey = key">{{ key === 'all' ? copy.all : key }}</button>
          </div>
          <span class="usage-sample">{{ copy.sample }}</span>
        </div>
        <dl class="usage-totals" aria-live="polite">
          <div><dt>{{ copy.requests }}</dt><dd>{{ totals.requests }}</dd></div>
          <div><dt>{{ copy.tokens }}</dt><dd>{{ totals.tokens }}</dd></div>
          <div><dt>{{ copy.cost }}</dt><dd>{{ totals.cost }}</dd></div>
        </dl>
        <div class="usage-table-wrap">
          <table class="usage-table">
            <caption>{{ copy.caption }}</caption>
            <thead>
              <tr><th class="col-time">{{ copy.time }}</th><th>{{ copy.model }}</th><th class="col-key">{{ copy.key }}</th><th class="num">{{ copy.input }}</th><th class="num">{{ copy.output }}</th><th class="num col-duration">{{ copy.duration }}</th><th class="num">{{ copy.cost }}</th></tr>
            </thead>
            <tbody>
              <tr v-for="row in rows" :key="row.time">
                <td class="col-time">{{ row.time }}</td>
                <td><span class="usage-model"><ModelIcon :model="row.model" size="16px" /><span>{{ row.model }}</span></span></td>
                <td class="col-key">{{ row.key }}</td>
                <td class="num">{{ formatNumber(row.input) }}</td>
                <td class="num">{{ formatNumber(row.output) }}</td>
                <td class="num col-duration">{{ row.duration }}</td>
                <td class="num usage-cost">{{ formatCost(row.cost) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <div class="usage-foot"><span><i></i>{{ copy.note }}</span><span>{{ copy.prices }}</span></div>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import ModelIcon from '@/components/common/ModelIcon.vue'
import { DEFAULT_CODEX_MODEL } from './gatewayCatalog'
import { formatCreditAmount } from '@/utils/credits'
import { vReveal } from './landingMotion'
import { useSectionCopy } from './sectionCopy'
import { useCanOpenModelPlaza } from './useCanOpenModelPlaza'

const canOpenModels = useCanOpenModelPlaza()
const copy = useSectionCopy('usage')
const keys = ['all', 'prod-app', 'dev-test']
const activeKey = ref('all')
// Sample rows only: they illustrate the shape of a usage record, not real prices.
const samples = [
  { time: '14:32:08', model: DEFAULT_CODEX_MODEL, key: 'prod-app', input: 18420, output: 2315, duration: '2.4s', cost: 0.0412 },
  { time: '14:31:40', model: 'claude-sonnet-4-5', key: 'prod-app', input: 42180, output: 1206, duration: '1.7s', cost: 0.0538 },
  { time: '14:29:55', model: 'gemini-3-pro-preview', key: 'dev-test', input: 3204, output: 512, duration: '2.1s', cost: 0.0031 },
  { time: '14:27:13', model: DEFAULT_CODEX_MODEL, key: 'dev-test', input: 9876, output: 1840, duration: '1.6s', cost: 0.0236 },
  { time: '14:21:02', model: 'claude-sonnet-4-5', key: 'prod-app', input: 27650, output: 3902, duration: '2.8s', cost: 0.0614 },
]
const formatNumber = (value: number) => value.toLocaleString('en-US')
const formatCost = (value: number) => formatCreditAmount(value, { minimumFractionDigits: 4, maximumFractionDigits: 4 })
const rows = computed(() => activeKey.value === 'all' ? samples : samples.filter(row => row.key === activeKey.value))
const totals = computed(() => ({
  requests: rows.value.length,
  tokens: formatNumber(rows.value.reduce((sum, row) => sum + row.input + row.output, 0)),
  cost: formatCost(rows.value.reduce((sum, row) => sum + row.cost, 0)),
}))
</script>

<style scoped>
.usage { position: relative; padding: 96px 28px 104px; background: #faf9f5; border-top: 1px solid #e6dfd8; }
.usage-shell { max-width: 1152px; margin: 0 auto; display: grid; grid-template-columns: 1.2fr 0.8fr; gap: 72px; align-items: center; }
.usage-copy { order: 2; }
.usage-kicker { margin: 0 0 22px; font-size: 13px; color: #a9583e; letter-spacing: 1px; }
.usage h2 { margin: 0; color: #141413; font-size: clamp(30px, 3vw, 42px); font-weight: 500; letter-spacing: -1.5px; line-height: 1.45; }
.usage-description { margin: 23px 0 32px; font-size: 14px; line-height: 1.9; color: #6c6a64; }
.usage-points { list-style: none; margin: 0 0 36px; padding: 0; display: grid; gap: 18px; }
.usage-points li { padding-left: 17px; border-left: 1px solid #d8cec2; }
.usage-points strong { font-weight: 550; font-size: 14px; color: #3d3d3a; }
.usage-points p { margin: 5px 0 0; color: #8e8b82; font-size: 13px; line-height: 1.7; }
.usage-link { display: inline-flex; align-items: center; gap: 24px; color: #a9583e; font-size: 13px; text-decoration: none; border-bottom: 1px solid #cc785c66; padding-bottom: 7px; }
.usage-link:hover { color: #6f3829; border-color: #a9583e; }
.usage button:focus-visible, .usage a:focus-visible { outline: 2px solid #cc785c; outline-offset: 2px; }
.usage-panel { min-width: 0; border-radius: 18px; border: 1px solid #ded5ca; background: #fffdf9; box-shadow: 0 20px 55px #45382909; overflow: hidden; }
.usage-bar { display: flex; justify-content: space-between; align-items: center; gap: 12px; padding: 10px 16px 10px 12px; border-bottom: 1px solid #e6dfd8; }
.usage-keys { display: flex; flex-wrap: wrap; gap: 5px; }
.usage-keys button { padding: 9px 12px; border: 1px solid transparent; border-radius: 8px; background: transparent; font: inherit; font-size: 13px; font-weight: 500; color: #8e8b82; cursor: pointer; }
.usage-keys button:hover { color: #504f49; }
.usage-keys button[aria-pressed=true] { color: #a9583e; background: #efe8df; border-color: #e6dfd8; }
.usage-sample { flex-shrink: 0; padding: 4px 10px; border: 1px dashed #cfc4b6; border-radius: 999px; font-size: 11px; color: #8e8b82; }
.usage-totals { display: grid; grid-template-columns: repeat(3, 1fr); margin: 0; border-bottom: 1px solid #e6dfd8; }
.usage-totals > div { padding: 18px 22px; }
.usage-totals > div + div { border-left: 1px solid #e6dfd8; }
.usage-totals dt { font-size: 12px; color: #8e8b82; }
.usage-totals dd { margin: 6px 0 0; font-size: 22px; font-weight: 500; color: #25231f; letter-spacing: -0.5px; font-variant-numeric: tabular-nums; }
.usage-table-wrap { min-height: 252px; overflow-x: auto; }
.usage-table { width: 100%; border-collapse: collapse; font-size: 12.5px; }
.usage-table caption { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); }
.usage-table th { padding: 13px 10px 9px; text-align: left; font-size: 11.5px; font-weight: 500; color: #8e8b82; white-space: nowrap; }
.usage-table td { padding: 11px 10px; border-top: 1px solid #efe9e0; color: #504f49; white-space: nowrap; font-variant-numeric: tabular-nums; }
.usage-table th:first-child, .usage-table td:first-child { padding-left: 22px; }
.usage-table th:last-child, .usage-table td:last-child { padding-right: 22px; }
.usage-table .num { text-align: right; }
.usage-table td.col-time, .usage-table td.col-key { color: #8e8b82; font-family: var(--public-font-mono, 'Consolas', monospace); font-size: 11.5px; }
.usage-model { display: inline-flex; align-items: center; gap: 8px; color: #3d3d3a; font-family: var(--public-font-mono, 'Consolas', monospace); }
.usage-table td.usage-cost { color: #a9583e; font-weight: 500; }
.usage-foot { display: flex; justify-content: space-between; flex-wrap: wrap; gap: 8px; padding: 13px 22px; border-top: 1px solid #e6dfd8; color: #8e8b82; font-size: 11px; }
.usage-foot > span:first-child { display: inline-flex; align-items: center; gap: 6px; }
.usage-foot i { width: 4px; height: 4px; background: #a0a48a; border-radius: 50%; }
@media(max-width:900px) { .usage-shell { gap: 32px; grid-template-columns: 1.15fr 0.85fr; } .usage-table .col-key { display: none; } }
@media(max-width:640px) { .usage { padding: 56px 20px 60px; } .usage-shell { grid-template-columns: 1fr; gap: 32px; } .usage-copy { order: 0; } .usage-kicker { margin-bottom: 15px; } .usage h2 { font-size: 30px; } .usage-description { margin: 16px 0 24px; font-size: 13px; } .usage-points { margin-bottom: 25px; gap: 15px; } .usage-bar { gap: 8px; padding: 8px 12px 8px 8px; } .usage-keys { gap: 2px; } .usage-keys button { padding: 8px 8px; font-size: 12.5px; } .usage-sample { padding: 3px 8px; } .usage-totals > div { padding: 14px 14px; } .usage-totals dd { font-size: 17px; } .usage-table { font-size: 12px; } .usage-table .col-time, .usage-table .col-key, .usage-table .col-duration { display: none; } .usage-table th, .usage-table td { padding-left: 6px; padding-right: 6px; } .usage-table th:first-child, .usage-table td:first-child { padding-left: 14px; } .usage-table th:last-child, .usage-table td:last-child { padding-right: 14px; } .usage-table-wrap { min-height: 0; } .usage-foot { padding: 13px 14px; } }
</style>
