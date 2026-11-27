<template>
  <section id="gateway-intro" ref="stage" class="constellation gateway-sky" aria-labelledby="gateway-title">
      <canvas ref="canvas" aria-hidden="true" @click="clearSelection"></canvas>
      <div aria-hidden="true" class="ambient-brands">
        <span v-for="model in ambientModels" :key="model.model" :style="{left:model.x+'%', top:model.y+'%'}"><ModelIcon :model="model.model" size="22px" /></span>
      </div>
      <button
        v-for="(model, index) in models"
        :key="model.name"
        :ref="element => { if (element) buttons[index] = element as HTMLButtonElement }"
        type="button"
        class="model-star"
        :class="{ 'is-active': activeIndex === index, 'mobile-hidden': index >= mobilePositions.length }"
        :style="{ '--x': model.x + '%', '--y': model.y + '%', '--mx': mobilePositions[index % mobilePositions.length][0] + '%', '--my': mobilePositions[index % mobilePositions.length][1] + '%', '--glow': model.glow }"
        :aria-label="model.name"
        :aria-describedby="activeIndex === index ? `model-name-${index}` : undefined"
        @pointerenter="event => { if (event.pointerType !== 'touch') hovered = index }"
        @pointerleave="hovered = -1"
        @focus="focused = index"
        @blur="focused = -1"
        @click.stop="selectModel(index)"
        @keydown.esc="clearSelection(); ($event.currentTarget as HTMLButtonElement).blur()"
      >
        <span class="model-symbol"><ModelIcon v-if="model.model" :model="model.model" size="27px" /><svg v-else width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" aria-hidden="true"><rect x="2" y="5" width="20" height="14" rx="3"/><path d="m10 9 5 3-5 3z"/></svg></span>
        <span v-if="activeIndex === index" :id="`model-name-${index}`" role="tooltip" class="model-tooltip" :class="{ 'tooltip-left': model.x > 80 }">{{ model.name }}</span>
      </button>
    <dialog ref="panel" class="provider-panel" aria-labelledby="provider-heading" @close="clearSelection" @click.self="panel?.close()">
      <div v-if="provider">
        <header>
          <h3 id="provider-heading">{{ t('home.gatewayCatalog.modelsFor', { provider: provider.name }) }}</h3>
          <button type="button" autofocus @click="panel?.close()">{{ t('home.gatewayCatalog.close') }}</button>
        </header>
        <template v-for="kind in (['chat', 'image', 'video'] as const)" :key="kind">
          <section v-if="provider[kind]?.length">
            <h4>{{ t(`home.gatewayCatalog.${kind}`) }}</h4>
            <ul><li v-for="id in provider[kind]" :key="id">{{ id }}</li></ul>
          </section>
        </template>
      </div>
    </dialog>
    <div ref="copy" class="gateway-intro-copy">
      <p class="home-gateway-kicker">{{ t('home.gatewayExplain.kicker') }}</p>
      <h2 id="gateway-title" class="home-gateway-title">{{ t('home.gatewayExplain.title') }}</h2>
      <p class="home-gateway-description">{{ t('home.gatewayExplain.description') }}</p>
    </div>
    <dl class="gateway-overview" :aria-label="t('home.gatewayCatalog.overview')" :title="t('home.gatewayCatalog.hint')">
      <div v-for="item in gatewayStats" :key="item.key">
        <dt>{{ t(`home.gatewayCatalog.${item.key}`) }}</dt><dd>{{ item.count }}</dd>
      </div>
    </dl>
    <RouterLink v-if="showModelPlaza" to="/models" class="gateway-catalog-link">{{ t('home.gatewayCatalog.viewAll') }} <span aria-hidden="true">→</span></RouterLink>
  </section>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import ModelIcon from '@/components/common/ModelIcon.vue'

import { useI18n } from 'vue-i18n'
import { useCanOpenModelPlaza } from './useCanOpenModelPlaza'
import { gatewayListings, gatewayProviders, gatewayStats } from './gatewayCatalog'

