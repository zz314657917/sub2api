<template>
  <div v-for="field in fields" :key="field.path" class="field" :style="{ '--depth': field.depth }">
    <div class="field-heading">
      <code class="field-name">{{ field.name }}</code>
      <span v-if="field.type" class="field-type">{{ field.type }}</span>
      <span v-if="field.required" class="required">必填</span>
      <span v-if="field.nullable" class="field-type">可为 null</span>
    </div>
    <div v-if="field.description" class="description" v-html="markdown(field.description)" />
    <p v-if="field.values" class="values">可选值 <code v-for="(value, index) in field.values" :key="index">{{ JSON.stringify(value) }}</code></p>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { renderTutorialMarkdown } from '@/utils/tutorialMarkdown'
import { componentName, type SchemaSpec } from './seedanceResponseTypes'

const props = defineProps<{
  schema: SchemaSpec
  schemas: Record<string, SchemaSpec>
  rootLabel: string
  namedField?: boolean
  required?: boolean
}>()
const markdown = (text: string) => renderTutorialMarkdown(text).html
type Field = { name: string; path: string; depth: number; type?: string; required: boolean; nullable?: boolean; description?: string; values?: unknown[] }

function resolveSchema(schema: SchemaSpec, seen: Set<string>): { schema: SchemaSpec; seen: Set<string> } {
  const name = componentName(schema.$ref, 'schemas')
  if (!name || seen.has(name) || !props.schemas[name]) return { schema, seen }
  const resolved = resolveSchema(props.schemas[name], new Set(seen).add(name))
  return { schema: { ...resolved.schema, ...schema, $ref: undefined }, seen: resolved.seen }
}

const fields = computed(() => {
  const rows: Field[] = []
  function visit(raw: SchemaSpec, name: string, path: string, depth: number, required: boolean, seen: Set<string>) {
    const resolved = resolveSchema(raw, seen)
    const current = resolved.schema
    const item = current.type === 'array' && current.items ? resolveSchema(current.items, resolved.seen) : undefined
    const type = item?.schema.type ? `array<${item.schema.type}>` : current.type
    rows.push({ name, path, depth, type: current.format ? `${type ?? ''} (${current.format})`.trim() : type, required, nullable: current.nullable, description: current.description, values: current.enum })
    const children = item ?? resolved
    for (const [key, child] of Object.entries(children.schema.properties ?? {})) {
      visit(child, key, `${path}.${key}`, depth + 1, children.schema.required?.includes(key) ?? false, children.seen)
    }
  }
  const root = resolveSchema(props.schema, new Set())
  if (!props.namedField && root.schema.properties) {
    for (const [name, child] of Object.entries(root.schema.properties)) {
      visit(child, name, name, 0, root.schema.required?.includes(name) ?? false, root.seen)
    }
  } else {
    visit(props.schema, props.rootLabel, '$', 0, props.required, new Set())
  }
  return rows
})
</script>

<style scoped>
.description { margin-top: .35rem; color: var(--public-body); font-size: .88rem; line-height: 1.65; overflow-wrap: anywhere; }
.description :deep(code), .values code { padding: .08rem .25rem; border-radius: 4px; background: var(--public-bg-soft); font-size: .82em; }
.description :deep(p + p) { margin-top: .5rem; }
.field { margin-left: calc(min(var(--depth), 3) * .8rem); padding: .75rem 0; border-bottom: 1px solid var(--public-border); overflow-wrap: anywhere; }
.field:last-child { border-bottom: 0; }
.field-heading { display: flex; flex-wrap: wrap; align-items: baseline; gap: .45rem; }
.field-name { color: var(--public-text); font-size: .88rem; font-weight: 650; }
.field-type { color: var(--public-muted); font-size: .78rem; }
.required { color: var(--public-accent-strong); font-size: .75rem; font-weight: 650; }
.values { margin-top: .35rem; color: var(--public-muted); font-size: .8rem; }
.values code { display: inline-block; margin-left: .35rem; color: var(--public-body); }
</style>
