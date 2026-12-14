<script setup lang="ts">
import { computed } from 'vue'
import { useClipboard } from '@/composables/useClipboard'
import { seedance25Specs, type ModelApiDoc } from '../modelApiCatalog'
import SeedanceExamples from './SeedanceExamples.vue'

const props = defineProps<{ doc: ModelApiDoc; call: NonNullable<ModelApiDoc['call']> }>()
const { copyToClipboard } = useClipboard()
const base = '/tutorial/seedance-video/api'
const path = '/api/v3/contents/generations/tasks'
const endpoint = `https://ai.3zapi.com${path}`
const auth = '-H "Authorization: Bearer $SUB2API_KEY"'
const text = { type: 'text', text: '海浪拍打沙滩' }
const reference = { type: 'video_url', video_url: { url: 'https://example.invalid/reference.mp4' }, role: 'reference_video' }
const create = computed(() => {
  const { model, resolution, requiresReferenceVideo } = props.call
  const body = { model, content: requiresReferenceVideo ? [text, reference] : [text], resolution, duration: 5 }
  return `curl -sS -X POST '${endpoint}' \\\n  ${auth} \\\n  -H 'Content-Type: application/json' \\\n  -d '${JSON.stringify(body, null, 2)}'`
})
const query = `TASK_ID='替换为创建响应中的 id'\ncurl -sS "${endpoint}/$TASK_ID" \\\n  ${auth}`
const id = 'task_example_3zapi'
const specs = computed(() => {
  const rows = new Map(props.doc.rows.map(row => [row.id, row]))
  return seedance25Specs.map(s => ({ resolution: s.resolution, plain: rows.get(s.plain), reference: rows.get(s.reference) })).filter(s => s.plain || s.reference)
})
</script>