const { t } = useI18n()
const showModelPlaza = useCanOpenModelPlaza()
const panel = ref<HTMLDialogElement>()
const provider = computed(() => gatewayListings[selected.value])
const decorativeModels = [
  { name: 'OpenAI', model: 'gpt-4', x: 29, y: 39, glow: '#8d9b87' },
  { name: 'Claude', model: 'claude', x: 72, y: 64, glow: '#cc785c' },
  { name: 'Gemini', model: 'gemini', x: 69, y: 31, glow: '#8ca3bb' },
  { name: 'DeepSeek', model: 'deepseek', x: 23, y: 66, glow: '#8ba0be' },
  { name: 'Qwen', model: 'qwen', x: 59, y: 17, glow: '#a29ab7' },
  { name: 'Grok', model: 'grok', x: 81, y: 45, glow: '#9c9a92' },
  { name: 'Kimi', model: 'kimi', x: 40, y: 79, glow: '#a1ab8f' },
  { name: 'Mistral', model: 'mistral', x: 13, y: 26, glow: '#d5a16f' },
  { name: 'Llama', model: 'llama', x: 91, y: 70, glow: '#91acb8' },
  { name: 'Cohere', model: 'command-r', x: 10, y: 81, glow: '#9aaf98' },
  { name: 'GLM', model: 'glm-4', x: 37, y: 18, glow: '#a4aac3' },
  { name: 'MiniMax', model: 'minimax', x: 65, y: 82, glow: '#c69e91' },
  { name: 'Doubao', model: 'doubao', x: 7, y: 49, glow: '#9dacc3' },
  { name: 'Hunyuan', model: 'hunyuan', x: 20, y: 43, glow: '#94b2ae' },
  { name: 'Yi', model: 'yi-large', x: 93, y: 15, glow: '#b4ae8b' },
  { name: 'ERNIE', model: 'ernie', x: 82, y: 87, glow: '#adb1c9' },
  { name: 'Spark', model: 'spark', x: 24, y: 13, glow: '#86a4ba' },
  { name: 'Workers AI', model: '@cf/worker', x: 48, y: 12, glow: '#d7aa7e' },
  { name: 'Midjourney', model: 'midjourney', x: 32, y: 84, glow: '#a6a59b' },
  { name: 'Perplexity', model: 'perplexity', x: 70, y: 12, glow: '#8daead' },
  { name: 'Jina', model: 'jina', x: 31, y: 64, glow: '#a7a296' },
  { name: 'OpenRouter', model: 'openrouter', x: 88, y: 34, glow: '#ac9ec0' },
  { name: 'Suno', model: 'suno', x: 50, y: 85, glow: '#b4a19b' },
  { name: 'Ollama', model: 'ollama', x: 77, y: 23, glow: '#aba79e' },
  { name: '360 AI', model: '360', x: 6, y: 13, glow: '#9cae8b' },
  { name: 'Dify', model: 'dify', x: 92, y: 51, glow: '#a3abc5' },
  { name: 'Coze', model: 'coze', x: 16, y: 71, glow: '#a6a2c4' },
  { name: 'Imagen', model: 'imagen-3', x: 77, y: 75, glow: '#9faec0' },
]
const mobilePositions = [[9,10],[91,10],[25,9],[75,9],[42,10],[9,92],[25,90],[42,92],[58,92],[75,90],[91,92],[58,9]]
const ambientModels = decorativeModels.filter(m => !gatewayProviders.some(p => p.icon === m.model))
const catalogPositions = [[14,28],[85,30],[62,12],[8,59],[31,14],[90,57],[22,83],[44,85],[77,82],[46,10],[62,87],[84,72]]
const models = gatewayListings.map((p,i) => ({ name:p.name, model:p.icon, x:catalogPositions[i][0], y:catalogPositions[i][1], glow:decorativeModels[i].glow }))
const stage = ref<HTMLElement>()
const copy = ref<HTMLElement>()
const canvas = ref<HTMLCanvasElement>()
const buttons: HTMLButtonElement[] = []
const hovered = ref(-1)
const focused = ref(-1)
const selected = ref(-1)
const activeIndex = computed(() => hovered.value >= 0 ? hovered.value : selected.value >= 0 ? selected.value : focused.value)
const clearSelection = () => { selected.value = -1 }
async function selectModel(index: number) {
  selected.value = index
  await nextTick() // Mount the dialog heading and autofocus button before opening.
  panel.value?.showModal()
}

