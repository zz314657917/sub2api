<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'

const props = defineProps<{
  headings?: { request: string; response: string }
  samples: { lang: string; source: string }[]
  responses: { code: string; description: string; examples: { label: string; value: unknown }[] }[]
}>()

const cards = ['request', 'response'] as const
type Card = typeof cards[number]
const titles = computed(() => props.headings ?? { request: '请求示例', response: '响应示例' })
const id = useId()
const selected = ref({ request: 0, response: 0 })
const labels = computed(() => ({
  request: props.samples.map(sample => sample.lang.toLowerCase() === 'curl' ? 'cURL' : sample.lang),
  response: props.responses.map(response => response.code),
}))
const response = computed(() => props.responses[selected.value.response])
const exampleIndex = ref(0)
watch(response, () => { exampleIndex.value = 0 }, { flush: 'sync' })
const example = computed(() => response.value?.examples[exampleIndex.value])
const responseBody = computed(() => {
  if (!example.value) return undefined
  const value = example.value.value
  if (typeof value === 'string') {
    try { return JSON.stringify(JSON.parse(value), null, 2) } catch { return value }
  }
  return JSON.stringify(value, null, 2)
})
const content = computed(() => ({
  request: props.samples[selected.value.request]?.source,
  response: responseBody.value ?? response.value?.description,
}))