<template>
  <article class="seedance-guide">
    <header class="intro prose"><p class="crumb"><RouterLink :to="base">API 文档</RouterLink> / 视频 / {{ doc.label }}</p>
      <h1>{{ doc.label }} · 官方折扣版</h1><p>提交文本提示词和可选参考素材，保存返回的任务 ID，再用同一密钥查询生成结果。</p>
    </header>
    <div class="fields prose">
    <section aria-labelledby="sd25-create">
      <h2 id="sd25-create">① 创建任务</h2>
      <div class="endpoint"><span class="method post">POST</span><code>{{ path }}</code><RouterLink :to="`${base}/createDiscountVideo`">查看创建任务完整参数</RouterLink></div>
      <p>广场与目录价格只是参考，不代表该密钥已开通。请先用同一密钥<RouterLink :to="`${base}/getVideoPrices`">查询可用规格及报价</RouterLink>，实际扣费以本站任务账单为准。</p>
      <p>若当前密钥已开通按实扣结算的线路：新任务可带唯一 <code>Idempotency-Key</code>；重试保留原键和原始请求正文。未带键时，相同原始 JSON 请求体重放原提交；要另建相同内容的新任务，请换新键。未开通该线路的旧版调用不保证重放。</p>
      <p>将 <code>SUB2API_KEY</code> 设为你的本站密钥。创建成功后保存响应中的 <code>id</code>，此时还没有视频地址。</p>
      <SeedanceExamples :headings="{ request: '创建请求', response: '创建响应' }" :samples="[{ lang: 'curl', source: create }]" :responses="[{ code: '2XX · 已受理', description: '', examples: [{ label: '', value: { id } }] }]" />
    </section>
    <section aria-labelledby="sd25-read">
      <h2 id="sd25-read">② 查询结果</h2>
      <p>用原密钥和任务 ID 查询。若仍在生成，隔几秒再查；成功后从 <code>content.video_url</code> 取视频地址。成功、失败、取消或过期后停止查询。</p>
      <SeedanceExamples :headings="{ request: '查询请求', response: '查询响应' }" :samples="[{ lang: 'curl', source: query }]" :responses="[{ code: '200 · 成功示例', description: '', examples: [{ label: '', value: { id, status: 'succeeded', content: { video_url: 'https://example.invalid/video.mp4' } } }] }]" />
      <RouterLink :to="`${base}/readDiscountVideo`">查看完整查询参数</RouterLink>
    </section>
    <section aria-labelledby="sd25-params">
      <h2 id="sd25-params">创建参数</h2>
      <dl aria-label="创建参数">
        <div><dt><code>model</code> 模型 ID</dt><dd class="api-model-id">必填。<code>{{ call.model }}</code> <button type="button" aria-label="复制 API 模型 ID" @click="copyToClipboard(call.model)">复制</button></dd></div>
        <div><dt><code>resolution</code> 分辨率</dt><dd>可选。传请求值，例如 <code>{{ call.resolution }}</code>，不要传报价规格名。</dd></div>
        <div><dt><code>content</code> 提示词与素材</dt><dd>必填，至少包含一项非空文本。提示词放在文本项的 <code>text</code> 中。使用参考视频时，另加下方的视频项。</dd></div>
        <div><dt><code>duration</code> 视频时长</dt><dd>示例传 <code>5</code> 秒；已开通按实扣结算的线路支持 4–30 秒。实际按规格和该密钥可用线路验证，不能据此推断已开通。</dd></div>
      </dl>
      <details :open="call.requiresReferenceVideo"><summary>使用参考视频时的 content 示例</summary><p>将示例地址替换为可访问的视频地址。</p><pre><code>{{ JSON.stringify({ content: [text, reference] }, null, 2) }}</code></pre></details>
    </section>
    <section aria-labelledby="sd25-specs"><h2 id="sd25-specs">分辨率与报价规格</h2>
      <p>创建时只传第一列的小写值。后两列是报价规格名：例如 <code>720P-input</code> 表示使用参考视频，创建时仍传 <code>720p</code>。</p>
      <table><thead><tr><th><code>resolution</code> 请求值</th><th>无参考视频</th><th>有参考视频</th></tr></thead><tbody>
        <tr v-for="s in specs" :key="s.resolution"><th scope="row"><code>{{ s.resolution }}</code></th><td>{{ s.plain?.spec || '未列出' }}</td><td>{{ s.reference?.spec || '未列出' }}</td></tr>
      </tbody></table>
    </section>
    <section><h2>仅查价 / 查账使用，不传入创建请求</h2>
      <p><code>provider</code>：此模型为 <code>{{ call.protocol }}</code>。用于匹配报价，并与任务 ID 一起填写<RouterLink :to="`${base}/getVideoTaskReceipt`">查账路径</RouterLink>。</p>
      <p><code>has_reference_video</code>：仅用于匹配报价。有参考视频选 <code>true</code>，否则选 <code>false</code>。</p>
    </section>
    </div>
  </article>
</template>

<style scoped>
.seedance-guide { min-width: 0; }
h2 { margin: 1.7rem 0 .55rem; font-size: 1.25rem; font-weight: 700; color: var(--public-text); }
.endpoint { display: flex; flex-wrap: wrap; align-items: center; gap: .6rem; margin-bottom: .65rem; }
a, button { color: var(--public-accent-strong); text-decoration: underline; }
table { width: 100%; border-collapse: collapse; margin: .8rem 0; }
th, td { padding: .55rem .4rem; border-bottom: 1px solid var(--public-border); text-align: left; vertical-align: top; }
th { font-weight: 600; }
summary { cursor: pointer; color: var(--public-accent-strong); }
details { margin: .75rem 0; }
details pre { overflow: auto; padding: .75rem; background: var(--public-bg-soft); }
.seedance-guide { max-width: 58rem; }
.seedance-examples { margin: 1rem 0; }
.fields > section + section { border-top: 1px solid var(--public-border); margin-top: 2rem; }
dl > div { padding: .6rem 0; border-bottom: 1px solid var(--public-border); }
dt { font-weight: 600; }
dd { margin: .25rem 0 0; }
</style>