type Particle = { x: number; y: number; vx: number; vy: number; radius: number; phase: number }
let particles: Particle[] = []
let width = 0
let height = 0
let frame = 0
let lastTime = 0
let motionTime = 0
let visible = true
let reduced = false
let observer: ResizeObserver | undefined
let intersection: IntersectionObserver | undefined
let media: MediaQueryList | undefined
let context: CanvasRenderingContext2D | null = null
let safe = { left: 0, right: 0, top: 0, bottom: 0 }
const positions: { x: number; y: number }[] = []
const strengths = models.map(() => 0)
const drifts = models.map(() => ({ x: 0, y: 0, fromX: 0, fromY: 0, toX: (Math.random() - 0.5) * 14, toY: (Math.random() - 0.5) * 14, elapsed: 0, duration: 1.4 + Math.random() * 2.2 }))
const inText = (x: number, y: number, margin = 0) => x > safe.left - margin && x < safe.right + margin && y > safe.top - margin && y < safe.bottom + margin

function resize() {
  if (!stage.value || !canvas.value || !copy.value) return
  const bounds = stage.value.getBoundingClientRect()
  const text = copy.value.getBoundingClientRect()
  width = bounds.width
  height = bounds.height
  safe = { left: text.left - bounds.left - 24, right: text.right - bounds.left + 24, top: text.top - bounds.top - 20, bottom: text.bottom - bounds.top + 20 }
  const dpr = Math.min(window.devicePixelRatio || 1, 2)
  canvas.value.width = Math.round(width * dpr)
  canvas.value.height = Math.round(height * dpr)
  context?.setTransform(dpr, 0, 0, dpr, 0, 0)
  positions.length = 0
  models.forEach((model, index) => {
    const coordinate = width <= 640 ? mobilePositions[index % mobilePositions.length] : [model.x, model.y]
    const position = { x: width * coordinate[0] / 100, y: height * coordinate[1] / 100 }
    if (width >= 1024 && index < 6) {
      const left = text.left - bounds.left
      const top = text.top - bounds.top
      const aroundIntro = [
        [left + text.width * 0.2, top - 38],
        [left + text.width * 0.5, top - 38],
        [left + text.width * 0.8, top - 38],
        [left - 42, top + text.height * 0.5],
        [left + text.width * 0.22, top + text.height + 36],
        [left + text.width + 42, top + text.height * 0.5],
      ]
      ;[position.x, position.y] = aroundIntro[index]
    } else if (width > 640 && inText(position.x, position.y, 38)) {
      // Tablet copy nearly spans the stage; place the icons above/below it instead of offscreen.
      position.y = coordinate[1] < 50 ? safe.top - 28 : safe.bottom + 28
    }
    positions.push(position)
    if (buttons[index]) {
      buttons[index].style.left = `${position.x}px`
      buttons[index].style.top = `${position.y}px`
    }
  })
  particles = []
  const count = width <= 640 ? 54 : 154
  for (let i = 0; i < count; i++) {
    let x = Math.random() * width
    let y = Math.random() * height
    // Seed small constellations around each icon, leaving the headline clear.
    if (i < (width <= 640 ? mobilePositions.length * 3 : models.length * 3)) {
      const anchor = positions[Math.floor(i / 3)]
      const angle = Math.random() * Math.PI * 2
      const distance = 30 + Math.random() * 65
      x = Math.max(8, Math.min(width - 8, anchor.x + Math.cos(angle) * distance))
      y = Math.max(8, Math.min(height - 8, anchor.y + Math.sin(angle) * distance))
    }
    if (inText(x, y, 8)) continue
    particles.push({ x, y, vx: (Math.random() - 0.5) * 9, vy: (Math.random() - 0.5) * 9, radius: 0.65 + Math.random() * 0.95, phase: Math.random() * Math.PI * 2 })
  }
  render(0)
  schedule()
}
function segmentCrossesText(a: { x: number; y: number }, b: { x: number; y: number }) {
  // Every edge of our text exclusion area is axis-aligned; clipping avoids even grazing it.
  let near = 0
  let far = 1
  const dx = b.x - a.x
  const dy = b.y - a.y
  for (const [p, q] of [[-dx, a.x - safe.left], [dx, safe.right - a.x], [-dy, a.y - safe.top], [dy, safe.bottom - a.y]]) {
    if (p === 0) { if (q < 0) return false; continue }
    const ratio = q / p
    if (p < 0) near = Math.max(near, ratio)
    else far = Math.min(far, ratio)
    if (near > far) return false
  }
  return true
}
function line(a: { x: number; y: number }, b: { x: number; y: number }, alpha: number, active = false) {
  if (!context || segmentCrossesText(a, b)) return
  context.beginPath()
  context.moveTo(a.x, a.y)
  context.lineTo(b.x, b.y)
  context.strokeStyle = active ? `rgba(169,88,62,${alpha})` : `rgba(142,139,130,${alpha})`
  context.lineWidth = active ? 0.85 : 0.6
  context.stroke()
}
function render(dt: number) {
  if (!context) return
  context.clearRect(0, 0, width, height)
  const total = width <= 640 ? mobilePositions.length : models.length
  positions.forEach((position, index) => {
    if (index >= total) return
    const active = activeIndex.value === index
    strengths[index] = reduced ? Number(active) : strengths[index] + (Number(active) - strengths[index]) * Math.min(1, dt * 9)
    const drift = drifts[index]
    if (reduced) { drift.x = 0; drift.y = 0 }
    else if (!active && dt > 0) {
      drift.elapsed += dt
      if (drift.elapsed >= drift.duration) {
        drift.fromX = drift.x
        drift.fromY = drift.y
        drift.toX = (Math.random() - 0.5) * 14
        drift.toY = (Math.random() - 0.5) * 14
        drift.elapsed = 0
        drift.duration = 1.4 + Math.random() * 2.2
      }
      const progress = Math.min(drift.elapsed / drift.duration, 1)
      const eased = progress * progress * (3 - 2 * progress)
      drift.x = drift.fromX + (drift.toX - drift.fromX) * eased
      drift.y = drift.fromY + (drift.toY - drift.fromY) * eased
    }
    const origin = { x: position.x + drift.x, y: position.y + drift.y }
    buttons[index]?.style.setProperty('transform', `translate(${drift.x}px, ${drift.y}px)`)
    const nearby = particles.map(p => ({ particle: p, distance: Math.hypot(p.x - origin.x, p.y - origin.y) }))
      .filter(item => item.distance < (width <= 640 ? 115 : 165))
      .sort((a, b) => a.distance - b.distance).slice(0, active || strengths[index] > 0.05 ? 5 : 2)
    nearby.forEach(({ particle, distance }) => {
      const intensity = strengths[index]
      line(origin, particle, (0.11 + intensity * 0.49) * (1 - distance / 220), intensity > 0.1)
      if (intensity > 0.1) {
        context!.beginPath()
        context!.arc(particle.x, particle.y, particle.radius + intensity * 0.8, 0, Math.PI * 2)
        context!.fillStyle = `rgba(169,88,62,${intensity * 0.65})`
        context!.fill()
      }
    })
    if (nearby.length > 1) line(nearby[0].particle, nearby[1].particle, 0.10 + strengths[index] * 0.2, strengths[index] > 0.1)
  })
  particles.forEach(p => {
    const previous = { x: p.x, y: p.y }
    p.x += p.vx * dt
    p.y += p.vy * dt
    if (p.x < 3 || p.x > width - 3) { p.vx *= -1; p.x = Math.max(3, Math.min(width - 3, p.x)) }
    if (p.y < 3 || p.y > height - 3) { p.vy *= -1; p.y = Math.max(3, Math.min(height - 3, p.y)) }
    if (inText(p.x, p.y, 8)) { p.x = previous.x; p.y = previous.y; p.vx *= -1; p.vy *= -1 }
    const alpha = 0.23 + (Math.sin(motionTime * 0.7 + p.phase) + 1) * 0.14
    context!.beginPath()
    context!.arc(p.x, p.y, p.radius, 0, Math.PI * 2)
    context!.fillStyle = `rgba(142,119,97,${alpha})`
    context!.shadowBlur = 5
    context!.shadowColor = 'rgba(204,120,92,0.22)'
    context!.fill()
    context!.shadowBlur = 0
  })
}
function tick(time: number) {
  frame = 0
  const dt = lastTime ? Math.min((time - lastTime) / 1000, 0.05) : 0
  lastTime = time
  motionTime += dt
  render(dt)
  schedule()
}
function schedule() {
  if (context && width && height && !frame && !reduced && visible && !document.hidden) frame = requestAnimationFrame(tick)
}
function syncPlayback() {
  cancelAnimationFrame(frame)
  frame = 0
  lastTime = 0
  render(0)
  schedule()
}
function motionChanged() { reduced = media?.matches ?? false; syncPlayback() }
watch(activeIndex, () => { if (reduced) render(0) })
onMounted(() => {
  context = canvas.value!.getContext('2d')
  media = matchMedia('(prefers-reduced-motion: reduce)')
  reduced = media.matches
  media.addEventListener('change', motionChanged)
  document.addEventListener('visibilitychange', syncPlayback)
  if (typeof ResizeObserver !== 'undefined') {
    observer = new ResizeObserver(resize)
    observer.observe(stage.value!)
    observer.observe(copy.value!)
  } else {
    window.addEventListener('resize', resize)
  }
  if (typeof IntersectionObserver !== 'undefined') {
    intersection = new IntersectionObserver(([entry]) => { visible = entry.isIntersecting; syncPlayback() })
    intersection.observe(stage.value!)
  }
  resize()
})
onBeforeUnmount(() => {
  cancelAnimationFrame(frame)
  observer?.disconnect()
  window.removeEventListener('resize', resize)
  intersection?.disconnect()
  media?.removeEventListener('change', motionChanged)
  document.removeEventListener('visibilitychange', syncPlayback)
})
</script>

