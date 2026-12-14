<template>
  <article class="detail model-call-detail">
    <header class="intro">
      <p class="crumb"><RouterLink to="/tutorial/seedance-video/api">API 文档</RouterLink> / {{ category }} / {{ doc.label }}</p>
      <h1>{{ doc.label }}</h1>
      <div v-if="doc.call && example" class="prose">
        <p>创建视频可能产生费用。提交前，请用同一密钥<RouterLink to="/tutorial/seedance-video/api/getVideoPrices">查询规格报价</RouterLink>。<template v-if="doc.call.protocol === '3zapi'">目录参考价不代表已开通，实际扣费以本站任务账单为准。</template></p>
        <p v-if="doc.call.protocol === '3zapi'">若当前密钥已开通按实扣结算的线路：新任务可带唯一 <code>Idempotency-Key</code>；重试保留原键和原始请求正文。未带键时，同一原始 JSON 请求体会重放原提交，需另建相同内容的新任务时请使用新键。仅适用于已开通线路，未开通该线路的旧版调用不保证重放。</p>
        <div class="endpoint"><span class="method post">POST</span><code>{{ example.path }}</code></div>
      </div>
      <p v-else class="prose">暂未提供调用示例。目录展示名称和规格不能直接当作 API 的 <code>model</code> 或请求参数。</p>
    </header>
    <div v-if="example" class="examples model-examples">
      <section><h2>① 创建任务</h2><p>保存创建响应里的 <code>id</code>，用于下一步查询。</p>
        <SeedanceExamples :headings="{ request: '创建请求', response: '创建响应' }" :samples="[{ lang: 'curl', source: example.create }]" :responses="[{ code: '2XX · 已受理', description: '', examples: [{ label: '', value: { id: example.id } }] }]" />
      </section>
      <section><h2>② 查询结果</h2><p>用原密钥查询任务，成功后从 <code>{{ doc.call?.protocol === '3zapi' ? 'content.video_url' : 'result_url' }}</code> 读取视频地址。</p>
        <SeedanceExamples :headings="{ request: '查询请求', response: '查询响应' }" :samples="[{ lang: 'curl', source: example.query }]" :responses="[{ code: '200 · 成功示例', description: '', examples: [{ label: '', value: example.result }] }]" />
      </section>
    </div>
    <div class="fields prose">
      <section v-if="doc.call" class="model-parameters"><h2>创建参数</h2>
        <dl>
          <div><dt><code>model</code> 模型 ID</dt><dd class="api-model-id"><code>{{ doc.call.model }}</code><button type="button" aria-label="复制 API 模型 ID" @click="copyToClipboard(doc.call.model)">复制</button></dd></div>
          <div><dt><code>resolution</code> 分辨率</dt><dd>按报价规格填写。示例：<code>{{ doc.call.resolution }}</code>。</dd></div>
          <template v-if="doc.call.protocol === '3zapi'">
            <div><dt><code>content</code> 提示词与素材</dt><dd>必传一项非空文本。参考视频另加 <code>type: video_url</code> 项，地址填入 <code>video_url.url</code>，并设置 <code>role: reference_video</code>。只有图片不算参考视频。</dd></div>
            <div><dt><code>duration</code> 时长</dt><dd>已开通的 Seedance 2.0 线路支持 4–15 秒。默认分辨率为 <code>720p</code>；Fast、Mini 仅支持 <code>480p</code> 和 <code>720p</code>。</dd></div>
          </template>
          <template v-else>
            <div><dt><code>prompt</code> 提示词</dt><dd>描述要生成的视频内容。</dd></div>
            <div><dt><code>reference_videos</code> 参考视频</dt><dd>{{ doc.call.requiresReferenceVideo ? '当前目录仅有带参考视频的规格。将示例地址替换为可访问的视频地址。' : '传入视频地址数组；不使用参考视频时省略。' }}</dd></div>
          </template>
        </dl>
      </section>
      <section class="model-specifications"><h2>目录规格（{{ doc.rows.length }}）</h2>
        <ul><li v-for="row in doc.rows" :key="row.id">{{ displayModelLabel(row.spec || row.model || doc.label) }}</li></ul>
      </section>
      <template v-if="doc.call">
        <section class="quote-parameters"><h2>查价与查账字段</h2>
          <dl>
            <div><dt><code>provider</code> 版本标识</dt><dd><code>{{ doc.call.protocol }}</code>。用于匹配报价和填写查账路径，不传入创建请求。</dd></div>
            <div><dt><code>has_reference_video</code> 报价条件</dt><dd>使用参考视频选 <code>true</code>，否则选 <code>false</code>。仅用于匹配报价。</dd></div>
          </dl>
        </section>
        <section class="protocol-links"><h2>完整接口参数</h2>
          <RouterLink :to="`/tutorial/seedance-video/api/${doc.call.protocol === '3zapi' ? 'createDiscountVideo' : 'createV2Video'}`"><span class="method post">POST</span> 创建视频任务：请求字段与受理响应</RouterLink>
          <RouterLink :to="`/tutorial/seedance-video/api/${doc.call.protocol === '3zapi' ? 'readDiscountVideo' : 'readV2Video'}`"><span class="method get">GET</span> 查询视频任务：状态与生成结果</RouterLink>
        </section>
      </template>
    </div>
  </article>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useClipboard } from '@/composables/useClipboard'
