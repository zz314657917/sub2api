<template>
  <main class="public-page-shell reference" lang="zh-CN">
    <PublicTopNav />
    <div v-if="!spec" class="layout status">
      <p v-if="!failed" role="status">正在加载 API 文档…</p>
      <div v-else role="alert">无法加载 API 文档。<button @click="load">重新加载</button></div>
    </div>
    <div v-else class="layout">
      <aside class="reference-sidebar">
        <button type="button" class="mobile-menu" :aria-expanded="menuOpen" aria-controls="reference-directory" @click="menuOpen = !menuOpen">接口目录 {{ menuOpen ? '收起' : '展开' }}</button>
        <nav id="reference-directory" aria-label="接口目录" :class="{ opened: menuOpen }">
          <input v-model="query" type="search" :aria-label="searchLabel" :placeholder="searchLabel" />
          <RouterLink :to="base" class="overview-link">接入概览</RouterLink>
          <section v-for="group in groups" :key="group.name">
            <h2>{{ group.name }}</h2>
            <details v-for="tag in group.tags" :key="tag.name" open>
              <summary><Icon :name="groupIcon(group.name)" size="xs" aria-hidden="true" /><span>{{ tag.label }}</span><Icon class="disclosure" name="chevronRight" size="xs" aria-hidden="true" /></summary>
              <RouterLink v-for="op in tag.items" :key="op.operationId" class="entry" :to="link(op)">
                <span class="method" :class="op.method">{{ op.method }}</span>{{ op.summary }}
              </RouterLink>
            </details>
          </section>
          <section v-if="modelSections.length">
            <h2>模型调用</h2>
            <details v-for="section in modelSections" :key="section.id" open>
              <summary><Icon :name="modelIcons[section.id]" size="xs" aria-hidden="true" /><span>{{ section.label }}</span><Icon class="disclosure" name="chevronRight" size="xs" aria-hidden="true" /></summary>
              <RouterLink v-for="protocol in section.protocols" :key="protocol.key" class="entry" :to="modelDocRoute(protocol.key)"><span class="method post">POST</span>{{ protocol.label }}</RouterLink>
              <details v-for="[family, models] in section.families" :key="family" class="family-group" open>
                <summary>{{ family }}<Icon class="disclosure" name="chevronRight" size="xs" aria-hidden="true" /></summary>
                <RouterLink v-for="doc in models" :key="doc.key" class="entry model-entry" :to="modelDocRoute(doc.key)" :title="doc.label"><span v-if="doc.badge" class="method" :class="doc.badge === 'POST' ? 'post' : 'pending'">{{ doc.badge }}</span>{{ doc.navLabel }}</RouterLink>
              </details>
            </details>
          </section>
          <p v-if="!groups.length && !modelSections.length" role="status">未找到匹配的条目。</p>
        </nav>
      </aside>
      <template v-if="isModelRoute">
        <p v-if="modelLoading" role="status">正在加载模型目录…</p>
        <article v-else-if="!canReadModels || modelFailed" role="alert">
          <h1>无法加载模型目录</h1><p>请确认当前账号具有目录访问权限，或稍后重试。</p>
          <button v-if="canReadModels" type="button" @click="loadModels()">重新加载</button>
        </article>
        <article v-else-if="!docKey" class="overview">
          <p class="crumb">API 文档 / 模型调用</p><h1>模型调用目录</h1>
          <p v-if="!docs.length">当前没有可查看的模型。</p>
          <div class="cards"><section v-for="section in modelSections" :key="section.id" class="reference-card">
            <h3>{{ section.label }}</h3>
            <RouterLink v-for="protocol in section.protocols" :key="protocol.key" :to="modelDocRoute(protocol.key)"><span class="method post">POST</span>{{ protocol.label }}</RouterLink>
            <details v-for="[family, models] in section.families" :key="family" open><summary>{{ family }}</summary>
              <RouterLink v-for="doc in models" :key="doc.key" :to="modelDocRoute(doc.key)" :title="doc.label"><span v-if="doc.badge" class="method" :class="doc.badge === 'POST' ? 'post' : 'pending'">{{ doc.badge }}</span>{{ doc.navLabel }}</RouterLink>
            </details>
          </section></div>
        </article>
        <MediaApiGuideDetail v-else-if="activeMediaGuide" :key="activeMediaGuide.key" :guide="activeMediaGuide" />
        <TextApiDetail v-else-if="activeProtocol" :key="activeProtocol.key" :protocol="activeProtocol" />
        <article v-else-if="modelDoc?.category === 'chat'" class="overview">
          <p class="crumb">API 文档 / 推理 / {{ modelDoc.family }}</p><h1>{{ modelDoc.label }}</h1>
          <p class="prose">推理模型共用以下接口说明，请按密钥和模型实际支持的协议选择。</p>
          <RouterLink v-for="protocol in textApiProtocols" :key="protocol.key" class="entry" :to="modelDocRoute(protocol.key)"><span class="method post">POST</span>{{ protocol.label }}</RouterLink>
        </article>
        <Seedance25Detail v-else-if="modelDoc?.key === 'seedance-2-5' && modelDoc.call" :doc="modelDoc" :call="modelDoc.call" />
        <ModelCallDetail v-else-if="modelDoc" :key="modelDoc.key" :doc="modelDoc" />
        <article v-else><h1>此模型不在当前目录中</h1><RouterLink :to="modelDocRoute()">返回模型调用目录</RouterLink></article>
      </template>
      <article v-else-if="!id" class="overview">
        <p class="crumb">API 文档 / 接入概览</p><h1>{{ spec.info.title }}</h1>
        <div class="prose" @click="copyMarkdown" v-html="markdown(spec.info.description)" />
        <h2>接口目录</h2>
        <div class="cards"><div v-for="tag in catalog" :key="tag.name" class="reference-card"><h3>{{ tag.label }}</h3><RouterLink v-for="op in tag.items" :key="op.operationId" :to="link(op)"><span class="method" :class="op.method">{{ op.method }}</span>{{ op.summary }}</RouterLink></div></div>
      </article>
      <article v-else-if="active" class="detail">
        <header class="intro"><p class="crumb"><RouterLink :to="base">API 文档</RouterLink> / {{ category }} / {{ active.summary }}</p>
          <h1>{{ active.summary }}</h1><div class="prose" v-html="markdown(lead)" />
          <div class="endpoint"><span class="method" :class="active.method">{{ active.method }}</span><code>{{ active.path }}</code><button @click="copyToClipboard(active.path, '接口路径已复制')" aria-label="复制接口路径">复制</button></div>
        </header>
        <div class="fields">
          <SeedanceFields :operation="active" :components="spec.components" />
          <SeedanceResponses :responses="active.responses" :components="spec.components" />
          <section v-if="body"><h2>{{ statusTitle }}</h2><div class="prose" v-html="markdown(body)" /></section>
        </div>
        <aside class="examples"><SeedanceExamples :key="id" :samples="active['x-codeSamples']" :responses="responses" /></aside>
      </article>
      <article v-else><h1>接口不存在</h1><RouterLink :to="base">返回接入概览</RouterLink></article>
    </div>
  </main>