<style scoped>
.constellation { position: relative; isolation: isolate; display: grid; align-content: center; justify-items: center; gap: clamp(40px, 5vw, 72px); min-height: clamp(580px, 47vw, 660px); padding: 54px 0 66px; border-radius: 18px; scroll-margin-top: 100px; overflow: hidden; background: radial-gradient(ellipse at 50% 54%, #faf9f5 19%, #f7f5f0 65%, #f3f0ea 115%); }
.gateway-intro-copy { position: relative; z-index: 1; width: min(calc(100% - 40px), 54rem); text-align: center; text-wrap: balance; background: radial-gradient(ellipse, #faf9f5 55%, transparent 78%); }
.home-gateway-kicker { color: #a9583e; font-size: .82rem; font-weight: 650; line-height: 1.5; }
.home-gateway-title { margin-top: 1rem; color: #141413; font: 400 3.08rem/1.1 var(--public-font-display); }
.home-gateway-description { margin: 1.35rem auto 0; max-width: 36em; color: #3d3d3a; font-size: 1.08rem; line-height: 1.85; }
.model-star { opacity: .36; }
.model-star:is(:hover,:focus-visible,.is-active) { opacity: 1; }
@media (max-width:680px) { .gateway-sky { padding:52px 0 32px; gap:32px; } }
@media (max-width:640px) { .home-gateway-title { font-size:1.95rem; line-height:1.14; margin-top:.82rem; } .home-gateway-description { font-size:1rem; line-height:1.75; } }
.gateway-overview { position:relative; z-index:1; display:grid; grid-template-columns:repeat(3,1fr); width:min(576px,calc(100% - 48px)); margin:0; padding:20px 0; text-align:center; border-block:1px solid #ded8cc; background:#faf9f5eb; color:#292720; }
.gateway-overview > div { display:flex; flex-direction:column-reverse; gap:4px; }
.gateway-overview > div + div { border-left:1px solid #ded8cc; }
.gateway-catalog-link { position:relative; top:10px; z-index:1; display:inline-flex; align-items:center; gap:8px; margin-top:clamp(-40px,-2vw,-12px); min-height:44px; padding:0 18px; color:#87492e; font-size:14px; }
.gateway-catalog-link:hover, .gateway-catalog-link:focus-visible { text-decoration:underline; text-underline-offset:3px; }
.gateway-overview dt { font-size:13px; color:#665f54; }
.gateway-overview dd { margin:0; font-size:30px; line-height:1.15; font-weight:550; }
.provider-panel { width:min(390px,calc(100% - 32px)); max-height:75svh; margin:auto; overflow:auto; padding:0; border:1px solid #ded8cc; border-radius:16px; background:#fffdf9; color:#292720; }
.provider-panel > div { padding:22px; }
.provider-panel::backdrop { background:#25201855; }
.provider-panel header { display:flex; justify-content:space-between; align-items:center; gap:12px; }
.provider-panel h3 { font-size:18px; font-weight:600; }
.provider-panel button { padding:7px 12px; background:#f2ede5; border-radius:7px; }
.provider-panel h4 { margin:14px 0 5px; color:#945438; font-size:13px; }
.provider-panel li { font-size:14px; line-height:1.7; }
.constellation canvas { position: absolute; inset: 0; width: 100%; height: 100%; }
.ambient-brands { position:absolute; inset:0; pointer-events:none; }
.ambient-brands > span { position:absolute; transform:translate(-50%,-50%); opacity:.22; filter:saturate(.55); }
@media (max-width:640px) { .ambient-brands > span { opacity:.14; } .ambient-brands > span:nth-child(even) { display:none; } }
.model-star { position: absolute; z-index: 2; left: var(--x); top: var(--y); width: 48px; height: 48px; margin: -24px 0 0 -24px; padding: 10px; border: 0; background: transparent; border-radius: 50%; cursor: pointer; outline: none; }
.model-symbol { display: flex; align-items: center; justify-content: center; width: 100%; height: 100%; opacity: 0.65; filter: saturate(0.55); transition: opacity 180ms, filter 180ms, transform 180ms; }
.model-symbol::before { content: ''; position: absolute; inset: -8px; z-index: -1; border-radius: 50%; background: radial-gradient(circle, var(--glow), transparent 68%); opacity: 0.12; filter: blur(6px); transition: opacity 180ms; }
.model-star.is-active .model-symbol { opacity: 1; filter: saturate(0.8) drop-shadow(0 0 7px color-mix(in srgb, var(--glow) 35%, transparent)); transform: scale(1.13); }
.model-star.is-active .model-symbol::before { opacity: 0.26; }
.model-star:focus-visible { outline: 1px solid #a9583e; outline-offset: 3px; }
.model-tooltip { position: absolute; left: calc(100% + 5px); top: 50%; transform: translateY(-50%); padding: 5px 9px; border-radius: 6px; background: #fffdf9; border: 1px solid #e6dfd8; box-shadow: 0 3px 12px #4538290a; white-space: nowrap; color: #504b43; font-size: 11px; font-weight: 550; pointer-events: none; animation: tooltip-in 160ms ease-out; }
.model-tooltip.tooltip-left { left: auto; right: calc(100% + 5px); }
@keyframes tooltip-in { from { opacity: 0; translate: -3px 0; } to { opacity: 1; translate: 0 0; } }
@media (max-width: 640px) {
  .model-star { left: var(--mx); top: var(--my); }
  .model-star.mobile-hidden { display: none; }
  .model-tooltip { left: 50%; top: calc(100% + 2px); transform: translateX(-50%); }
  .model-tooltip.tooltip-left { left: 50%; right: auto; }
}
@media (prefers-reduced-motion: reduce) {
  *, *::before { animation: none !important; transition: none !important; }
}
</style>