import { displayModelLabel } from '@/utils/modelDisplay'
import SeedanceExamples from './SeedanceExamples.vue'
import { modelApiCategories, type ModelApiDoc } from '../modelApiCatalog'

const props = defineProps<{ doc: ModelApiDoc }>()
const { copyToClipboard } = useClipboard()
const category = computed(() => modelApiCategories.find(item => item.id === props.doc.category)?.label)
const example = computed(() => {
  const call = props.doc.call
  if (!call) return undefined
  const isDiscount = call.protocol === '3zapi'
  const path = isDiscount ? '/api/v3/contents/generations/tasks' : '/v2/model-center/tasks'
  const endpoint = `https://ai.3zapi.com${path}`
  const prompt = '海浪拍打沙滩'
  const body = isDiscount
    ? { model: call.model, content: [{ type: 'text', text: prompt }, ...(call.requiresReferenceVideo ? [{ type: 'video_url', video_url: { url: 'https://example.invalid/reference.mp4' }, role: 'reference_video' }] : [])], resolution: call.resolution, duration: 5 }
    : { model: call.model, prompt, resolution: call.resolution, duration: 5, ...(call.requiresReferenceVideo ? { reference_videos: ['https://example.invalid/reference.mp4'] } : {}) }
  const authorization = '-H "Authorization: Bearer $SUB2API_KEY"'
  const setup = isDiscount ? '# 创建超时不代表失败，不要直接重试\n' : '# 仅新任务生成幂等键；重试保留原值和请求体\nREQUEST_KEY="$(uuidgen)"\n'
  const create = setup + [
    `curl -sS '${endpoint}'`,
    `  ${authorization}`,
    "  -H 'Content-Type: application/json'",
    ...(!isDiscount ? ['  -H "Idempotency-Key: $REQUEST_KEY"'] : []),
    `  -d '${JSON.stringify(body)}'`
  ].join(' \\\n')
  const query = `TASK_ID='替换为创建响应中的 id'\ncurl -sS "${endpoint}/$TASK_ID" \\\n  ${authorization}`
  const id = `task_example_${call.protocol}`
  const video = 'https://example.invalid/video.mp4'
  const result = isDiscount
    ? { id, status: 'succeeded', content: { video_url: video }, usage: { completion_tokens: 100000 } }
    : { id, status: 'completed', result_url: video }
  return { path, create, query, id, result }
})
</script>

<style scoped>
.model-specifications li { padding: .45rem 0; border-bottom: 1px solid var(--public-border); }
.protocol-links a { display: block; }
.api-model-id { display: flex; align-items: baseline; flex-wrap: wrap; gap: .5rem; }
.api-model-id code { user-select: all; overflow-wrap: anywhere; }
.api-model-id button { font-size: .8rem; text-decoration: underline; }
</style>
