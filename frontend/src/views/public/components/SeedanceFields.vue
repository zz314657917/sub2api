<template>
  <section class="seedance-fields">
    <h2>请求参数</h2>
    <section v-for="group in groups" :key="group.location">
      <h3>{{ group.label }}</h3>
      <SeedanceSchemaFields v-for="param in group.params" :key="param.name" named-field
        :root-label="param.name" :required="param.required" :schemas="components.schemas"
        :schema="param.description ? { ...param.schema, description: param.description } : param.schema" />
    </section>
    <section v-for="(media, name) in operation.requestBody?.content" :key="name">
      <h3>请求体 <code>{{ name }}</code> <span v-if="operation.requestBody?.required" class="required">必填</span></h3>
      <SeedanceSchemaFields :schema="media.schema" :schemas="components.schemas" root-label="请求体" />
    </section>
    <p v-if="!operation.requestBody" class="prose">此接口不需要请求体。</p>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import SeedanceSchemaFields from './SeedanceSchemaFields.vue'
import { componentName, type ParameterSpec, type RequestSpec, type SpecComponents } from './seedanceResponseTypes'

const props = defineProps<{ operation: RequestSpec; components: SpecComponents }>()
const locations = { header: '请求头', path: '路径参数', query: '查询参数', cookie: 'Cookie 参数' } as const
const groups = computed(() => {
  // All six operations inherit the tutorial's SiteApiKey bearer requirement.
  const params: ParameterSpec[] = [{
    name: 'Authorization', in: 'header', required: true, schema: { type: 'string' },
    description: `格式为 \`Bearer $SUB2API_KEY\`。${props.components.securitySchemes.SiteApiKey.description}`
  }]
  for (const raw of props.operation.parameters ?? []) {
    const param = '$ref' in raw ? props.components.parameters[componentName(raw.$ref, 'parameters') ?? ''] : raw
    if (param) params.push(param)
  }
  return Object.entries(locations).map(([location, label]) => ({
    location, label, params: params.filter(param => param.in === location)
  })).filter(group => group.params.length)
})
</script>

<style scoped>
.seedance-fields h3 { margin-top: .85rem; color: var(--public-body); font-size: .9rem; font-weight: 650; }
.seedance-fields h3 code { color: var(--public-muted); font-size: .78rem; }
</style>
