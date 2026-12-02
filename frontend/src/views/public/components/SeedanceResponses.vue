<template>
  <section class="responses">
    <h2>响应参数</h2>
    <section v-for="response in sections" :key="response.code" class="response-status">
      <h3><code>{{ response.code }}</code></h3>
      <div v-if="response.description" class="description" v-html="markdown(response.description)" />
      <div v-for="(media, name) in response.content" :key="name" class="media">
        <template v-if="media.schema">
          <p class="media-name">{{ name }}</p>
          <SeedanceSchemaFields :schema="media.schema" :schemas="components.schemas" root-label="响应体" />
        </template>
      </div>
    </section>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { renderTutorialMarkdown } from '@/utils/tutorialMarkdown'
import SeedanceSchemaFields from './SeedanceSchemaFields.vue'
import { componentName, type ResponseSpec, type SpecComponents } from './seedanceResponseTypes'

const props = defineProps<{
  responses: Record<string, ResponseSpec>
  components: Pick<SpecComponents, 'responses' | 'schemas'>
}>()
const markdown = (text: string) => renderTutorialMarkdown(text).html
const sections = computed(() => Object.entries(props.responses).map(([code, raw]) => {
  const name = componentName(raw.$ref, 'responses')
  const response = name ? props.components.responses[name] ?? raw : raw
  return { code, description: response.description, content: response.content }
}))
</script>

<style scoped>
.responses { margin-top: 1.5rem; min-width: 0; }
.response-status { padding: .9rem 0; border-bottom: 1px solid var(--public-border); }
.response-status h3 { font-size: .9rem; font-weight: 700; color: var(--public-accent-strong); }
.description { margin-top: .35rem; color: var(--public-body); font-size: .88rem; line-height: 1.65; overflow-wrap: anywhere; }
.description :deep(code) { padding: .08rem .25rem; border-radius: 4px; background: var(--public-bg-soft); font-size: .82em; }
.description :deep(p + p) { margin-top: .5rem; }
.media-name { margin-top: .8rem; color: var(--public-muted); font-size: .75rem; }
</style>