</template>

<script setup lang="ts">
import { computed, onMounted, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { renderTutorialMarkdown } from '@/utils/tutorialMarkdown'
import { useClipboard } from '@/composables/useClipboard'
import Icon from '@/components/icons/Icon.vue'
import PublicTopNav from './components/PublicTopNav.vue'
import SeedanceExamples from './components/SeedanceExamples.vue'
import SeedanceFields from './components/SeedanceFields.vue'
import SeedanceResponses from './components/SeedanceResponses.vue'
import type { RequestSpec, ResponseSpec, SpecComponents } from './components/seedanceResponseTypes'
import ModelCallDetail from './components/ModelCallDetail.vue'
import Seedance25Detail from './components/Seedance25Detail.vue'
import MediaApiGuideDetail from './components/MediaApiGuideDetail.vue'
import { museApiGuide } from './museApiGuide'
import { imageApiGuides } from './imageApiGuides'
import TextApiDetail from './components/TextApiDetail.vue'
import { textApiProtocols } from './textApiProtocols'
import { buildApiUrl } from '@/api/url'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { buildModelApiDocs, modelApiCategories, modelDocRoute, normalizeModelApiCatalog, type ModelApiDoc } from './modelApiCatalog'

const groupIcon = (name: string) => name === '视频生成' ? 'play' : name === '模型价格' ? 'chart' : 'book'

type Operation = RequestSpec & { operationId: string; tags: string[]; summary: string; description: string; responses: Record<string, ResponseSpec>; 'x-codeSamples': {lang: string; source: string}[] }
type Entry = Operation & { path: string; method: string }
type Spec = { info: { title: string; version: string; description: string }; tags: { name: string; 'x-displayName'?: string }[]; 'x-tagGroups': {name: string; tags: string[]}[]; paths: Record<string, Record<string, Operation>>; components: SpecComponents }
const base = '/tutorial/seedance-video/api'
const route = useRoute(), router = useRouter(), { copyToClipboard } = useClipboard()
const spec = shallowRef<Spec>(), failed = ref(false), menuOpen = ref(false), query = ref('')
const request = new AbortController()
const id = computed(() => String(route.params.operationId ?? ''))
const app = useAppStore(), auth = useAuthStore()
const isModelRoute = computed(() => route.name === 'ModelApiReference')
const docKey = computed(() => String(route.params.docKey ?? ''))
const canReadModels = computed(() => app.publicSettingsLoaded && app.cachedPublicSettings?.model_plaza_enabled === true
  && (!app.cachedPublicSettings.model_plaza_require_auth || auth.isAuthenticated)
  && (!app.backendModeEnabled || (auth.isAuthenticated && auth.isAdmin)))
const docs = shallowRef<ModelApiDoc[]>([]), modelLoading = ref(false), modelFailed = ref(false)
const modelDoc = computed(() => docs.value.find(doc => doc.key === docKey.value))
// Image tutorials describe public protocols, not offers for a particular key.
const mediaGuides = computed(() => [
  ...(docs.value.some(doc => doc.key === museApiGuide.key) ? [museApiGuide] : []),
  ...(docs.value.some(doc => doc.category === 'image') ? imageApiGuides : [])
])
const activeMediaGuide = computed(() => mediaGuides.value.find(guide => guide.key === docKey.value))
const activeProtocol = computed(() => docs.value.some(doc => doc.category === 'chat')
  ? textApiProtocols.find(protocol => protocol.key === docKey.value) : undefined)
const modelIcons = { chat: 'cube', image: 'image', video: 'play' } as const
const searchLabel = computed(() => docs.value.length ? '搜索接口、模型或规格' : '搜索接口')
const seedanceOrder = [
  'seedance-2-5', 'seedance-2-5-flash-special', 'seedance-2-5-v1-special', 'seedance-2-5-relay-special',
  'seedance-2-0', 'seedance-2-0-fast', 'seedance-2-0-mini', 'seedance-2-0-special', 'seedance-2-0-fast-special', 'seedance-2-0-mini-special'
]
const seedanceRank = new Map(seedanceOrder.map((key, index) => [key, index]))
const listedImageFamilies = new Set(['GPT Image', 'Nano Banana', 'Midjourney', 'Grok Imagine', 'Seedream'])
const modelSections = computed(() => {
  const term = query.value.trim().toLowerCase()
  return modelApiCategories.map(category => {
    const entries = docs.value.filter(doc => doc.category === category.id && (category.id !== 'image' || doc.call))
    type DirectoryItem = { key: string; label: string; navLabel: string; badge?: 'POST' | '待验证' }
    const families = new Map<string, DirectoryItem[]>()
    for (const guide of mediaGuides.value.filter(guide => guide.category === category.id)) {
      if (guide.category === 'image' && !listedImageFamilies.has(guide.family)) continue
      const methods = [...new Set(guide.endpoints.map(endpoint => endpoint.method))]
      const badge = methods.includes('POST') ? 'POST' : undefined
      const modelNames = guide.fields.find(([name]) => name === 'model')?.[1] ?? ''
      if (![category.label, guide.family, guide.label, guide.model, modelNames, ...(guide.aliases ?? []), ...methods].some(value => value.toLowerCase().includes(term))) continue
      if (!families.has(guide.family)) families.set(guide.family, [])
      families.get(guide.family)!.push({ key: guide.key, label: guide.label, navLabel: guide.label, badge })
    }
    for (const doc of category.id === 'chat' ? [] : entries) {
      if (![category.label, doc.family, doc.label, doc.call?.model, ...doc.rows.flatMap(row => [row.spec, row.model])]
        .some(value => value?.toLowerCase().includes(term))) continue
      if (!families.has(doc.family)) families.set(doc.family, [])
      if (doc.key !== museApiGuide.key) families.get(doc.family)!.push({ ...doc, badge: doc.call ? 'POST' : undefined })
    }
    families.get('Seedance')?.sort((a, b) => (seedanceRank.get(a.key) ?? seedanceOrder.length) - (seedanceRank.get(b.key) ?? seedanceOrder.length))
    const protocols = category.id === 'chat' && entries.length ? textApiProtocols.filter(p =>
      `${category.label} POST ${p.label} ${p.path}`.toLowerCase().includes(term)) : []
    const videoPriority = (family: string) => family === 'Seedance' ? 0 : family === 'Muse' ? 1 : 2
    const orderedFamilies = category.id === 'video'
      ? new Map([...families].sort(([a], [b]) => videoPriority(a) - videoPriority(b))) : families
    return { ...category, families: orderedFamilies, protocols }
  }).filter(section => section.families.size || section.protocols.length)
})
let catalogRequest: AbortController | undefined
async function loadModels(keepDirectory = false) {
  catalogRequest?.abort()
  if (!keepDirectory || !canReadModels.value) docs.value = []
  modelFailed.value = false
  modelLoading.value = canReadModels.value
  if (!canReadModels.value) return
  const controller = new AbortController()
  catalogRequest = controller
  try {
    // This optional directory must not trigger the global API client's login redirect on 401.
    const response = await fetch(buildApiUrl('/model-market/catalog'), {
      signal: controller.signal, credentials: 'include', cache: 'no-store',
      headers: auth.isAuthenticated && auth.token ? { Authorization: `Bearer ${auth.token}` } : {}
    })
    if (!response.ok) throw new Error(String(response.status))
    const payload = await response.json()
    if (payload.code !== 0) throw new Error('Invalid catalog response')
    if (!controller.signal.aborted) docs.value = buildModelApiDocs(normalizeModelApiCatalog(payload.data))
  } catch {
    if (!controller.signal.aborted) {
      docs.value = []
      modelFailed.value = true
    }
  } finally {
    if (!controller.signal.aborted) modelLoading.value = false
  }
}
watch([canReadModels, () => auth.user?.id, () => auth.token], () => loadModels(), { immediate: true, flush: 'sync' })
// Keep the scrollable directory mounted while revalidating a document navigation.
watch([isModelRoute, docKey], () => loadModels(true))
const entries = computed<Entry[]>(() => Object.entries(spec.value?.paths ?? {}).flatMap(([path, methods]) => Object.entries(methods).map(([method, op]) => ({...op, path, method}))))
const active = computed(() => entries.value.find(op => op.operationId === id.value))
const catalog = computed(() => (spec.value?.tags ?? []).map(t => ({name:t.name, label:t['x-displayName'] ?? t.name, items:entries.value.filter(op => op.tags.includes(t.name))})))
const category = computed(() => catalog.value.find(t => active.value?.tags.includes(t.name))?.label)
const groups = computed(() => (spec.value?.['x-tagGroups'] ?? []).map(g => ({name:g.name, tags:catalog.value.filter(t => g.tags.includes(t.name)).map(t => ({...t, items:t.items.filter(op => `${g.name} ${t.label} ${op.summary} ${op.method} ${op.path} ${op.operationId}`.toLowerCase().includes(query.value.trim().toLowerCase()))})).filter(t => t.items.length)})).filter(g => g.tags.length))
const link = (op: Entry) => `${base}/${encodeURIComponent(op.operationId)}`
const markdown = (s: string) => renderTutorialMarkdown(s).html
const paragraphs = computed(() => active.value?.description.split('\n\n') ?? [])
const lead = computed(() => paragraphs.value[0] ?? '')
const body = computed(() => paragraphs.value.slice(1).join('\n\n'))
const statusTitle = computed(() => id.value === 'getVideoPrices' ? '报价状态' : id.value === 'getVideoTaskReceipt' ? '结算状态' : '素材与任务状态')
const responses = computed(() => Object.entries(active.value?.responses ?? {}).map(([code, raw]) => {
  const response = raw.$ref ? spec.value?.components.responses[raw.$ref.split('/').pop()!] : raw
  const media = response?.content?.['application/json']
  return {code, description: response?.description ?? '', examples: media?.examples ? Object.entries(media.examples).map(([key, ex]) => ({label: ex.summary ?? key, value: ex.value})) : media?.example !== undefined ? [{label: '响应示例', value: media.example}] : []}
}))
async function load() {
  failed.value = false
  try {
    const r = await fetch(`${import.meta.env.BASE_URL}tutorial/seedance-api/openapi.json`, {signal:request.signal})
    if (!r.ok) throw new Error(String(r.status))
    spec.value = await r.json()
  } catch { if (!request.signal.aborted) failed.value = true }
}
function copyMarkdown(event: MouseEvent) {
  const code = (event.target as HTMLElement).closest<HTMLElement>('[data-copy-code]')?.dataset.copyCode
  if (code) void copyToClipboard(decodeURIComponent(code))
}
watch([spec, () => route.hash, id], () => {
  if (isModelRoute.value || !spec.value || id.value || !route.hash) return
  let hash: string
  try { hash = decodeURIComponent(route.hash.slice(1)) } catch { return }
  const op = entries.value.find(e => hash === `operation/${e.operationId}` || hash.endsWith(`/operation/${e.operationId}`)) ?? catalog.value.find(t => hash === `tag/${t.name}` || hash === `tag/${t.label}`)?.items[0]
  if (op) void router.replace({path: link(op), query: route.query})
})
watch(() => route.path, () => { menuOpen.value = false })
onMounted(() => {
  void load()
  if (!app.publicSettingsLoaded) void app.fetchPublicSettings().catch(() => { /* Keep the public reference available. */ })
})
onBeforeUnmount(() => { request.abort(); catalogRequest?.abort() })
</script>

<style scoped>
@import './public-page.css';
.reference { min-height:100vh; overflow:visible; padding-top:var(--public-nav-height); color-scheme:light; }
.layout { max-width:94rem; margin:auto; padding:2rem clamp(1rem,3vw,3rem); display:grid; grid-template-columns:clamp(16rem,21vw,19rem) minmax(0,1fr); gap:clamp(1.5rem,3vw,3rem); align-items:start; }
.reference-sidebar { position:sticky; top:calc(var(--public-nav-height) + 1rem); max-height:calc(100dvh - var(--public-nav-height) - 2rem); overflow:auto; }
.reference-sidebar nav { padding:.25rem .35rem; } .reference-sidebar input,.endpoint,.reference-card{ border:1px solid var(--public-border); border-radius:9px; }
.reference-sidebar input { width:100%; margin-bottom:.8rem; padding:.55rem .8rem; background:var(--public-bg); }
.overview-link,.entry,.reference-card a { display:flex; align-items:center; gap:.55rem; padding:.48rem .6rem; border-radius:6px; font-size:.84rem; }
.reference-sidebar section { margin:1rem 0; } .layout :deep(.crumb) { color:var(--public-muted); font-size:.78rem; font-weight:600; }
.reference-sidebar h2, .reference-sidebar summary { display:flex; align-items:center; gap:.45rem; }
.reference-sidebar h2 { margin:0 .55rem .3rem; color:var(--public-body); font-size:.95rem; font-weight:700; }
.reference-sidebar summary { list-style:none; cursor:pointer; padding:.45rem .55rem; font-size:.84rem; }
.family-group { margin-left:.85rem; }
.reference-sidebar .family-group > summary { color:var(--public-body); font-weight:600; }
.reference-sidebar summary::-webkit-details-marker { display:none; }
.reference-sidebar summary svg { color:var(--public-muted); }
.reference-sidebar summary .disclosure { width:.65rem; height:.65rem; }
.reference-sidebar details[open] > summary .disclosure { transform:rotate(90deg); }
.entry { margin-left:1.1rem; }
.detail :deep(.fields h2) { margin:1.5rem 0 .75rem; font-size:1.25rem; font-weight:700; }
.detail :deep(.fields .field-name), .detail :deep(.fields dt > code) {
  color:#2459bd; background:transparent; padding:0; font:600 .87rem/1.5 var(--public-font-mono); overflow-wrap:anywhere;
}
.detail :deep(.fields .field-type), .detail :deep(.fields .param-type) {
  color:var(--public-body); background:var(--public-bg-muted); border-radius:4px; padding:.1rem .4rem; font:.76rem/1.45 var(--public-font-mono);
}
.detail :deep(.fields .required) {
  display:inline-block; color:#a32d28; background:#fbecea; border-radius:4px; padding:.1rem .4rem; font:.76rem/1.45 var(--public-font-sans);
}
.detail :deep(.fields dt) { display:flex; flex-wrap:wrap; align-items:baseline; gap:.4rem; }
.detail :deep(.fields dl > div) { padding:.85rem 0; }
.detail :deep(.fields dd) { margin-top:.35rem; }
.entry:hover,.reference-card a:hover,.overview-link:hover { background:var(--public-bg-soft); } .reference-sidebar .router-link-exact-active { color:var(--public-accent-strong); background:var(--public-accent-soft); }
.reference :deep(.method) { font:650 .65rem/1.4 var(--public-font-mono); text-transform:uppercase; border-radius:4px; padding:.12rem .3rem; flex:none; }
.reference :deep(.method.get) { color:#23674d;background:#e3efe6; } .reference :deep(.method.post) { color:#375e82;background:#e4edf5; }
.reference :deep(.method.pending) { color:var(--public-body); background:var(--public-bg-muted); }
.mobile-menu {display:none} .layout :deep(h1) { font-size:clamp(1.8rem,3vw,2.5rem); font-weight:650; line-height:1.25; margin:.65rem 0 1rem; }
.overview { max-width:52rem; } .overview h2,.prose :deep(h3) { font-size:1.2rem; font-weight:650; margin:1.4rem 0 .6rem; }
.cards {display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:.75rem} .reference-card { padding:.8rem; background:var(--public-bg); color:var(--public-body); } .reference-card h3 { font-weight:600; margin:0 .5rem .3rem; }
.detail { display:grid; grid-template-columns:minmax(0,1fr); grid-template-areas:'intro' 'samples' 'fields'; gap:1.2rem; align-items:start; min-width:0; width:100%; max-width:58rem; }
.detail :deep(.intro) {grid-area:intro} .detail :deep(.fields) {grid-area:fields;min-width:0} .detail :deep(.examples) {grid-area:samples;min-width:0;padding-top:1.85rem} .detail :deep(.endpoint) {display:flex;align-items:center;gap:.65rem;padding:.75rem;margin-top:1rem;background:var(--public-bg-soft);border:1px solid var(--public-border);border-radius:9px} .detail :deep(.endpoint code) { min-width:0;overflow-wrap:anywhere;font-size:.82rem; } .endpoint button {margin-left:auto;font-size:.76rem;white-space:nowrap;color:var(--public-accent-strong)}
.layout :deep(.prose) {font-size:.94rem;line-height:1.75;color:var(--public-body);overflow-wrap:anywhere;} .prose :deep(p + p) {margin-top:.75rem} .prose :deep(code) {font-size:.85em;background:var(--public-bg-soft);border-radius:4px;padding:.08em .24em} .prose :deep(a) {text-decoration:underline;color:var(--public-accent-strong)} .prose :deep(table) {width:100%;font-size:.82rem;margin:1rem 0} .prose :deep(th),.prose :deep(td) {text-align:left;padding:.45rem;border-bottom:1px solid var(--public-border)} .prose :deep(.command-block) {margin:1rem 0;border:1px solid var(--public-border);border-radius:8px;overflow:hidden} .prose :deep(.command-block-header) {display:flex;justify-content:space-between;padding:.4rem .7rem;background:var(--public-bg-soft);font-size:.8rem} .prose :deep(pre) {padding:.8rem;overflow-x:auto} .prose :deep(pre code) {background:transparent}
.detail :deep(.examples) { padding-top:0; }
.detail :deep(.model-examples h2) { font-size:1.25rem; font-weight:700; margin:1.5rem 0 .6rem; }
.detail :deep(.model-examples p + .seedance-examples) { margin-top:.75rem; }
@media(max-width:1023px){.reference{--public-nav-height:6.8rem}}
@media(max-width:760px){.layout{grid-template-columns:minmax(0,1fr);padding:1rem;gap:1rem}.reference-sidebar{position:static;max-height:none}.mobile-menu{display:block;width:100%;text-align:left;padding:.55rem .75rem;border:1px solid var(--public-border);border-radius:8px}.reference-sidebar nav:not(.opened){display:none}.cards{grid-template-columns:1fr}}
</style>
