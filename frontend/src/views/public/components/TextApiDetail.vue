<script setup lang="ts">
import type { TextApiProtocol } from '../textApiProtocols'
import SeedanceExamples from './SeedanceExamples.vue'
import SeedanceSchemaFields from './SeedanceSchemaFields.vue'

defineProps<{ protocol: TextApiProtocol }>()
</script>

<template>
  <article class="detail">
    <header class="intro">
      <p class="crumb"><RouterLink to="/tutorial/seedance-video/api">API 文档</RouterLink> / 文本推理 / {{ protocol.label }}</p>
      <h1>{{ protocol.label }}</h1>
      <div class="prose">
        <p>{{ protocol.content.intro }}</p>
        <p>运行示例前，请设置环境变量：<code>SUB2API_KEY</code> 为本站 API 密钥，<code>MODEL</code> 为该密钥有权通过本协议调用的模型 ID。不要直接使用目录展示名。</p>
        <p>示例默认请求 <code>https://ai.3zapi.com</code>。其他部署请设置 <code>SITE_URL</code> 为站点地址，不含接口路径或末尾斜杠。</p>
      </div>
      <div class="endpoint"><span class="method post">POST</span><code>{{ protocol.path }}</code></div>
    </header>
    <section class="examples" aria-label="调用示例">
      <SeedanceExamples :headings="{ request: '请求示例', response: '响应示例' }" :samples="protocol.content.samples" :responses="[{ code: '200', description: '', examples: [{ label: '响应片段（格式示例）', value: protocol.content.example }] }]" />
    </section>
    <div class="fields prose">
      <section v-for="[title, fields] in [['请求参数', protocol.content.request], ['响应参数', protocol.content.response]] as const" :key="title">
        <h2>{{ title }}</h2>
        <SeedanceSchemaFields v-for="[name, description] in fields" :key="name" named-field :root-label="name" :schema="{ description }" :schemas="{}" />
      </section>
    </div>
  </article>
</template>