// Keep the source intact (including SSE event boundaries); Vue escapes each text token.
function highlight(source = '') {
  const pattern = /(?<comment>^[ \t]*(?:#|\/\/)[^\n]*)|(?<key>"(?:\\.|[^"\\\n])*"(?=\s*:))|(?<string>"(?:\\.|[^"\\\n])*"|'(?![\[{])(?:\\.|[^'\\\n])*')|(?<keyword>\b(?:curl|import|from|const|await|async|for|if|return|data(?=:))\b)|(?<literal>\b(?:true|false|null|True|False|None|\d+(?:\.\d+)?)\b)/gm
  const tokens: { kind?: string; text: string }[] = []
  let pos = 0
  for (const match of source.matchAll(pattern)) {
    if (pos < match.index!) tokens.push({ text: source.slice(pos, match.index) })
    tokens.push({ kind: Object.keys(match.groups!).find(key => match.groups![key] !== undefined), text: match[0] })
    pos = match.index! + match[0].length
  }
  if (pos < source.length) tokens.push({ text: source.slice(pos) })
  return tokens
}
const highlighted = computed(() => ({ request: highlight(content.value.request), response: highlight(responseBody.value) }))

function moveTab(event: KeyboardEvent, card: Card, index: number) {
  const count = labels.value[card].length
  let next: number
  switch (event.key) {
    case 'ArrowRight': next = (index + 1) % count; break
    case 'ArrowLeft': next = (index - 1 + count) % count; break
    case 'Home': next = 0; break
    case 'End': next = count - 1; break
    default: return
  }
  event.preventDefault()
  selected.value[card] = next
  document.getElementById(`${id}-${card}-tab-${next}`)?.focus()
}

const feedback = ref({ request: '', response: '' })
const attempts = { request: 0, response: 0 }
for (const card of cards) {
  watch(() => [selected.value[card], content.value[card]], () => {
    attempts[card]++
    feedback.value[card] = ''
  }, { flush: 'sync' })
}
async function copy(card: Card) {
  const text = content.value[card]
  if (!text) return
  const attempt = ++attempts[card]
  feedback.value[card] = ''
  let message: string
  try {
    await navigator.clipboard.writeText(text)
    message = `已复制${titles.value[card]}`
  } catch {
    message = '未能复制，请选中内容后手动复制。'
  }
  if (attempt === attempts[card]) feedback.value[card] = message
}
</script>

<template>
  <div class="seedance-examples">
    <section v-for="card in cards.filter(item => labels[item].length)" :key="card" class="seedance-example-card" :aria-label="titles[card]">
      <h3 :class="headings ? 'visible-heading' : 'example-heading'">{{ titles[card] }}</h3>
      <div class="seedance-example-toolbar">
        <div v-if="labels[card].length > 1" class="seedance-example-tablist" role="tablist" :aria-label="card === 'request' ? '请求语言' : '响应状态码'">
          <button
            v-for="(label, i) in labels[card]" :id="`${id}-${card}-tab-${i}`" :key="i" class="seedance-example-tab"
            type="button" role="tab" :aria-selected="selected[card] === i" :aria-controls="`${id}-${card}-panel`"
            :tabindex="selected[card] === i ? 0 : -1" @click="selected[card] = i" @keydown="moveTab($event, card, i)"
          >{{ label }}</button>
        </div>
        <span v-else class="seedance-example-label">{{ labels[card][0] ?? titles[card] }}</span>
        <button v-if="content[card]" class="seedance-example-copy" type="button" :title="`复制${titles[card]}`" :aria-label="`复制${titles[card]}`" @click="copy(card)">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" aria-hidden="true" focusable="false">
            <rect x="8" y="8" width="12" height="13" rx="2" />
            <path d="M16 5V4a1 1 0 0 0-1-1H5a2 2 0 0 0-2 2v10a2 2 0 0 0 2 2h1" />
          </svg>
        </button>
      </div>
      <div
        :id="`${id}-${card}-panel`" class="seedance-example-panel" :role="labels[card].length > 1 ? 'tabpanel' : undefined"
        :aria-labelledby="labels[card].length > 1 ? `${id}-${card}-tab-${selected[card]}` : undefined"
        :tabindex="labels[card].length > 1 ? 0 : undefined"
      >
        <template v-if="card === 'response' && response">
          <p v-if="responseBody == null && response.description" class="description">{{ response.description }}</p>
          <label v-if="response.examples.length > 1" class="picker">
            示例名称
            <select v-model="exampleIndex">
              <option v-for="(item, i) in response.examples" :key="i" :value="i">{{ item.label }}</option>
            </select>
          </label>
          <p v-else-if="example?.label && example.label !== titles.response" class="example-name">{{ example.label }}</p>
        </template>
        <pre v-if="content[card] != null && (card === 'request' || responseBody != null)"><code><span v-for="(token, i) in highlighted[card]" :key="i" :class="token.kind && `syntax-${token.kind}`">{{ token.text }}</span></code></pre>
        <p v-else-if="!content[card]" class="description">暂无{{ titles[card] }}。</p>
      </div>
      <p class="feedback" role="status" aria-atomic="true">{{ feedback[card] }}</p>
    </section>
  </div>
</template>

<style scoped>
.seedance-examples { display: grid; grid-template-columns: minmax(0, 1fr); gap: 1rem; min-width: 0; color-scheme: light; }
.seedance-example-card {
  min-width: 0; border: 1px solid var(--public-border); border-radius: .65rem;
  background: var(--public-bg); color: var(--public-text); overflow-wrap: anywhere;
}
.visible-heading { margin: 0; padding: .65rem .85rem; font-size: 1rem; font-weight: 650; }
.example-heading { position:absolute; width:1px; height:1px; overflow:hidden; clip-path:inset(50%); white-space:nowrap; }
.seedance-example-toolbar {
  display: flex; align-items: center; gap: .5rem; padding-inline: .8rem;
  background: var(--public-bg-soft); border-radius: .65rem .65rem 0 0; border-bottom: 1px solid var(--public-border);
}
.seedance-example-tablist { display: flex; flex-wrap: wrap; gap: 0 .65rem; min-width: 0; }
.seedance-example-tab, .seedance-example-label {
  max-width: 100%; min-width: 0; padding: .65rem .15rem; border: 0; border-bottom: 2px solid transparent;
  border-radius: 0; background: transparent; color: var(--public-body); font-size: .84rem; font-weight: 550;
}
.seedance-example-tab[aria-selected='true'], .seedance-example-label { color: #2459bd; border-bottom-color: currentColor; }
.seedance-example-tab:hover, .seedance-example-copy:hover { color: var(--public-accent-strong); }
.seedance-example-copy {
  display: grid; place-items: center; flex: none; width: 2rem; height: 2rem; margin-inline-start: auto;
  border: 0; background: transparent; color: var(--public-body);
}
:focus-visible { outline: 2px solid var(--public-accent-strong); outline-offset: -2px; }
.seedance-example-panel { display: grid; grid-template-columns: minmax(0, 1fr); gap: .65rem; min-width: 0; padding: clamp(.8rem, 2vw, 1.1rem); }
.description, .picker, .example-name, .feedback { margin: 0; color: var(--public-body); font-size: .86rem; }
.picker { display: flex; flex-wrap: wrap; align-items: center; gap: .5rem; }
.picker select { min-width: 0; max-width: 100%; padding: .25rem .5rem; color: inherit; background: var(--public-input-surface); border: 1px solid var(--public-border); border-radius: .3rem; }
.description { white-space: pre-wrap; }
.seedance-example-panel pre, .seedance-example-panel code { margin: 0; padding: 0; border: 0; background: transparent; color: inherit; }
.seedance-example-panel pre {
  min-width: 0; max-width: 100%; max-height: 30rem; overflow: auto; overscroll-behavior: contain;
  white-space: pre; overflow-wrap: normal; font: .82rem/1.65 var(--public-font-mono); tab-size: 2;
  scrollbar-width: thin;
}
.seedance-example-panel code { font: inherit; white-space: inherit; }
.syntax-key { color:#236340; }
.syntax-string, .syntax-literal { color:#234f96; }
.syntax-keyword { color:#7740a3; }
.syntax-comment { color:#646b73; }
.feedback:not(:empty) { padding: 0 .85rem .8rem; }
</style>
