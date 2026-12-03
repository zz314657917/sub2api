<script setup lang="ts">
import { useClipboard } from '@/composables/useClipboard'
import type { MediaApiGuide } from '../mediaApiGuideTypes'
import SeedanceExamples from './SeedanceExamples.vue'

defineProps<{ guide: MediaApiGuide }>()
const { copyToClipboard } = useClipboard()
</script>

<template>
  <article class="detail">
    <header class="intro">
      <p class="crumb"><RouterLink to="/tutorial/seedance-video/api">API 文档</RouterLink> / {{ guide.category === 'video' ? '视频' : '图像' }} / {{ guide.family }}</p>
      <h1>{{ guide.label }}</h1>
      <div class="prose">
        <p>运行示例前，请将 API 密钥设为本地环境变量 <code>SUB2API_KEY</code>。本页说明调用协议；是否可用取决于密钥所属分组、账号权限和站点配置。</p>
        <p v-if="guide.tutorial"><RouterLink :to="`/tutorial/${guide.tutorial}`">查看{{ guide.label }}原教程</RouterLink></p>
      </div>
      <div v-for="endpoint in guide.endpoints" :key="`${endpoint.method}:${endpoint.path}`" class="endpoint">
        <span class="method" :class="endpoint.method.toLowerCase()">{{ endpoint.method }}</span>
        <code>{{ endpoint.path }}</code><span>{{ endpoint.label }}</span>
      </div>
    </header>
    <section class="examples" aria-label="调用示例">
      <SeedanceExamples :headings="{ request: '调用示例', response: '响应示例' }" :samples="guide.samples" :responses="guide.responses ?? []" />
    </section>
    <div class="fields prose">
      <section v-if="guide.result"><h2>获取结果</h2><p>{{ guide.result }}</p></section>
      <section><h2>请求参数</h2>
        <dl>
          <div><dt><code>model</code> 模型 ID</dt>
            <dd class="api-model-id"><code>{{ guide.model }}</code><button type="button" aria-label="复制 API 模型 ID" @click="copyToClipboard(guide.model)">复制</button></dd></div>
          <div v-if="guide.aliases?.length"><dt>兼容短名称</dt><dd>{{ guide.aliases.join('、') }}</dd></div>
          <div v-for="[name, description] in guide.fields" :key="name"><dt><code>{{ name }}</code></dt><dd>{{ description }}</dd></div>
        </dl>
      </section>
    </div>
  </article>
</template>

<style scoped>
.api-model-id { display: flex; flex-wrap: wrap; align-items: baseline; gap: .5rem; }
.api-model-id code { user-select: all; overflow-wrap: anywhere; }
.api-model-id button { font-size: .8rem; text-decoration: underline; }
</style>
